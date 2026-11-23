<script setup>
/**
 * Pengaturan Tab Grouping — menentukan tab apa saja yang muncul di papan.
 *
 * Satu baris di sini = satu tab. `group_label` menghubungkannya ke sekumpulan
 * master group (`MasterGroupPanel.vue`): master berlabel itu yang menjadi kolom
 * tab tersebut. Karena itu label wajib dipilih dari label yang sudah ada — tab
 * tanpa label tidak punya kolom apa pun dan akan ditolak server saat dipakai.
 *
 * `filters` menyaring siapa yang boleh muncul di tab ini (mis. hanya karyawan
 * tetap), dan `tab_id` adalah kunci yang dipakai papan untuk menyimpan
 * keanggotaan — ia tidak boleh berubah setelah tab dipakai, jadi kolomnya
 * dikunci saat mengubah.
 *
 * Endpointnya milik halaman ini, bukan endpoint Pengaturan — lihat catatan di
 * `MasterGroupPanel.vue` soal duplikasi yang disengaja itu.
 */
import { computed, onMounted, reactive, ref } from 'vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseCard from '../../../../../Components/BaseCard.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotification } from '../../../../../composables/useNotification'

const ENDPOINT = '/api/v1/employees/grouping/tab-settings'
const GROUPS_ENDPOINT = '/api/v1/employees/grouping/groups'

const emit = defineEmits(['saved'])

const api = useApi()
const notification = useNotification()

const settings = ref([])
const masters = ref([])
const statusOptions = ref([])
const loading = ref(false)
const saving = ref(false)
const isEditing = ref(false)
const errors = ref({})
const pendingDelete = ref(null)

const form = reactive({
  id: null,
  tab_id: '',
  tab_name: '',
  group_label: '',
  icon: 'bx-folder',
  sort_order: 0,
  is_active: true,
  statuses: [],
})

const headers = [
  { key: 'tab_name', label: 'Nama Tab' },
  { key: 'tab_id', label: 'ID Tab' },
  { key: 'group_label', label: 'Label Master' },
  { key: 'sort_order', label: 'Urutan', align: 'right', width: '88px' },
  { key: 'is_active', label: 'Status' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '96px' },
]

// Pilihan label diambil dari master yang sudah ada, bukan diketik bebas: tab
// dengan label yang tidak punya master akan tampil kosong tanpa penjelasan.
const labelOptions = computed(() => {
  const labels = [...new Set(masters.value.map((row) => row.group_label))].filter(Boolean)

  return labels.map((label) => ({ value: label, label }))
})

function firstError(error) {
  const bag = error?.response?.data?.errors
  if (bag) {
    const first = Object.values(bag).flat()[0]
    if (first) return first
  }

  return error?.message || null
}

async function fetchSettings() {
  loading.value = true

  try {
    const response = await api.get(ENDPOINT)
    settings.value = response.data || []
  } catch (error) {
    notification.error(firstError(error) || 'Gagal memuat pengaturan tab.')
  } finally {
    loading.value = false
  }
}

async function fetchMasters() {
  try {
    const response = await api.get(GROUPS_ENDPOINT)
    masters.value = response.data || []
  } catch (error) {
    notification.error(firstError(error) || 'Gagal memuat master group.')
  }
}

/** Status kepegawaian dibaca dari Konstanta lewat `/employees/options`, bukan disalin di sini. */
async function fetchStatusOptions() {
  try {
    const response = await api.get('/api/v1/employees/options')
    statusOptions.value = response.data?.employment_statuses || []
  } catch {
    // Penyaring ini opsional; kalau daftarnya gagal dimuat, tab tetap bisa diatur.
    statusOptions.value = []
  }
}

onMounted(() => {
  fetchSettings()
  fetchMasters()
  fetchStatusOptions()
})

/** ID tab diturunkan dari nama tab, sama seperti di halaman Pengaturan. */
function onTabNameInput() {
  if (isEditing.value) return

  form.tab_id = form.tab_name
    .toLowerCase()
    .replace(/[^a-z0-9_]/g, '_')
    .replace(/_+/g, '_')
    .replace(/^_+|_+$/g, '')
}

function editSetting(item) {
  isEditing.value = true
  errors.value = {}
  form.id = item.id
  form.tab_id = item.tab_id
  form.tab_name = item.tab_name
  form.group_label = item.group_label || ''
  form.icon = item.icon || 'bx-folder'
  form.sort_order = item.sort_order ?? 0
  form.is_active = item.is_active !== false
  form.statuses = [...(item.filters?.employment_status || [])]
}

function resetForm() {
  isEditing.value = false
  errors.value = {}
  form.id = null
  form.tab_id = ''
  form.tab_name = ''
  form.group_label = ''
  form.icon = 'bx-folder'
  form.sort_order = 0
  form.is_active = true
  form.statuses = []
}

async function saveSetting() {
  saving.value = true
  errors.value = {}

  const payload = {
    tab_id: form.tab_id,
    tab_name: form.tab_name,
    group_label: form.group_label || null,
    icon: form.icon || 'bx-folder',
    sort_order: Number(form.sort_order) || 0,
    is_active: form.is_active,
    filters: form.statuses.length ? { employment_status: form.statuses } : null,
  }

  try {
    if (form.id) {
      await api.put(`${ENDPOINT}/${form.id}`, payload)
      notification.success('Tab grouping diperbarui.')
    } else {
      await api.post(ENDPOINT, payload)
      notification.success('Tab grouping ditambahkan.')
    }

    resetForm()
    await fetchSettings()
    emit('saved')
  } catch (error) {
    errors.value = error?.response?.data?.errors || {}
    notification.error(firstError(error) || 'Gagal menyimpan tab grouping.')
  } finally {
    saving.value = false
  }
}

async function deleteSetting() {
  if (!pendingDelete.value) return

  try {
    await api.destroy(`${ENDPOINT}/${pendingDelete.value.id}`)
    notification.success('Tab grouping dihapus.')
    await fetchSettings()
    emit('saved')
  } catch (error) {
    notification.error(firstError(error) || 'Gagal menghapus tab grouping.')
  } finally {
    pendingDelete.value = null
  }
}
</script>

<template>
  <div class="space-y-4">
    <BaseCard>
      <template #title>
        {{ isEditing ? 'Ubah tab grouping' : 'Tambah tab grouping' }}
      </template>

      <div class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <TextInput
            v-model="form.tab_name"
            label="Nama Tab"
            placeholder="Ex: Shift"
            required
            :error="errors.tab_name?.[0]"
            @input="onTabNameInput"
          />
          <TextInput
            v-model="form.tab_id"
            label="ID Tab"
            placeholder="Ex: shift"
            required
            :disabled="isEditing"
            :error="errors.tab_id?.[0]"
            helper="Kunci unik (snake_case). Tidak bisa diubah setelah dibuat."
          />
        </div>

        <SelectInput
          v-model="form.group_label"
          label="Label Master Group"
          :options="labelOptions"
          placeholder="Pilih label master…"
          required
          :error="errors.group_label?.[0]"
          helper="Master group berlabel ini yang menjadi kolom di tab tersebut."
        />

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <TextInput
            v-model="form.icon"
            label="Ikon (Boxicon)"
            placeholder="Ex: bx-time"
            :error="errors.icon?.[0]"
          />
          <TextInput
            v-model="form.sort_order"
            type="number"
            label="Urutan Tab"
            placeholder="0"
            :error="errors.sort_order?.[0]"
          />
        </div>

        <div v-if="statusOptions.length" class="ui-field">
          <label class="ui-label">Penyaring status kepegawaian (opsional)</label>
          <div class="flex flex-wrap gap-3">
            <label
              v-for="option in statusOptions"
              :key="option.value"
              class="flex items-center gap-2 text-xs text-(--text-main) select-none"
            >
              <input
                v-model="form.statuses"
                type="checkbox"
                :value="option.value"
                class="ui-checkbox"
              />
              {{ option.label }}
            </label>
          </div>
          <p class="ui-help">Dikosongkan berarti semua status karyawan muncul di tab ini.</p>
        </div>

        <label class="flex items-center gap-2 text-sm text-(--text-main) select-none">
          <input v-model="form.is_active" type="checkbox" class="ui-checkbox" />
          Aktif — tampil sebagai tab di papan
        </label>

        <div class="flex gap-2">
          <BaseButton variant="primary" :loading="saving" @click="saveSetting">
            {{ isEditing ? 'Simpan Perubahan' : 'Tambah Tab' }}
          </BaseButton>
          <BaseButton v-if="isEditing" variant="ghost" @click="resetForm">Batal</BaseButton>
        </div>
      </div>
    </BaseCard>

    <BaseCard>
      <template #title>Daftar Tab Grouping</template>
      <template #subtitle>
        Satu baris = satu tab di papan. Urutan tab dibaca dari kolom Urutan.
      </template>

      <DataTable
        :headers="headers"
        :items="settings"
        :loading="loading"
        empty-text="Belum ada tab grouping"
      >
        <template #item.is_active="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
        </template>

        <template #item.actions="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button
              type="button"
              class="ui-row-action ui-row-action-primary"
              title="Ubah"
              @click="editSetting(item)"
            >
              <i class="bx bx-pencil text-lg"></i>
            </button>
            <button
              type="button"
              class="ui-row-action ui-row-action-danger"
              title="Hapus"
              @click="pendingDelete = item"
            >
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <ConfirmDialog
      :show="pendingDelete !== null"
      title="Hapus tab grouping?"
      :message="pendingDelete ? `Tab “${pendingDelete.tab_name}” akan dihapus dari papan. Keanggotaan karyawan di grupnya tidak ikut terhapus.` : ''"
      confirm-text="Ya, Hapus"
      variant="danger"
      @confirm="deleteSetting"
      @cancel="pendingDelete = null"
    />
  </div>
</template>
