<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Laporan Kehadiran</h1>
        <p class="ui-page-sub">
          Rekapitulasi kehadiran harian — matrix per Group Karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar print-hide">
        <SectionSettingsButton report-type="kehadiran" report-label="Laporan Kehadiran" @saved="loadData" />
        <BaseButton
          variant="secondary"
          :loading="loading"
          title="Tambahkan revisi Karyawan Periode ke uang makan section A. GROUP JAKARTA"
          @click="updateRevisi"
        >
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Update Revisi
        </BaseButton>
        <BaseButton variant="secondary" @click="$router.push('/admin/employees/karyawan-titipan')">
          <template #icon-left><i class="bx bx-group text-lg"></i></template>
          Karyawan Titipan
        </BaseButton>

        <BaseButton variant="secondary" :disabled="!hasData" @click="printPage">
          <template #icon-left><i class="bx bx-printer text-lg"></i></template>
          Print
        </BaseButton>

        <BaseButton variant="primary" :loading="exporting" :disabled="!hasData" @click="exportExcel">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export
        </BaseButton>
      </div>
    </div>

    <!-- Filter: periode + Group Karyawan -->
    <BaseCard class="print-hide">
      <div class="flex flex-wrap items-end gap-4">
        <div class="ui-field">
          <label class="ui-label" for="kehadiran-period">Periode</label>
          <select id="kehadiran-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
            <option v-if="periods.length === 0" :value="null">Belum ada periode</option>
            <option v-for="period in periods" :key="period.id" :value="period.id">{{ period.name }}</option>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label">Group Karyawan</label>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <label v-for="group in groups" :key="group.code"
              class="flex items-center gap-2 select-none cursor-pointer text-sm"
              :class="{ 'opacity-50': !selectedCodes.includes(group.code) }">
              <input type="checkbox" class="ui-checkbox" :checked="selectedCodes.includes(group.code)"
                @change="toggleGroup(group.code, $event)" />
              <span class="font-medium text-(--text-main)">{{ group.label }}</span>
              <span class="text-xs text-(--text-soft)">{{ group.count }}</span>
            </label>

            <span v-if="groups.length === 0" class="text-sm text-(--text-muted) italic">
              Belum ada Group Karyawan di buku ini.
            </span>
          </div>
        </div>
      </div>

      <div class="mt-3 pt-3 border-t border-(--border-soft) flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-(--text-muted)">
        <span>{{ summary.members ?? 0 }} karyawan periode</span>
        <span>·</span>
        <span>{{ summary.with_data ?? 0 }} punya data kehadiran</span>
        <span>·</span>
        <span>{{ summary.without_data ?? 0 }} belum ada data</span>
        <span class="ml-auto text-(--text-soft)">{{ dates.length }} hari</span>
      </div>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

    <!-- Legenda -->
    <div class="flex flex-wrap gap-4 text-xs text-(--text-muted) print-hide">
      <span><b class="text-(--success)">H</b> Hadir</span>
      <span><b class="text-(--danger)">A</b> Absen</span>
      <span><b class="text-(--info)">L</b> Libur Masuk</span>
      <span><b class="text-(--text-soft)">Off</b> Libur</span>
      <span><b class="text-(--warning)">C</b> Cuti</span>
      <span><b class="text-purple-500">I</b> Izin</span>
      <span><b class="text-orange-500">S</b> Sakit</span>
      <span class="text-(--text-soft)">|</span>
      <span class="text-(--text-soft)">Jam = overtime hari kerja / LM Minggu &amp; libur</span>
    </div>

    <!-- Tabel per Group Karyawan -->
    <BaseCard padding="p-0">
      <div v-if="loading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat data…</p>
      </div>

      <div v-else-if="!hasData" class="ui-empty">
        <i class="bx bx-calendar-x"></i>
        <p>Tidak ada karyawan yang cocok dengan filter.</p>
      </div>

      <div v-else class="overflow-auto matrix-scroll" style="max-height: var(--table-max-h)">
        <template v-for="section in sections" :key="section.key">
          <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex flex-wrap items-center gap-2">
            <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
            <span class="ui-badge ui-badge-neutral">{{ section.totals.count }} karyawan</span>
            <span class="text-xs text-(--text-soft)">
              <template v-if="section.show_jam !== false">{{ formatNumber(section.totals.total_jam) }} jam ·</template>
              uang makan {{ formatNumber(section.totals.total_uang_makan) }}
              <template v-if="section.totals.total_insentif > 0"> · insentif {{ formatNumber(section.totals.total_insentif) }}</template>
            </span>
          </div>

          <table class="ui-table text-[10px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left">NIP</th>
                <th rowspan="2" class="sticky-col-left-2">Nama</th>
                <th v-for="date in dates" :key="'h-' + section.key + '-' + date.date"
                  :colspan="section.show_jam !== false ? 2 : 1"
                  class="text-center"
                  :class="date.is_weekend ? 'bg-(--danger)/10 text-(--danger)' : ''"
                  :title="date.day_name + ', ' + date.date">
                  {{ date.day }}
                  <div class="text-[8px] font-normal leading-none">{{ date.day_name }}</div>
                </th>
                <th v-if="section.show_jam !== false" rowspan="2" class="ui-table-num">Total<br>Jam</th>
                <th rowspan="2" class="ui-table-num">Uang<br>Makan</th>
                <th v-if="section.show_insentif" rowspan="2" class="ui-table-num">Insentif</th>
              </tr>
              <tr>
                <template v-for="date in dates" :key="'sh-' + section.key + '-' + date.date">
                  <th class="text-center" :class="date.is_weekend ? 'bg-(--danger)/10' : ''">St</th>
                  <th v-if="section.show_jam !== false" class="ui-table-num" :class="date.is_weekend ? 'bg-(--danger)/10' : ''">
                    {{ date.is_weekend ? 'LM' : 'OT' }}
                  </th>
                </template>
              </tr>
            </thead>

            <tbody>
              <tr v-for="row in section.data" :key="section.key + '-' + row.id">
                <td class="sticky-col-left font-mono text-(--text-muted)">{{ row.employee_code }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>

                <template v-for="date in dates" :key="'c-' + section.key + '-' + row.id + '-' + date.date">
                  <td class="text-center"
                    :class="[statusClass(row.attendance[date.date]?.status), row.attendance[date.date]?.is_holiday ? 'bg-(--danger)/10' : '']"
                    :title="date.day_name + ', ' + date.date + (row.attendance[date.date]?.holiday_name ? ' — ' + row.attendance[date.date].holiday_name : '')">
                    {{ row.attendance[date.date]?.status || '-' }}
                  </td>
                  <td v-if="section.show_jam !== false" class="ui-table-num"
                    :class="row.attendance[date.date]?.is_holiday ? 'bg-(--danger)/10' : ''">
                    {{ row.attendance[date.date]?.jam ?? '-' }}
                  </td>
                </template>

                <td v-if="section.show_jam !== false" class="ui-table-num font-semibold">{{ formatNumber(row.total_jam) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_uang_makan) }}</td>
                <td v-if="section.show_insentif" class="ui-table-num font-semibold">{{ formatNumber(row.total_insentif) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="2" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td v-for="date in dates" :key="'t-' + section.key + '-' + date.date" :colspan="section.show_jam !== false ? 2 : 1"></td>
                <td v-if="section.show_jam !== false" class="ui-table-num">{{ formatNumber(section.totals.total_jam) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_uang_makan) }}</td>
                <td v-if="section.show_insentif" class="ui-table-num">{{ formatNumber(section.totals.total_insentif) }}</td>
              </tr>
            </tfoot>
          </table>
        </template>
      </div>
    </BaseCard>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { useReportOptions } from '@/composables/useReportOptions'
import PageTabs from '@/Components/PageTabs.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseButton from '@/Components/BaseButton.vue'
import SectionSettingsButton from '@/Components/ReportPage/SectionSettingsButton.vue'

/**
 * **Laporan Kehadiran** — matrix harian per buku.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter Group Karyawan**.
 * `work_base_id` selalu dikirim; tanpa buku halaman tidak memanggil API.
 * Section datang dari server (satu per Group Karyawan), bukan kelompok A/B/C
 * legacy yang porosnya `GRP-*`.
 */
const route = useRoute()
const api = useApi()
const notification = useNotification()
const reportOptions = useReportOptions()

const ready = ref(false)
const loading = ref(false)
const exporting = ref(false)

const periods = ref([])
const periodId = ref(null)
const groups = ref([])
const selectedCodes = ref([])
const dates = ref([])
const sections = ref([])
const summary = ref({})
const revisiApplied = ref(false)

const hasData = computed(() => sections.value.some((section) => (section.data || []).length > 0))

// ── Pita work base ───────────────────────────────────────────────────────
const workBaseTabs = computed(() => {
  if (!ready.value) return []

  return reportOptions.workBases.value.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => reportOptions.findByCode(activeKey.value))

// ── Muat data ────────────────────────────────────────────────────────────
function params() {
  const search = new URLSearchParams()
  search.set('work_base_id', activeWorkBase.value?.id ?? '')
  search.set('period_id', periodId.value ?? '')
  if (revisiApplied.value) search.set('with_revisi', '1')

  if (selectedCodes.value.length > 0) {
    selectedCodes.value.forEach((code) => search.append('group_codes[]', code))
  }

  return search
}

async function loadPeriods() {
  try {
    const response = await api.get('/api/v1/reports/options?scope=payroll')
    periods.value = response.payroll_periods || []

    if (!periodId.value && periods.value.length) {
      periodId.value = defaultPeriod()?.id ?? periods.value[0].id
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

function defaultPeriod() {
  const today = new Date().toISOString().slice(0, 10)

  return periods.value.find((period) => period.start_date <= today && period.end_date >= today)
    ?? periods.value.find((period) => period.start_date <= today)
    ?? periods.value[0]
    ?? null
}

let suppressGroupWatch = false
let filterInitialized = false

async function loadData() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  if (groups.value.length > 0 && selectedCodes.value.length === 0) {
    sections.value = []
    return
  }

  loading.value = true

  try {
    const response = await api.get(`/api/v1/laporan/kehadiran?${params()}`)
    const data = response.data || {}

    dates.value = data.dates || []
    sections.value = data.sections || []
    summary.value = data.summary || {}
    groups.value = data.groups || []

    const codes = groups.value.map((group) => group.code)
    const next = filterInitialized ? selectedCodes.value.filter((code) => codes.includes(code)) : codes
    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat laporan kehadiran.')
    sections.value = []
  } finally {
    loading.value = false
  }
}

async function updateRevisi() {
  revisiApplied.value = true
  await loadData()
  if (hasData.value) {
    notification.success('Revisi Karyawan Periode ditambahkan ke uang makan section A. GROUP JAKARTA.')
  }
}

function toggleGroup(code, event) {
  if (event.target.checked) {
    if (!selectedCodes.value.includes(code)) selectedCodes.value.push(code)
  } else {
    selectedCodes.value = selectedCodes.value.filter((item) => item !== code)
  }
}

// ── Print / Export ───────────────────────────────────────────────────────
function printPage() {
  window.print()
}

async function exportExcel() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  exporting.value = true

  try {
    const response = await fetch(`/api/v1/laporan/kehadiran/export?${params()}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor laporan kehadiran.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Laporan_Kehadiran.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor laporan kehadiran.')
  } finally {
    exporting.value = false
  }
}

// ── Tampilan ─────────────────────────────────────────────────────────────
function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'

  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(number)
}

function statusClass(status) {
  switch (status) {
    case 'H':   return 'font-bold text-(--success)'
    case 'L':   return 'font-bold text-(--info)'
    case 'A':   return 'font-bold text-(--danger)'
    case 'C':   return 'font-bold text-(--warning)'
    case 'I':   return 'font-bold text-purple-500'
    case 'S':   return 'font-bold text-orange-500'
    case 'Off': return 'text-(--text-soft)'
    default:    return 'text-(--text-main)'
  }
}

// ── Siklus hidup ─────────────────────────────────────────────────────────
watch([periodId], () => {
  if (!ready.value) return
  revisiApplied.value = false
  loadData()
})

watch(() => activeWorkBase.value?.id, () => {
  if (!ready.value) return
  revisiApplied.value = false
  selectedCodes.value = []
  filterInitialized = false
  loadData()
})

watch(selectedCodes, () => {
  if (!ready.value || suppressGroupWatch) return
  loadData()
}, { deep: true })

onMounted(async () => {
  await Promise.all([reportOptions.load(), loadPeriods()])
  ready.value = true
  await loadData()
})
</script>

<style scoped>
.sticky-col-left {
  position: sticky;
  left: 0;
  z-index: 2;
  background: var(--bg-card);
  min-width: 96px;
}

.sticky-col-left-2 {
  position: sticky;
  left: 96px;
  z-index: 2;
  background: var(--bg-card);
  min-width: 190px;
}

thead .sticky-col-left,
thead .sticky-col-left-2 {
  z-index: 3;
  background: var(--bg-elevated);
}

@media print {
  .print-hide {
    display: none !important;
  }

  .matrix-scroll {
    max-height: none !important;
    overflow: visible !important;
  }
}
</style>
