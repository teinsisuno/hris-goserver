<script setup>
/**
 * Impor daftar cuti/izin/sakit dari spreadsheet.
 *
 * Dua langkah: pratinjau **tidak menulis apa pun**; penyimpanan memakai token dari
 * langkah pertama dan membaca ulang berkasnya di server, jadi yang tersimpan selalu
 * berkas yang tadi dilihat HR.
 *
 * Satu hari kerja = satu record. Berkas yang satu barisnya berupa rentang tanggal
 * tetap dipecah per hari oleh server, tetapi Minggu dan hari libur nasional tidak
 * dibuatkan record (Sabtu tetap dihitung sebagai hari kerja). Baris dengan nama
 * tak dikenal, status tak dikenal, hari libur, atau tanggal yang sudah ditempati
 * pengajuan lain ditandai di sini, bukan dilewati diam-diam.
 */
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'imported'])

const api = useApi()
const notify = useNotification()

const fileInput = ref(null)
const selectedFile = ref(null)
const isDragging = ref(false)
const previewing = ref(false)
const saving = ref(false)
const result = ref(null)
const statusFilter = ref('')

const STATUS_META = {
  siap: { label: 'Siap', variant: 'success' },
  dilewati: { label: 'Dilewati', variant: 'neutral' },
  gagal: { label: 'Gagal', variant: 'danger' },
}

const headers = [
  { key: 'row', label: 'Baris', width: '70px' },
  { key: 'nama', label: 'Nama' },
  { key: 'nip', label: 'NIP', width: '90px' },
  { key: 'tanggal', label: 'Tanggal', width: '110px' },
  { key: 'leave_type', label: 'Jenis', width: '120px' },
  { key: 'leave_period', label: 'Periode' },
  { key: 'status', label: 'Status', width: '100px' },
  { key: 'message', label: 'Keterangan' },
]

const rows = computed(() => result.value?.rows ?? [])

const filteredRows = computed(() =>
  statusFilter.value ? rows.value.filter((row) => row.status === statusFilter.value) : rows.value
)

const summary = computed(() => result.value?.summary ?? null)

const hasWritableRows = computed(() => (summary.value?.siap ?? 0) > 0)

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
  statusFilter.value = ''
}

function clearFile() {
  selectedFile.value = null
  result.value = null
  statusFilter.value = ''
  if (fileInput.value) fileInput.value.value = ''
}

function formatSize(bytes) {
  if (!bytes) return '-'

  return bytes < 1024 * 1024
    ? `${Math.round(bytes / 1024)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function formatDate(dateStr) {
  if (!dateStr) return '-'

  const d = new Date(dateStr)
  if (isNaN(d.getTime())) return dateStr

  return d.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

// ========== AKSI ==========

async function preview() {
  if (!selectedFile.value || previewing.value) return

  previewing.value = true

  try {
    const data = new FormData()
    data.append('file', selectedFile.value)

    // `useApi` sudah menghapus Content-Type untuk FormData — jangan di-set manual.
    const res = await api.post('/api/v1/leave/requests/import/preview', data)

    // `id` unik per baris pratinjau — satu baris Excel bisa menjadi beberapa baris
    // hari, sehingga nomor barisnya saja tidak cukup sebagai key tabel.
    result.value = {
      ...res.data,
      rows: (res.data.rows ?? []).map((row, index) => ({ ...row, id: `${index}-${row.row}` })),
    }
    statusFilter.value = ''
    notify.success(`${res.data.summary.total} record hari dianalisa.`)
  } catch (error) {
    notify.error(error.message || 'Berkas gagal dianalisa.')
  } finally {
    previewing.value = false
  }
}

async function save() {
  if (!result.value?.token || saving.value) return

  saving.value = true

  try {
    const res = await api.post('/api/v1/leave/requests/import', {
      token: result.value.token,
    })

    notify.success(res.message)

    if (res.data?.failed?.length) {
      notify.warning(`${res.data.failed.length} baris gagal disimpan.`)
    }

    emit('imported', res.data ?? {})
    emit('close')
  } catch (error) {
    notify.error(error.message || 'Gagal menyimpan hasil impor.')
  } finally {
    saving.value = false
  }
}

// Dibuka ulang = mulai dari bersih; pratinjau lama tidak boleh diterapkan.
watch(() => props.show, (visible) => {
  if (!visible) return

  clearFile()
})
</script>

<template>
  <BaseModal :show="show" title="Import Cuti, Izin & Sakit" size="xl" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-(--text-muted)">
        Unggah berkas, periksa hasilnya per baris, lalu simpan. <strong class="text-(--text-main)">Satu hari
        kerja menjadi satu record</strong>; baris yang rentang tanggalnya lebih dari sehari dipecah otomatis.
        Minggu dan hari libur nasional tidak dihitung dan tidak dibuatkan record; Sabtu tetap dihitung.
        Pratinjau belum menyimpan apa pun.
      </p>

      <!-- ── 1. Pilih berkas ─────────────────────────────────────────────── -->
      <div
        class="rounded-md border border-dashed p-4 text-center transition-colors cursor-pointer"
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

        <p v-if="!selectedFile" class="text-sm text-(--text-main) mt-1">
          Tarik berkas ke sini atau klik untuk memilih
        </p>
        <template v-else>
          <p class="text-sm font-medium text-(--text-main) mt-1">{{ selectedFile.name }}</p>
          <p class="text-xs text-(--text-muted)">{{ formatSize(selectedFile.size) }}</p>
        </template>

        <p class="text-xs text-(--text-muted) mt-1">
          Format .xlsx, .xls, atau .csv, maksimal 10 MB. Kolom dibaca dari namanya —
          <strong>NIP</strong>, NAMA, DARI (TANGGAL AWAL), SAMPAI (TANGGAL AKHIR), STATUS, KETERANGAN.
        </p>
      </div>

      <div class="flex justify-end ui-toolbar">
        <BaseButton v-if="selectedFile" variant="ghost" @click="clearFile">
          Hapus Pilihan
        </BaseButton>
        <BaseButton :disabled="!selectedFile" :loading="previewing" @click="preview">
          <template #icon-left><i class="bx bx-search-alt text-base"></i></template>
          Pratinjau
        </BaseButton>
      </div>

      <!-- ── 2. Hasil pratinjau ──────────────────────────────────────────── -->
      <template v-if="result">
        <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
          <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) px-3 py-2">
            <p class="text-xs text-(--text-muted)">Total record</p>
            <p class="text-lg font-semibold text-(--text-main)">{{ summary.total }}</p>
          </div>
          <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) px-3 py-2">
            <p class="text-xs text-(--text-muted)">Siap disimpan</p>
            <p class="text-lg font-semibold text-(--success)">{{ summary.siap }}</p>
          </div>
          <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) px-3 py-2">
            <p class="text-xs text-(--text-muted)">Dilewati</p>
            <p class="text-lg font-semibold text-(--text-main)">{{ summary.dilewati }}</p>
          </div>
          <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) px-3 py-2">
            <p class="text-xs text-(--text-muted)">Gagal</p>
            <p class="text-lg font-semibold" :class="summary.gagal ? 'text-(--danger)' : 'text-(--text-main)'">
              {{ summary.gagal }}
            </p>
          </div>
        </div>

        <p v-if="summary.dilewati" class="text-xs text-(--text-muted)">
          Baris <strong class="text-(--text-main)">dilewati</strong> karena tanggalnya sudah dipakai pengajuan
          lain atau karena hari libur (Minggu/libur nasional) — impor ulang berkas yang sama tidak akan
          menggandakan record.
        </p>

        <div class="flex flex-wrap items-center gap-3">
          <h3 class="text-sm font-semibold text-(--text-main)">Rincian per Baris</h3>

          <select v-model="statusFilter" class="ui-select w-40 ml-auto">
            <option value="">Semua status</option>
            <option value="siap">Siap</option>
            <option value="dilewati">Dilewati</option>
            <option value="gagal">Gagal</option>
          </select>
        </div>

        <DataTable
          :headers="headers"
          :items="filteredRows"
          empty-text="Tidak ada baris dengan status ini."
        >
          <template #item.nama="{ item }">
            <span class="font-medium text-(--text-main)">{{ item.nama || '-' }}</span>
          </template>

          <template #item.nip="{ item }">
            <span class="font-mono text-xs text-(--text-muted)">{{ item.nip || '-' }}</span>
          </template>

          <template #item.tanggal="{ item }">
            {{ formatDate(item.tanggal) }}
          </template>

          <template #item.leave_type="{ item }">
            <Badge v-if="item.leave_type" variant="neutral">{{ item.leave_type }}</Badge>
            <span v-else class="text-(--text-soft) italic text-sm">—</span>
          </template>

          <template #item.leave_period="{ item }">
            <span class="text-xs text-(--text-muted)">{{ item.leave_period || '—' }}</span>
          </template>

          <template #item.status="{ item }">
            <Badge :variant="meta(item.status).variant">{{ meta(item.status).label }}</Badge>
          </template>

          <template #item.message="{ item }">
            <span :class="item.status === 'gagal' ? 'text-(--danger)' : 'text-(--text-muted)'">
              {{ item.message || '—' }}
            </span>
          </template>
        </DataTable>
      </template>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="saving" @click="emit('close')">Batal</BaseButton>
      <BaseButton
        variant="primary"
        :disabled="!hasWritableRows || previewing"
        :loading="saving"
        @click="save"
      >
        <template #icon-left><i class="bx bx-import text-base"></i></template>
        Simpan {{ summary?.siap ?? 0 }} Record
      </BaseButton>
    </template>
  </BaseModal>
</template>
