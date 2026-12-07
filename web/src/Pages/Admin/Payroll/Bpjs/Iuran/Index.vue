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
import ConfirmDialog from '@/Components/ConfirmDialog.vue'
import DataTable from '@/Components/Table/DataTable.vue'

/**
 * **Iuran BPJS** — nominal iuran per karyawan pada satu periode payroll.
 *
 * Karyawannya tetap urutan baku (S15): **work_base → Karyawan Periode → filter**.
 * Halaman ini tidak punya daftar karyawan sendiri — ia menghitung nominal untuk
 * orang yang sudah ditandai HR di Pengelolaan Gaji dan dicentang pesertanya di
 * halaman Keanggotaan BPJS.
 *
 * Angka ditulis ke `employee_bpjs` (satu baris per karyawan × periode). Payroll
 * membaca baris yang sama saat **Simpan/Finalisasi** di Gaji Karyawan — tidak
 * ada angka kedua yang disimpan di sini, jadi tidak ada yang bisa kalah.
 *
 * Baris yang belum dihitung tetap tampil (`computed = false`) supaya HR melihat
 * siapa yang masih perlu di-generate, bukan hanya yang sudah beres.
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
const summary = ref({ members: 0, computed: 0, not_computed: 0, employer_total: 0, employee_total: 0, grand_total: 0 })
const config = ref(null)
const currentPage = ref(1)
const search = ref('')
const exporting = ref(false)
const generating = ref(false)
const showGenerateConfirm = ref(false)
const resultBanner = ref(null)

const canGenerate = computed(() => permission.canCreate('bpjs_contributions'))
const canExport = computed(() => permission.canView('bpjs_export'))
const canManageConfig = computed(() => permission.canView('bpjs_configs'))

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

// Daftar ini ter-paginasi di server dan sudah berurut nama; pengurutan bawaan
// DataTable hanya menyortir satu halaman, jadi dimatikan.
const headers = [
  { key: 'name', label: 'Karyawan', sortable: false },
  { key: 'gaji_pokok', label: 'Gaji Pokok', align: 'right', sortable: false, width: '110px' },
  { key: 'tj_masa_kerja', label: 'TJ MK', align: 'right', sortable: false, width: '96px' },
  { key: 'tunjangan', label: 'Tunjangan', align: 'right', sortable: false, width: '100px' },
  { key: 'bpjs_base_salary', label: 'Dasar BPJS', align: 'right', sortable: false, width: '110px' },
  { key: 'employer_jht', label: 'JHT (P)', align: 'right', sortable: false, width: '92px' },
  { key: 'employer_jkk', label: 'JKK (P)', align: 'right', sortable: false, width: '84px' },
  { key: 'employer_jkm', label: 'JKM (P)', align: 'right', sortable: false, width: '84px' },
  { key: 'employer_kesehatan', label: 'KES (P)', align: 'right', sortable: false, width: '92px' },
  { key: 'employer_jp', label: 'JP (P)', align: 'right', sortable: false, width: '88px' },
  { key: 'employee_jht', label: 'JHT (K)', align: 'right', sortable: false, width: '88px' },
  { key: 'employee_kesehatan', label: 'KES (K)', align: 'right', sortable: false, width: '88px' },
  { key: 'employee_jp', label: 'JP (K)', align: 'right', sortable: false, width: '84px' },
  { key: 'grand_total', label: 'Total', align: 'right', sortable: false, width: '104px' },
  { key: 'computed', label: 'Status', align: 'center', sortable: false, width: '92px' },
]

const emptyText = computed(() => {
  if (!periodId.value) return 'Pilih periode payroll untuk melihat iuran.'
  if ((summary.value.members ?? 0) === 0) {
    return 'Belum ada karyawan di daftar Karyawan Periode untuk periode & buku ini. Tandai dulu di Pengelolaan Gaji → tab Karyawan Periode.'
  }
  return 'Tidak ada karyawan yang cocok dengan pencarian.'
})

/** Rp 1.234.567 — dipakai kartu ringkasan. */
function formatRupiah(value) {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(Number(value) || 0)
}

/** 1.234.567 — dipakai sel tabel; nol tampil sebagai tanda hubung. */
function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'

  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(number)
}

/** 3,7% — persentase konfigurasi. */
function formatPercent(value) {
  return `${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(Number(value) || 0)}%`
}

function formatDate(value) {
  if (! value) return '-'

  const date = new Date(value)

  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }).format(date)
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
    const response = await api.get('/api/v1/bpjs/periods')
    periods.value = response.data || []

    if (! periodId.value && periods.value.length) {
      periodId.value = defaultPeriod()?.id ?? periods.value[0].id
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

async function loadIuran() {
  if (! periodId.value || ! activeWorkBase.value?.id) {
    rows.value = []
    pagination.value = { current_page: 1, last_page: 1, per_page: 25, total: 0 }
    summary.value = { members: 0, computed: 0, not_computed: 0, employer_total: 0, employee_total: 0, grand_total: 0 }
    config.value = null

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

    const response = await api.get(`/api/v1/bpjs/iuran?${params}`)

    rows.value = response.data || []
    pagination.value = response.meta || {}
    summary.value = response.summary || summary.value
    config.value = response.config ?? null
  } catch (error) {
    notification.error(error.message || 'Gagal memuat iuran BPJS.')
    rows.value = []
  } finally {
    loading.value = false
  }
}

// ── Generate ─────────────────────────────────────────────────────────────
const scopeLabel = computed(() => {
  const parts = []

  if (activeWorkBase.value) parts.push(`${activeWorkBase.value.code} — ${activeWorkBase.value.name}`)
  if (activePeriod.value) parts.push(activePeriod.value.name)

  return parts.join(' · ')
})

function openGenerate() {
  if (! config.value) {
    notification.error('Belum ada konfigurasi BPJS aktif untuk periode ini.')
    return
  }

  showGenerateConfirm.value = true
}

async function runGenerate() {
  if (! periodId.value || ! activeWorkBase.value?.id) return

  generating.value = true

  try {
    const response = await api.post('/api/v1/bpjs/generate-iuran', {
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
    })

    const details = []
    if (response.zero_base > 0) {
      details.push(`Dasar upah 0: ${response.zero_base_names.join(', ')}${response.zero_base > response.zero_base_names.length ? ', …' : ''}`)
    }
    if (response.payroll_generated > 0) {
      details.push(`${response.payroll_generated} baris payroll sudah final — generate ulang payroll agar memakai angka BPJS terbaru.`)
    }
    resultBanner.value = {
      success: true,
      message: response.message,
      detail: details.length ? details.join(' · ') : null,
    }

    notification.success(response.message || 'Iuran berhasil dihitung.')
    currentPage.value = 1
    await loadIuran()
  } catch (error) {
    resultBanner.value = { success: false, message: error.message || 'Gagal menghitung iuran.' }
    notification.error(error.message || 'Gagal menghitung iuran.')
  } finally {
    generating.value = false
    showGenerateConfirm.value = false
  }
}

// ── Export ───────────────────────────────────────────────────────────────
async function exportExcel() {
  if (! periodId.value || ! activeWorkBase.value?.id) return

  exporting.value = true

  try {
    const params = new URLSearchParams({
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
    })

    const response = await fetch(`/api/v1/bpjs/iuran/export?${params}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (! response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor iuran.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Iuran_BPJS.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor iuran.')
  } finally {
    exporting.value = false
  }
}

function goToPage(page) {
  if (page < 1 || page > (pagination.value.last_page ?? 1)) return

  currentPage.value = page
  loadIuran()
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    loadIuran()
  }, 400)
})

// `flush: 'sync'` menahan pemuatan ganda saat halaman pertama kali dibuka:
// watcher ikut menyala ketika work base & periode baru terisi, dan saat itu
// `ready` masih false.
watch(
  [periodId, () => activeWorkBase.value?.id],
  () => {
    if (!ready.value) return

    resultBanner.value = null
    currentPage.value = 1
    loadIuran()
  },
  { flush: 'sync' },
)

onMounted(async () => {
  await Promise.all([workBase.fetch(), loadPeriods()])
  ready.value = true
  await loadIuran()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Iuran BPJS</h1>
        <p class="ui-page-sub">
          Nominal iuran per karyawan — 5 porsi perusahaan + 3 porsi karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton
          v-if="canExport"
          variant="secondary"
          :loading="exporting"
          :disabled="!periodId || (summary.computed ?? 0) === 0"
          @click="exportExcel"
        >
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export
        </BaseButton>

        <BaseButton
          v-if="canGenerate"
          variant="primary"
          :loading="generating"
          :disabled="!periodId || !config || (summary.members ?? 0) === 0"
          @click="openGenerate"
        >
          <template #icon-left><i class="bx bx-calculator text-lg"></i></template>
          Generate Iuran
        </BaseButton>
      </div>
    </div>

    <!-- Konfigurasi yang dipakai — persentase tidak ditulis di halaman ini,
         hanya ditampilkan supaya HR tahu angka mana yang berlaku. -->
    <div
      v-if="config"
      class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-xs text-(--text-muted) flex flex-wrap items-center gap-x-4 gap-y-1"
    >
      <span class="font-semibold text-(--text-main)">Konfigurasi {{ formatDate(config.effective_date) }}</span>
      <span>JHT {{ formatPercent(config.jht_employer) }} / {{ formatPercent(config.jht_employee) }}</span>
      <span>JKK {{ formatPercent(config.jkk) }}</span>
      <span>JKM {{ formatPercent(config.jkm) }}</span>
      <span>JP {{ formatPercent(config.jp_employer) }} / {{ formatPercent(config.jp_employee) }}</span>
      <span>KES {{ formatPercent(config.kesehatan_employer) }} / {{ formatPercent(config.kesehatan_employee) }}</span>
      <span>Batas upah {{ formatRupiah(config.max_wage_cap) }}</span>
      <span class="text-(--text-soft)">(P / K = porsi perusahaan / karyawan)</span>
    </div>

    <div
      v-else
      class="px-3 py-2 rounded-md border border-(--warning)/30 bg-(--warning)/10 text-xs text-(--warning) flex flex-wrap items-center gap-3"
    >
      <span>
        Belum ada konfigurasi BPJS aktif yang berlaku pada periode ini — iuran tidak bisa dihitung.
      </span>
      <RouterLink
        v-if="canManageConfig"
        to="/admin/payroll/bpjs/konfigurasi"
        class="underline font-medium"
      >
        Buka Konfigurasi BPJS
      </RouterLink>
    </div>

    <!-- Hasil generate terakhir (bertahan sampai periode/buku diganti). -->
    <div
      v-if="resultBanner"
      class="px-3 py-2 rounded-md text-sm border"
      :class="resultBanner.success
        ? 'bg-(--success)/10 border-(--success)/30 text-(--success)'
        : 'bg-(--danger)/10 border-(--danger)/30 text-(--danger)'"
    >
      <div class="flex items-start justify-between gap-3">
        <div>
          <p class="font-medium">{{ resultBanner.message }}</p>
          <p v-if="resultBanner.detail" class="text-xs mt-0.5">{{ resultBanner.detail }}</p>
        </div>
        <button class="text-xs underline shrink-0" @click="resultBanner = null">Tutup</button>
      </div>
    </div>

    <!-- Ringkasan. Angkanya untuk seluruh anggota periode di buku ini. -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Karyawan Periode</p>
        <p class="text-xl font-bold text-(--text-main) leading-tight">{{ summary.members ?? 0 }}</p>
        <p class="text-[11px] text-(--text-soft)">
          {{ summary.computed ?? 0 }} dihitung · {{ summary.not_computed ?? 0 }} belum
        </p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Beban Perusahaan</p>
        <p class="text-lg font-bold text-(--text-main) leading-tight">{{ formatRupiah(summary.employer_total) }}</p>
        <p class="text-[11px] text-(--text-soft)">5 porsi</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Potongan Karyawan</p>
        <p class="text-lg font-bold text-(--text-main) leading-tight">{{ formatRupiah(summary.employee_total) }}</p>
        <p class="text-[11px] text-(--text-soft)">3 porsi</p>
      </div>

      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
        <p class="text-xs font-semibold text-(--text-muted) uppercase tracking-wider">Total Iuran</p>
        <p class="text-lg font-bold text-(--primary) leading-tight">{{ formatRupiah(summary.grand_total) }}</p>
        <p class="text-[11px] text-(--text-soft)">perusahaan + karyawan</p>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <label class="text-xs font-medium text-(--text-muted)" for="iuran-period">Periode</label>
        <select
          id="iuran-period"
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
          (P) porsi perusahaan · (K) porsi karyawan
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

        <template #item.gaji_pokok="{ value }">{{ formatNumber(value) }}</template>
        <template #item.tj_masa_kerja="{ value }">{{ formatNumber(value) }}</template>
        <template #item.tunjangan="{ value }">{{ formatNumber(value) }}</template>

        <template #item.bpjs_base_salary="{ value }">
          <span class="font-medium">{{ formatNumber(value) }}</span>
        </template>

        <template #item.employer_jht="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employer_jkk="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employer_jkm="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employer_kesehatan="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employer_jp="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employee_jht="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employee_kesehatan="{ value }">{{ formatNumber(value) }}</template>
        <template #item.employee_jp="{ value }">{{ formatNumber(value) }}</template>

        <template #item.grand_total="{ value }">
          <span class="font-medium">{{ formatNumber(value) }}</span>
        </template>

        <template #item.computed="{ item }">
          <Badge :variant="item.computed ? 'success' : 'neutral'">
            {{ item.computed ? 'Dihitung' : 'Belum' }}
          </Badge>
        </template>
      </DataTable>
    </BaseCard>

    <ConfirmDialog
      :show="showGenerateConfirm"
      title="Hitung Iuran BPJS"
      :message="`Hitung ulang iuran untuk ${summary.members ?? 0} karyawan pada ${scopeLabel}? Nominal lama akan ditimpa dengan hitungan konfigurasi yang berlaku. Karyawan yang bukan peserta atau dasar upahnya 0 dilewati dan dilaporkan.`"
      confirm-text="Ya, Hitung"
      :loading="generating"
      @confirm="runGenerate"
      @cancel="showGenerateConfirm = false"
    />
  </div>
</template>
