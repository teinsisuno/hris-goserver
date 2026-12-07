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
 * **Keanggotaan BPJS** — daftar peserta BPJS pada satu periode payroll.
 *
 * Karyawannya **tidak** diambil dari tabel BPJS, melainkan lewat urutan baku
 * `docs/00-fondasi.md` §13.1 **S15**:
 *
 *     work_base (pita tab, wajib) → Karyawan Periode (periode terpilih) → pencarian
 *
 * Jadi orang yang belum ditandai HR di tab **Karyawan Periode** (Pengelolaan
 * Gaji) memang tidak muncul di sini — sama seperti grid hak komponen. Halaman
 * ini menjawab "peserta program apa", bukan "siapa yang digaji".
 *
 * Satu baris tabel = satu karyawan × satu periode, dengan tiga centang:
 * BPJS TK, BPJS KES, BPJS PENSIUN. Centang langsung tersimpan (tanpa tombol
 * Simpan) supaya yang terlihat dan yang tersimpan tidak pernah berbeda.
 *
 * Karyawan yang belum pernah diatur periode ini tampil dengan **bawaan sistem**
 * (ketiga program diikuti) dan bertanda "Bawaan" — centangnya menunjukkan
 * keadaan yang berlaku, tanda itu menunjukkan bahwa HR belum memutuskan.
 */
const route = useRoute()
const api = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

const ready = ref(false)
const loading = ref(false)
const periods = ref([])
const periodId = ref(null)
const rows = ref([])
const pagination = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })
const summary = ref({ total: 0, configured: 0, tk: 0, ks: 0, pen: 0 })
const currentPage = ref(1)
const search = ref('')
// Penanda baris yang sedang menyimpan — mencegah klik ganda pada baris yang sama.
const savingRows = ref({})

const canEdit = computed(() => permission.canUpdate('bpjs_membership'))

// ── Pita work base ───────────────────────────────────────────────────────
// Tab aktif hidup di URL (`?tab=CODE`), pola yang sama dengan Pengelolaan Gaji
// dan Pengelolaan Karyawan. Daftar tab ditahan sampai work base selesai dimuat,
// kalau tidak PageTabs menormalkan URL ke tab kosong.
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

// Daftar ini ter-paginasi di server dan sudah berurut nama dari server, jadi
// pengurutan bawaan DataTable (yang hanya menyortir halaman yang tampil) dimatikan:
// kalau dibiarkan, HR bisa mengira urutannya berlaku untuk seluruh periode.
const headers = [
  { key: 'name', label: 'Karyawan', sortable: false },
  { key: 'bpjs_ketenagakerjaan_no', label: 'No. BPJS TK', sortable: false, width: '150px' },
  { key: 'bpjs_kesehatan_no', label: 'No. BPJS KES', sortable: false, width: '150px' },
  { key: 'has_bpjs_tk', label: 'BPJS TK', align: 'center', sortable: false, width: '92px' },
  { key: 'has_bpjs_ks', label: 'BPJS KES', align: 'center', sortable: false, width: '92px' },
  { key: 'has_bpjs_pen', label: 'BPJS PENSIUN', align: 'center', sortable: false, width: '108px' },
  { key: 'kesehatan_dependents', label: 'Tanggungan KES', align: 'center', sortable: false, width: '126px' },
  { key: 'configured', label: 'Sumber', align: 'center', sortable: false, width: '96px' },
]

const emptyText = computed(() => {
  if (!periodId.value) return 'Pilih periode payroll untuk melihat keanggotaan.'
  if ((summary.value.total ?? 0) === 0) {
    return 'Belum ada karyawan di daftar Karyawan Periode untuk periode & buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.'
  }
  return 'Tidak ada karyawan yang cocok dengan pencarian.'
})

// ── Pemuatan data ────────────────────────────────────────────────────────
/** Tanggal hari ini menurut waktu setempat — bukan UTC, supaya batas periode tidak meleset sehari. */
function today() {
  const now = new Date()
  const pad = (value) => String(value).padStart(2, '0')

  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}

/** Periode yang paling mungkin sedang dikerjakan: yang memuat hari ini, lalu yang terbaru. */
function defaultPeriod() {
  const now = today()

  return periods.value.find((period) => period.start_date <= now && period.end_date >= now)
    ?? periods.value.find((period) => period.start_date <= now)
    ?? periods.value[0]
    ?? null
}

async function loadPeriods() {
  try {
    const response = await api.get('/api/v1/bpjs/periods')
    periods.value = response.data || []

    if (!periodId.value && periods.value.length) {
      periodId.value = defaultPeriod()?.id ?? periods.value[0].id
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

async function loadMembers() {
  if (!periodId.value || !activeWorkBase.value?.id) {
    rows.value = []
    pagination.value = { current_page: 1, last_page: 1, per_page: 25, total: 0 }
    summary.value = { total: 0, configured: 0, tk: 0, ks: 0, pen: 0 }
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

    const response = await api.get(`/api/v1/bpjs/keanggotaan?${params}`)

    rows.value = response.data || []
    pagination.value = response.meta || {}
    summary.value = response.summary || { total: 0, configured: 0, tk: 0, ks: 0, pen: 0 }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat keanggotaan BPJS.')
    rows.value = []
  } finally {
    loading.value = false
  }
}

// ── Menyimpan centang ────────────────────────────────────────────────────
/**
 * Perubahan dikirim apa adanya, lalu dikembalikan bila server menolak — supaya
 * tampilan tidak pernah berbohong tentang apa yang tersimpan.
 */
async function toggle(row, field, event) {
  const next = event.target.checked
  const previous = row[field]
  const wasConfigured = row.configured

  row[field] = next
  row.configured = true
  savingRows.value = { ...savingRows.value, [row.id]: true }

  try {
    const response = await api.put(`/api/v1/bpjs/keanggotaan/${row.id}`, {
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
      [field]: next,
    })

    Object.assign(row, response.data || {})
    adjustSummary(field, previous, next, wasConfigured)
  } catch (error) {
    row[field] = previous
    row.configured = wasConfigured
    event.target.checked = previous
    notification.error(error.message || 'Gagal menyimpan keanggotaan.')
  } finally {
    const pending = { ...savingRows.value }
    delete pending[row.id]
    savingRows.value = pending
  }
}

/**
 * Angka di kepala halaman ikut bergerak tanpa memuat ulang tabel.
 *
 * Anggota tanpa baris `employee_bpjs` sudah dihitung sebagai peserta (bawaan
 * `true`), jadi menyalakan centangnya tidak menambah jumlah peserta — yang
 * bertambah hanya "sudah diatur". Mematikan centang baru mengurangi.
 */
async function saveDependents(row, event) {
  const raw = Number(event.target.value)
  const next = Number.isFinite(raw) ? Math.min(5, Math.max(0, Math.trunc(raw))) : 0
  const previous = row.kesehatan_dependents ?? 0

  event.target.value = next
  if (next === previous) return

  row.kesehatan_dependents = next
  savingRows.value = { ...savingRows.value, [row.id]: true }

  try {
    const response = await api.put(`/api/v1/bpjs/keanggotaan/${row.id}`, {
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
      kesehatan_dependents: next,
    })

    Object.assign(row, response.data || {})
  } catch (error) {
    row.kesehatan_dependents = previous
    event.target.value = previous
    notification.error(error.message || 'Gagal menyimpan tanggungan KES.')
  } finally {
    const pending = { ...savingRows.value }
    delete pending[row.id]
    savingRows.value = pending
  }
}

function adjustSummary(field, before, after, wasConfigured) {
  const next = { ...summary.value }

  if (!wasConfigured) next.configured = (next.configured ?? 0) + 1

  if (before !== after) {
    const key = field === 'has_bpjs_tk' ? 'tk' : field === 'has_bpjs_ks' ? 'ks' : 'pen'
    const total = next.total ?? 0
    next[key] = Math.max(0, Math.min(total, (next[key] ?? 0) + (after ? 1 : -1)))
  }

  summary.value = next
}

function goToPage(page) {
  if (page < 1 || page > (pagination.value.last_page ?? 1)) return

  currentPage.value = page
  loadMembers()
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    loadMembers()
  }, 400)
})

// Buku & periode adalah dua sumbu yang menentukan himpunannya, jadi setiap
// perubahan memuat ulang dari halaman pertama. `flush: 'sync'` menahan
// pemuatan ganda saat halaman pertama kali dibuka: watcher ikut menyala ketika
// work base & periode baru terisi, dan pada saat itu `ready` masih false.
watch(
  [periodId, () => activeWorkBase.value?.id],
  () => {
    if (!ready.value) return

    currentPage.value = 1
    loadMembers()
  },
  { flush: 'sync' },
)

onMounted(async () => {
  await Promise.all([workBase.fetch(), loadPeriods()])
  ready.value = true
  await loadMembers()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Keanggotaan BPJS</h1>
        <p class="ui-page-sub">
          Peserta BPJS TK, BPJS KES, dan BPJS PENSIUN pada satu periode payroll.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="secondary" :loading="loading" @click="loadMembers">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>
      </div>
    </div>

    <!-- Ringkasan peserta. Angkanya untuk seluruh anggota periode di buku ini,
         bukan hanya halaman yang tampil. -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Karyawan Periode</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.total ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">
          {{ summary.configured ?? 0 }} sudah diatur · {{ (summary.total ?? 0) - (summary.configured ?? 0) }} bawaan
        </p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Peserta BPJS TK</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.tk ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">Ketenagakerjaan</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Peserta BPJS KES</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.ks ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">Kesehatan</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Peserta BPJS PENSIUN</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.pen ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">Jaminan Pensiun</p>
      </div>
    </div>

    <BaseCard padding="p-0">
      <!-- Pita toolbar: periode + pencarian. Periode wajib — himpunan karyawan
           ditentukan oleh periode dan buku sekaligus. -->
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <label class="text-xs font-medium text-(--text-muted)" for="bpjs-period">Periode</label>
        <select
          id="bpjs-period"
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

        <span v-if="!canEdit" class="ml-auto text-xs text-(--text-warning)">
          Hanya lihat — centang nonaktif
        </span>
        <span v-else class="hidden xl:inline ml-auto text-xs text-(--text-soft)">
          Centang & tanggungan langsung tersimpan · “Bawaan” = belum diatur periode ini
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

        <template #item.bpjs_ketenagakerjaan_no="{ item, value }">
          <span v-if="value" class="tabular-nums">{{ value }}</span>
          <span v-else class="text-xs italic text-(--text-soft)">-</span>
        </template>

        <template #item.bpjs_kesehatan_no="{ item, value }">
          <span v-if="value" class="tabular-nums">{{ value }}</span>
          <span v-else class="text-xs italic text-(--text-soft)">-</span>
        </template>

        <template #item.has_bpjs_tk="{ item }">
          <input
            type="checkbox"
            class="ui-checkbox"
            :checked="item.has_bpjs_tk"
            :disabled="!canEdit || savingRows[item.id]"
            :title="`BPJS TK — ${item.name}`"
            :aria-label="`BPJS TK untuk ${item.name}`"
            @change="toggle(item, 'has_bpjs_tk', $event)"
          />
        </template>

        <template #item.has_bpjs_ks="{ item }">
          <input
            type="checkbox"
            class="ui-checkbox"
            :checked="item.has_bpjs_ks"
            :disabled="!canEdit || savingRows[item.id]"
            :title="`BPJS KES — ${item.name}`"
            :aria-label="`BPJS KES untuk ${item.name}`"
            @change="toggle(item, 'has_bpjs_ks', $event)"
          />
        </template>

        <template #item.has_bpjs_pen="{ item }">
          <input
            type="checkbox"
            class="ui-checkbox"
            :checked="item.has_bpjs_pen"
            :disabled="!canEdit || savingRows[item.id]"
            :title="`BPJS PENSIUN — ${item.name}`"
            :aria-label="`BPJS PENSIUN untuk ${item.name}`"
            @change="toggle(item, 'has_bpjs_pen', $event)"
          />
        </template>

        <template #item.kesehatan_dependents="{ item }">
          <input
            type="number"
            min="0"
            max="5"
            class="ui-input w-20 text-center"
            :value="item.kesehatan_dependents"
            :disabled="!canEdit || savingRows[item.id]"
            :title="`Tanggungan BPJS KES — ${item.name}`"
            :aria-label="`Tanggungan BPJS KES untuk ${item.name}`"
            @change="saveDependents(item, $event)"
          />
        </template>

        <template #item.configured="{ item }">
          <Badge :variant="item.configured ? 'success' : 'neutral'" :title="item.configured
            ? 'Sudah diatur untuk periode ini'
            : 'Belum pernah diatur; mengikuti bawaan sistem (ketiga program diikuti)'">
            {{ item.configured ? 'Diatur' : 'Bawaan' }}
          </Badge>
        </template>
      </DataTable>
    </BaseCard>
  </div>
</template>
