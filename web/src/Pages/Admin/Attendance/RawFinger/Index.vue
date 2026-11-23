<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import Pagination from '../../../../Components/Table/Pagination.vue'

/**
 * Halaman **Preview Raw Finger** — pratinjau scan mentah (`att_raw_logs`) per
 * work base per periode payroll.
 *
 * Bentuknya matriks: satu baris per karyawan, satu kolom per tanggal periode,
 * isi sel daftar jam scan. Halaman ini **hanya membaca**; tidak ada jalur tulis.
 *
 * Urutan baku S15 dipegang server: work base wajib lebih dulu, lalu penempatan
 * pada periode (`inWorkBasePeriod`, termasuk karyawan nonaktif), baru pencarian.
 * Pita tab hidup di URL (`?tab=CODE`) seperti halaman kehadiran lain.
 */
const route = useRoute()
const { get } = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
const WEEKDAYS = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']

const periods = ref([])
const periodsLoading = ref(false)
const periodId = ref(null)

const dates = ref([])
const rows = ref([])
const meta = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })

const loading = ref(false)
const search = ref('')
const page = ref(1)
const perPage = ref(25)

// ── Tab work base ────────────────────────────────────────────────────────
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

// ── Periode payroll ──────────────────────────────────────────────────────
const periodOptions = computed(() =>
  periods.value.map((period) => ({
    value: period.id,
    label: period.name,
  }))
)

/**
 * Periode yang paling mungkin sedang dikerjakan: yang memuat hari ini, lalu
 * periode terbaru. Daftar dari server sudah urut terbaru dulu.
 */
function defaultPeriodId() {
  const now = new Date()
  const pad = (value) => String(value).padStart(2, '0')
  const today = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`

  const current = periods.value.find(
    (period) => period.start_date <= today && period.end_date >= today
  )

  return current?.id ?? periods.value[0]?.id ?? null
}

async function fetchPeriods() {
  periodsLoading.value = true
  try {
    const response = await get('/api/v1/attendance/logs/raw-finger/periods')
    periods.value = response?.data ?? []
  } catch (error) {
    notification.error(error.message || 'Gagal memuat periode payroll.')
    periods.value = []
  } finally {
    periodsLoading.value = false
  }
}

// ── Data scan ────────────────────────────────────────────────────────────
const scanCount = computed(() =>
  rows.value.reduce(
    (total, row) => total + Object.values(row.scans ?? {}).reduce((sum, scans) => sum + scans.length, 0),
    0
  )
)

const tableMinWidth = computed(() => `${224 + dates.value.length * 72}px`)

function scansFor(row, date) {
  return row.scans?.[date] ?? []
}

function parseDate(date) {
  const [year, month, day] = date.split('-').map(Number)
  return new Date(year, month - 1, day)
}

function dayLabel(date) {
  const value = parseDate(date)
  return `${String(value.getDate()).padStart(2, '0')} ${MONTHS[value.getMonth()]}`
}

function weekdayLabel(date) {
  return WEEKDAYS[parseDate(date).getDay()]
}

function isWeekend(date) {
  const day = parseDate(date).getDay()
  return day === 0 || day === 6
}

function scanTooltip(scan) {
  const parts = [scan.datetime]

  if (scan.machine_name) parts.push(scan.machine_name)
  if (scan.verify_type) parts.push(scan.verify_type)
  parts.push(scan.is_processed ? 'sudah diproses' : 'belum diproses')

  return parts.join(' · ')
}

async function fetchData() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  loading.value = true
  try {
    const query = new URLSearchParams({
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
      page: page.value,
      per_page: perPage.value,
    })

    if (search.value.trim()) query.set('search', search.value.trim())

    const response = await get(`/api/v1/attendance/logs/raw-finger?${query.toString()}`)

    dates.value = response?.dates ?? []
    rows.value = response?.data ?? []
    meta.value = response?.meta ?? meta.value
  } catch (error) {
    notification.error(error.message || 'Gagal memuat scan mentah.')
    dates.value = []
    rows.value = []
  } finally {
    loading.value = false
  }
}

function reload() {
  page.value = 1
  fetchData()
}

function onPageChange(value) {
  page.value = value
  fetchData()
}

watch(activeCode, () => reload())
watch(periodId, () => reload())
watch(perPage, () => reload())

let searchTimer = null
watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(reload, 350)
})

onMounted(async () => {
  await Promise.all([workBase.fetch(), fetchPeriods()])

  if (!periodId.value) {
    periodId.value = defaultPeriodId()
  }

  fetchData()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Preview Raw Finger</h1>
        <p class="ui-page-sub">
          Semua scan mentah karyawan{{ workBaseLabel ? ` di ${workBaseLabel}` : '' }} pada periode payroll terpilih.
        </p>
      </div>

      <div class="ui-toolbar w-full sm:w-auto">
        <div class="w-full sm:w-56">
          <SelectInput
            v-model="periodId"
            label="Periode Payroll"
            :options="periodOptions"
            :disabled="periodsLoading || !periodOptions.length"
          />
        </div>
      </div>
    </div>

    <!-- Kartu pencarian karyawan -->
    <BaseCard>
      <div class="flex flex-wrap items-center gap-3">
        <div class="relative flex-1 min-w-[240px]">
          <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
          <input
            v-model="search"
            type="search"
            class="ui-input ui-input-icon"
            placeholder="Cari nama, NIP, atau kode karyawan…"
          />
        </div>
        <p class="text-xs text-(--text-muted)">
          {{ meta.total }} karyawan
          <span v-if="rows.length"> · {{ scanCount }} scan di halaman ini</span>
        </p>
      </div>
    </BaseCard>

    <!-- Matriks scan per tanggal -->
    <BaseCard padding="p-0">
      <div class="p-3 border-b border-(--border-soft) flex flex-wrap items-center justify-between gap-3">
        <div>
          <p class="text-sm font-semibold text-(--text-main)">Roster Scan per Tanggal</p>
          <p class="text-xs text-(--text-muted)">
            {{ meta.total }} karyawan · halaman {{ meta.current_page }}/{{ meta.last_page || 1 }}
          </p>
        </div>

        <select v-model.number="perPage" class="ui-select w-24" title="Karyawan per halaman">
          <option :value="10">10</option>
          <option :value="20">20</option>
          <option :value="25">25</option>
          <option :value="50">50</option>
          <option :value="100">100</option>
        </select>
      </div>

      <div v-if="loading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat scan mentah…</p>
      </div>

      <div v-else-if="!periodId" class="ui-empty">
        <i class="bx bx-calendar-x"></i>
        <p>Belum ada periode payroll. Tambahkan periode dulu di menu Payroll.</p>
      </div>

      <div v-else-if="!activeWorkBase" class="ui-empty">
        <i class="bx bx-map-pin"></i>
        <p>Belum ada work base aktif di instance ini.</p>
      </div>

      <div v-else-if="rows.length === 0" class="ui-empty">
        <i class="bx bx-inbox"></i>
        <p>Belum ada karyawan yang cocok di work base dan periode ini.</p>
      </div>

      <div v-else class="overflow-x-auto scrollbar-thin">
        <table class="ui-table border-collapse" :style="{ minWidth: tableMinWidth }">
          <thead class="bg-(--bg-elevated) sticky top-0 z-20">
            <tr>
              <th class="sticky left-0 z-30 bg-(--bg-elevated) w-56">Karyawan</th>
              <th
                v-for="date in dates"
                :key="date"
                class="text-center whitespace-nowrap"
                :class="isWeekend(date) ? 'bg-(--bg-elevated)' : ''"
              >
                <div>{{ dayLabel(date) }}</div>
                <div class="text-[10px] font-normal text-(--text-muted)">{{ weekdayLabel(date) }}</div>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in rows"
              :key="row.id"
              class="hover:bg-(--bg-elevated)/50 transition-colors"
            >
              <td class="sticky left-0 z-10 bg-(--bg-card)">
                <div class="font-medium text-(--text-main)">{{ row.name }}</div>
                <div class="text-xs text-(--text-muted)">{{ row.nip || row.employee_code || '—' }}</div>
              </td>
              <td
                v-for="date in dates"
                :key="`${row.id}-${date}`"
                class="align-top"
                :class="isWeekend(date) ? 'bg-(--bg-elevated)/40' : ''"
              >
                <div v-if="scansFor(row, date).length === 0" class="text-center text-(--text-soft)">—</div>
                <div v-else class="flex flex-wrap gap-1">
                  <span
                    v-for="scan in scansFor(row, date)"
                    :key="scan.id"
                    class="inline-flex items-center px-1.5 py-0.5 rounded border border-(--border-soft) bg-(--bg-elevated) text-[11px] font-medium text-(--text-main) tabular-nums"
                    :title="scanTooltip(scan)"
                  >
                    {{ scan.time }}
                  </span>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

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
  </div>
</template>
