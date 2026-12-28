<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Rekap PPh &amp; Kompensasi</h1>
        <p class="ui-page-sub">
          PPh 21 per karyawan dan kompensasi yang dibayar pada periode ini, disusun per Group Karyawan.
          PPh dibaca dari <strong>Pajak Karyawan</strong> (modul PPh); kompensasi dari catatan pembayaran kontrak.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar print-hide">
        <SectionSettingsButton report-type="rekap-pph-kompensasi" report-label="Rekap PPh & Kompensasi" @saved="loadData" />
        <BaseButton variant="secondary" :loading="exporting === 'pph'" :disabled="!pph.length" @click="exportPph">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export PPh
        </BaseButton>

        <BaseButton variant="secondary" :loading="exporting === 'kompensasi'" :disabled="!filteredKompensasi.length" @click="exportKompensasi">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export Kompensasi
        </BaseButton>
      </div>
    </div>

    <!-- Filter: periode + Group Karyawan -->
    <BaseCard class="print-hide">
      <div class="flex flex-wrap items-end gap-4">
        <div class="ui-field">
          <label class="ui-label" for="pph-period">Periode</label>
          <select id="pph-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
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
        <span>{{ totals.count ?? 0 }} karyawan</span>
        <span>·</span>
        <span>total gaji {{ formatNumber(totals.total_gaji) }}</span>
        <span>·</span>
        <span>PPh {{ formatNumber(totals.pph) }}</span>
        <span>·</span>
        <span>{{ filteredKompensasi.length }} baris kompensasi</span>
      </div>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!pph.length && !kompensasi.length" class="ui-empty">
      <i class="bx bx-table"></i>
      <p>Tidak ada karyawan yang cocok dengan filter.</p>
    </div>

    <template v-else>
      <!-- ── Section A: PPh per Group Karyawan ── -->
      <BaseCard v-for="section in sections" :key="'pph-' + section.key" padding="p-0">
        <div class="px-4 py-2 bg-(--bg-soft) border-b border-(--border-soft) flex flex-wrap items-center gap-2">
          <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
          <span class="ui-badge ui-badge-neutral">{{ section.totals.count }} karyawan</span>
          <span class="text-xs text-(--text-soft)">PPh {{ formatNumber(section.totals.pph) }}</span>
        </div>

        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="sticky-col-left text-center">No</th>
                <th class="sticky-col-left-2">Nama</th>
                <th>NIK</th>
                <th>NIK TKU</th>
                <th class="text-center">L/P</th>
                <th class="text-center">Status</th>
                <th class="ui-table-num">Total Gaji</th>
                <th class="ui-table-num">UM</th>
                <th class="ui-table-num">BPJS TK</th>
                <th class="ui-table-num">BPJS KES</th>
                <th class="ui-table-num">PPh</th>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-' + row.id">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="font-mono text-(--text-muted)">{{ row.nik }}</td>
                <td class="font-mono text-(--text-muted)">{{ row.nik_tku }}</td>
                <td class="text-center">{{ row.gender }}</td>
                <td class="text-center text-(--text-muted)">{{ row.status_label }}</td>
                <td class="ui-table-num">{{ formatNumber(row.total_gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.um) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(row.bpjs_ks) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.pph) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="6" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.um) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_tk) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_ks) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.pph) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </BaseCard>

      <!-- ── Section B: Kompensasi ── -->
      <BaseCard padding="p-0">
        <div class="px-4 py-2 bg-(--bg-soft) border-b border-(--border-soft) flex flex-wrap items-center gap-2">
          <span class="font-bold text-sm text-(--text-main) uppercase">Kompensasi</span>
          <span class="ui-badge ui-badge-neutral">{{ filteredKompensasi.length }} pembayaran</span>
          <span class="text-xs text-(--text-soft)">total {{ formatNumber(totalKompensasi) }}</span>

          <div v-if="kompensasiGroups.length > 0" class="print-hide ml-auto flex flex-wrap items-center gap-x-3 gap-y-1">
            <span class="text-xs font-medium text-(--text-muted)">Group pembayaran:</span>
            <label v-for="group in kompensasiGroups" :key="'cg-' + group.name"
              class="flex items-center gap-1.5 select-none cursor-pointer text-xs"
              :class="{ 'opacity-50': !selectedCompGroups.includes(group.name) }">
              <input type="checkbox" class="ui-checkbox" :checked="selectedCompGroups.includes(group.name)"
                @change="toggleCompGroup(group.name, $event)" />
              <span class="font-medium text-(--text-main)">{{ group.label }}</span>
              <span class="text-(--text-muted)">{{ group.count }}</span>
            </label>
          </div>
        </div>

        <div v-if="kompensasiGroups.length > 0 && selectedCompGroups.length === 0" class="ui-empty">
          <i class="bx bx-filter"></i>
          <p>Semua group pembayaran dilepas. Centang minimal satu group untuk menampilkan kompensasi.</p>
        </div>

        <div v-else-if="filteredKompensasi.length === 0" class="ui-empty">
          <i class="bx bx-wallet"></i>
          <p>Tidak ada kompensasi yang dibayar pada jendela periode ini.</p>
        </div>

        <div v-else class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="sticky-col-left text-center">No</th>
                <th class="sticky-col-left-2">Nama</th>
                <th>NIK</th>
                <th>NIK TKU</th>
                <th class="text-center">L/P</th>
                <th class="text-center">Status</th>
                <th>Group Pembayaran</th>
                <th class="text-center">Tanggal Bayar</th>
                <th class="ui-table-num">Total Kompensasi</th>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in filteredKompensasi" :key="row.id">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="font-mono text-(--text-muted)">{{ row.nik }}</td>
                <td class="font-mono text-(--text-muted)">{{ row.nik_tku }}</td>
                <td class="text-center">{{ row.gender }}</td>
                <td class="text-center text-(--text-muted)">{{ row.status_label }}</td>
                <td>{{ row.comp_group || 'Tanpa Kelompok' }}</td>
                <td class="text-center">{{ formatDate(row.paid_at) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_kompensasi) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="8" class="sticky-col-left text-right uppercase text-xs">Total Kompensasi</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(totalKompensasi) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </BaseCard>
    </template>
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
 * **Rekap PPh & Kompensasi** — per buku, per Group Karyawan.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter**. PPh dibaca dari
 * `employee_pph` periode itu (dihitung modul PPh), kompensasi dari
 * `employee_compensations` yang dibayar pada jendela periode.
 */
const route = useRoute()
const api = useApi()
const notification = useNotification()
const reportOptions = useReportOptions()

const ready = ref(false)
const loading = ref(false)
const exporting = ref(null)

const periods = ref([])
const periodId = ref(null)
const groups = ref([])
const selectedCodes = ref([])
const sections = ref([])
const pph = ref([])
const kompensasi = ref([])
const kompensasiGroups = ref([])
const selectedCompGroups = ref([])
const compFilterInitialized = ref(false)
const totals = ref({})

// Group pembayaran (comp_group) dipilih di sisi klien seperti referensi Laravel
// (checkbox tanggal bayar); export mengirim pilihan yang sama ke backend.
const filteredKompensasi = computed(() => {
  if (!compFilterInitialized.value || selectedCompGroups.value.length === 0) return []

  return kompensasi.value.filter((row) => selectedCompGroups.value.includes(row.comp_group || ''))
})

const totalKompensasi = computed(() => filteredKompensasi.value.reduce((sum, row) => sum + Number(row.total_kompensasi || 0), 0))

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
    pph.value = []
    kompensasi.value = []
    kompensasiGroups.value = []
    selectedCompGroups.value = []
    return
  }

  loading.value = true

  try {
    const response = await api.get(`/api/v1/reports/rekap-pph-kompensasi?${params()}`)

    sections.value = response.sections || []
    pph.value = response.pph || []
    kompensasi.value = response.kompensasi || []
    totals.value = response.totals || {}
    groups.value = response.groups || []

    const nextCompGroups = response.kompensasi_groups || []
    const availableComp = nextCompGroups.map((group) => group.name)
    if (!compFilterInitialized.value || (kompensasiGroups.value.length === 0 && selectedCompGroups.value.length === 0)) {
      selectedCompGroups.value = [...availableComp]
      compFilterInitialized.value = true
    } else if (kompensasiGroups.value.every((group) => selectedCompGroups.value.includes(group.name))) {
      selectedCompGroups.value = [...availableComp]
    } else {
      selectedCompGroups.value = selectedCompGroups.value.filter((name) => availableComp.includes(name))
    }
    kompensasiGroups.value = nextCompGroups

    const codes = groups.value.map((group) => group.code)
    const next = filterInitialized ? selectedCodes.value.filter((code) => codes.includes(code)) : codes
    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rekap PPh & kompensasi.')
    sections.value = []
    pph.value = []
    kompensasi.value = []
    kompensasiGroups.value = []
    selectedCompGroups.value = []
  } finally {
    loading.value = false
  }
}

function toggleCompGroup(name, event) {
  if (event.target.checked) {
    if (!selectedCompGroups.value.includes(name)) selectedCompGroups.value = [...selectedCompGroups.value, name]
  } else {
    selectedCompGroups.value = selectedCompGroups.value.filter((item) => item !== name)
  }
}

function toggleGroup(code, event) {
  if (event.target.checked) {
    if (!selectedCodes.value.includes(code)) selectedCodes.value.push(code)
  } else {
    selectedCodes.value = selectedCodes.value.filter((item) => item !== code)
  }
}

// ── Export ───────────────────────────────────────────────────────────────
async function download(endpoint, filename) {
  if (!activeWorkBase.value?.id || !periodId.value) return

  exporting.value = endpoint

  try {
    const query = params()
    if (endpoint === 'export-kompensasi') {
      selectedCompGroups.value.forEach((name) => query.append('comp_groups[]', name))
    }

    const response = await fetch(`/api/v1/reports/rekap-pph-kompensasi/${endpoint}?${query}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor berkas.')
    }

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor berkas.')
  } finally {
    exporting.value = null
  }
}

function exportPph() {
  return download('export-pph', 'Rekap_PPH.xlsx')
}

function exportKompensasi() {
  return download('export-kompensasi', 'Rekap_Kompensasi.xlsx')
}

// ── Tampilan ─────────────────────────────────────────────────────────────
function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'

  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(number)
}

function formatDate(value) {
  if (!value) return '-'

  const date = new Date(value)

  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat('id-ID', { day: '2-digit', month: 'short', year: 'numeric' }).format(date)
}

// ── Siklus hidup ─────────────────────────────────────────────────────────
watch([periodId], () => {
  if (!ready.value) return
  compFilterInitialized.value = false
  selectedCompGroups.value = []
  kompensasiGroups.value = []
  loadData()
})

watch(() => activeWorkBase.value?.id, () => {
  if (!ready.value) return
  selectedCodes.value = []
  filterInitialized = false
  groups.value = []
  compFilterInitialized.value = false
  selectedCompGroups.value = []
  kompensasiGroups.value = []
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
}
</style>
