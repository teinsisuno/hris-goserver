<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Laporan Lembur &amp; Uang Makan</h1>
        <p class="ui-page-sub">
          Rincian per karyawan dan resume per bagian, disusun per Group Karyawan.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <SectionSettingsButton report-type="lembur_uang_makan" report-label="Lembur & Uang Makan" @saved="loadDetail" />

        <BaseButton v-if="canUpdate('report_configs')" variant="secondary" @click="showSettings = true">
          <template #icon-left><i class="bx bx-cog text-lg"></i></template>
          Setting
        </BaseButton>

        <BaseButton variant="primary" :loading="exporting" :disabled="!hasData" @click="exportExcel">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export
        </BaseButton>
      </div>
    </div>

    <!-- Filter: periode + Group Karyawan -->
    <BaseCard>
      <div class="flex flex-wrap items-end gap-4">
        <div class="ui-field">
          <label class="ui-label" for="lum-period">Periode</label>
          <select id="lum-period" v-model="periodId" class="ui-select w-56" :disabled="periods.length === 0">
            <option v-if="periods.length === 0" :value="null">Belum ada periode</option>
            <option v-for="period in periods" :key="period.id" :value="period.id">{{ period.name }}</option>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label">Group Karyawan</label>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <label v-for="group in groupOptions" :key="group.code"
              class="flex items-center gap-2 select-none cursor-pointer text-sm"
              :class="{ 'opacity-50': !selectedCodes.includes(group.code) }">
              <input type="checkbox" class="ui-checkbox" :checked="selectedCodes.includes(group.code)"
                @change="toggleGroup(group.code, $event)" />
              <span class="font-medium text-(--text-main)">{{ group.label }}</span>
              <span class="text-xs text-(--text-soft)">{{ group.count }}</span>
            </label>

            <span v-if="groupOptions.length === 0" class="text-sm text-(--text-muted) italic">
              Belum ada Group Karyawan di buku ini.
            </span>
          </div>
        </div>

        <label class="flex items-center gap-2 text-sm text-(--text-main) select-none cursor-pointer ml-auto">
          <input v-model="onlyWithData" type="checkbox" class="ui-checkbox" />
          Sembunyikan karyawan tanpa data
        </label>
      </div>

      <div class="mt-3 pt-3 border-t border-(--border-soft) flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-(--text-muted)">
        <span>{{ summary.members ?? 0 }} karyawan periode</span>
        <span>·</span>
        <span>{{ summary.with_records ?? 0 }} punya data lembur/uang makan</span>
        <span>·</span>
        <span>{{ summary.without_records ?? 0 }} belum ada data</span>
        <span class="ml-auto text-(--text-soft)">{{ dates.length }} tanggal ({{ dateRangeLabel }})</span>
      </div>

      <p v-if="groupOptions.length > 0 && selectedCodes.length === 0" class="mt-2 text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </BaseCard>

    <div v-if="!loading && summary.members > 0 && (summary.with_records ?? 0) === 0"
      class="px-3 py-2 rounded-md border border-(--warning)/30 bg-(--warning)/10 text-xs text-(--warning)">
      Belum ada data lembur & uang makan untuk periode ini. Hitung dulu di halaman
      <strong>Hitung Lembur &amp; Uang Makan</strong> — laporan tetap menampilkan seluruh karyawan periode dengan angka nol.
    </div>

    <!-- Tab laporan -->
    <PageTabs v-model="activeTab" :tabs="viewTabs" />

    <TabDetail
      v-if="activeTab === 'detail'"
      :sections="detail.sections"
      :dates="detail.dates"
      :grand-totals="detail.grand_totals"
      :summary="summary"
      :loading="loading"
      :has-rows="hasRows"
    />

    <TabResume
      v-else
      :sections="resumeSections"
      :dates="resumeDates"
      :loading="loading"
    />

    <!-- Modal Pengaturan -->
    <ReportSettingsModal
      v-if="showSettings"
      report-type="lembur_uang_makan"
      report-label="Lembur & Uang Makan"
      :available-groups="[]"
      :extra-data="settingsExtra"
      @close="showSettings = false"
      @saved="onSettingsSaved"
    >
      <template #config="{ config, updateConfig, extraData }">
        <LemburUangMakanSettingsTable :config="config" :extra-data="extraData" @update:config="updateConfig" />
      </template>
    </ReportSettingsModal>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { usePermission } from '@/composables/usePermission'
import { useNotification } from '@/composables/useNotification'
import { useReportOptions } from '@/composables/useReportOptions'
import PageTabs from '@/Components/PageTabs.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseButton from '@/Components/BaseButton.vue'
import ReportSettingsModal from '@/Components/ReportPage/ReportSettingsModal.vue'
import SectionSettingsButton from '@/Components/ReportPage/SectionSettingsButton.vue'
import LemburUangMakanSettingsTable from '@/Components/ReportPage/settings/LemburUangMakanSettingsTable.vue'
import TabDetail from './TabDetail.vue'
import TabResume from './TabResume.vue'

/**
 * **Laporan Lembur & Uang Makan** — satu laporan, dibaca per buku.
 *
 * Urutan baku pengambilan karyawan (S15): **work_base → Karyawan Periode → filter**.
 * `work_base_id` selalu dikirim; tanpa buku halaman ini tidak memanggil API.
 * Filter berikutnya adalah Group Karyawan (label payroll aktif), bukan kode
 * legacy `GRP-*` lagi.
 *
 * Pita tab work base memasang `?tab=CODE`; tab laporan (Detail/Resume) murni
 * tampilan dan tidak ditulis ke URL.
 */
const route = useRoute()
const api = useApi()
const { canUpdate } = usePermission()
const notification = useNotification()
const reportOptions = useReportOptions()

const ready = ref(false)
const loading = ref(false)
const exporting = ref(false)

const periods = ref([])
const periodId = ref(null)
const groupOptions = ref([])
const selectedCodes = ref([])
const onlyWithData = ref(false)
const summary = ref({})
const detail = ref({ sections: [], dates: [], grand_totals: null })
const resume = ref({ sections: [], dates: [] })
const hasRows = ref(false)

const activeTab = ref('detail')
const showSettings = ref(false)

const ruleLabels = ref({})

// Menahan watcher `selectedCodes` saat pilihan disetel ulang oleh `loadOptions()`,
// supaya tidak ada dua permintaan detail untuk satu perubahan.
let suppressGroupWatch = false
let filterInitialized = false

const viewTabs = [
  { key: 'detail', label: 'Detail', icon: 'bx bx-table' },
  { key: 'resume', label: 'Resume', icon: 'bx bx-list-ul' },
]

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

const dates = computed(() => detail.value.dates || [])
const hasData = computed(() => (detail.value.sections || []).some((section) => (section.data || []).length > 0))

const resumeSections = computed(() => resume.value.sections || [])
const resumeDates = computed(() => resume.value.dates || [])

const dateRangeLabel = computed(() => {
  const list = dates.value
  if (list.length === 0) return '-'

  const fmt = new Intl.DateTimeFormat('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
  return `${fmt.format(new Date(list[0] + 'T00:00:00'))} – ${fmt.format(new Date(list[list.length - 1] + 'T00:00:00'))}`
})

const settingsExtra = computed(() => ({
  groupOptions: groupOptions.value,
  rules: ruleLabels.value,
}))

// ── Muat data ────────────────────────────────────────────────────────────
function params(extra = {}) {
  const search = new URLSearchParams()
  search.set('work_base_id', activeWorkBase.value?.id ?? '')
  search.set('period_id', periodId.value ?? '')

  if (selectedCodes.value.length > 0) {
    selectedCodes.value.forEach((code) => search.append('group_codes[]', code))
  }

  if (onlyWithData.value) search.set('only_with_data', '1')

  for (const [key, value] of Object.entries(extra)) search.set(key, value)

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

async function loadOptions() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  try {
    const response = await api.get(`/api/v1/reports/lembur-uang-makan/options?${params()}`)
    groupOptions.value = response.groups || []
    summary.value = response.summary || {}
    ruleLabels.value = response.rules || {}

    // Pilihan awal: semua grup. Setelah itu pilihan HR yang dipertahankan apa adanya
    // (termasuk saat semuanya dilepas — halaman lalu menampilkan tabel kosong).
    const codes = groupOptions.value.map((group) => group.code)
    const next = filterInitialized
      ? selectedCodes.value.filter((code) => codes.includes(code))
      : codes

    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat pilihan Group Karyawan.')
  }
}

async function loadDetail() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  // Semua centang dilepas = tidak ada yang ditampilkan (bukan diam-diam "semua").
  if (groupOptions.value.length > 0 && selectedCodes.value.length === 0) {
    detail.value = { sections: [], dates: [], grand_totals: null }
    return
  }

  loading.value = true

  try {
    const response = await api.get(`/api/v1/reports/lembur-uang-makan/detail?${params()}`)
    detail.value = {
      sections: response.sections || [],
      dates: response.dates || [],
      grand_totals: response.grand_totals || null,
    }
    hasRows.value = Boolean(response.has_rows)
    summary.value = response.summary || summary.value
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rincian lembur & uang makan.')
    detail.value = { sections: [], dates: [], grand_totals: null }
  } finally {
    loading.value = false
  }
}

async function loadResume() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  if (groupOptions.value.length > 0 && selectedCodes.value.length === 0) {
    resume.value = { sections: [], dates: [] }
    return
  }

  loading.value = true

  try {
    const response = await api.get(`/api/v1/reports/lembur-uang-makan/resume?${params()}`)
    resume.value = { sections: response.sections || [], dates: response.dates || [] }
    summary.value = response.summary || summary.value
  } catch (error) {
    notification.error(error.message || 'Gagal memuat resume lembur & uang makan.')
    resume.value = { sections: [], dates: [] }
  } finally {
    loading.value = false
  }
}

async function refreshAll() {
  await loadOptions()
  await (activeTab.value === 'detail' ? loadDetail() : loadResume())
}

function toggleGroup(code, event) {
  if (event.target.checked) {
    if (!selectedCodes.value.includes(code)) selectedCodes.value.push(code)
  } else {
    selectedCodes.value = selectedCodes.value.filter((item) => item !== code)
  }
}

// ── Export ───────────────────────────────────────────────────────────────
async function exportExcel() {
  if (!activeWorkBase.value?.id || !periodId.value) return

  exporting.value = true

  try {
    const endpoint = activeTab.value === 'detail' ? 'detail' : 'resume'
    const response = await fetch(`/api/v1/reports/lembur-uang-makan/${endpoint}/export?${params()}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal mengekspor laporan.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || `Lembur_Uang_Makan_${activeTab.value}.xlsx`

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor laporan.')
  } finally {
    exporting.value = false
  }
}

// ── Modal ────────────────────────────────────────────────────────────────
function onSettingsSaved() {
  showSettings.value = false
  refreshAll()
}

// ── Siklus hidup ─────────────────────────────────────────────────────────
watch([periodId, onlyWithData], () => {
  if (!ready.value) return
  refreshAll()
})

watch(() => activeWorkBase.value?.id, () => {
  if (!ready.value) return
  selectedCodes.value = []
  filterInitialized = false
  refreshAll()
})

watch(selectedCodes, () => {
  if (!ready.value || suppressGroupWatch) return
  activeTab.value === 'resume' ? loadResume() : loadDetail()
}, { deep: true })

watch(activeTab, () => {
  if (!ready.value) return
  if (activeTab.value === 'resume') loadResume()
  else loadDetail()
})

onMounted(async () => {
  // Pemuatan pertama eksplisit setelah store work base & periode siap,
  // supaya tidak ada permintaan ganda.
  await Promise.all([reportOptions.load(), loadPeriods()])
  ready.value = true
  await refreshAll()
})
</script>
