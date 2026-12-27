<script setup>
/**
 * Offcanvas Pengaturan Hitung Lembur dan UM — lima tab, satu record per tab.
 *
 * Setiap tab menulis page miliknya sendiri lewat composable `settings`
 * (fase UI: mock localStorage; fase backend: API config). Perpindahan tab
 * tidak menyimpan otomatis: semua suntingan hidup di `drafts` sampai tombol
 * Simpan ditekan, dan tab yang belum tersimpan diberi titik penanda.
 */
import { computed, reactive, ref, watch } from 'vue'
import Offcanvas from '@/Components/Offcanvas.vue'
import BaseButton from '@/Components/BaseButton.vue'
import { useApi } from '@/composables/useApi'
import { useAuth } from '@/composables/useAuth'
import { useNotificationStore } from '@/Stores/notification'
import { SETTINGS_PAGES, prepareForSave } from '../composables/settingsDefaults.js'
import { useSettingsConfig } from '../composables/useSettingsConfig.js'
import GeneralTab from './GeneralTab.vue'
import GroupTab from './GroupTab.vue'
import UmOvTab from './UmOvTab.vue'
import KalkulasiOvTab from './KalkulasiOvTab.vue'
import RateUmTab from './RateUmTab.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'saved'])

const settings = useSettingsConfig()
const { get } = useApi()
const auth = useAuth()
const notification = useNotificationStore()

const TABS = [
  { key: 'general', page: SETTINGS_PAGES.general, label: 'General' },
  { key: 'group', page: SETTINGS_PAGES.group, label: 'Group' },
  { key: 'umOv', page: SETTINGS_PAGES.umOv, label: 'UM-OV' },
  { key: 'kalkulasiOv', page: SETTINGS_PAGES.kalkulasiOv, label: 'Kalkulasi OV' },
  { key: 'rateUm', page: SETTINGS_PAGES.rateUm, label: 'Rate UM' },
]

const activeTab = ref('general')
const drafts = reactive({})
const snapshots = reactive({})
const isLoading = ref(false)
const loadError = ref('')
const isSaving = ref(false)
const saveMsg = ref(null)

// Data pendukung tab. Kegagalan salah satunya tidak memblokir tab lain.
const groupLabels = ref([])
const groupMasters = ref([])
const groupsError = ref('')
const patterns = ref([])
const patternsLoading = ref(false)
const patternsError = ref('')
const employees = ref([])
const employeesLoading = ref(false)
const employeesError = ref('')

const canView = computed(() => auth.canView('attendances'))
const canEdit = computed(() => auth.canUpdate('attendance_configs'))
const active = computed(() => TABS.find((tab) => tab.key === activeTab.value) || TABS[0])

function dirty(key) {
  return !!snapshots[key] && JSON.stringify(drafts[key]) !== snapshots[key]
}

async function fetchGroups() {
  groupsError.value = ''
  try {
    const res = await get('/api/v1/attendance/manual-sync/groups')
    groupLabels.value = Array.isArray(res.labels) ? res.labels : []
    groupMasters.value = Array.isArray(res.masters) ? res.masters : []
  } catch {
    groupsError.value = 'Daftar group tidak dapat dimuat.'
  }
}

async function fetchPatterns() {
  if (!auth.canView('work_patterns')) {
    patternsError.value = 'Butuh izin view work patterns untuk memuat pola kerja.'
    return
  }
  patternsLoading.value = true
  try {
    const res = await get('/api/schedule/work-patterns')
    const rows = Array.isArray(res.data) ? res.data : []
    patterns.value = rows
      .filter((pattern) => pattern.is_active !== false)
      .sort((a, b) => String(a.code).localeCompare(String(b.code)))
  } catch {
    patternsError.value = 'Pola kerja tidak dapat dimuat.'
  } finally {
    patternsLoading.value = false
  }
}

async function fetchEmployees() {
  if (!auth.canView('employees')) {
    employeesError.value = 'Butuh izin view employees untuk memuat karyawan.'
    return
  }
  employeesLoading.value = true
  try {
    const collected = []
    let page = 1
    let lastPage = 1
    do {
      const res = await get(`/api/v1/employees?all_work_bases=1&per_page=100&page=${page}`)
      const rows = Array.isArray(res.data) ? res.data : []
      collected.push(...rows)
      lastPage = Number(res.meta?.last_page) || 1
      page++
    } while (page <= lastPage && page <= 10)

    employees.value = collected.map((employee) => ({
      id: employee.id,
      employee_code: employee.employee_code,
      name: employee.name,
    }))
  } catch {
    employeesError.value = 'Daftar karyawan tidak dapat dimuat.'
  } finally {
    employeesLoading.value = false
  }
}

async function loadAll() {
  isLoading.value = true
  loadError.value = ''
  saveMsg.value = null

  if (!canView.value) {
    loadError.value = 'Butuh izin view attendances untuk membaca pengaturan.'
    isLoading.value = false
    return
  }

  try {
    const records = await Promise.all(TABS.map((tab) => settings.load(tab.page)))
    TABS.forEach((tab, index) => {
      drafts[tab.key] = records[index]
      snapshots[tab.key] = JSON.stringify(records[index])
    })
  } catch (e) {
    loadError.value = e.response?.status === 403
      ? 'Butuh izin view attendances untuk membaca pengaturan.'
      : (e.message || 'Gagal memuat pengaturan.')
    isLoading.value = false
    return
  }

  isLoading.value = false
  await Promise.all([fetchGroups(), fetchPatterns(), fetchEmployees()])
}

async function saveActive() {
  // Tangkap tab SEBELUM await: pengguna bisa berpindah tab saat PUT berjalan.
  // Memakai `active.value` setelah await akan menulis payload tab lama ke tab
  // yang baru aktif dan mengirim `page` yang salah ke Index.
  const tab = active.value
  if (!canEdit.value || isSaving.value || !dirty(tab.key)) return

  isSaving.value = true
  saveMsg.value = null

  const payload = prepareForSave(tab.page, drafts[tab.key], { patterns: patterns.value })

  try {
    const res = await settings.save(tab.page, payload)
    drafts[tab.key] = payload
    snapshots[tab.key] = JSON.stringify(payload)
    saveMsg.value = { success: true, message: res.message || 'Pengaturan tersimpan.' }
    notification.success(res.message || 'Pengaturan tersimpan.')
    emit('saved', { page: tab.page, config: payload })
  } catch (e) {
    saveMsg.value = { success: false, message: e.message || 'Gagal menyimpan pengaturan.' }
    notification.error(e.message || 'Gagal menyimpan pengaturan.')
  } finally {
    isSaving.value = false
  }
}

function close() {
  emit('close')
}

// Dibuka ulang = muat ulang dari sumber, supaya tidak menyisakan state sesi lalu.
watch(
  () => props.show,
  (isOpen) => {
    if (!isOpen) return
    activeTab.value = 'general'
    loadAll()
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Hitung Lembur dan UM"
    subtitle="General · Group · UM-OV · Kalkulasi OV · Rate UM"
    size="lg"
    @close="close"
  >
    <div class="space-y-4">
      <div v-if="isLoading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat pengaturan…</p>
      </div>

      <div v-else-if="loadError" class="ui-empty">
        <i class="bx bx-error-circle"></i>
        <p>{{ loadError }}</p>
        <BaseButton v-if="canView" variant="secondary" size="sm" @click="loadAll">Coba lagi</BaseButton>
      </div>

      <template v-else>
        <div v-if="saveMsg" class="rounded-md p-3 text-sm font-medium"
          :class="saveMsg.success
            ? 'bg-(--success)/10 text-(--success)'
            : 'bg-(--danger)/10 text-(--danger)'">
          {{ saveMsg.message }}
        </div>

        <!-- Tab bar lima tab; titik = ada perubahan belum tersimpan. -->
        <div class="grid grid-cols-5 gap-1 rounded-md bg-(--bg-elevated) p-1" role="tablist">
          <button
            v-for="tab in TABS"
            :key="tab.key"
            type="button"
            role="tab"
            class="ui-btn ui-btn-sm"
            :class="activeTab === tab.key ? 'ui-btn-primary' : 'ui-btn-ghost'"
            :aria-selected="activeTab === tab.key"
            :disabled="isSaving"
            @click="activeTab = tab.key"
          >
            {{ tab.label }}<span v-if="dirty(tab.key)" class="ml-1" title="Belum disimpan">•</span>
          </button>
        </div>

        <p v-if="groupsError" class="text-xs text-(--text-muted)">{{ groupsError }}</p>

        <GeneralTab
          v-if="activeTab === 'general'"
          :draft="drafts.general"
          :group-labels="groupLabels"
          :group-masters="groupMasters"
          :employees="employees"
          :loading="employeesLoading"
          :error="employeesError"
          :disabled="!canEdit"
        />

        <GroupTab
          v-else-if="activeTab === 'group'"
          :draft="drafts.group"
          :group-labels="groupLabels"
          :group-masters="groupMasters"
          :disabled="!canEdit"
        />

        <UmOvTab
          v-else-if="activeTab === 'umOv'"
          :draft="drafts.umOv"
          :group-labels="groupLabels"
          :group-masters="groupMasters"
          :employees="employees"
          :loading="employeesLoading"
          :error="employeesError"
          :disabled="!canEdit"
        />

        <KalkulasiOvTab
          v-else-if="activeTab === 'kalkulasiOv'"
          :draft="drafts.kalkulasiOv"
          :patterns="patterns"
          :loading="patternsLoading"
          :error="patternsError"
          :disabled="!canEdit"
        />

        <RateUmTab
          v-else-if="activeTab === 'rateUm'"
          :draft="drafts.rateUm"
          :employees="employees"
          :loading="employeesLoading"
          :error="employeesError"
          :disabled="!canEdit"
        />

        <div v-else class="ui-empty">
          <i class="bx bx-time-five"></i>
          <p>Tab {{ active.label }} segera hadir.</p>
        </div>

        <p v-if="!canEdit" class="text-xs italic text-(--text-muted)">
          Butuh izin <span class="font-medium">manage attendance configs</span> untuk mengubah pengaturan.
        </p>
      </template>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="close">Tutup</BaseButton>
      <BaseButton
        variant="primary"
        :loading="isSaving"
        :disabled="!canEdit || isLoading || !!loadError || !dirty(activeTab)"
        @click="saveActive"
      >
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
