<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Rekap Gaji</h1>
        <p class="ui-page-sub">
          Ringkasan gaji, BPJS, dan uang makan per karyawan satu periode, disusun per Group Karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar print-hide">
        <SectionSettingsButton report-type="rekap-gaji" report-label="Rekap Gaji" @saved="loadData" />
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
          <label class="ui-label" for="rekap-gaji-period">Periode</label>
          <select id="rekap-gaji-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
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
        <span>{{ summary.members ?? 0 }} karyawan</span>
        <span>·</span>
        <span>gaji {{ formatNumber(totals.gaji) }}</span>
        <span>·</span>
        <span>BPJS TK {{ formatNumber(totals.bpjs_tk) }}</span>
        <span>·</span>
        <span>BPJS KES {{ formatNumber(totals.bpjs_ks) }}</span>
        <span class="ml-auto font-bold text-(--primary)">Total {{ formatNumber(totals.total_gaji) }}</span>
      </div>

      <p v-if="(summary.without_pay_record ?? 0) > 0" class="mt-2 text-xs text-(--warning)">
        {{ summary.without_pay_record }} karyawan belum punya record gaji periode ini —
        angkanya 0 sampai payroll disimpan di Gaji Karyawan.
      </p>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

    <!-- Tabel per Group Karyawan -->
    <BaseCard padding="p-0">
      <div v-if="loading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat data…</p>
      </div>

      <div v-else-if="!hasData" class="ui-empty">
        <i class="bx bx-table"></i>
        <p>Tidak ada karyawan yang cocok dengan filter.</p>
      </div>

      <div v-else class="overflow-auto matrix-scroll" style="max-height: var(--table-max-h)">
        <template v-for="section in sections" :key="section.key">
          <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex flex-wrap items-center gap-2">
            <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
            <span class="ui-badge ui-badge-neutral">{{ section.totals.count }} karyawan</span>
            <span class="text-xs text-(--text-soft)">total {{ formatNumber(section.totals.total_gaji) }}</span>
          </div>

          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left text-center">No</th>
                <th rowspan="2" class="sticky-col-left-2">Nama</th>
                <th rowspan="2" class="text-center">Account No</th>
                <th rowspan="2" class="text-center">Status</th>
                <th rowspan="2" class="text-center">L/P</th>
                <th colspan="5" class="text-center bg-(--bg-elevated)">{{ activePeriod?.name || 'Periode' }}</th>
              </tr>
              <tr>
                <th class="ui-table-num">Gaji</th>
                <th class="ui-table-num">Total Gaji</th>
                <th class="ui-table-num">BPJS TK<br><span class="font-normal text-[9px]">(JKK, JKM)</span></th>
                <th class="ui-table-num">BPJS KES</th>
                <th class="ui-table-num">UM</th>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-' + row.id">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="text-center font-mono text-(--text-muted)">{{ row.account_no }}</td>
                <td class="text-center text-(--text-muted)">{{ row.status_label }}</td>
                <td class="text-center">{{ row.gender }}</td>
                <td class="ui-table-num">{{ formatNumber(row.gaji) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_gaji) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_ks) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.uang_makan) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="5" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_gaji) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(section.totals.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(section.totals.bpjs_ks) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.uang_makan) }}</td>
              </tr>
            </tfoot>
          </table>
        </template>
      </div>

      <div v-if="!loading && hasData"
        class="flex flex-wrap items-center justify-end gap-6 px-4 py-3 border-t-2 border-(--primary) bg-(--primary)/5 text-sm font-bold">
        <span class="mr-auto text-xs uppercase text-(--text-muted)">
          Total keseluruhan · {{ totals.count ?? 0 }} karyawan
        </span>
        <span>Gaji: {{ formatNumber(totals.gaji) }}</span>
        <span>Total Gaji: {{ formatNumber(totals.total_gaji) }}</span>
        <span class="text-(--danger)">BPJS TK: {{ formatNumber(totals.bpjs_tk) }}</span>
        <span class="text-(--danger)">BPJS KES: {{ formatNumber(totals.bpjs_ks) }}</span>
        <span class="text-(--primary)">UM: {{ formatNumber(totals.uang_makan) }}</span>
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
 * **Rekap Gaji** — per buku, per Group Karyawan.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter**. Tanpa buku halaman
 * tidak memanggil API; `work_base_id` selalu dikirim.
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
const sections = ref([])
const totals = ref({})
const summary = ref({})

const activePeriod = computed(() => periods.value.find((period) => period.id === periodId.value) || null)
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
    const response = await api.get(`/api/v1/reports/rekap-gaji?${params()}`)

    sections.value = response.sections || []
    totals.value = response.totals || {}
    summary.value = response.summary || {}
    groups.value = response.groups || []

    const codes = groups.value.map((group) => group.code)
    const next = filterInitialized ? selectedCodes.value.filter((code) => codes.includes(code)) : codes
    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rekap gaji.')
    sections.value = []
  } finally {
    loading.value = false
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
    const response = await fetch(`/api/v1/reports/rekap-gaji/export?${params()}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor rekap gaji.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Rekap_Gaji.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor rekap gaji.')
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

// ── Siklus hidup ─────────────────────────────────────────────────────────
watch([periodId], () => {
  if (!ready.value) return
  loadData()
})

watch(() => activeWorkBase.value?.id, () => {
  if (!ready.value) return
  selectedCodes.value = []
  filterInitialized = false
  groups.value = []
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
  min-width: 44px;
}

.sticky-col-left-2 {
  position: sticky;
  left: 44px;
  z-index: 2;
  background: var(--bg-card);
  min-width: 200px;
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

