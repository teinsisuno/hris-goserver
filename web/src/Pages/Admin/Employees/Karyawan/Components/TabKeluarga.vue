<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useDate } from '../../../../../composables/useDate'
import { useNotificationStore } from '../../../../../Stores/notification'
import { usePermissionStore } from '../../../../../Stores/permission'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import Badge from '../../../../../Components/Badge.vue'
import { IconPencil, IconPlus, IconRefresh, IconTrash } from '../../../../../Components/Icons/index.js'

/**
 * Tab **Keluarga** — keluarga & tanggungan karyawan, dengan CRUD.
 *
 * Data keluarga boleh langsung diubah tanpa persetujuan (dokumen 04 E10), jadi
 * ditulis dari tab ini. `relation` dan `gender` adalah enum database — daftarnya
 * disalin di sini karena bukan bagian dari Konstanta; kalau nanti HR perlu
 * menambah hubungan keluarga sendiri, keduanya pindah ke Konstanta.
 *
 * Isian dikirim hanya yang berubah dari `emptyForm`, supaya checkbox yang tidak
 * disentuh tidak mengirim `false` yang menimpa nilai lama.
 */
const props = defineProps({
  employeeId: { type: [Number, String], required: true },
})

const { get, post, put, destroy } = useApi()
const { format: formatDate } = useDate()
const notification = useNotificationStore()
const permission = usePermissionStore()

const items = ref([])
const loading = ref(true)
const saving = ref(false)
const deleting = ref(false)

const showForm = ref(false)
const showConfirm = ref(false)
const editing = ref(null)
const target = ref(null)

const canEdit = computed(() => permission.canUpdate('employees'))

const headers = [
  { key: 'name', label: 'Nama' },
  { key: 'relation_label', label: 'Hubungan' },
  { key: 'gender_label', label: 'Jenis Kelamin' },
  { key: 'date_of_birth', label: 'Tanggal Lahir' },
  { key: 'is_dependent', label: 'Tanggungan' },
  { key: 'aksi', label: 'Aksi', sortable: false, align: 'right', width: '100px' },
]

const relationOptions = [
  { value: 'spouse', label: 'Pasangan' },
  { value: 'child', label: 'Anak' },
  { value: 'parent', label: 'Orang Tua' },
  { value: 'sibling', label: 'Saudara' },
  { value: 'other', label: 'Lainnya' },
]

const genderOptions = [
  { value: 'L', label: 'Laki-laki' },
  { value: 'P', label: 'Perempuan' },
]

const emptyForm = () => ({
  name: '',
  relation: 'child',
  gender: 'L',
  nik: '',
  date_of_birth: '',
  education: '',
  occupation: '',
  is_dependent: false,
  is_emergency_contact: false,
  emergency_phone: '',
})

const form = ref(emptyForm())

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/families`)
    items.value = res.data || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  form.value = emptyForm()
  showForm.value = true
}

function openEdit(row) {
  editing.value = row
  form.value = { ...emptyForm(), ...row }
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editing.value = null
}

async function save() {
  saving.value = true

  try {
    if (editing.value) {
      await put(`/api/v1/employees/${props.employeeId}/families/${editing.value.id}`, form.value)
      notification.success('Data keluarga diperbarui.')
    } else {
      await post(`/api/v1/employees/${props.employeeId}/families`, form.value)
      notification.success('Anggota keluarga ditambahkan.')
    }

    closeForm()
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menyimpan data keluarga.')
  } finally {
    saving.value = false
  }
}

function askDelete(row) {
  target.value = row
  showConfirm.value = true
}

async function confirmDelete() {
  deleting.value = true

  try {
    await destroy(`/api/v1/employees/${props.employeeId}/families/${target.value.id}`)
    notification.success('Anggota keluarga dihapus.')
    showConfirm.value = false
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menghapus data keluarga.')
  } finally {
    deleting.value = false
  }
}

onMounted(fetchItems)
</script>

<template>
  <BaseCard padding="p-0">
    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <h2 class="text-sm font-semibold text-(--text-main)">Keluarga &amp; Tanggungan</h2>

      <div class="flex items-center gap-2">
        <span class="text-xs text-(--text-muted)">{{ items.length }} anggota</span>

        <BaseButton variant="ghost" size="sm" :disabled="loading" @click="fetchItems">
          <template #icon-left><IconRefresh class="w-4 h-4" /></template>
          Muat ulang
        </BaseButton>

        <BaseButton v-if="canEdit" size="sm" @click="openCreate">
          <template #icon-left><IconPlus class="w-4 h-4" /></template>
          Tambah Anggota
        </BaseButton>
      </div>
    </div>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada data keluarga."
    >
      <template #item.name="{ item }">
        <span class="font-medium">{{ item.name }}</span>
        <Badge v-if="item.is_emergency_contact" variant="info" class="ml-2">Kontak darurat</Badge>
      </template>

      <template #item.date_of_birth="{ item }">
        {{ item.date_of_birth ? formatDate(item.date_of_birth) : '-' }}
      </template>

      <template #item.is_dependent="{ item }">
        <Badge :variant="item.is_dependent ? 'success' : 'neutral'">
          {{ item.is_dependent ? 'Ya' : 'Tidak' }}
        </Badge>
      </template>

      <template #item.aksi="{ item }">
        <div v-if="canEdit" class="flex items-center justify-end gap-1">
          <button class="ui-row-action ui-row-action-primary" title="Ubah" @click="openEdit(item)">
            <IconPencil class="w-4 h-4" />
          </button>
          <button class="ui-row-action ui-row-action-danger" title="Hapus" @click="askDelete(item)">
            <IconTrash class="w-4 h-4" />
          </button>
        </div>
        <span v-else class="text-(--text-muted) text-sm">-</span>
      </template>
    </DataTable>
  </BaseCard>

  <BaseModal
    :show="showForm"
    :title="editing ? 'Ubah Anggota Keluarga' : 'Tambah Anggota Keluarga'"
    :closeable="!saving"
    @close="closeForm"
  >
    <div class="space-y-4">
      <TextInput v-model="form.name" label="Nama" placeholder="Nama lengkap" required />

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <SelectInput v-model="form.relation" label="Hubungan" :options="relationOptions" required />
        <SelectInput v-model="form.gender" label="Jenis Kelamin" :options="genderOptions" required />
        <TextInput v-model="form.date_of_birth" label="Tanggal Lahir" type="date" />
        <TextInput v-model="form.nik" label="NIK" placeholder="Opsional" />
        <TextInput v-model="form.education" label="Pendidikan" placeholder="Opsional" />
        <TextInput v-model="form.occupation" label="Pekerjaan" placeholder="Opsional" />
      </div>

      <div class="space-y-2">
        <label class="flex items-center gap-2 text-sm text-(--text-main)">
          <input v-model="form.is_dependent" type="checkbox" class="ui-checkbox" />
          Tanggungan PTKP
        </label>

        <label class="flex items-center gap-2 text-sm text-(--text-main)">
          <input v-model="form.is_emergency_contact" type="checkbox" class="ui-checkbox" />
          Kontak darurat
        </label>
      </div>

      <TextInput
        v-if="form.is_emergency_contact"
        v-model="form.emergency_phone"
        label="Telepon Darurat"
        placeholder="Nomor yang dihubungi saat darurat"
      />
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="saving" @click="closeForm">Batal</BaseButton>
      <BaseButton :loading="saving" @click="save">Simpan</BaseButton>
    </template>
  </BaseModal>

  <ConfirmDialog
    :show="showConfirm"
    title="Hapus Anggota Keluarga"
    :message="`Hapus ${target?.name || 'anggota ini'} dari data keluarga karyawan?`"
    confirm-text="Ya, Hapus"
    variant="danger"
    :loading="deleting"
    @confirm="confirmDelete"
    @cancel="showConfirm = false"
  />
</template>
