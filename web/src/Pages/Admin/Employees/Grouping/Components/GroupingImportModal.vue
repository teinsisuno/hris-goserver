<script setup>
import { ref, watch } from 'vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'

/**
 * Import Group Karyawan — unggah, pratinjau, lalu simpan.
 *
 * Kolom berkas: NIP | NAMA | LABEL GROUP | GROUP NAME | GROUP CODE | START DATE |
 * END DATE. Label/name/code yang belum ada dibuat otomatis di
 * employee_group_masters saat simpan.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  workBaseId: { type: [Number, String, null], default: null },
  workBaseLabel: { type: String, default: '' },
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
    const res = await fetch('/api/v1/employees/grouping/import/template', {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('Gagal mengunduh template.')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = downloadFileName(
      res.headers.get('Content-Disposition'),
      'template-import-group-karyawan.xlsx',
    )
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengunduh template import.')
  } finally {
    isDownloading.value = false
  }
}

async function preview() {
  if (!selectedFile.value) return
  if (!props.workBaseId) {
    notification.error('Work base belum dipilih.')
    return
  }
  isPreviewing.value = true
  try {
    const data = new FormData()
    data.append('file', selectedFile.value)
    data.append('work_base_id', String(props.workBaseId))
    const res = await post('/api/v1/employees/grouping/import/preview', data)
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
    const res = await post('/api/v1/employees/grouping/import', {
      token: result.value.token,
      work_base_id: props.workBaseId,
    })
    notification.success(res.message)
    if (res.data?.failed?.length) {
      notification.warning(`${res.data.failed.length} baris gagal disimpan.`)
    }
    emit('imported', res)
    emit('close')
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan hasil import.')
  } finally {
    isSaving.value = false
  }
}

function rowMessages(row) {
  const messages = [...(row.messages || [])]
  if (messages.length === 0 && row.status === 'siap') {
    if (row.group_action === 'buat') messages.push('Group master baru akan dibuat.')
    else if (row.group_action === 'pakai') messages.push('Group master sudah ada.')
  }
  return messages.join(' ')
}

function statusLabel(row) {
  if (row.status === 'gagal') return 'Gagal'
  return row.group_action === 'buat' ? 'Siap · Group baru' : 'Siap'
}
</script>

<template>
  <BaseModal :show="show" title="Import Group Karyawan" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <p class="ui-help">
          Format kolom:
          <strong>NIP · NAMA · LABEL GROUP · GROUP NAME · GROUP CODE · START DATE · END DATE</strong>.
          Label/group yang belum ada dibuat otomatis di master group.
          <template v-if="workBaseLabel">
            Cakupan: work base <strong>{{ workBaseLabel }}</strong>.
          </template>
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
          <span class="text-(--text-muted)">Group baru: <b class="text-(--text-main)">{{ result.summary.grup_baru }}</b></span>
        </div>

        <div class="overflow-auto rounded-md border border-(--border-soft) max-h-72">
          <table class="ui-table text-xs">
            <thead>
              <tr class="text-left sticky top-0 z-10">
                <th>Baris</th>
                <th>NIP</th>
                <th>Nama</th>
                <th>Label Group</th>
                <th>Group Name</th>
                <th>Group Code</th>
                <th>Start</th>
                <th>End</th>
                <th>Status</th>
                <th>Keterangan</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in result.rows" :key="row.row">
                <td>{{ row.row }}</td>
                <td class="font-mono">{{ row.nip || '—' }}</td>
                <td>{{ row.nama || '—' }}</td>
                <td>{{ row.label_group || '—' }}</td>
                <td>{{ row.group_name || '—' }}</td>
                <td class="font-mono">{{ row.group_code || '—' }}</td>
                <td>{{ row.start_date || '—' }}</td>
                <td>{{ row.end_date || '—' }}</td>
                <td>
                  <span class="ui-badge" :class="row.status === 'gagal' ? 'ui-badge-danger' : 'ui-badge-success'">
                    {{ statusLabel(row) }}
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
