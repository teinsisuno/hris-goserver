<script setup>
import { ref, watch } from 'vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'

/**
 * Upload Data Bank karyawan — unggah, pratinjau, lalu simpan.
 *
 * Kolom berkas: NIP | NAMA BANK | NOMOR REKENING | NAMA DI REKENING.
 * Baris yang valid memperbarui bank_name, bank_account_number, dan
 * bank_account_name di profil karyawan; baris gagal tidak mengubah data lama.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'imported'])

const { post } = useApi()
const notification = useNotificationStore()

const fileInput = ref(null)
const selectedFile = ref(null)
const isDragging = ref(false)
const isPreviewing = ref(false)
const isSaving = ref(false)
const isDownloading = ref(false)
const result = ref(null)

function reset() {
  selectedFile.value = null
  result.value = null
  isDragging.value = false
  if (fileInput.value) fileInput.value.value = ''
}

watch(() => props.show, (open) => {
  if (open) reset()
})

function pickFile() {
  fileInput.value?.click()
}

function selectFile(file) {
  selectedFile.value = file
  result.value = null
}

function onFileChange(event) {
  const file = event.target.files?.[0]
  if (file) selectFile(file)
}

function onDrop(event) {
  isDragging.value = false
  const file = event.dataTransfer?.files?.[0]
  if (file) selectFile(file)
}

function formatSize(bytes) {
  if (!bytes) return '-'
  return bytes < 1024 * 1024
    ? `${Math.round(bytes / 1024)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function downloadFileName(disposition, fallback) {
  const match = (disposition || '').match(/filename="?([^"]+)"?/)
  return match?.[1] || fallback
}

async function downloadTemplate() {
  if (isDownloading.value) return
  isDownloading.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch('/api/v1/employees/compensation/bank/template', {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('Gagal mengunduh template.')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = downloadFileName(
      res.headers.get('Content-Disposition'),
      'template-data-bank.xlsx',
    )
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengunduh template data bank.')
  } finally {
    isDownloading.value = false
  }
}

async function preview() {
  if (!selectedFile.value) return
  isPreviewing.value = true
  try {
    const data = new FormData()
    data.append('file', selectedFile.value)
    const res = await post('/api/v1/employees/compensation/bank/import/preview', data)
    result.value = res.data
    notification.success(`${res.data.summary.total} baris dianalisa.`)
  } catch (error) {
    notification.error(error.message || 'Berkas gagal dianalisa.')
  } finally {
    isPreviewing.value = false
  }
}

async function save() {
  if (!result.value?.token) return
  isSaving.value = true
  try {
    const res = await post('/api/v1/employees/compensation/bank/import', {
      token: result.value.token,
    })
    notification.success(res.message)
    if (res.data?.failed?.length) {
      notification.warning(`${res.data.failed.length} baris gagal disimpan.`)
    }
    emit('imported', res)
    emit('close')
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan data bank.')
  } finally {
    isSaving.value = false
  }
}

function rowMessages(row) {
  return (row.messages || []).join(' ')
}
</script>

<template>
  <BaseModal :show="show" title="Upload Data Bank" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <p class="ui-help">
          Format kolom:
          <strong>NIP · NAMA BANK · NOMOR REKENING · NAMA DI REKENING</strong>.
          Data bank karyawan dicocokkan berdasarkan NIP, lalu memperbarui profil karyawan.
        </p>
        <BaseButton variant="secondary" size="sm" :loading="isDownloading" @click="downloadTemplate">
          <template #icon-left><i class="bx bx-download text-base"></i></template>
          Unduh Template
        </BaseButton>
      </div>

      <div
        class="border border-dashed rounded-md p-5 text-center cursor-pointer transition-colors"
        :class="isDragging
          ? 'border-(--primary) bg-(--primary)/5'
          : 'border-(--border-strong) hover:border-(--primary)/60'"
        @click="pickFile"
        @dragover.prevent="isDragging = true"
        @dragleave.prevent="isDragging = false"
        @drop.prevent="onDrop"
      >
        <input
          ref="fileInput"
          type="file"
          accept=".xlsx,.xls,.csv"
          class="hidden"
          @change="onFileChange"
        >
        <i class="bx bx-cloud-upload text-3xl text-(--text-soft)"></i>
        <p v-if="!selectedFile" class="text-sm text-(--text-main) mt-2">
          Tarik berkas ke sini atau klik untuk memilih
        </p>
        <template v-else>
          <p class="text-sm font-medium text-(--text-main) mt-2">{{ selectedFile.name }}</p>
          <p class="text-xs text-(--text-muted)">{{ formatSize(selectedFile.size) }}</p>
        </template>
        <p class="text-xs text-(--text-muted) mt-2">Format .xlsx, .xls, atau .csv. Maksimal 10 MB.</p>
      </div>

      <template v-if="result">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
          <span class="text-(--text-muted)">Total: <b class="text-(--text-main)">{{ result.summary.total }}</b></span>
          <span class="text-(--success)">Siap: <b>{{ result.summary.siap }}</b></span>
          <span class="text-(--danger)">Gagal: <b>{{ result.summary.gagal }}</b></span>
        </div>

        <div class="overflow-auto rounded-md border border-(--border-soft) max-h-72">
          <table class="ui-table text-xs">
            <thead>
              <tr class="text-left sticky top-0 z-10">
                <th>Baris</th>
                <th>NIP</th>
                <th>Nama Karyawan</th>
                <th>Nama Bank</th>
                <th>No. Rekening</th>
                <th>Nama di Rekening</th>
                <th>Status</th>
                <th>Keterangan</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in result.rows" :key="row.row">
                <td>{{ row.row }}</td>
                <td class="font-mono">{{ row.nip || '—' }}</td>
                <td>{{ row.employee_name || '—' }}</td>
                <td>{{ row.bank_name || '—' }}</td>
                <td class="font-mono">{{ row.bank_account_number || '—' }}</td>
                <td>{{ row.bank_account_name || '—' }}</td>
                <td>
                  <span class="ui-badge" :class="row.status === 'gagal' ? 'ui-badge-danger' : 'ui-badge-success'">
                    {{ row.status === 'gagal' ? 'Gagal' : 'Siap' }}
                  </span>
                </td>
                <td>{{ rowMessages(row) || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="isSaving" @click="emit('close')">Batal</BaseButton>
      <BaseButton
        variant="secondary"
        :disabled="!selectedFile || isSaving"
        :loading="isPreviewing"
        @click="preview"
      >
        Pratinjau
      </BaseButton>
      <BaseButton
        v-if="result?.token"
        variant="primary"
        :loading="isSaving"
        :disabled="isPreviewing || (result.summary?.siap ?? 0) === 0"
        @click="save"
      >
        <template #icon-left><i class="bx bx-upload text-base"></i></template>
        Import
      </BaseButton>
    </template>
  </BaseModal>
</template>
