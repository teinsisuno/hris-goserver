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
import {
  IconPencil,
  IconRefresh,
  IconTrash,
  IconUpload,
} from '../../../../../Components/Icons/index.js'

/**
 * Tab **Dokumen** — berkas legal karyawan, dengan unggah/ubah/hapus.
 *
 * Berkas baru wajib saat mengunggah, tetapi **opsional saat mengubah** — kalau
 * dikosongkan, hanya keterangannya yang berubah dan berkas lama tetap dipakai.
 *
 * Pengiriman: berkas dikirim sebagai `FormData`. PHP tidak membaca berkas pada
 * permintaan PUT, jadi saat mengganti berkas permintaannya dikirim sebagai POST
 * dengan `_method=PUT` (method spoofing Laravel) — bukan PUT biasa.
 *
 * Menghapus dokumen menghapus barisnya saja; berkas fisiknya sengaja
 * ditinggalkan supaya salah hapus masih bisa dipulihkan (lihat controller).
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

const file = ref(null)
const fileError = ref('')

const canEdit = computed(() => permission.canUpdate('employees'))

const headers = [
  { key: 'title', label: 'Nama Dokumen' },
  { key: 'document_type_label', label: 'Tipe' },
  { key: 'document_number', label: 'Nomor' },
  { key: 'issue_date', label: 'Terbit' },
  { key: 'verification_status_label', label: 'Verifikasi' },
  { key: 'file_url', label: 'Berkas', align: 'right' },
  { key: 'aksi', label: 'Aksi', sortable: false, align: 'right', width: '100px' },
]

const typeOptions = [
  { value: 'ktp', label: 'KTP' },
  { value: 'kk', label: 'Kartu Keluarga' },
  { value: 'npwp', label: 'NPWP' },
  { value: 'bpjs', label: 'BPJS' },
  { value: 'ijazah', label: 'Ijazah' },
  { value: 'transkrip', label: 'Transkrip' },
  { value: 'sertifikat', label: 'Sertifikat' },
  { value: 'kontrak', label: 'Kontrak' },
  { value: 'sk', label: 'Surat Keputusan' },
  { value: 'other', label: 'Lainnya' },
]

const verificationOptions = [
  { value: 'pending', label: 'Menunggu' },
  { value: 'verified', label: 'Terverifikasi' },
  { value: 'rejected', label: 'Ditolak' },
]

const VERIFICATION_VARIANTS = {
  pending: 'warning',
  verified: 'success',
  rejected: 'danger',
}

const emptyForm = () => ({
  title: '',
  document_type: 'ktp',
  document_number: '',
  description: '',
  issue_date: '',
  expiry_date: '',
  verification_status: 'pending',
})

const form = ref(emptyForm())

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/documents`)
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
  file.value = null
  fileError.value = ''
  showForm.value = true
}

function openEdit(row) {
  editing.value = row
  form.value = { ...emptyForm(), ...row }
  file.value = null
  fileError.value = ''
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editing.value = null
  file.value = null
  fileError.value = ''
}

function onFileChange(event) {
  file.value = event.target.files?.[0] ?? null
  fileError.value = ''
}

async function save() {
  if (!editing.value && !file.value) {
    fileError.value = 'Berkas wajib dipilih.'

    return
  }

  saving.value = true

  try {
    const url = editing.value
      ? `/api/v1/employees/${props.employeeId}/documents/${editing.value.id}`
      : `/api/v1/employees/${props.employeeId}/documents`

    if (!file.value) {
      await put(url, form.value)
    } else {
      const body = new FormData()

      Object.entries(form.value).forEach(([key, value]) => body.append(key, value ?? ''))

      // Berkas + PUT tidak dibaca PHP, jadi kirim POST dengan _method=PUT.
      if (editing.value) body.append('_method', 'PUT')

      body.append('file', file.value)

      await post(url, body)
    }

    notification.success(editing.value ? 'Dokumen diperbarui.' : 'Dokumen diunggah.')
    closeForm()
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menyimpan dokumen.')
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
    await destroy(`/api/v1/employees/${props.employeeId}/documents/${target.value.id}`)
    notification.success('Dokumen dihapus.')
    showConfirm.value = false
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menghapus dokumen.')
  } finally {
    deleting.value = false
  }
}

onMounted(fetchItems)
</script>

<template>
  <BaseCard padding="p-0">
    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <h2 class="text-sm font-semibold text-(--text-main)">Dokumen</h2>

      <div class="flex items-center gap-2">
        <span class="text-xs text-(--text-muted)">{{ items.length }} berkas</span>

        <BaseButton variant="ghost" size="sm" :disabled="loading" @click="fetchItems">
          <template #icon-left><IconRefresh class="w-4 h-4" /></template>
          Muat ulang
        </BaseButton>

        <BaseButton v-if="canEdit" size="sm" @click="openCreate">
          <template #icon-left><IconUpload class="w-4 h-4" /></template>
          Unggah Dokumen
        </BaseButton>
      </div>
    </div>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada dokumen."
    >
      <template #item.issue_date="{ item }">
        {{ item.issue_date ? formatDate(item.issue_date) : '-' }}
      </template>

      <template #item.verification_status_label="{ item }">
        <Badge :variant="VERIFICATION_VARIANTS[item.verification_status] || 'neutral'">
          {{ item.verification_status_label }}
        </Badge>
      </template>

      <template #item.file_url="{ item }">
        <div class="flex justify-end">
          <a
            v-if="item.file_url"
            :href="item.file_url"
            target="_blank"
            rel="noopener"
            class="text-(--primary) hover:underline text-sm"
          >
            Unduh
          </a>
          <span v-else class="text-(--text-muted)">-</span>
        </div>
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
    :title="editing ? 'Ubah Dokumen' : 'Unggah Dokumen'"
    :closeable="!saving"
    @close="closeForm"
  >
    <div class="space-y-4">
      <TextInput v-model="form.title" label="Nama Dokumen" placeholder="Mis. KTP Budi Santoso" required />

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <SelectInput v-model="form.document_type" label="Tipe Dokumen" :options="typeOptions" required />
        <TextInput v-model="form.document_number" label="Nomor Dokumen" placeholder="Opsional" />
        <TextInput v-model="form.issue_date" label="Tanggal Terbit" type="date" />
        <TextInput v-model="form.expiry_date" label="Tanggal Kadaluarsa" type="date" />
      </div>

      <SelectInput
        v-if="editing"
        v-model="form.verification_status"
        label="Status Verifikasi"
        :options="verificationOptions"
      />

      <div class="ui-field">
        <label class="ui-label" :class="{ 'ui-label-required': !editing }">
          Berkas (PDF, JPG, PNG — maks 5 MB)
        </label>
        <input
          type="file"
          accept=".pdf,.jpg,.jpeg,.png"
          class="ui-input"
          @change="onFileChange"
        />
        <p v-if="fileError" class="ui-error">{{ fileError }}</p>
        <p v-else-if="editing" class="ui-help">
          Biarkan kosong bila berkas tidak diganti (sekarang: {{ editing.file_name }}).
        </p>
        <p v-else-if="file" class="ui-help">{{ file.name }}</p>
      </div>

      <div class="ui-field">
        <label class="ui-label">Keterangan</label>
        <textarea v-model="form.description" rows="3" class="ui-textarea" placeholder="Opsional"></textarea>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="saving" @click="closeForm">Batal</BaseButton>
      <BaseButton :loading="saving" @click="save">Simpan</BaseButton>
    </template>
  </BaseModal>

  <ConfirmDialog
    :show="showConfirm"
    title="Hapus Dokumen"
    :message="`Hapus dokumen ${target?.title || 'ini'}? Berkasnya tidak ikut terhapus, jadi masih bisa dipulihkan.`"
    confirm-text="Ya, Hapus"
    variant="danger"
    :loading="deleting"
    @confirm="confirmDelete"
    @cancel="showConfirm = false"
  />
</template>
