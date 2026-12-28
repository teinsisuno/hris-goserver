<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <div class="flex items-center gap-2">
          <router-link
            to="/admin/attendance/auto-sync"
            class="ui-row-action"
            title="Kembali ke Auto Sync Kehadiran"
          >
            <i class="bx bx-arrow-back text-lg"></i>
          </router-link>
          <h1 class="ui-page-title">Hitung Lembur dan UM</h1>
        </div>
        <p class="ui-page-sub">
          <i class="bx bx-calendar-alt mr-1"></i>
          Periode: {{ formatDateRange() }}
          <template v-if="activeWorkBase">
            · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}
          </template>
        </p>
      </div>

      <div class="ui-toolbar ml-auto">
        <BaseButton
          variant="secondary"
          title="Pengaturan Hitung Lembur dan UM"
          @click="settingsOpen = true"
        >
          <template #icon-left><i class="bx bx-cog text-lg"></i></template>
          Pengaturan
        </BaseButton>

        <BaseButton
          variant="primary"
          :disabled="!canCalculate"
          :loading="isCalculating"
          @click="handleCalculate()"
        >
          <template #icon-left><i class="bx bx-calculator text-lg"></i></template>
          Hitung Lembur
        </BaseButton>

        <BaseButton
          variant="success"
          :disabled="!canCalculateUangLembur"
          :loading="isCalculatingUang"
          @click="handleCalculateUangLembur()"
        >
          <template #icon-left><i class="bx bx-restaurant text-lg"></i></template>
          Hitung Uang Makan &amp; Lembur
        </BaseButton>

        <BaseButton
          variant="secondary"
          :loading="isExporting"
          @click="handleExport"
        >
          <template #icon-left><i class="bx bx-file text-lg"></i></template>
          Export Excel
        </BaseButton>

        <BaseButton
          variant="secondary"
          :loading="isExportingRoster"
          @click="handleExportRoster"
        >
          <template #icon-left><i class="bx bx-table text-lg"></i></template>
          Export Roster
        </BaseButton>
      </div>
    </div>

    <!-- Status / hasil banner -->
    <div
      v-if="resultBanner"
      class="flex items-start gap-2 rounded-md border p-3 text-sm text-(--text-main)"
      :class="resultBanner.success === false
        ? 'border-(--danger)/40 bg-(--bg-card)'
        : resultBanner.warning
          ? 'border-(--accent)/40 bg-(--accent-soft)'
          : 'border-(--border-soft) bg-(--primary-soft)'"
    >
      <i
        class="bx text-lg shrink-0"
        :class="resultBanner.success === false
          ? 'bx-error-circle text-(--danger)'
          : resultBanner.warning
            ? 'bx-error text-(--accent)'
            : 'bx-check-circle text-(--primary)'"
      ></i>
      <span class="flex-1">{{ resultBanner.message }}</span>
      <button class="ui-btn ui-btn-sm ui-btn-ghost" @click="resultBanner = null">Tutup</button>
    </div>

    <!-- Progres job Hitung (dipantau lewat polling tiap 1 detik) -->
    <div
      v-if="jobProgress"
      class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3 text-sm"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="flex items-center gap-2 font-medium text-(--text-main)">
          <i
            class="bx text-base"
            :class="isJobRunning ? 'bx-loader-alt animate-spin text-(--primary)' : 'bx-check-circle text-(--text-muted)'"
          ></i>
          {{ jobStatusLabel }}
        </span>
        <span class="text-xs text-(--text-muted)">
          {{ jobProgress.processed }}/{{ jobProgress.total }}
          <template v-if="jobProgress.total"> · {{ jobPercent }}%</template>
        </span>
      </div>

      <div class="mt-2 h-2 w-full overflow-hidden rounded-full bg-(--bg-card)">
        <div
          class="h-full rounded-full transition-all duration-300"
          :class="jobProgress.status === 'failed' || jobProgress.status === 'interrupted'
            ? 'bg-(--danger)'
            : 'bg-(--primary)'"
          :style="{ width: jobPercent + '%' }"
        ></div>
      </div>

      <p v-if="jobProgress.message" class="mt-2 text-xs text-(--text-muted)">
        {{ jobProgress.message }}
      </p>
    </div>

    <!-- Filter periode & rentang tanggal -->
    <BaseCard padding="p-3">
      <div
        v-if="periodsError"
        class="mb-3 flex items-start gap-2 rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)"
      >
        <i class="bx bx-error-circle text-base shrink-0"></i>
        <span>
          {{ periodsError }} Rentang tanggal di bawah tetap bisa dipakai untuk
          <strong>Hitung Lembur</strong> (tahap 1).
        </span>
      </div>

      <div class="flex flex-wrap items-end gap-3">
        <div class="ui-field w-full sm:w-64">
          <label class="ui-label" for="overtime-period">
            <i class="bx bx-calendar-check mr-1"></i>
            Periode
          </label>
          <select
            id="overtime-period"
            v-model="selectedPeriodId"
            class="ui-select"
            :disabled="periodsLoading || !!periodsError"
            @change="onPeriodChange"
          >
            <option value="">{{ periodsLoading ? 'Memuat periode...' : 'Pilih Periode' }}</option>
            <option v-for="p in periods" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </div>

        <div class="ui-field w-full sm:w-44">
          <label class="ui-label" for="overtime-start">
            <i class="bx bx-calendar mr-1"></i>
            Tanggal Mulai
          </label>
          <input
            id="overtime-start"
            v-model="startDate"
            type="date"
            class="ui-input"
            :min="selectedPeriod?.start_date || undefined"
            :max="selectedPeriod?.end_date || undefined"
          />
        </div>

        <div class="ui-field w-full sm:w-44">
          <label class="ui-label" for="overtime-end">
            <i class="bx bx-calendar mr-1"></i>
            Tanggal Akhir
          </label>
          <input
            id="overtime-end"
            v-model="endDate"
            type="date"
            class="ui-input"
            :min="selectedPeriod?.start_date || undefined"
            :max="selectedPeriod?.end_date || undefined"
          />
        </div>

        <BaseButton variant="primary" @click="applyPeriod">
          <template #icon-left><i class="bx bx-check text-lg"></i></template>
          Terapkan
        </BaseButton>
      </div>

      <p v-if="selectedPeriod" class="ui-help mt-2">
        <i class="bx bx-info-circle mr-1"></i>
        Tahap 2 (uang makan &amp; nominal lembur) memakai periode
        <strong>{{ selectedPeriod.name }}</strong>; tanggal di atas hanya mengatur tahap 1.
      </p>
    </BaseCard>

    <!-- Tab group: hanya menyaring baris tabel; tombol Hitung tidak terpengaruh. -->
    <div class="space-y-2">
      <PageTabs v-model="activeGroupTab" :tabs="groupTabItems" />
    </div>

    <!-- Tabel rekap -->
    <BaseCard>
      <template #title>Rekap Hitung Lembur</template>
      <template #subtitle>
        {{ pagination.total || 0 }} karyawan · anggota Karyawan Periode di buku ini
      </template>
      <template #actions>
        <div class="flex items-center gap-2">
          <div class="relative w-56">
            <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Cari karyawan..."
              class="ui-input ui-input-icon"
              @keyup.enter="submitFilter"
            />
          </div>
          <BaseButton
            v-if="searchQuery"
            variant="ghost"
            size="sm"
            title="Reset pencarian"
            @click="resetFilter"
          >
            <template #icon-left><i class="bx bx-x text-lg"></i></template>
          </BaseButton>
        </div>
      </template>

      <DataTable
        :headers="headers"
        :items="employees"
        :loading="isLoading"
        :pagination="pagination"
        :empty-text="tableEmptyText"
        @page-change="fetchData"
      >
        <template #item.employee_name="{ item }">
          <div class="font-medium text-(--text-main)">{{ item.employee_name }}</div>
          <div class="text-xs text-(--text-muted)">{{ item.employee_code }} · {{ item.department || '—' }}</div>
        </template>

        <template #item.total_hadir="{ value }">
          <Badge variant="neutral">{{ value }} Hari</Badge>
        </template>

        <template #item.lm="{ value }">{{ formatMinutes(value) }}</template>

        <template #item.total_lm="{ value }">
          <span class="text-(--warning)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.lembur_hb="{ value }">{{ formatMinutes(value) }}</template>

        <template #item.total_lhb="{ value }">
          <span class="text-(--warning)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.total_lembur="{ value }">
          <span class="font-semibold text-(--primary)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.uang_makan_total="{ value }">
          {{ formatRupiah(value) }}
        </template>

        <template #item.lembur_nominal_total="{ value }">
          <span class="font-medium">{{ formatRupiah(value) }}</span>
        </template>

        <template #item.actions="{ item }">
          <router-link
            :to="`/admin/attendance/hitung-lembur-dan-um/${item.id}?start_date=${startDate}&end_date=${endDate}&tab=${activeKey}&work_base_id=${activeWorkBase?.id}&period_id=${selectedPeriodId}`"
            class="ui-btn ui-btn-sm ui-btn-secondary"
          >
            <i class="bx bx-list-ul text-base"></i>
            Detail
          </router-link>
        </template>
      </DataTable>
    </BaseCard>

    <SettingsOffcanvas
      :show="settingsOpen"
      @close="settingsOpen = false"
      @saved="onSettingsSaved"
    />
  </div>
</template>

<script setup>
import { ref, onMounted, onBeforeUnmount, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import Badge from '@/Components/Badge.vue'
import DataTable from '@/Components/Table/DataTable.vue'
import PageTabs from '@/Components/PageTabs.vue'
import SettingsOffcanvas from './Components/SettingsOffcanvas.vue'
import { useApi } from '@/composables/useApi'
import { useAuth } from '@/composables/useAuth'
import { useCurrency } from '@/composables/useCurrency'
import { useWorkBaseStore } from '@/Stores/workBase'
import { SETTINGS_PAGES, normalizeSettings } from './composables/settingsDefaults.js'
import { useSettingsConfig } from './composables/useSettingsConfig.js'

const { get, post } = useApi()
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const workBase = useWorkBaseStore()
const { format: formatRupiah } = useCurrency()

// Offcanvas Pengaturan (diisi pada task berikutnya).
const settingsOpen = ref(false)

// ── Tab group (filter tampilan, bukan pembatas tombol Hitung) ──
const settings = useSettingsConfig()
const groupSettings = ref(normalizeSettings(SETTINGS_PAGES.group, {}))
const activeGroupTab = ref('all')

const groupTabItems = computed(() => {
  const label = groupSettings.value.source_group_label
  const tabs = groupSettings.value.by_label?.[label] || []
  return [
    { key: 'all', label: 'Semua' },
    ...tabs.map((tab) => ({ key: tab.id, label: tab.name })),
  ]
})

const activeGroupCodes = computed(() => {
  if (activeGroupTab.value === 'all') return []
  const label = groupSettings.value.source_group_label
  const tab = (groupSettings.value.by_label?.[label] || [])
    .find((item) => item.id === activeGroupTab.value)
  return tab?.codes || []
})

// Filter dikerjakan server sebelum paginasi supaya total & jumlah halaman benar.
function appendGroupParams(params) {
  if (activeGroupTab.value === 'all') return params
  const label = groupSettings.value.source_group_label || ''
  const codes = activeGroupCodes.value
  if (!label || codes.length === 0) return params

  params.set('group_label', label)
  for (const code of codes) params.append('group_codes[]', code)
  return params
}

async function fetchGroupSettings() {
  try {
    groupSettings.value = await settings.load(SETTINGS_PAGES.group)
  } catch {
    groupSettings.value = normalizeSettings(SETTINGS_PAGES.group, {})
  }
}

function onSettingsSaved({ page, config }) {
  if (page !== SETTINGS_PAGES.group) return
  groupSettings.value = normalizeSettings(SETTINGS_PAGES.group, config)

  // Kode tab bisa berubah (mis. tambah BANDUNG). Muat ulang tabel supaya isi
  // layar dan kedua export memakai filter yang sama.
  if (!groupTabItems.value.some((tab) => tab.key === activeGroupTab.value)) {
    activeGroupTab.value = 'all'
    return
  }
  fetchData(1)
}

// ── Tab work base (pola sama dengan halaman Data Karyawan) ──
const ready = ref(false)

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

// Kolom tabel rekap. API mengurutkan `employee_code` di server dan belum
// menerima parameter sort, jadi header dibuat tidak dapat diklik — kalau
// diurutkan di peramban hanya halaman yang tampil yang berubah (menyesatkan).
const headers = [
  { key: 'employee_name', label: 'Karyawan', sortable: false },
  { key: 'total_hadir', label: 'Total Hadir', align: 'center', width: '110px', sortable: false },
  { key: 'lm', label: 'LM', align: 'center', width: '80px', sortable: false },
  { key: 'total_lm', label: 'Total L/M', align: 'center', width: '90px', sortable: false },
  { key: 'lembur_hb', label: 'Lembur HB', align: 'center', width: '100px', sortable: false },
  { key: 'total_lhb', label: 'Total LHB', align: 'center', width: '95px', sortable: false },
  { key: 'total_lembur', label: 'Total Lembur', align: 'center', width: '110px', sortable: false },
  { key: 'uang_makan_total', label: 'Uang Makan', align: 'right', width: '130px', sortable: false },
  { key: 'lembur_nominal_total', label: 'Nominal Lembur', align: 'right', width: '140px', sortable: false },
  { key: 'actions', label: 'Aksi', align: 'right', width: '90px', sortable: false },
]

// ── State ──
const isCalculating = ref(false)
const isCalculatingUang = ref(false)
const isLoading = ref(true)
const isExporting = ref(false)
const isExportingRoster = ref(false)
const resultBanner = ref(null)

// Job Hitung berjalan asinkron di server; UI memantau progresnya lewat polling.
const jobProgress = ref(null)
let pollInFlight = false
let jobTimer = null

const JOB_STATUS_LABELS = {
  queued: 'Menunggu',
  running: 'Berjalan',
  done: 'Selesai',
  failed: 'Gagal',
  interrupted: 'Terhenti (server restart)',
}
const TERMINAL_JOB_STATUSES = ['done', 'failed', 'interrupted']

const startDate = ref(route.query.start_date || new Date().toISOString().split('T')[0].slice(0, 8) + '01')
const endDate = ref(route.query.end_date || new Date().toISOString().split('T')[0])
const searchQuery = ref(route.query.search || '')

const periods = ref([])
const periodsLoading = ref(false)
const periodsError = ref('')
const selectedPeriodId = ref('')

const employees = ref([])
const pagination = ref({
  current_page: 1,
  last_page: 1,
  total: 0,
  from: 0,
  to: 0,
  prev: null,
  next: null,
})

// ── Computed ──
const isJobRunning = computed(
  () => !!jobProgress.value
    && (jobProgress.value.status === 'queued' || jobProgress.value.status === 'running'),
)

const jobStatusLabel = computed(
  () => (jobProgress.value ? JOB_STATUS_LABELS[jobProgress.value.status] || jobProgress.value.status : ''),
)

// Persentase bar: pakai total dari server; saat selesai tanpa total anggap penuh.
const jobPercent = computed(() => {
  const job = jobProgress.value
  if (!job) return 0
  const raw = job.total
    ? Math.round((job.processed / job.total) * 100)
    : (job.status === 'done' ? 100 : 0)
  return Math.min(100, Math.max(0, raw))
})

const selectedPeriod = computed(() =>
  periods.value.find((period) => period.id === selectedPeriodId.value) || null,
)

const canCalculate = computed(
  () => auth.canCreate('overtime') && !!activeWorkBase.value?.id && !isJobRunning.value,
)

const canCalculateUangLembur = computed(
  () => auth.canCreate('overtime') && !!activeWorkBase.value?.id && !!selectedPeriodId.value && !isJobRunning.value,
)

const tableEmptyText = computed(() =>
  activeWorkBase.value
    ? 'Tidak ada karyawan di buku ini untuk periode terpilih.'
    : 'Belum ada work base aktif.',
)

// Penanda tahap 1 periode-wide dari server (`meta.has_stage1_data`).
// null = belum diketahui / tanpa periode; false = periode belum punya hasil tahap 1.
// JANGAN memakai `total_hadir`: baris hadir dibuat sync/lengkapi, bukan Hitung Lembur.
const hasStage1Data = ref(null)

// ── Methods ──
function formatDateRange() {
  if (!startDate.value || !endDate.value) return ''
  const start = new Date(startDate.value)
  const end = new Date(endDate.value)
  const formatOptions = { day: 'numeric', month: 'short', year: 'numeric' }
  return `${start.toLocaleDateString('id-ID', formatOptions)} - ${end.toLocaleDateString('id-ID', formatOptions)}`
}

function formatMinutes(minutes) {
  if (!minutes || minutes === 0) return '0'
  return Number((minutes / 60).toFixed(2)).toString()
}

function todayISO() {
  const now = new Date()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')

  return `${now.getFullYear()}-${month}-${day}`
}

function pickDefaultPeriod(list) {
  const today = todayISO()
  const current = list.find(
    (period) => period.start_date && period.end_date
      && period.start_date <= today && today <= period.end_date,
  )

  return current || list[0] || null
}

function applyPeriodDates(period) {
  if (!period) return
  if (period.start_date) startDate.value = period.start_date
  if (period.end_date) endDate.value = period.end_date
}

async function fetchPeriods() {
  periodsLoading.value = true
  periodsError.value = ''

  try {
    const res = await get('/api/v1/payroll/periods')
    periods.value = Array.isArray(res.data) ? res.data : []

    // Kembali dari halaman Detail membawa period_id; hormati periode itu.
    const fromQuery = periods.value.find(
      (period) => String(period.id) === String(route.query.period_id || ''),
    )
    const picked = fromQuery || pickDefaultPeriod(periods.value)

    if (picked) {
      selectedPeriodId.value = picked.id
      applyPeriodDates(picked)
    }
  } catch (error) {
    // Halaman tetap hidup untuk tahap 1; pesan harus jelas, bukan blank.
    periodsError.value = 'Periode tidak dapat dimuat — butuh izin view payroll.'
    periods.value = []
    selectedPeriodId.value = ''
  } finally {
    periodsLoading.value = false
  }
}

function onPeriodChange() {
  applyPeriodDates(selectedPeriod.value)
  // Jangan pakai flag periode sebelumnya selama permintaan baru berjalan.
  hasStage1Data.value = null
  fetchData(1)
}

async function fetchData(page = 1) {
  if (!activeWorkBase.value?.id) {
    employees.value = []
    pagination.value = { current_page: 1, last_page: 1, total: 0, from: 0, to: 0, prev: null, next: null }
    isLoading.value = false
    return
  }

  isLoading.value = true
  try {
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
      search: searchQuery.value,
      page,
    })

    // Tanpa period_id server mengirim total uang makan/lembur 0.
    if (selectedPeriodId.value) params.set('period_id', selectedPeriodId.value)

    appendGroupParams(params)

    const res = await get(`/api/v1/attendance/prepare/overtime-summary?${params}`)
    employees.value = res.data || []
    if (res.meta) {
      pagination.value = res.meta
      // false = periode terpilih belum punya hasil tahap 1 (page-independent).
      hasStage1Data.value = res.meta.has_stage1_data ?? null
    }
  } catch (e) {
    console.error('Gagal fetch data lembur:', e)
  } finally {
    isLoading.value = false
  }
}

function applyPeriod() {
  router.push({
    query: {
      ...route.query,
      start_date: startDate.value,
      end_date: endDate.value,
      period_id: selectedPeriodId.value || undefined,
      search: searchQuery.value,
    },
  })
  fetchData(1)
}

function submitFilter() {
  applyPeriod()
}

function resetFilter() {
  searchQuery.value = ''
  applyPeriod()
}

// ── Polling status job Hitung ──
function stopPolling() {
  if (jobTimer) {
    clearInterval(jobTimer)
    jobTimer = null
  }
  pollInFlight = false
}

function startPolling() {
  stopPolling()
  jobTimer = setInterval(pollJob, 1000)
  pollJob()
}

async function pollJob() {
  const jobId = jobProgress.value?.id
  if (!jobId) {
    stopPolling()
    return
  }
  if (pollInFlight) return

  pollInFlight = true
  try {
    const res = await get(`/api/v1/attendance/prepare/jobs/${jobId}`)

    // Abaikan respons basi bila job sudah berganti selama permintaan berjalan.
    if (jobProgress.value?.id !== jobId) return

    if (res?.data) {
      jobProgress.value = { ...jobProgress.value, ...res.data }
    }

    const status = jobProgress.value?.status
    if (TERMINAL_JOB_STATUSES.includes(status)) {
      stopPolling()

      const message = jobProgress.value.message
        || (status === 'done'
          ? 'Perhitungan selesai.'
          : 'Perhitungan gagal atau terhenti.')

      resultBanner.value = status === 'done'
        ? { success: true, warning: !!jobProgress.value.warning, message }
        : { success: false, message }

      isCalculating.value = false
      isCalculatingUang.value = false

      if (status === 'done') fetchData(pagination.value.current_page)
    }
  } catch (error) {
    // Gangguan sementara: pertahankan progres terakhir dan coba lagi tick berikutnya.
    console.error('Gagal memantau status job hitung:', error)
  } finally {
    pollInFlight = false
  }
}

function beginJob(res, type, { warning = false } = {}) {
  const jobId = res.job_id || res.data?.job_id
  if (!jobId) throw new Error('Server tidak mengembalikan job id.')

  jobProgress.value = {
    id: jobId,
    type,
    status: 'queued',
    processed: 0,
    total: 0,
    message: res.message || 'Perhitungan dijadwalkan.',
    warning,
  }
  startPolling()
}

function resetCalculatingFlags() {
  isCalculating.value = false
  isCalculatingUang.value = false
}

async function handleCalculate() {
  if (!activeWorkBase.value?.id) {
    resultBanner.value = { success: false, message: 'Pilih buku kerja (tab work base) terlebih dahulu.' }
    return
  }

  if (!startDate.value || !endDate.value) {
    resultBanner.value = { success: false, message: 'Silakan pilih rentang tanggal terlebih dahulu.' }
    return
  }

  if (!confirm('Kalkulasi ulang multiplier overtime untuk semua data pending di periode ini?')) return

  isCalculating.value = true
  resultBanner.value = null

  try {
    const res = await post('/api/v1/attendance/prepare/hitung-lembur', {
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
      // Scope karyawan: anggota Karyawan Periode untuk periode × buku ini.
      period_id: selectedPeriodId.value || undefined,
    })

    beginJob(res, 'hitung-lembur')
  } catch (error) {
    const status = error.response?.status
    const msg = error.response?.data?.message || error.message || 'Unknown error'

    resultBanner.value = {
      success: false,
      message: status === 409 ? msg : 'Gagal mengalkulasi: ' + msg,
    }
    resetCalculatingFlags()
  }
}

async function handleCalculateUangLembur() {
  if (!activeWorkBase.value?.id) {
    resultBanner.value = { success: false, message: 'Pilih buku kerja (tab work base) terlebih dahulu.' }
    return
  }

  if (!selectedPeriodId.value) {
    resultBanner.value = { success: false, message: 'Pilih periode terlebih dahulu (butuh izin view payroll).' }
    return
  }

  // Tahap 2 menulis ulang periode ini. Bila tahap 1 belum jalan, hasilnya nol.
  // Sumbernya flag server periode-wide, bukan kolom halaman yang sedang tampil.
  const stage1Missing = !!selectedPeriodId.value && hasStage1Data.value === false

  if (stage1Missing) {
    resultBanner.value = {
      warning: true,
      message: 'Periode ini belum punya hasil Hitung Lembur (tahap 1). Tahap 2 akan menulis ulang uang makan & nominal lembur menjadi nol untuk buku ini.',
    }
  }

  const confirmMessage = stage1Missing
    ? 'Hasil Hitung Lembur (tahap 1) periode ini masih nol. Tahap 2 akan menulis ulang uang makan & nominal lembur menjadi nol. Tetap lanjutkan?'
    : 'Hitung uang makan & nominal lembur periode terpilih untuk buku ini? Baris periode itu akan ditulis ulang.'

  if (!confirm(confirmMessage)) return

  isCalculatingUang.value = true

  try {
    const res = await post('/api/v1/attendance/prepare/hitung-uang-lembur', {
      work_base_id: activeWorkBase.value.id,
      period_id: selectedPeriodId.value,
    })

    beginJob(res, 'hitung-uang-lembur', { warning: stage1Missing })
  } catch (error) {
    const status = error.response?.status
    const msg = error.response?.data?.message || error.message || 'Unknown error'

    resultBanner.value = {
      success: false,
      message: status === 409 ? msg : 'Gagal mengalkulasi: ' + msg,
    }
    resetCalculatingFlags()
  }
}

async function handleExport() {
  isExporting.value = true
  try {
    if (!activeWorkBase.value?.id) return

    const token = localStorage.getItem('token')
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (searchQuery.value) params.set('search', searchQuery.value)
    // Export harus memakai scope karyawan yang sama dengan tabel.
    if (selectedPeriodId.value) params.set('period_id', selectedPeriodId.value)

    appendGroupParams(params)
    // Tab group aktif → laporan hanya memuat section tab tersebut.
    if (activeGroupTab.value !== 'all') params.set('group_tab_id', activeGroupTab.value)

    const response = await fetch(`/api/v1/attendance/prepare/overtime-summary/export?${params}`, {
      headers: { 'Authorization': `Bearer ${token}` },
    })

    if (!response.ok) throw new Error('Gagal export data')

    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Rekap_Hitung_Lembur_${startDate.value}_${endDate.value}.xlsx`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch (e) {
    alert('Gagal export Excel: ' + e.message)
  } finally {
    isExporting.value = false
  }
}

async function handleExportRoster() {
  isExportingRoster.value = true
  try {
    if (!activeWorkBase.value?.id) return

    const token = localStorage.getItem('token')
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (searchQuery.value) params.set('search', searchQuery.value)
    // Roster juga dibatasi anggota Karyawan Periode yang sama.
    if (selectedPeriodId.value) params.set('period_id', selectedPeriodId.value)

    appendGroupParams(params)

    const response = await fetch(`/api/v1/attendance/prepare/overtime-roster/export?${params}`, {
      headers: { 'Authorization': `Bearer ${token}` },
    })

    if (!response.ok) throw new Error('Gagal export roster')

    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Roster_Absensi_Lembur_${startDate.value}_${endDate.value}.xlsx`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch (e) {
    alert('Gagal export Roster: ' + e.message)
  } finally {
    isExportingRoster.value = false
  }
}

// ── Init ──
onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  await fetchGroupSettings()
  await fetchPeriods()
  fetchData(1)
})

// Tab pertama (atau perpindahan buku) memicu muat daftar dari halaman pertama.
watch(() => activeWorkBase.value?.id, () => fetchData(1), { immediate: true })

// Ganti tab group selalu mulai dari halaman pertama.
watch(activeGroupTab, () => fetchData(1))

// Hentikan polling saat halaman ditinggalkan.
onBeforeUnmount(stopPolling)
</script>
