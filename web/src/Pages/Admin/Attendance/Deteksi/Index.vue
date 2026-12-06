<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { useAuth } from '../../../../composables/useAuth'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import Pagination from '../../../../Components/Table/Pagination.vue'
import SessionMatrix from './SessionMatrix.vue'
import SessionDetail from './SessionDetail.vue'
import CompareTable from './CompareTable.vue'
import VariantDiffTable from './VariantDiffTable.vue'

/**
 * Halaman **Deteksi Kehadiran** — alat auditor internal.
 *
 * Engine membaca hanya scan mentah dan menyimpan hasilnya di tabel
 * `att_detect_*`. Halaman ini tidak menulis data kehadiran HR dan tidak
 * menampilkan `att_prepares`; pembanding HR ada di tab terpisah.
 */
const route = useRoute()
const { get, post } = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()
const auth = useAuth()

const periods = ref([])
// SelectInput memancarkan `select.value` dari DOM, yang selalu berupa string.
// ID periode adalah angka di API, jadi paksa ke number di sini — kalau tidak,
// POST /attendance/detect/runs mengirim `"pay_period_id":"12"` dan server
// menolaknya sebagai "Body tidak valid."
const selectedPeriod = ref(null)
const periodId = computed({
  get: () => selectedPeriod.value,
  set: (value) => {
    const id = Number(value)
    selectedPeriod.value = Number.isFinite(id) && id > 0 ? id : null
  },
})
const run = ref(null)
const runs = ref([])
const rows = ref([])
const dates = ref([])
const meta = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })
const loading = ref(false)
const running = ref(false)
const search = ref('')
const page = ref(1)
const perPage = ref(25)
const detailId = ref(null)
const detailOpen = ref(false)
const view = ref('hasil')
const variant = ref('pattern')

let pollTimer = null
let searchTimer = null

const tabs = computed(() =>
  workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
)

const activeCode = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some((tab) => tab.key === value)) return value
  return tabs.value[0]?.key ?? null
})
const activeWorkBase = computed(() => workBase.findByCode(activeCode.value))
const workBaseLabel = computed(() => {
  const item = activeWorkBase.value
  return item ? `${item.code} — ${item.name}` : ''
})

const periodOptions = computed(() => periods.value.map((p) => ({ value: p.id, label: p.name })))

function defaultPeriodId() {
  const now = new Date()
  const pad = (v) => String(v).padStart(2, '0')
  const today = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
  const current = periods.value.find((p) => p.start_date <= today && p.end_date >= today)
  return current?.id ?? periods.value[0]?.id ?? null
}

const summary = computed(() => run.value?.summary ?? null)
const warnings = computed(() => run.value?.data_warnings ?? [])
const runStatus = computed(() => run.value?.status ?? '')
const isBusy = computed(() => ['queued', 'running'].includes(runStatus.value))
const progressLabel = computed(() => {
  if (!run.value) return ''
  if (run.value.status === 'queued') return 'Menunggu antrean…'
  if (run.value.status === 'running') {
    const total = run.value.total || 0
    return `${run.value.phase || 'memproses'} ${run.value.processed || 0}/${total}`
  }
  return ''
})

async function fetchPeriods() {
  try {
    const response = await get('/api/v1/attendance/logs/raw-finger/periods')
    periods.value = response?.data ?? []
  } catch (error) {
    notification.error(error.message || 'Gagal memuat periode payroll.')
  }
}

async function fetchRuns() {
  if (!activeWorkBase.value?.id || !periodId.value) return
  try {
    const response = await get(
      `/api/v1/attendance/detect/runs?work_base_id=${activeWorkBase.value.id}&pay_period_id=${periodId.value}`
    )
    runs.value = response?.data ?? []
  } catch {
    runs.value = []
  }
}

async function startRun(mode = 'pattern') {
  if (!activeWorkBase.value?.id || !periodId.value || running.value) return
  running.value = true
  try {
    const response = await post('/api/v1/attendance/detect/runs', {
      work_base_id: activeWorkBase.value.id,
      pay_period_id: periodId.value,
      mode,
    })
    run.value = { uuid: response?.data?.uuid, mode, status: 'queued', phase: 'queued', processed: 0, total: 0 }
    pollRun(run.value.uuid)
  } catch (error) {
    notification.error(error.message || 'Gagal memulai deteksi.')
    running.value = false
  }
}

function pollRun(uuid) {
  clearTimeout(pollTimer)
  pollTimer = setTimeout(async () => {
    try {
      const response = await get(`/api/v1/attendance/detect/runs/${uuid}`)
      run.value = response?.data ?? run.value
      if (isBusy.value) {
        pollRun(uuid)
        return
      }
      running.value = false
      await fetchRuns()
      if (runStatus.value === 'done') {
        variant.value = run.value?.mode ?? variant.value
        await fetchSessions()
      } else if (runStatus.value === 'failed') {
        notification.error(run.value?.message || 'Deteksi gagal.')
      }
    } catch (error) {
      running.value = false
      notification.error(error.message || 'Gagal memantau deteksi.')
    }
  }, 2000)
}

async function fetchSessions() {
  if (!run.value?.uuid) return
  loading.value = true
  try {
    const query = new URLSearchParams({
      run_id: run.value.uuid,
      page: page.value,
      per_page: perPage.value,
    })
    if (search.value.trim()) query.set('search', search.value.trim())
    const response = await get(`/api/v1/attendance/detect/sessions?${query.toString()}`)
    dates.value = response?.dates ?? []
    rows.value = response?.data ?? []
    meta.value = response?.meta ?? meta.value
  } catch (error) {
    notification.error(error.message || 'Gagal memuat hasil deteksi.')
    rows.value = []
  } finally {
    loading.value = false
  }
}

async function selectRun(item) {
  run.value = item
  page.value = 1
  await fetchSessions()
}

function latestDone(mode) {
  return runs.value.find((r) => r.mode === mode && r.status === 'done') ?? null
}

async function selectVariant(mode) {
  variant.value = mode
  run.value = null
  rows.value = []
  dates.value = []
  page.value = 1
  const item = latestDone(mode)
  if (item) await selectRun(item)
}

function openDetail(id) {
  detailId.value = id
  detailOpen.value = true
}

function reload() {
  page.value = 1
  fetchSessions()
}

function onPageChange(value) {
  page.value = value
  fetchSessions()
}

watch(activeCode, async () => {
  run.value = null
  rows.value = []
  dates.value = []
  await fetchRuns()
  const latest = latestDone(variant.value)
  if (latest) await selectRun(latest)
})

watch(periodId, async () => {
  run.value = null
  rows.value = []
  dates.value = []
  await fetchRuns()
  const latest = latestDone(variant.value)
  if (latest) await selectRun(latest)
})

watch(perPage, reload)
watch(view, () => {
  if (view.value === 'selisih') fetchSessions()
})

watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(reload, 350)
})

onMounted(async () => {
  await Promise.all([workBase.fetch(), fetchPeriods()])
  if (!periodId.value) periodId.value = defaultPeriodId()
  await fetchRuns()
  const latest = latestDone(variant.value)
  if (latest) await selectRun(latest)
})

onBeforeUnmount(() => {
  clearTimeout(pollTimer)
  clearTimeout(searchTimer)
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Deteksi Kehadiran</h1>
        <p class="ui-page-sub">
          Pasangan IN/OUT independen dari scan mentah{{ workBaseLabel ? ` di ${workBaseLabel}` : '' }}.
          Arah siang/malam memakai pola kerja; Deteksi 2 memakai shift roster per tanggal.
        </p>
      </div>
      <div class="ui-toolbar w-full sm:w-auto">
        <div class="w-full sm:w-56">
          <SelectInput v-model="periodId" label="Periode Payroll" :options="periodOptions" />
        </div>
        <button class="ui-btn ui-btn-primary" :disabled="running || isBusy || !periodId || !auth.canUpdate('attendances')" @click="auth.canUpdate('attendances') ? startRun('pattern') : null">
          <i class="bx bx-scan"></i>
          Jalankan Deteksi
        </button>
        <button class="ui-btn" :disabled="running || isBusy || !periodId || !auth.canUpdate('attendances')" @click="auth.canUpdate('attendances') ? startRun('roster') : null">
          <i class="bx bx-calendar"></i>
          Deteksi 2 (Roster)
        </button>
      </div>
    </div>

    <BaseCard>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-3">
          <span class="text-sm font-semibold text-(--text-main)">
            {{ run?.uuid ? `Run ${run.uuid.slice(0, 8)}` : 'Belum ada hasil' }}
          </span>
          <span v-if="runStatus" class="ui-badge">{{ runStatus }}</span>
          <span v-if="progressLabel" class="text-xs text-(--text-muted)">{{ progressLabel }}</span>
        </div>
        <div class="flex items-center gap-2 text-xs text-(--text-muted)">
          <span v-if="summary">{{ summary.employees }} karyawan · {{ summary.sessions }} sesi · {{ summary.needs_audit }} audit</span>
          <span v-if="summary && summary.no_profile"> · {{ summary.no_profile }} tanpa profil</span>
        </div>
      </div>
      <div v-if="warnings.length" class="mt-3 flex flex-wrap gap-2">
        <span v-for="w in warnings" :key="w" class="ui-badge ui-badge-warning">{{ w }}</span>
      </div>
    </BaseCard>

    <div class="flex flex-wrap items-center gap-2">
      <div class="inline-flex items-center gap-1">
        <button class="ui-btn" :class="variant === 'pattern' ? 'ui-btn-primary' : ''" @click="selectVariant('pattern')">Pola</button>
        <button class="ui-btn" :class="variant === 'roster' ? 'ui-btn-primary' : ''" @click="selectVariant('roster')">Roster</button>
      </div>
      <button class="ui-btn" :class="view === 'hasil' ? 'ui-btn-primary' : ''" @click="view = 'hasil'">Hasil Deteksi</button>
      <button
        v-if="auth.canView('attendances')"
        class="ui-btn"
        :class="view === 'selisih' ? 'ui-btn-primary' : ''"
        @click="view = 'selisih'"
      >
        Selisih dengan HR
      </button>
      <button
        class="ui-btn"
        :class="view === 'varian' ? 'ui-btn-primary' : ''"
        @click="view = 'varian'"
      >
        Selisih Varian
      </button>
      <div class="relative ml-auto min-w-[240px]">
        <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
        <input v-model="search" type="search" class="ui-input ui-input-icon" placeholder="Cari nama, NIP, atau kode…" />
      </div>
      <select v-model.number="perPage" class="ui-select w-24">
        <option :value="10">10</option>
        <option :value="25">25</option>
        <option :value="50">50</option>
        <option :value="100">100</option>
      </select>
    </div>

    <BaseCard v-if="view === 'hasil'" padding="p-0">
      <div v-if="loading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat hasil deteksi…</p>
      </div>
      <div v-else-if="!run?.uuid" class="ui-empty">
        <i class="bx bx-scan"></i>
        <p>Belum ada hasil. Pilih periode lalu jalankan deteksi.</p>
      </div>
      <SessionMatrix v-else :dates="dates" :rows="rows" @open-session="openDetail" />
      <div v-if="!loading && rows.length" class="px-3 pb-3">
        <Pagination
          :current-page="meta.current_page"
          :total-pages="meta.last_page"
          :total="meta.total"
          :per-page="meta.per_page"
          @page-change="onPageChange"
        />
      </div>
    </BaseCard>

    <BaseCard v-else-if="view === 'selisih'" padding="p-0">
      <CompareTable :run-id="latestDone('pattern')?.uuid ?? ''" />
    </BaseCard>

    <BaseCard v-else padding="p-0">
      <VariantDiffTable
        :key="`${latestDone('pattern')?.uuid ?? ''}-${latestDone('roster')?.uuid ?? ''}`"
        :work-base-id="activeWorkBase?.id ?? null"
        :pay-period-id="periodId"
        @run-roster="startRun('roster')"
      />
    </BaseCard>

    <BaseCard v-if="runs.length">
      <div class="flex items-center justify-between gap-3">
        <p class="text-sm font-semibold text-(--text-main)">Riwayat Run</p>
        <span class="text-xs text-(--text-muted)">{{ runs.length }} run</span>
      </div>
      <div class="mt-3 divide-y divide-(--border-soft)">
        <button
          v-for="item in runs"
          :key="item.uuid"
          class="w-full flex flex-wrap items-center justify-between gap-2 py-2 text-left"
          @click="selectRun(item)"
        >
          <span class="text-sm text-(--text-main)">{{ item.created_at }}</span>
          <span class="ui-badge">{{ item.mode }}</span>
          <span class="ui-badge">{{ item.status }}</span>
          <span class="text-xs text-(--text-muted)">
            {{ item.summary?.employees ?? 0 }} karyawan · {{ item.summary?.sessions ?? 0 }} sesi
          </span>
        </button>
      </div>
    </BaseCard>

    <SessionDetail :show="detailOpen" :session-id="detailId" @close="detailOpen = false" />
  </div>
</template>
