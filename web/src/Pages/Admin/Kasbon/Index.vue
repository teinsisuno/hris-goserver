<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { useWorkBaseStore } from '@/Stores/workBase'
import { usePermissionStore } from '@/Stores/permission'
import PageTabs from '@/Components/PageTabs.vue'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import Badge from '@/Components/Badge.vue'
import DataTable from '@/Components/Table/DataTable.vue'

/**
 * **Kasbon** — daftar karyawan yang punya kasbon pada satu periode gaji.
 *
 * Bukan halaman pengajuan. Tidak ada alur ajukan → setujui → cairkan, tidak ada
 * tenor atau cicilan: HR hanya mengisi nominal potongan per karyawan per periode,
 * dan **payroll yang mengambilnya** saat Simpan/Finalisasi di Gaji Karyawan
 * (`pay_records.cashbon`). Karena itu tidak ada angka kedua yang tersimpan di
 * halaman ini — satu sumber, satu tabel `employee_kasbon`.
 *
 * Karyawannya tetap urutan baku (S15): **work_base → Karyawan Periode**. Kasbon
 * adalah potongan atas upah periode itu, jadi orang yang tidak digaji periode
 * tersebut tidak muncul di sini.
 */
const route = useRoute()
const api = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

const ready = ref(false)
const loading = ref(false)
const saving = ref(false)
const locked = ref(false)
const periods = ref([])
const periodId = ref(null)
const rows = ref([])
const pagination = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })
const summary = ref({ members: 0, with_kasbon: 0, without_kasbon: 0, total: 0, average: 0 })
const currentPage = ref(1)
const search = ref('')

/**
 * Perubahan yang belum disimpan: `employee_id → { amount, notes }`.
 *
 * Disimpan terpisah dari `rows` supaya isian tidak hilang saat HR berpindah
 * halaman tabel atau mengganti pencarian — yang dikirim ke server saat Simpan
 * adalah seluruh isian yang berubah, bukan hanya yang terlihat di layar.
 */
const edits = ref({})

const canEdit = computed(() => permission.canProcess('kasbon') && !locked.value)

const editHint = computed(() => {
  if (locked.value) return 'Payroll periode ini sudah dikunci.'
  if (!canEdit.value) return 'Tidak punya izin mengubah kasbon.'
  return ''
})

// ── Pita work base ───────────────────────────────────────────────────────
const tabs = computed(() => {
  if (!ready.value) return []

  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && tabs.value.some((tab) => tab.key === value)) return value

  return tabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))
const activePeriod = computed(() => periods.value.find((period) => period.id === periodId.value) || null)

// Daftar ter-paginasi di server dan sudah berurut nama; pengurutan bawaan
// DataTable hanya menyortir satu halaman, jadi dimatikan.
const headers = [
  { key: 'name', label: 'Karyawan', sortable: false },
  { key: 'amount', label: 'Nominal Kasbon (Rp)', align: 'right', sortable: false, width: '190px' },
  { key: 'notes', label: 'Keterangan', sortable: false },
  { key: 'has_kasbon', label: 'Status', align: 'center', sortable: false, width: '110px' },
]

const emptyText = computed(() => {
  if (!periodId.value) return 'Pilih periode payroll untuk melihat daftar kasbon.'
  if ((summary.value.members ?? 0) === 0) {
    return 'Belum ada karyawan di daftar Karyawan Periode untuk periode & buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.'
  }
  return 'Tidak ada karyawan yang cocok dengan pencarian.'
})

const dirtyCount = computed(() => Object.keys(edits.value).length)

const dirtyTotal = computed(() => Object.values(edits.value).reduce((sum, item) => sum + (Number(item.amount) || 0), 0))

/** Rp 1.234.567 — dipakai kartu ringkasan. */
function formatRupiah(value) {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(Number(value) || 0)
}

// ── Isian yang belum disimpan ────────────────────────────────────────────
function draftOf(row) {
  return edits.value[row.employee_id]
}

function amountOf(row) {
  const draft = draftOf(row)

  return draft ? Number(draft.amount) || 0 : Number(row.amount) || 0
}

function notesOf(row) {
  const draft = draftOf(row)

  return draft ? (draft.notes ?? '') : (row.notes ?? '')
}

function isDirty(row) {
  return Boolean(draftOf(row))
}

/** Tandai baris berubah; isian disalin supaya Batal bisa mengembalikannya. */
function touch(row) {
  if (!edits.value[row.employee_id]) {
    edits.value[row.employee_id] = {
      employee_id: row.employee_id,
      amount: Number(row.amount) || 0,
      notes: row.notes ?? '',
    }
  }

  return edits.value[row.employee_id]
}

function setAmount(row, value) {
  if (!canEdit.value) return

  touch(row).amount = value === '' ? 0 : Math.max(0, Number(value) || 0)
}

function setNotes(row, value) {
  if (!canEdit.value) return

  touch(row).notes = value
}

function discardEdits() {
  edits.value = {}
}

// ── Pemuatan data ────────────────────────────────────────────────────────
function today() {
  const now = new Date()
  const pad = (value) => String(value).padStart(2, '0')

  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}

function defaultPeriod() {
  const now = today()

  return periods.value.find((period) => period.start_date <= now && period.end_date >= now)
    ?? periods.value.find((period) => period.start_date <= now)
    ?? periods.value[0]
    ?? null
}

async function loadPeriods() {
  try {
    const response = await api.get('/api/v1/kasbon/periods')
    periods.value = response.data || []

    if (! periodId.value && periods.value.length) {
      periodId.value = defaultPeriod()?.id ?? periods.value[0].id
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

async function loadKasbon() {
  if (! periodId.value || ! activeWorkBase.value?.id) {
    rows.value = []
    pagination.value = { current_page: 1, last_page: 1, per_page: 25, total: 0 }
    summary.value = { members: 0, with_kasbon: 0, without_kasbon: 0, total: 0, average: 0 }
    locked.value = false

    return
  }

  loading.value = true

  try {
    const params = new URLSearchParams()
    params.set('pay_period_id', periodId.value)
    params.set('work_base_id', activeWorkBase.value.id)
    params.set('page', currentPage.value)
    params.set('per_page', pagination.value.per_page || 25)
    if (search.value) params.set('search', search.value)

    const response = await api.get(`/api/v1/kasbon?${params}`)

    rows.value = response.data || []
    pagination.value = response.meta || {}
    summary.value = response.summary || summary.value
    locked.value = Boolean(response.locked)
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar kasbon.')
    rows.value = []
    locked.value = false
  } finally {
    loading.value = false
  }
}

// ── Simpan ───────────────────────────────────────────────────────────────
async function saveKasbon() {
  if (! periodId.value || ! activeWorkBase.value?.id || dirtyCount.value === 0 || !canEdit.value) return

  saving.value = true

  try {
    const items = Object.values(edits.value).map((item) => ({
      employee_id: item.employee_id,
      amount: Number(item.amount) || 0,
      notes: item.notes === '' ? null : item.notes,
    }))

    const response = await api.post('/api/v1/kasbon/save', {
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
      items,
    })

    notification.success(response.message || 'Kasbon berhasil disimpan.')
    edits.value = {}
    await loadKasbon()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan kasbon.')
  } finally {
    saving.value = false
  }
}

function goToPage(page) {
  if (page < 1 || page > (pagination.value.last_page ?? 1)) return

  currentPage.value = page
  loadKasbon()
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    loadKasbon()
  }, 400)
})

// `flush: 'sync'` menahan pemuatan ganda saat halaman pertama kali dibuka:
// watcher ikut menyala ketika work base & periode baru terisi, dan saat itu
// `ready` masih false.
watch(
  [periodId, () => activeWorkBase.value?.id],
  () => {
    if (!ready.value) return

    // Ganti periode/buku = ganti daftar; isian yang belum disimpan tidak
    // dibawa ke daftar lain supaya tidak tersimpan ke periode yang salah.
    discardEdits()
    currentPage.value = 1
    loadKasbon()
  },
  { flush: 'sync' },
)

onMounted(async () => {
  await Promise.all([workBase.fetch(), loadPeriods()])
  ready.value = true
  await loadKasbon()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Kasbon</h1>
        <p class="ui-page-sub">
          Daftar karyawan yang punya kasbon pada periode ini beserta nominal potongannya.
          Potongan ini yang diambil payroll saat Simpan/Finalisasi di Gaji Karyawan.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton
          v-if="dirtyCount > 0"
          variant="secondary"
          :disabled="saving"
          @click="discardEdits"
        >
          Batalkan Perubahan
        </BaseButton>

        <BaseButton
          variant="primary"
          :loading="saving"
          :disabled="!canEdit || dirtyCount === 0 || !periodId"
          :title="editHint"
          @click="saveKasbon"
        >
          <template #icon-left><i class="bx bx-save text-lg"></i></template>
          Simpan Kasbon
        </BaseButton>
      </div>
    </div>

    <div
      v-if="locked"
      class="flex items-start gap-2 rounded-md border border-(--warning) bg-(--bg-card) px-3 py-2 text-xs text-(--text-main)"
    >
      <i class="bx bx-lock-alt text-base text-(--warning)"></i>
      <span>Payroll periode ini sudah dikunci. Buka kunci di halaman Gaji Karyawan untuk mengubah kasbon.</span>
    </div>

    <!-- Ringkasan. Angkanya untuk seluruh anggota periode di buku ini. -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Karyawan Periode</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.members ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">anggota buku ini</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Punya Kasbon</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.with_kasbon ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">{{ summary.without_kasbon ?? 0 }} tanpa kasbon</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Total Kasbon</p>
        <p class="text-lg font-bold text-(--primary) leading-tight">{{ formatRupiah(summary.total) }}</p>
        <p class="text-[11px] text-(--text-soft)">seluruh karyawan periode</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Belum Disimpan</p>
        <p class="text-xl font-bold leading-tight" :class="dirtyCount > 0 ? 'text-(--warning)' : 'text-(--text-main)'">
          {{ dirtyCount }}
        </p>
        <p class="text-[11px] text-(--text-soft)">
          <template v-if="dirtyCount > 0">{{ formatRupiah(dirtyTotal) }} menunggu disimpan</template>
          <template v-else>semua perubahan tersimpan</template>
        </p>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <label class="text-xs font-medium text-(--text-muted)" for="kasbon-period">Periode</label>
        <select
          id="kasbon-period"
          v-model="periodId"
          class="ui-select w-52"
          :disabled="periods.length === 0"
        >
          <option v-if="periods.length === 0" :value="null">Belum ada periode</option>
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }}
          </option>
        </select>

        <div class="relative w-64">
          <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
          <input
            v-model="search"
            type="search"
            class="ui-input ui-input-icon"
            placeholder="Cari nama, kode, atau NIP…"
          />
        </div>

        <span class="text-xs text-(--text-muted)">
          {{ pagination.total ?? 0 }} karyawan
          <template v-if="activePeriod"> · {{ activePeriod.name }}</template>
        </span>

        <span class="hidden xl:inline ml-auto text-xs text-(--text-soft)">
          Isi nominal lalu klik Simpan — nol berarti tidak punya kasbon
        </span>
      </div>

      <DataTable
        :headers="headers"
        :items="rows"
        :loading="loading"
        :empty-text="emptyText"
        :pagination="pagination"
        @page-change="goToPage"
      >
        <template #item.name="{ item }">
          <div class="font-medium text-(--text-main)">{{ item.name }}</div>
          <div class="text-xs text-(--text-muted)">
            {{ item.employee_code }}<template v-if="item.nip"> · {{ item.nip }}</template>
          </div>
        </template>

        <template #item.amount="{ item }">
          <div class="flex items-center justify-end gap-2" @click.stop>
            <span class="text-xs text-(--text-soft)">Rp</span>
            <input
              type="number"
              min="0"
              step="1"
              inputmode="numeric"
              placeholder="0"
              class="ui-input w-32 text-right"
              :class="isDirty(item) ? 'border-(--warning)' : ''"
              :value="amountOf(item)"
              :disabled="!canEdit"
              :title="editHint"
              @input="setAmount(item, $event.target.value)"
            />
          </div>
        </template>

        <template #item.notes="{ item }">
          <input
            type="text"
            class="ui-input"
            placeholder="Keterangan (opsional)"
            :value="notesOf(item)"
            :disabled="!canEdit"
            :title="editHint"
            @click.stop
            @input="setNotes(item, $event.target.value)"
          />
        </template>

        <template #item.has_kasbon="{ item }">
          <Badge :variant="amountOf(item) > 0 ? 'success' : 'neutral'">
            {{ amountOf(item) > 0 ? 'Ada Kasbon' : 'Tidak Ada' }}
          </Badge>
        </template>
      </DataTable>
    </BaseCard>

    <p v-if="dirtyCount > 0" class="text-xs text-(--warning)">
      Ada {{ dirtyCount }} isian yang belum disimpan. Pindah periode atau buku akan membuang isian ini.
    </p>
  </div>
</template>
