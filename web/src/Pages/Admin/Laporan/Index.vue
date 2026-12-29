<template>
  <div v-if="group" class="space-y-3">
    <LaporanShell
      :group="group"
      :active-page="activePage?.key || ''"
      :work-bases="workBases"
      :model-value="workBase"
      :can-manage="canManage && hasConfigPages"
      :show-export-group="groupKey === 'absensi' || groupKey === 'absensi-staff'"
      @update:model-value="setWorkBase"
      @open-settings="openSettings"
      @export-group="onExportGroup"
      @navigate="goToPage"
    >
      <LaporanPage
        :title="activePage?.title || activePage?.label || 'Laporan'"
        :work-base-label="workBaseLabel"
        :periods="periodOptions"
        :period-id="periodId"
        :exporting="exporting"
        :export-disabled="!activePage?.component"
        :hide-export="Boolean(activePage?.customExport)"
        @update:period-id="periodId = $event"
        @export="exportActivePage"
      >
        <component
          :is="activePage.component"
          v-if="activePage?.component"
          ref="pageRef"
          :key="activePage.key"
          :work-base-id="activeWorkBaseId"
          :period-id="activePeriodId"
          :period="activePeriod"
        />
        <div v-else class="ui-empty">
          <i class="bx bx-buildings"></i>
          <p>Halaman {{ activePage?.label || 'laporan' }} belum dikerjakan.</p>
        </div>
      </LaporanPage>
    </LaporanShell>

    <ExportGroupModal
      :show="showExportGroup"
      :work-base-id="activeWorkBaseId"
      :period-id="activePeriodId"
      :periods="periodOptions"
      @close="showExportGroup = false"
    />

    <LaporanSettingsDrawer
      :show="showSettings"
      :title="settingsTitle"
      :subtitle="settingsSubtitle"
      :pages="settingsPages"
      :group-options="serverGroupOptions.length ? serverGroupOptions : groups"
      :group-pickers="groupPickers"
      @close="showSettings = false"
      @save="onSaveSettings"
    />
  </div>

  <div v-else class="ui-empty">
    <i class="bx bx-error-circle"></i>
    <p>Kelompok laporan tidak ditemukan.</p>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { usePermission } from '@/composables/usePermission'
import { useLaporanOptions } from './composables/useLaporanOptions'
import LaporanShell from './Layouts/LaporanShell.vue'
import LaporanPage from './Layouts/LaporanPage.vue'
import LaporanSettingsDrawer from './Layouts/LaporanSettingsDrawer.vue'
import ExportGroupModal from './Layouts/ExportGroupModal.vue'
import { useLaporanContext } from './composables/useLaporanContext'
import { findLaporanGroup } from './registry'

const route = useRoute()
const router = useRouter()
const notify = useNotification()
const { canUpdate } = usePermission()
const { get, put } = useApi()

const groupKey = computed(() => String(route.params.group || ''))
const pageKey = computed(() => String(route.params.page || ''))
const group = computed(() => findLaporanGroup(groupKey.value))
const activePage = computed(() => group.value?.pages.find((page) => page.key === pageKey.value) || null)

// Kelompok dikenal tapi halaman tidak (atau belum ada di URL) → arahkan ke
// halaman pertama kelompok.
watch(
  [group, pageKey],
  ([currentGroup, currentPage]) => {
    if (!currentGroup || !currentGroup.pages.length) return
    if (!currentGroup.pages.some((page) => page.key === currentPage)) {
      const first = currentGroup.pages[0]
      router.replace({
        name: 'laporan.group',
        params: { group: currentGroup.key, page: first.key },
        query: route.query,
      })
    }
  },
  { immediate: true },
)

// Opsi work base, periode payroll, dan Group Karyawan dari modul laporan baru.
const { workBases, payrollPeriods, groups, load } = useLaporanOptions('payroll')
const { workBase, setWorkBase, syncFromQuery } = useLaporanContext()
const periodId = ref('')

const periodOptions = computed(() =>
  payrollPeriods.value.map((period) => ({
    id: String(period.id),
    name: period.name,
    is_split: period.is_split,
    start_date: period.start_date,
    end_date: period.end_date,
  })),
)

const activeWorkBaseId = computed(() => {
  const found = workBases.value.find((item) => item.code === workBase.value)
  return found ? found.id : ''
})

const activePeriodId = computed(() => {
  const found = payrollPeriods.value.find((p) => String(p.id) === String(periodId.value))
  return found ? found.id : ''
})

const activePeriod = computed(() =>
  payrollPeriods.value.find((p) => String(p.id) === String(periodId.value)) || null,
)

const workBaseLabel = computed(() => {
  const found = workBases.value.find((item) => item.code === workBase.value)
  return found ? `${found.code} — ${found.name}` : (workBase.value || '')
})

const canManage = computed(() => canUpdate('report_configs'))
const hasConfigPages = computed(
  () => Boolean(group.value?.configKey) || (group.value?.pages || []).some((page) => page.configKey),
)
const hasGroupConfig = computed(() => Boolean(group.value?.configKey))
const settingsTitle = computed(() =>
  hasGroupConfig.value ? `Pengaturan Umum — ${group.value?.label || ''}` : 'Pengaturan Section Kelompok',
)
const settingsSubtitle = computed(() =>
  hasGroupConfig.value ? 'Pengaturan umum untuk semua halaman dalam kelompok' : 'Section tabel & penempatan grup',
)

function syncWorkBase() {
  const list = workBases.value || []
  if (list.length === 0) return
  syncFromQuery(list[0].code, list.map((item) => item.code))
}

watch(workBases, syncWorkBase, { immediate: true })

watch(
  payrollPeriods,
  (list) => {
    if (!list || list.length === 0) return
    if (!list.some((period) => String(period.id) === String(periodId.value))) {
      periodId.value = String(list[0].id)
    }
  },
  { immediate: true },
)

onMounted(async () => {
  await load()
  syncWorkBase()
})

function goToPage(page) {
  router.push({
    name: 'laporan.group',
    params: { group: groupKey.value, page },
    query: route.query,
  })
}

// ── Export halaman aktif ──
const pageRef = ref(null)
const exporting = ref(false)

async function exportActivePage() {
  const instance = pageRef.value
  if (!instance?.exportData) {
    notify.info('Export halaman belum tersedia untuk tahap ini.')
    return
  }
  exporting.value = true
  try {
    await instance.exportData()
  } catch (error) {
    notify.error(error?.message || 'Gagal export laporan.')
  } finally {
    exporting.value = false
  }
}

// ── Pengaturan section (tersimpan per halaman di backend modul laporan) ──
const showSettings = ref(false)
const pagesConfig = ref([])
const serverGroupOptions = ref([])
const groupPickers = ref([])

function defaultSections() {
  return [{ key: 'A', label: 'A. SEMUA KARYAWAN', groups: [] }]
}

function resetPagesConfig(currentGroup) {
  // Hanya halaman yang punya pengaturan global (configKey) yang tampil di drawer.
  pagesConfig.value = (currentGroup?.pages || [])
    .filter((page) => page.configKey && !page.groupsOnly)
    .map((page) => ({
      key: page.key,
      label: page.label,
      sections: defaultSections(),
    }))
}

watch(group, resetPagesConfig, { immediate: true })

const settingsPages = computed(() => pagesConfig.value)

async function openSettings() {
  const currentGroup = group.value
  if (!currentGroup) return

  const configDefs = (currentGroup.pages || []).filter((page) => page.configKey)
  const pages = configDefs
    .filter((page) => !page.groupsOnly)
    .map((page) => ({
      key: page.key,
      label: page.label,
      sections: defaultSections(),
    }))
  const pickers = []
  groupPickers.value = []

  // Pengaturan umum kelompok: satu pilihan yang dipakai semua halaman.
  if (currentGroup.configKey) {
    try {
      const res = await get(`/api/v1/laporan/configs/${currentGroup.configKey}`)
      groupPickers.value.push({
        key: 'staff_groups',
        configKey: currentGroup.configKey,
        title: 'Kelompok Karyawan Staff',
        hint: 'Centang kelompok karyawan yang masuk sebagai staff di semua halaman Absensi Staff.',
        options: Array.isArray(res.staff_group_options) ? res.staff_group_options : [],
        groups: Array.isArray(res.groups) ? res.groups : [],
      })
    } catch (error) {
      console.error('Gagal memuat pengaturan umum', error)
    }
  }

  await Promise.all(
    configDefs.map(async (def) => {
      try {
        const res = await get(`/api/v1/laporan/configs/${def.configKey}`)
        if (Array.isArray(res.group_options) && res.group_options.length > 0) {
          serverGroupOptions.value = res.group_options
        }
        if (def.groupsOnly) {
          pickers.push({
            key: def.key + '_groups',
            configKey: def.configKey,
            title: def.label + ' — Kelompok Karyawan',
            groups: res.groups || [],
          })
          return
        }
        const entry = pages.find((item) => item.key === def.key)
        if (entry) {
          entry.sections = res.sections || defaultSections()
          if (def.configKey === 'gaji') {
            entry.extraSection = typeof res.extra_section === 'string' ? res.extra_section : ''
          }
          if (def.configKey === 'resume-gaji') {
            entry.extraPosition = res.extra_position || 'UMUM 2'
            entry.positionOptions = Array.isArray(res.position_options) ? res.position_options : []
          }
        }
        if (def.configKey === 'resume-gaji' && Array.isArray(res.um_groups)) {
          groupPickers.value.push({
            key: 'um_groups',
            title: 'D. UANG MAKAN — Kelompok Karyawan',
            groups: res.um_groups,
          })
        }
      } catch (error) {
        console.error('Gagal memuat pengaturan section', error)
      }
    }),
  )

  pagesConfig.value = pages
  groupPickers.value.push(...pickers)
  showSettings.value = true
}

async function onSaveSettings(pages, pickers = []) {
  try {
    for (const entry of pages) {
      const def = (group.value?.pages || []).find((page) => page.key === entry.key)
      if (!def?.configKey) continue
      const payload = { sections: entry.sections }
      if (def.configKey === 'gaji') {
        payload.extra_section = entry.extraSection || ''
      }
      if (def.configKey === 'resume-gaji') {
        const picker = (pickers || []).find((item) => item.key === 'um_groups')
        payload.um_groups = picker?.groups || []
        payload.extra_position = entry.extraPosition || ''
      }
      const res = await put(`/api/v1/laporan/configs/${def.configKey}`, payload)
      entry.sections = res.sections || entry.sections
      if (def.configKey === 'gaji' && typeof res.extra_section === 'string') {
        entry.extraSection = res.extra_section
      }
      if (def.configKey === 'resume-gaji' && typeof res.extra_position === 'string') {
        entry.extraPosition = res.extra_position
      }
      if (Array.isArray(res.group_options) && res.group_options.length > 0) {
        serverGroupOptions.value = res.group_options
      }
      if (def.configKey === 'resume-gaji' && Array.isArray(res.um_groups)) {
        groupPickers.value = [{
          key: 'um_groups',
          title: 'D. UANG MAKAN — Kelompok Karyawan',
          groups: res.um_groups,
        }]
      }
    }
    // Halaman groups-only (mis. Rekap Gaji) menyimpan pilihan group saja.
    for (const picker of pickers || []) {
      if (!picker.configKey || picker.key === 'um_groups') continue
      const res = await put(`/api/v1/laporan/configs/${picker.configKey}`, {
        sections: [],
        groups: picker.groups || [],
      })
      if (Array.isArray(res.groups)) picker.groups = res.groups
    }
    pagesConfig.value = pages
    showSettings.value = false
    notify.success('Pengaturan disimpan.')
    await nextTick()
    pageRef.value?.reload?.()
  } catch (error) {
    notify.error(error?.message || 'Gagal menyimpan pengaturan.')
  }
}

const showExportGroup = ref(false)
const exportingStaffGroup = ref(false)

async function exportAbsensiStaffGroup() {
  if (exportingStaffGroup.value) return
  exportingStaffGroup.value = true
  try {
    const token = localStorage.getItem('token')
    const params = new URLSearchParams()
    params.append('work_base_id', activeWorkBaseId.value)
    params.append('period_id', activePeriodId.value)
    const res = await fetch(`/api/v1/laporan/absensi-staff/export-group?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) {
      let message = 'Gagal export grup laporan.'
      try {
        const body = await res.json()
        if (body?.message) message = body.message
      } catch {}
      throw new Error(message)
    }
    const disposition = res.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Absensi_Staff.xlsx'
    const url = URL.createObjectURL(await res.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
    notify.success('File export grup berhasil diunduh.')
  } catch (error) {
    notify.error(error?.message || 'Gagal export grup laporan.')
  } finally {
    exportingStaffGroup.value = false
  }
}

function onExportGroup() {
  if (!activeWorkBaseId.value || !activePeriodId.value) {
    notify.warning('Pilih work base dan periode terlebih dahulu.')
    return
  }
  if (groupKey.value === 'absensi-staff') {
    exportAbsensiStaffGroup()
    return
  }
  showExportGroup.value = true
}
</script>
