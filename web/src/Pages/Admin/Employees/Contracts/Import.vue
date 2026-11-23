<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import { IconChevronLeft, IconDownload, IconUpload } from '../../../../Components/Icons/index.js'

/**
 * Import Kontrak — unggah, pratinjau, lalu simpan.
 *
 * Dua langkah dan bukan satu: berkas kontrak berisi rentetan periode yang panjang
 * dan tanggal yang bisa salah baca, jadi HR perlu melihat dulu baris mana yang akan
 * masuk sebelum menyentuh database. Pratinjau **tidak menulis apa pun** —
 * penyimpanan membaca ulang berkas yang sama di server, memakai token dari
 * langkah pertama.
 *
 * Kontrak dicocokkan pada **karyawan + tanggal mulai**, jadi mengimpor berkas yang
 * sama dua kali memperbarui baris yang sama, bukan menggandakannya.
 */
const router = useRouter()
const notification = useNotificationStore()
const permission = usePermissionStore()
const { post } = useApi()

const LIST_ROUTE = '/admin/employees/contracts'
const TEMPLATE_URL = '/templates/template_import_kontrak.xlsx'

const fileInput = ref(null)
const selectedFile = ref(null)
const isDragging = ref(false)
const previewing = ref(false)
const saving = ref(false)
const result = ref(null)
const saved = ref(null)
const statusFilter = ref('')

/** Status analisa dari server → label & varian badge. */
const STATUS_META = {
  siap: { label: 'Siap', variant: 'success' },
  gagal: { label: 'Bermasalah', variant: 'danger' },
}

const headers = [
  { key: 'row', label: 'Baris', width: '70px' },
  { key: 'nip', label: 'NIP', width: '100px' },
  { key: 'nama', label: 'Nama' },
  { key: 'periode', label: 'Kontrak', width: '100px' },
  { key: 'status', label: 'Status', width: '130px' },
  { key: 'messages', label: 'Keterangan' },
]

const filteredRows = computed(() => {
  const rows = result.value?.rows ?? []
  if (!statusFilter.value) return rows
  return rows.filter((row) => row.status === statusFilter.value)
})

const summary = computed(() => result.value?.summary ?? null)

function meta(status) {
  return STATUS_META[status] ?? { label: status, variant: 'neutral' }
}

// ========== BERKAS ==========

function pickFile() {
  fileInput.value?.click()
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

function selectFile(file) {
  selectedFile.value = file
  result.value = null
  saved.value = null
  statusFilter.value = ''
}

function clearFile() {
  selectedFile.value = null
  result.value = null
  if (fileInput.value) fileInput.value.value = ''
}

function formatSize(bytes) {
  if (!bytes) return '-'
  return bytes < 1024 * 1024
    ? `${Math.round(bytes / 1024)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

// Template adalah berkas statis di `public/`, jadi tidak perlu Bearer token —
// `window.open` memang tidak membawanya.
function downloadTemplate() {
  window.open(TEMPLATE_URL, '_blank')
}

// ========== AKSI ==========

async function preview() {
  if (!selectedFile.value) return

  previewing.value = true
  try {
    const data = new FormData()
    data.append('file', selectedFile.value)

    // `useApi` sudah menghapus Content-Type untuk FormData — jangan di-set manual,
    // boundary multipart-nya bisa rusak.
    const res = await post('/api/v1/employees/contracts/import/preview', data)

    result.value = res.data
    notification.success(`${res.data.summary.total} baris dianalisa.`)
  } catch (e) {
    notification.error(e.message || 'Berkas gagal dianalisa.')
  } finally {
    previewing.value = false
  }
}

async function save() {
  if (!result.value?.token) return

  saving.value = true
  try {
    const res = await post('/api/v1/employees/contracts/import', { token: result.value.token })

    notification.success(res.message)

    if (res.data?.failed?.length) {
      notification.warning(`${res.data.failed.length} baris gagal disimpan.`)
    }

    // Hasilnya ditahan di layar supaya baris yang gagal masih bisa dibaca —
    // tidak langsung dialihkan seperti impor karyawan yang perlu lanjut menempatkan.
    saved.value = res.data
    result.value = null
    selectedFile.value = null
    if (fileInput.value) fileInput.value.value = ''
  } catch (e) {
    notification.error(e.message || 'Gagal menyimpan hasil impor.')
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  if (!permission.can('import employee contracts')) {
    router.replace(LIST_ROUTE)
  }
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Import Kontrak</h1>
        <p class="ui-page-sub">
          Unggah berkas, periksa hasilnya per baris, lalu simpan. Impor yang sama
          diulang tidak menggandakan kontrak.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" @click="downloadTemplate">
          <template #icon-left>
            <IconDownload class="w-4 h-4" />
          </template>
          Unduh Template
        </BaseButton>
        <BaseButton variant="ghost" @click="router.push(LIST_ROUTE)">
          <template #icon-left>
            <IconChevronLeft class="w-5 h-5" />
          </template>
          Kembali
        </BaseButton>
      </div>
    </div>

    <!-- ── 1. Pilih berkas ─────────────────────────────────────────────── -->
    <BaseCard>
      <template #title>1. Pilih Berkas</template>

      <div
        class="border border-dashed rounded-md p-6 text-center cursor-pointer transition-colors"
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

        <i class="bx bx-cloud-upload text-4xl text-(--text-soft)"></i>

        <p v-if="!selectedFile" class="text-sm text-(--text-main) mt-2">
          Tarik berkas ke sini atau klik untuk memilih
        </p>
        <template v-else>
          <p class="text-sm font-medium text-(--text-main) mt-2">{{ selectedFile.name }}</p>
          <p class="text-xs text-(--text-muted)">{{ formatSize(selectedFile.size) }}</p>
        </template>

        <p class="text-xs text-(--text-muted) mt-2">Format .xlsx, .xls, atau .csv. Maksimal 10 MB.</p>
      </div>

      <div class="mt-4 rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
        <p class="text-xs text-(--text-muted)">
          Satu baris mewakili <span class="font-medium text-(--text-main)">satu periode kontrak</span>
          dengan kolom <span class="font-medium text-(--text-main)">NIP · Nama · Tipe Kontrak · Start Data · End Date · Durasi</span>.
          Karyawan yang punya beberapa kontrak ditulis di beberapa baris dengan NIP yang sama —
          baris-baris itu digabung otomatis dan urutannya tidak harus kronologis. Kolom
          <span class="font-medium text-(--text-main)">Durasi</span> tidak dipakai; durasi dihitung
          dari selisih tanggal.
        </p>
      </div>

      <div class="flex justify-end ui-toolbar mt-4">
        <BaseButton v-if="selectedFile" variant="ghost" @click="clearFile">
          Hapus Pilihan
        </BaseButton>
        <BaseButton
          :disabled="!selectedFile"
          :loading="previewing"
          @click="preview"
        >
          <template #icon-left>
            <IconUpload class="w-4 h-4" />
          </template>
          Pratinjau
        </BaseButton>
      </div>
    </BaseCard>

    <!-- ── 2. Ringkasan ────────────────────────────────────────────────── -->
    <BaseCard v-if="summary">
      <template #title>2. Ringkasan</template>

      <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
        <div>
          <p class="ui-label">Total Baris</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ summary.total }}</p>
        </div>
        <div>
          <p class="ui-label">Siap Disimpan</p>
          <p class="text-2xl font-bold" :class="summary.siap ? 'text-(--success)' : 'text-(--text-muted)'">
            {{ summary.siap }}
          </p>
        </div>
        <div>
          <p class="ui-label">Bermasalah</p>
          <p class="text-2xl font-bold" :class="summary.gagal ? 'text-(--danger)' : 'text-(--text-muted)'">
            {{ summary.gagal }}
          </p>
        </div>
        <div>
          <p class="ui-label">Kontrak Terbaca</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ summary.kontrak }}</p>
        </div>
      </div>

      <div class="pt-4 border-t border-(--border-soft) mt-4">
        <p class="text-sm text-(--text-muted)">
          Baris bermasalah dilewati seluruhnya; sisanya tetap disimpan. Kontrak dicocokkan pada
          <span class="text-(--text-main) font-medium">karyawan + tanggal mulai</span>, jadi mengimpor
          berkas yang sama dua kali tidak menggandakan data.
        </p>
      </div>

      <div class="flex justify-end ui-toolbar mt-4">
        <BaseButton
          :disabled="!summary.siap"
          :loading="saving"
          @click="save"
        >
          Simpan {{ summary.siap }} Baris
        </BaseButton>
      </div>
    </BaseCard>

    <!-- ── 3. Pratinjau ────────────────────────────────────────────────── -->
    <BaseCard v-if="result" padding="p-0">
      <div class="ui-card-header">
        <h3 class="text-base font-semibold text-(--text-main)">3. Pratinjau</h3>
        <div class="ui-toolbar">
          <select v-model="statusFilter" class="ui-select w-44">
            <option value="">Semua Status</option>
            <option v-for="(item, key) in STATUS_META" :key="key" :value="key">
              {{ item.label }}
            </option>
          </select>
        </div>
      </div>

      <DataTable
        :headers="headers"
        :items="filteredRows"
        :show-search="true"
        empty-text="Tidak ada baris pada status ini."
      >
        <template #item.status="{ value }">
          <Badge :variant="meta(value).variant">{{ meta(value).label }}</Badge>
        </template>

        <template #item.messages="{ value }">
          <span v-if="!value?.length" class="text-(--text-muted)">-</span>
          <ul v-else class="space-y-0.5">
            <li v-for="(message, index) in value" :key="index" class="text-xs text-(--text-muted)">
              {{ message }}
            </li>
          </ul>
        </template>
      </DataTable>
    </BaseCard>

    <!-- ── 4. Selesai ──────────────────────────────────────────────────── -->
    <BaseCard v-if="saved">
      <template #title>4. Selesai</template>

      <div class="space-y-4">
        <div class="grid grid-cols-2 sm:grid-cols-3 gap-4">
          <div>
            <p class="ui-label">Karyawan Tersimpan</p>
            <p class="text-2xl font-bold text-(--success)">{{ saved.saved }}</p>
          </div>
          <div>
            <p class="ui-label">Kontrak Tertulis</p>
            <p class="text-2xl font-bold text-(--text-main)">{{ saved.contracts }}</p>
          </div>
          <div>
            <p class="ui-label">Gagal</p>
            <p class="text-2xl font-bold" :class="saved.failed.length ? 'text-(--danger)' : 'text-(--text-muted)'">
              {{ saved.failed.length }}
            </p>
          </div>
        </div>

        <div v-if="saved.failed.length" class="rounded-md border border-(--border-soft) overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th style="width: 70px">Baris</th>
                <th style="width: 110px">NIP</th>
                <th>Keterangan</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in saved.failed" :key="index">
                <td>{{ row.row }}</td>
                <td>{{ row.nip }}</td>
                <td>
                  <ul class="space-y-0.5">
                    <li v-for="(message, i) in row.errors" :key="i" class="text-xs text-(--danger)">
                      {{ message }}
                    </li>
                  </ul>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="flex justify-end ui-toolbar">
          <BaseButton variant="secondary" @click="saved = null">
            Impor Berkas Lain
          </BaseButton>
          <BaseButton variant="primary" @click="router.push(LIST_ROUTE)">
            Lihat Daftar Kontrak
          </BaseButton>
        </div>
      </div>
    </BaseCard>
  </div>
</template>
