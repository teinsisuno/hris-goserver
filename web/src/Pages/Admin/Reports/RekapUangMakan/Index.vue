<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Rekap Uang Makan</h1>
        <p class="ui-page-sub">
          Rekapitulasi uang makan &amp; lembur per karyawan dan resume per bagian, disusun per Group Karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar print-hide">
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
          <label class="ui-label" for="rekap-period">Periode</label>
          <select id="rekap-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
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
        <span>{{ totals.employees ?? 0 }} karyawan</span>
        <span>·</span>
        <span>uang makan {{ formatNumber(totals.nominals?.uang_makan) }}</span>
        <span>·</span>
        <span>lembur Sabtu {{ formatNumber(totals.nominals?.lembur_sabtu) }}</span>
        <span>·</span>
        <span>lembur Minggu {{ formatNumber(totals.nominals?.lembur_minggu) }}</span>
        <span class="ml-auto font-bold text-(--primary)">Total {{ formatNumber(totals.total) }}</span>
      </div>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

    <p class="text-xs text-(--text-soft) print-hide">
      Grup ber-aturan <strong>lembur</strong> (Produksi, Security, Driver) tidak punya kode uang makan —
      angkanya nol di sini dan lengkapnya ada di <strong>Laporan Lembur &amp; Uang Makan</strong>.
    </p>

    <!-- Tab laporan -->
    <PageTabs v-model="activeTab" :tabs="viewTabs" class="print-hide" />

    <TabRekap
      v-if="activeTab === 'rekap'"
      :sections="sections"
      :totals="totals"
      :loading="loading"
    />

    <TabResume
      v-else
      :sections="resumeSections"
      :totals="resumeTotals"
      :loading="loading"
    />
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
import TabRekap from './TabRekap.vue'
import TabResume from './TabResume.vue'

/**
 * **Rekap Uang Makan** — per buku, per Group Karyawan.
 *
 * Karyawannya sama dengan Laporan Lembur & Uang Makan (S15: work_base →
 * Karyawan Periode), jadi angkanya tidak bisa berbeda antar dua halaman itu.
 * `work_base_id` selalu dikirim; tanpa buku halaman tidak memanggil API.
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
const resumeSections = ref([])
const resumeTotals = ref({})

const activeTab = ref('rekap')

const viewTabs = [
  { key: 'rekap', label: 'Rekap', icon: 'bx bx-table' },
  { key: 'resume', label: 'Resume', icon: 'bx bx-list-ul' },
]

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
    resumeSections.value = []
    return
  }

  loading.value = true

  try {
    const [rekap, resume] = await Promise.all([
      api.get(`/api/v1/reports/uang-makan/rekap?${params()}`),
      api.get(`/api/v1/reports/uang-makan/rekap-resume?${params()}`),
    ])

    sections.value = rekap.sections || []
    totals.value = rekap.totals || {}
    resumeSections.value = resume.sections || []
    resumeTotals.value = resume.totals || {}

    if ((groups.value || []).length === 0) {
      groups.value = rekap.groups || []
    }

    const codes = (rekap.groups || []).map((group) => group.code)
    groups.value = rekap.groups || groups.value
    const next = filterInitialized ? selectedCodes.value.filter((code) => codes.includes(code)) : codes
    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rekap uang makan.')
    sections.value = []
    resumeSections.value = []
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
    const endpoint = activeTab.value === 'rekap' ? 'rekap' : 'rekap-resume'
    const response = await fetch(`/api/v1/reports/uang-makan/${endpoint}/export?${params()}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor rekap uang makan.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Rekap_Uang_Makan.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor rekap uang makan.')
  } finally {
    exporting.value = false
  }
}

// ── Tampilan ─────────────────────────────────────────────────────────────
function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'

  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(number)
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
@media print {
  .print-hide {
    display: none !important;
  }
}
</style>
