<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-xl font-semibold text-(--text-main)">Pola Kerja</h1>
        <p class="text-sm text-(--text-muted) mt-1">Pola dasar jadwal kerja karyawan — digunakan untuk generate roster</p>
      </div>
      <div class="ui-toolbar">
        <!-- Group Pola Kerja: grup sistem modul Jadwal (satu grup per pola) — pintu
             masuknya sengaja di halaman pola kerja, bukan di sidebar. Disembunyikan
             bila pemegang halaman ini tidak boleh membaca roster. -->
        <BaseButton
          v-if="permission.canUpdate('rosters')"
          variant="secondary"
          @click="router.push({ name: 'schedule.work-pattern-groups' })"
        >
          <template #icon-left>
            <i class="bx bx-group text-lg"></i>
          </template>
          Group Pola Kerja
        </BaseButton>

        <BaseButton
          v-if="canCreatePattern"
          variant="secondary"
          :disabled="isExporting"
          @click="isImportOpen = true"
        >
          <template #icon-left>
            <i class="bx bx-upload text-lg"></i>
          </template>
          Import
        </BaseButton>

        <BaseButton variant="secondary" :loading="isExporting" @click="exportWorkPatterns">
          <template #icon-left>
            <i class="bx bx-download text-lg"></i>
          </template>
          Export
        </BaseButton>

        <BaseButton :disabled="!canCreatePattern" variant="primary" @click="!canCreatePattern ? null : openForm(null)">
          <template #icon-left>
            <IconPlus class="w-4 h-4" />
          </template>
          Tambah Pola
        </BaseButton>
      </div>
    </div>

    <BaseCard>
      <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
        <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
        <p class="text-(--text-muted)">Memuat data pola kerja...</p>
      </div>

      <template v-else>
        <DataTable :headers="headers" :items="workPatterns" showSearch>
          <template #item.code="{ value }">
            <span class="inline-flex items-center px-2 py-1 rounded-md bg-(--primary)/10 text-(--primary) font-mono text-xs">
              {{ value }}
            </span>
          </template>
          <template #item.name="{ item }">
            <div class="font-medium text-(--text-main)">{{ item.name }}</div>
            <div v-if="item.description" class="text-xs text-(--text-muted) truncate max-w-[300px] mt-1">{{ item.description }}</div>
          </template>
          <template #item.employee_type="{ item, value }">
            <span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-(--primary)/10 text-(--primary)">
              {{ item.work_pattern_type ? (item.work_pattern_type.label || item.work_pattern_type.name) : value }}
            </span>
          </template>
          <template #item.config="{ item }">
            <div class="space-y-1 text-xs text-(--text-muted)">
              <div class="flex items-center gap-1">
                <span>📅 {{ item.work_day }} Hari/Minggu</span>
              </div>
              <div class="flex items-center gap-1">
                <span>⏱️ Sabtu: {{ getSatTypeLabel(item.sat_type) }}</span>
              </div>
              <div class="flex items-center gap-1">
                <span>✂️ Cut-off: Tanggal {{ item.cut_off_date }}</span>
              </div>
            </div>
          </template>
          <template #item.details_count="{ item }">
            <Badge :variant="item.details && item.details.length > 0 ? 'success' : 'warning'">
              {{ item.details ? item.details.length : 0 }} Detail
            </Badge>
          </template>
          <template #item.status="{ item }">
            <button
              @click="!canUpdatePattern ? null : toggleStatus(item)"
              class="px-2 py-1 text-xs rounded-md border transition-all"
              :disabled="!canUpdatePattern"
              :class="[
                item.is_active ? 'bg-green-500/10 text-green-600 border-green-200' : 'bg-(--bg-elevated) text-(--text-muted) border-(--border-soft)',
                !canUpdatePattern ? 'opacity-60 cursor-not-allowed' : 'hover:opacity-80'
              ]"
            >
              {{ item.is_active ? 'Aktif' : 'Nonaktif' }}
            </button>
          </template>
          <template #item.actions="{ item }">
            <div class="flex items-center gap-1">
              <button
                class="inline-flex items-center h-8 px-2 text-xs font-semibold rounded-md transition-colors gap-1 text-(--primary) bg-(--primary)/10 hover:bg-(--primary)/20"
                title="Atur Siklus Detail"
                @click="openDetailsPage(item)"
              >
                <span>Siklus</span>
              </button>
              <button
                class="p-1.5 rounded-md transition-colors"
                :class="!canUpdatePattern ? 'text-(--text-muted)/50 cursor-not-allowed' : 'text-(--text-muted) hover:text-(--primary) hover:bg-(--primary)/10'"
                :disabled="!canUpdatePattern"
                title="Edit"
                @click="!canUpdatePattern ? null : openForm(item)"
              >
                <IconPencil class="w-4 h-4" />
              </button>
              <button
                class="p-1.5 rounded-md transition-colors"
                :class="!canDeletePattern ? 'text-(--text-muted)/50 cursor-not-allowed' : 'text-(--text-muted) hover:text-(--danger) hover:bg-(--danger)/10'"
                :disabled="!canDeletePattern"
                title="Hapus"
                @click="!canDeletePattern ? null : (confirmDelete = item)"
              >
                <IconTrash class="w-4 h-4" />
              </button>
            </div>
          </template>
        </DataTable>
        <Pagination :current-page="1" :total-pages="1" :total="workPatterns.length" :per-page="10" @page-change="() => {}" />
      </template>
    </BaseCard>

    <!-- Modal Form -->
    <BaseModal :show="!!formVisible" :title="editingItem?.id ? 'Edit Pola Kerja' : 'Tambah Pola Kerja'" size="lg" @close="formVisible = null">
      <div class="space-y-4">
        <div class="grid grid-cols-3 gap-4">
          <div class="col-span-2">
            <TextInput v-model="form.name" label="Nama Pola Kerja" placeholder="Contoh: Pola 5 Hari Kerja Staff" />
          </div>
          <div>
            <TextInput v-model="form.code" label="Kode Pola" placeholder="Contoh: PL-5D" />
          </div>
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="col-span-2">
            <label class="block text-sm font-medium mb-1 text-(--text-muted)">Tipe Pola</label>
            <select
              v-model="form.employee_type"
              class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) placeholder:text-(--text-soft) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300"
            >
              <option v-for="t in workPatternTypes" :key="t.code" :value="t.code">
                {{ t.label || t.name }}
              </option>
            </select>
          </div>
          <SelectInput
            v-model="form.sat_type"
            label="Tipe Hari Sabtu"
            :options="[
              { value: 'off', label: 'Libur (Off)' },
              { value: 'half', label: 'Setengah Hari (Half)' },
              { value: 'full', label: 'Kerja Penuh (Full)' },
            ]"
          />
        </div>

        <div class="grid grid-cols-2 gap-4">
          <TextInput v-model.number="form.work_day" label="Hari Kerja Per Minggu" type="number" min="1" max="7" />
          <TextInput v-model.number="form.cut_off_date" label="Tanggal Cut-off" type="number" min="1" max="31" />
        </div>

        <TextInput v-model="form.description" label="Deskripsi Pola Kerja" placeholder="Deskripsi singkat mengenai aturan pola kerja ini" />

        <!-- Jam & Istirahat -->
        <div>
          <label class="block text-sm font-medium mb-2 text-(--text-main)">Jam Kerja & Istirahat</label>
          <div class="grid grid-cols-4 gap-3">
            <div>
              <label class="block text-xs text-(--text-muted) mb-1">Jam Kerja/Hari</label>
              <input v-model.number="form.work_day_hours" type="number" min="1" max="24"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all" />
            </div>
            <div>
              <label class="block text-xs text-(--text-muted) mb-1">Jam ½ Hari</label>
              <input v-model.number="form.half_day_hours" type="number" min="0" max="24"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all" />
            </div>
            <div>
              <label class="block text-xs text-(--text-muted) mb-1">Istirahat Kerja (jam)</label>
              <input v-model.number="form.wd_rest_hours" type="number" min="0" max="12"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all" />
            </div>
            <div>
              <label class="block text-xs text-(--text-muted) mb-1">Istirahat ½ Hari (jam)</label>
              <input v-model.number="form.hd_rest_hours" type="number" min="0" max="12"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all" />
            </div>
          </div>
        </div>

        <div class="space-y-2">
          <label class="flex items-center gap-2 cursor-pointer">
            <input type="checkbox" v-model="form.sun_overtime" class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary-glow)" />
            <span class="text-sm text-(--text-main)">Lembur Hari Minggu</span>
          </label>
          <label class="flex items-center gap-2 cursor-pointer">
            <input type="checkbox" v-model="form.is_half_day_all" class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary-glow)" />
            <span class="text-sm text-(--text-main)">Setengah Hari Semua (Half Day All)</span>
          </label>
          <label class="flex items-center gap-2 cursor-pointer">
            <input type="checkbox" v-model="form.is_active" class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary-glow)" />
            <span class="text-sm font-medium text-(--text-main)">Aktif</span>
          </label>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="formVisible = null">Batal</BaseButton>
        <BaseButton variant="primary" @click="savePattern">Simpan</BaseButton>
      </template>
    </BaseModal>

    <ConfirmDialog
      :show="!!confirmDelete"
      title="Hapus Pola Kerja"
      :message="`Apakah Anda yakin ingin menghapus pola kerja '${confirmDelete?.name}'?`"
      confirm-text="Hapus"
      variant="danger"
      @confirm="deletePattern"
      @cancel="confirmDelete = null"
    />

    <WorkPatternImportModal
      :show="isImportOpen"
      @close="isImportOpen = false"
      @imported="fetchWorkPatterns"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useScheduleStore } from '../../../../Stores/schedule'
import DataTable from '../../../../Components/Table/DataTable.vue'
import Pagination from '../../../../Components/Table/Pagination.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import WorkPatternImportModal from './Components/WorkPatternImportModal.vue'
import { IconPlus, IconPencil, IconTrash } from '../../../../Components/Icons/index.js'

const { get, post, put, destroy } = useApi()
const notificationStore = useNotificationStore()
const router = useRouter()
const permission = usePermissionStore()
const canCreatePattern = computed(() => permission.canCreate('work_patterns'))
const canUpdatePattern = computed(() => permission.canUpdate('work_patterns'))
const canDeletePattern = computed(() => permission.canDelete('work_patterns'))

const headers = [
  { key: 'code', label: 'Kode' },
  { key: 'name', label: 'Nama Pola' },
  { key: 'employee_type', label: 'Tipe Pola' },
  { key: 'config', label: 'Konfigurasi' },
  { key: 'details_count', label: 'Siklus' },
  { key: 'status', label: 'Status' },
  { key: 'actions', label: 'Aksi', sortable: false, width: '150px' },
]

const store = useScheduleStore()

const workPatterns = computed(() => store.workPatterns)
const workPatternTypes = ref([])
const loading = ref(false)

const fetchWorkPatterns = async () => {
  loading.value = true
  try {
    const [_, typesResponse] = await Promise.all([
      store.fetchWorkPatterns(),
      get('/api/v1/settings/work-pattern-types')
    ])
    workPatternTypes.value = typesResponse.data || []
    
    // Set default employee_type if not set and options exist
    if (workPatternTypes.value.length > 0 && !form.employee_type) {
      form.employee_type = workPatternTypes.value[0].code
    }
  } catch (error) {
    notificationStore.addNotification('Gagal mengambil data', 'error')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchWorkPatterns()
})

const formVisible = ref(null)
const editingItem = ref(null)
const confirmDelete = ref(null)
const isImportOpen = ref(false)
const isExporting = ref(false)

async function exportWorkPatterns() {
  if (isExporting.value) return
  isExporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch('/api/schedule/work-patterns/export', {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('Gagal export pola kerja.')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    const disposition = res.headers.get('Content-Disposition') || ''
    const nama = disposition.match(/filename="?([^"]+)"?/)?.[1]
    link.download = nama || 'pola-kerja.xlsx'
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notificationStore.addNotification(error.message || 'Gagal export pola kerja', 'error')
  } finally {
    isExporting.value = false
  }
}

const form = reactive({
  name: '',
  code: '',
  employee_type: '',
  work_day: 5,
  sat_type: 'off',
  cut_off_date: 25,
  description: '',
  is_active: true,
  sun_overtime: false,
  is_half_day_all: false,
  work_day_hours: 8,
  half_day_hours: 4,
  wd_rest_hours: 1,
  hd_rest_hours: 0,
})

function getSatTypeLabel(type) {
  const map = { off: 'Libur', half: '½ Hari Kerja', full: 'Kerja Penuh' }
  return map[type] || type
}

function openForm(item) {
  editingItem.value = item
  if (item) {
    form.name = item.name
    form.code = item.code
    form.employee_type = item.employee_type || (workPatternTypes.value[0]?.code || '')
    form.work_day = item.work_day || 5
    form.sat_type = item.sat_type || 'off'
    form.cut_off_date = item.cut_off_date || 25
    form.description = item.description || ''
    form.is_active = item.is_active ?? true
    form.sun_overtime = item.sun_overtime ?? false
    form.is_half_day_all = item.is_half_day_all ?? false
    form.work_day_hours = item.work_day_hours ?? 8
    form.half_day_hours = item.half_day_hours ?? 4
    form.wd_rest_hours = item.wd_rest_hours ?? 1
    form.hd_rest_hours = item.hd_rest_hours ?? 0
  } else {
    form.name = ''
    form.code = ''
    form.employee_type = workPatternTypes.value[0]?.code || ''
    form.work_day = 5
    form.sat_type = 'off'
    form.cut_off_date = 25
    form.description = ''
    form.is_active = true
    form.sun_overtime = false
    form.is_half_day_all = false
    form.work_day_hours = 8
    form.half_day_hours = 4
    form.wd_rest_hours = 1
    form.hd_rest_hours = 0
  }
  formVisible.value = {}
}

async function savePattern() {
  const payload = {
    name: form.name,
    code: form.code,
    employee_type: form.employee_type,
    work_day: form.work_day,
    sat_type: form.sat_type,
    cut_off_date: form.cut_off_date,
    description: form.description,
    is_active: form.is_active,
    sun_overtime: form.sun_overtime,
    is_half_day_all: form.is_half_day_all,
    work_day_hours: form.work_day_hours,
    half_day_hours: form.half_day_hours,
    wd_rest_hours: form.wd_rest_hours,
    hd_rest_hours: form.hd_rest_hours,
  }
  
  try {
    if (editingItem.value?.id) {
      await put(`/api/schedule/work-patterns/${editingItem.value.id}`, payload)
      notificationStore.addNotification('Pola kerja berhasil diperbarui', 'success')
    } else {
      await post('/api/schedule/work-patterns', payload)
      notificationStore.addNotification('Pola kerja berhasil ditambahkan', 'success')
    }
    fetchWorkPatterns()
    formVisible.value = null
    editingItem.value = null
  } catch (error) {
    notificationStore.addNotification('Gagal menyimpan pola kerja', 'error')
  }
}

async function deletePattern() {
  if (confirmDelete.value) {
    try {
      await destroy(`/api/schedule/work-patterns/${confirmDelete.value.id}`)
      notificationStore.addNotification('Pola kerja berhasil dihapus', 'success')
      fetchWorkPatterns()
    } catch (error) {
      notificationStore.addNotification('Gagal menghapus pola kerja', 'error')
    }
    confirmDelete.value = null
  }
}

async function toggleStatus(pattern) {
  try {
    await put(`/api/schedule/work-patterns/${pattern.id}`, {
      ...pattern,
      is_active: !pattern.is_active
    })
    pattern.is_active = !pattern.is_active
    notificationStore.addNotification('Status pola kerja berhasil diubah', 'success')
  } catch (error) {
    notificationStore.addNotification('Gagal mengubah status', 'error')
  }
}

function openDetailsPage(pattern) {
  router.push({ name: 'schedule.work-patterns.details', params: { id: pattern.id } })
}
</script>
