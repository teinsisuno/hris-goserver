<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useCurrency } from '../../../../composables/useCurrency'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import { IconArrowLeft, IconUpload } from '../../../../Components/Icons/index.js'

/**
 * Import Gaji — unggah, pratinjau, lalu simpan.
 *
 * Dua langkah dan bukan satu: pratinjau **tidak menulis apa pun**. Penyimpanan
 * membaca ulang berkas yang sama di server memakai token dari langkah pertama,
 * jadi yang disimpan selalu berkas yang tadi dilihat HR.
 *
 * Dua hal yang sengaja ditonjolkan di layar ini:
 *
 *   - **Baris gagal** — gaji pokok kosong, NIP tidak dikenal, sel berformula.
 *     Semuanya ditolak, bukan disimpan sebagai nol: "gaji orang ini nol" terlihat
 *     sah, dan itu justru yang paling berbahaya.
 *   - **Nilai yang belum menjadi hak** — impor tidak membuat hak; hak lahir dari
 *     halaman Pengelolaan Gaji. Selama haknya belum dibuat untuk periode itu,
 *     angka yang barusan diimpor **tidak akan terbaca** di perhitungan.
 */
const router = useRouter()
const api = useApi()
const notification = useNotification()
const permission = usePermissionStore()
const { format: formatRupiah } = useCurrency()

const LIST_ROUTE = '/admin/employees/gaji-karyawan'

const fileInput = ref(null)
const selectedFile = ref(null)
const isDragging = ref(false)
const previewing = ref(false)
const saving = ref(false)
const result = ref(null)
const statusFilter = ref('')

const STATUS_META = {
  ok: { label: 'Siap', variant: 'success' },
  gagal: { label: 'Gagal', variant: 'danger' },
  dilewati: { label: 'Dilewati', variant: 'neutral' },
}

const headers = [
  { key: 'row', label: 'Baris', width: '70px' },
  { key: 'nip', label: 'NIP', width: '100px' },
  { key: 'name', label: 'Nama' },
  { key: 'effective_date', label: 'Tgl Efektif', width: '110px' },
  { key: 'total', label: 'Total', align: 'right' },
  { key: 'punya_hak', label: 'Hak', width: '130px' },
  { key: 'status', label: 'Status', width: '110px' },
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
  if (fileInput.value) fileInput.value.value = ''
}

function formatSize(bytes) {
  if (!bytes) return '-'

  return bytes < 1024 * 1024
    ? `${Math.round(bytes / 1024)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

// ========== AKSI ==========

async function preview() {
  if (!selectedFile.value) return

  previewing.value = true

  try {
    const data = new FormData()
    data.append('file', selectedFile.value)

    // `useApi` sudah menghapus Content-Type untuk FormData — jangan di-set manual.
    const res = await api.post('/api/v1/employees/salary-records/import/preview', data)

    result.value = res.data
    notification.success(`${res.data.summary.total} baris dianalisa.`)
  } catch (error) {
    notification.error(error.message || 'Berkas gagal dianalisa.')
  } finally {
    previewing.value = false
  }
}

async function save() {
  if (!result.value?.token) return

  saving.value = true

  try {
    const res = await api.post('/api/v1/employees/salary-records/import', {
      token: result.value.token,
    })

    notification.success(res.message)

    if (res.data?.failed?.length) {
      notification.warning(`${res.data.failed.length} baris gagal disimpan.`)
    }

    router.push(LIST_ROUTE)
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan hasil impor.')
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  if (!permission.canCreate('employee_salaries')) {
    router.replace(LIST_ROUTE)
  }
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Import Gaji</h1>
        <p class="ui-page-sub">
          Unggah berkas, periksa hasilnya per baris, lalu simpan. Impor tidak membuat hak
          komponen — haknya diatur di halaman Pengelolaan Gaji.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="router.push(LIST_ROUTE)">
          <template #icon-left><IconArrowLeft class="w-4 h-4" /></template>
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

        <p class="text-xs text-(--text-muted) mt-2">
          Format .xlsx, .xls, atau .csv. Maksimal 10 MB. Kolom dibaca dari namanya —
          <strong>NIP</strong>, Nama, Gaji Pokok, Tunjangan, Premi, Insentif, Tanggal Efektif,
          End Date. Baris judul di atas header (seperti template Gaji Karyawan) dilewati otomatis.
        </p>
      </div>

      <div class="flex justify-end ui-toolbar mt-4">
        <BaseButton v-if="selectedFile" variant="ghost" @click="clearFile">
          Hapus Pilihan
        </BaseButton>
        <BaseButton :disabled="!selectedFile" :loading="previewing" @click="preview">
          <template #icon-left><IconUpload class="w-4 h-4" /></template>
          Pratinjau
        </BaseButton>
      </div>
    </BaseCard>

    <!-- ── 2. Hasil pratinjau ──────────────────────────────────────────── -->
    <template v-if="result">
      <BaseCard>
        <template #title>2. Hasil Pratinjau</template>

        <div class="grid grid-cols-2 md:grid-cols-5 gap-4">
          <div>
            <p class="text-xs text-(--text-muted)">Total baris</p>
            <p class="text-lg font-semibold text-(--text-main)">{{ summary.total }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Siap disimpan</p>
            <p class="text-lg font-semibold text-(--text-success)">{{ summary.siap }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Dilewati</p>
            <p class="text-lg font-semibold text-(--text-main)">{{ summary.dilewati }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Gagal</p>
            <p class="text-lg font-semibold text-(--text-danger)">{{ summary.gagal }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Belum jadi hak</p>
            <p class="text-lg font-semibold" :class="summary.belum_jadi_hak ? 'text-(--warning)' : 'text-(--text-main)'">
              {{ summary.belum_jadi_hak }}
            </p>
          </div>
        </div>

        <div
          v-if="summary.belum_jadi_hak > 0"
          class="mt-4 rounded-md border border-(--warning)/40 bg-(--warning)/5 p-3"
        >
          <p class="text-sm text-(--text-main)">
            <strong>{{ summary.belum_jadi_hak }} baris</strong> nilainya belum akan terbaca, karena
            komponennya belum menjadi hak karyawan di periode yang dituju. Impor tetap menyimpan
            angkanya — jalankan <strong>Mulai Periode</strong> di halaman
            <RouterLink class="text-(--primary) hover:underline" to="/admin/employees/salaries">
              Pengelolaan Gaji
            </RouterLink>
            untuk periode tersebut supaya ikut dihitung.
          </p>
        </div>

        <div v-if="result.unknown_headings?.length" class="mt-4">
          <p class="text-xs text-(--text-muted)">
            Kolom yang tidak dikenal dan diabaikan:
            <strong class="text-(--text-main)">{{ result.unknown_headings.join(', ') }}</strong>
          </p>
        </div>
      </BaseCard>

      <BaseCard padding="p-0">
        <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
          <h2 class="text-sm font-semibold text-(--text-main)">Rincian per Baris</h2>

          <select v-model="statusFilter" class="ui-select w-40 ml-auto">
            <option value="">Semua status</option>
            <option value="ok">Siap</option>
            <option value="gagal">Gagal</option>
            <option value="dilewati">Dilewati</option>
          </select>
        </div>

        <DataTable
          :headers="headers"
          :items="filteredRows"
          empty-text="Tidak ada baris dengan status ini."
        >
          <template #item.total="{ item }">
            {{ formatRupiah(item.total) }}
          </template>

          <template #item.punya_hak="{ item }">
            <Badge v-if="item.status !== 'ok'" variant="neutral">—</Badge>
            <Badge v-else :variant="item.punya_hak ? 'success' : 'warning'">
              {{ item.punya_hak ? 'Sudah berhak' : 'Belum berhak' }}
            </Badge>
          </template>

          <template #item.status="{ item }">
            <Badge :variant="meta(item.status).variant">{{ meta(item.status).label }}</Badge>
          </template>

          <template #item.message="{ item }">
            <span :class="item.status === 'gagal' ? 'text-(--text-danger)' : 'text-(--text-muted)'">
              {{ item.message || '—' }}
            </span>
          </template>
        </DataTable>

        <div class="flex items-center justify-end gap-3 p-3 border-t border-(--border-soft)">
          <span class="text-xs text-(--text-muted) mr-auto">
            Pratinjau belum menyimpan apa pun.
          </span>
          <BaseButton variant="ghost" @click="clearFile">Batal</BaseButton>
          <BaseButton
            variant="primary"
            :disabled="!hasWritableRows"
            :loading="saving"
            @click="save"
          >
            Simpan {{ summary?.siap ?? 0 }} Baris
          </BaseButton>
        </div>
      </BaseCard>
    </template>
  </div>
</template>
