<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Rekap Kerja</h1>
        <p class="ui-page-sub">
          Gaji, lembur, dan BPJS per bagian — serta rekap uang makan — disusun per Group Karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar print-hide">
        <SectionSettingsButton report-type="rekap-kerja" report-label="Rekap Kerja" @saved="loadData" />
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
          <label class="ui-label" for="rekap-kerja-period">Periode</label>
          <select id="rekap-kerja-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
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
        <span>{{ totals.jml ?? 0 }} karyawan</span>
        <span>·</span>
        <span>gaji {{ formatNumber(totals.gaji) }}</span>
        <span>·</span>
        <span>lembur {{ formatNumber(totals.lembur) }}</span>
        <span>·</span>
        <span>BPJS {{ formatNumber(totals.bpjs) }}</span>
        <span class="ml-auto font-bold text-(--primary)">Total {{ formatNumber(totals.total) }}</span>
      </div>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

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
        <template v-for="section in sections" :key="'g-' + section.key">
          <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex flex-wrap items-center gap-2">
            <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
            <span class="ui-badge ui-badge-neutral">{{ section.totals.jml }} karyawan</span>
            <span class="text-xs text-(--text-soft)">total {{ formatNumber(section.totals.total) }}</span>
          </div>

          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left text-center">No</th>
                <th rowspan="2" class="sticky-col-left-2">Bagian</th>
                <th rowspan="2" class="ui-table-num">Jml</th>
                <th colspan="3" class="text-center bg-(--bg-elevated)">{{ activePeriod?.name || 'Periode' }}</th>
                <th colspan="3" class="text-center bg-(--bg-elevated)">BPJS (perusahaan)</th>
              </tr>
              <tr>
                <th class="ui-table-num">Gaji</th>
                <th class="ui-table-num">Lembur</th>
                <th class="ui-table-num">Total</th>
                <th class="ui-table-num">TK<br><span class="font-normal text-[9px]">(JKK, JKM)</span></th>
                <th class="ui-table-num">KES</th>
                <th class="ui-table-num">TK + KES</th>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-' + row.bagian">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.bagian }}</td>
                <td class="ui-table-num">{{ row.jml }}</td>
                <td class="ui-table-num">{{ formatNumber(row.gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.lembur) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_ks) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="2" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ section.totals.jml }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.lembur) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_tk) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_ks) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs) }}</td>
              </tr>
            </tfoot>
          </table>
        </template>

        <!-- ── Tabel uang makan (sumber sama dengan Rekap Uang Makan) ── -->
        <template v-for="section in umSections" :key="'um-' + section.key">
          <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex flex-wrap items-center gap-2">
            <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
            <span class="ui-badge ui-badge-info">Uang Makan</span>
            <span class="text-xs text-(--text-soft)">total {{ formatNumber(section.totals.total) }}</span>
          </div>

          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left text-center">No</th>
                <th rowspan="2" class="sticky-col-left-2">Bagian</th>
                <th rowspan="2" class="ui-table-num">Jml</th>
                <th rowspan="2" class="ui-table-num">Uang<br>Makan</th>
                <th rowspan="2" class="ui-table-num">Lbr<br>Sabtu</th>
                <th rowspan="2" class="ui-table-num">Lbr<br>Minggu</th>
                <th rowspan="2" class="ui-table-num">Insentif</th>
                <th rowspan="2" class="ui-table-num">Total</th>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-um-' + row.bagian">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.bagian }}</td>
                <td class="ui-table-num">{{ row.jml }}</td>
                <td class="ui-table-num">{{ formatNumber(row.uang_makan) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.lembur_sabtu) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.lembur_minggu) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.insentif) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="2" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ section.totals.jml }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.uang_makan) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.lembur_sabtu) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.lembur_minggu) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.insentif) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.total) }}</td>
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
 * **Rekap Kerja** — per buku, per Group Karyawan.
 *
 * Satu section = satu Group Karyawan; baris = bagian/jabatan. Tabel kedua memakai
 * `LemburUangMakanReportService::rekap()`, jadi angkanya identik dengan Rekap
 * Uang Makan (dan tidak ada lagi panggilan HTTP internal seperti versi lama).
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
const umSections = ref([])
const totals = ref({})
const umTotals = ref({})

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
    umSections.value = []
    return
  }

  loading.value = true

  try {
    const response = await api.get(`/api/v1/reports/rekap-kerja?${params()}`)

    sections.value = response.sections || []
    umSections.value = response.uang_makan_sections || []
    totals.value = response.totals || {}
    umTotals.value = response.uang_makan_totals || {}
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
    notification.error(error.message || 'Gagal memuat rekap kerja.')
    sections.value = []
    umSections.value = []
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
    const response = await fetch(`/api/v1/reports/rekap-kerja/export?${params()}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor rekap kerja.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Rekap_Kerja.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor rekap kerja.')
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

