<template>
  <div>
    <!-- Header -->
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Consecutive Day</h1>
        <p class="text-sm text-(--text-muted) mt-1">
          Input manual hari kerja / absen berturut-turut dari permintaan karyawan
        </p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton variant="secondary" @click="auth.canCreate('consecutive_days') ? openImportModal() : null" :disabled="!auth.canCreate('consecutive_days')">
          <template #icon-left>
            <i class="bx bx-upload text-base"></i>
          </template>
          Import Excel
        </BaseButton>
        <BaseButton variant="secondary" @click="auth.canView('attendance_export') ? openExportModal() : null" :disabled="!auth.canView('attendance_export')">
          <template #icon-left>
            <i class="bx bx-spreadsheet text-base"></i>
          </template>
          Export Excel
        </BaseButton>
        <BaseButton
          variant="primary"
          @click="auth.canCreate('consecutive_days') ? openAdd() : null"
          :disabled="!auth.canCreate('consecutive_days')"
          :class="!auth.canCreate('consecutive_days') ? 'opacity-50 cursor-not-allowed' : ''"
        >
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <line x1="12" y1="5" x2="12" y2="19" />
              <line x1="5" y1="12" x2="19" y2="12" />
            </svg>
          </template>
          Tambah
        </BaseButton>
      </div>
    </div>

    <!-- Filter Bar -->
    <div class="bg-(--bg-card) border border-(--border-soft) rounded-xl shadow-sm p-4 mb-6">
      <div class="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-4">
        <div class="flex items-center gap-3 flex-wrap">
          <label class="text-sm font-medium whitespace-nowrap">Periode</label>
          <select v-model="selectedPeriod"
            class="px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-elevated) text-sm min-w-[280px]"
            @change="fetchList" :disabled="isLoading">
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
          <label class="text-sm font-medium whitespace-nowrap ml-2">Karyawan</label>
          <SearchableSelect
            v-model="filterEmployeeId"
            :options="employeeSelectOptions"
            placeholder="Cari nama atau kode karyawan..."
            class="min-w-[240px]"
          />
        </div>
        <div class="flex gap-2">
          <select v-model="filterType"
            class="px-3 py-1.5 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm" @change="fetchList">
            <option value="">Semua Tipe</option>
            <option value="worked">Hadir</option>
            <option value="absent">Absen</option>
          </select>
          <span class="text-xs text-(--text-muted) self-center" v-if="!isLoading">
            {{ streaks.length }} data
          </span>
        </div>
      </div>
    </div>

    <!-- Table -->
    <div class="overflow-auto max-h-[60vh] bg-(--bg-card) border border-(--border-soft) rounded-xl shadow-sm">
      <table class="w-full text-sm">
        <thead class="sticky top-0 z-10 bg-(--bg-elevated)">
          <tr class="border-b border-(--border-soft)">
            <th class="px-4 py-3 text-left text-xs font-medium text-(--text-muted) uppercase">Karyawan</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase">Tipe</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase">Dari</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase">Sampai</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase">Hari</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase">Catatan</th>
            <th class="px-4 py-3 text-center text-xs font-medium text-(--text-muted) uppercase w-20">Aksi</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in streaks" :key="s.id" class="border-b border-(--border-soft) hover:bg-(--bg-elevated)/30">
            <td class="px-4 py-3">
              <div class="font-semibold">{{ s.employee?.name }}</div>
              <div class="text-xs text-(--text-muted)">{{ s.employee?.employee_code }}</div>
            </td>
            <td class="px-4 py-3 text-center">
              <span class="px-2 py-0.5 text-xs rounded-full font-semibold"
                :class="s.type === 'worked' ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'">
                {{ s.type === 'worked' ? 'Hadir' : 'Absen' }}
              </span>
            </td>
            <td class="px-4 py-3 text-center">{{ s.start_date }}</td>
            <td class="px-4 py-3 text-center">{{ s.end_date }}</td>
            <td class="px-4 py-3 text-center font-bold" :class="s.total_days >= 7 ? 'text-red-600' : ''">{{ s.total_days
              }}
            </td>
            <td class="px-4 py-3 text-xs text-(--text-muted) max-w-[200px] truncate">{{ s.notes || '—' }}</td>
            <td class="px-4 py-3 text-center">
              <div class="flex items-center justify-center gap-1">
                <button 
                  class="p-1 rounded transition"
                  :class="!auth.canUpdate('consecutive_days') ? 'opacity-50 cursor-not-allowed text-gray-400' : 'hover:bg-(--bg-elevated) text-(--text-soft) hover:text-(--primary)'"
                  title="Edit"
                  @click="auth.canUpdate('consecutive_days') ? openEdit(s) : null"
                  :disabled="!auth.canUpdate('consecutive_days')"
                ><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none"
                    stroke="currentColor" stroke-width="2">
                    <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
                    <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z" />
                  </svg></button>
                <button 
                  class="p-1 rounded transition" 
                  :class="!auth.canDelete('consecutive_days') ? 'opacity-50 cursor-not-allowed text-gray-400' : 'hover:bg-red-50 text-(--text-soft) hover:text-red-600'"
                  title="Hapus"
                  @click="auth.canDelete('consecutive_days') ? handleDelete(s) : null"
                  :disabled="!auth.canDelete('consecutive_days')"
                ><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none"
                    stroke="currentColor" stroke-width="2">
                    <polyline points="3 6 5 6 21 6" />
                    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                  </svg></button>
              </div>
            </td>
          </tr>
          <tr v-if="streaks.length === 0 && !isLoading">
            <td colspan="7" class="px-4 py-12 text-center text-(--text-muted)">Belum ada data.</td>
          </tr>
          <tr v-if="isLoading">
            <td colspan="7" class="px-4 py-12 text-center text-(--text-muted)">Memuat data...</td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination -->
    <div class="mt-4 text-sm text-(--text-muted) text-center" v-if="pagination.lastPage > 1">
      <div class="flex items-center justify-center gap-2">
        <button :disabled="pagination.currentPage <= 1" @click="goToPage(pagination.currentPage - 1)"
          class="px-3 py-1 border rounded disabled:opacity-30">←</button>
        <span>Hlm {{ pagination.currentPage }}/{{ pagination.lastPage }}</span>
        <button :disabled="pagination.currentPage >= pagination.lastPage" @click="goToPage(pagination.currentPage + 1)"
          class="px-3 py-1 border rounded disabled:opacity-30">→</button>
      </div>
    </div>

    <!-- Add/Edit Modal -->
    <BaseModal v-if="showModal" :show="showModal" :title="editingId ? 'Edit Consecutive Day' : 'Tambah Consecutive Day'"
      size="md" @close="closeModal">
      <div class="space-y-4">
        <SearchableSelect v-model="form.employee_id" :options="employeeSelectOptions" label="Karyawan"
          placeholder="Cari nama atau kode karyawan..." :disabled="!!editingId" :required="true" />
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-sm font-medium mb-1">Dari Tanggal</label>
            <input v-model="form.start_date" type="date"
              class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm" required />
          </div>
          <div>
            <label class="block text-sm font-medium mb-1">Sampai Tanggal</label>
            <input v-model="form.end_date" type="date"
              class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm" required />
          </div>
        </div>
        <div v-if="form.start_date && form.end_date" class="text-xs text-(--text-muted)">
          Total: <strong>{{ computedDays }}</strong> hari
        </div>
        <div>
          <label class="block text-sm font-medium mb-1">Tipe</label>
          <select v-model="form.type"
            class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm">
            <option value="worked">Hadir</option>
            <option value="absent">Absen</option>
          </select>
        </div>
        <div>
          <label class="block text-sm font-medium mb-1">Catatan</label>
          <textarea v-model="form.notes" rows="2"
            class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm"
            placeholder="Opsional..."></textarea>
        </div>
      </div>
      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" @click="closeModal">Batal</BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="isSaving" @click="handleSave">{{ editingId ? 'Simpan' : 'Tambah' }}
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Confirm Delete -->
    <BaseModal v-if="deletingId" :show="!!deletingId" title="Hapus Consecutive Day" size="sm"
      @close="deletingId = null">
      <p class="text-sm text-(--text-muted)">Yakin hapus data ini?</p>
      <template #footer>
        <BaseButton variant="secondary" @click="deletingId = null">Batal</BaseButton>
        <BaseButton variant="primary" class="!bg-red-600" :loading="isSaving" @click="confirmDelete">Hapus</BaseButton>
      </template>
    </BaseModal>

    <!-- Import Modal -->
    <BaseModal :show="showImportModal" title="Import Consecutive Day" size="md" @close="closeImportModal">
      <div class="space-y-4">
        <div class="p-3 rounded-md bg-(--bg-elevated) border border-(--border-soft)">
          <p class="text-xs text-(--text-muted) leading-relaxed">
            Format kolom sama dengan hasil <strong>Export Excel</strong>:
            <strong>No, NIP, Nama Karyawan, Tipe (Hadir/Absen), Dari, Sampai, Hari, Catatan</strong>.
            Baris judul di atas header dilewati otomatis. Kolom <strong>NIP</strong> harus berisi
            <strong>NIP karyawan</strong> (bukan kode karyawan); pencocokan hanya lewat NIP, dan NIP yang
            tidak terdaftar dilaporkan sebagai error. Kolom Hari dihitung ulang dari tanggal.
          </p>
        </div>

        <div class="space-y-2">
          <div class="flex items-center gap-4">
            <label class="flex items-center gap-2 cursor-pointer">
              <input type="radio" v-model="importMode" value="create" class="text-(--primary)" />
              <span class="text-sm">Create (tambah, data kembar dilewati)</span>
            </label>
            <label class="flex items-center gap-2 cursor-pointer">
              <input type="radio" v-model="importMode" value="replace" class="text-(--primary)" />
              <span class="text-sm">Replace (perbarui data kembar)</span>
            </label>
          </div>
          <p class="text-xs text-(--text-muted)">
            Data kembar = <strong>karyawan yang sama</strong> (berdasarkan NIP) dengan
            <strong>tanggal Dari dan Sampai yang sama</strong>, apa pun Tipenya.
          </p>
        </div>

        <div
          class="border-2 border-dashed rounded-md p-6 text-center transition-colors cursor-pointer"
          :class="dragOver ? 'border-(--primary) bg-(--primary)/5' : 'border-(--border-soft) hover:border-(--primary)/50 hover:bg-(--primary)/5'"
          @click="triggerImportInput"
          @dragover.prevent="dragOver = true"
          @dragleave.prevent="dragOver = false"
          @drop.prevent="onImportDrop($event)"
        >
          <input ref="importInput" type="file" accept=".xlsx,.xls,.csv" class="hidden" @change="onImportFileSelect" />
          <i class="bx bx-cloud-upload text-3xl text-(--text-muted)"></i>
          <p class="text-sm mt-2">
            Seret &amp; lepas file di sini, atau
            <span class="text-(--primary) font-medium">klik untuk memilih</span>
          </p>
          <p class="text-xs text-(--text-muted) mt-1">Format: .xlsx, .xls, .csv (maks. 20MB)</p>
        </div>

        <div v-if="importFile" class="flex items-center gap-3 p-3 rounded-md bg-(--bg-elevated)">
          <div class="flex-1">
            <p class="text-sm font-medium">{{ importFile.name }}</p>
            <p class="text-xs text-(--text-muted)">{{ (importFile.size / 1024).toFixed(1) }} KB</p>
          </div>
          <button class="p-1 rounded hover:bg-(--bg-card)" title="Buang file" @click="clearImportFile">
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <line x1="18" y1="6" x2="6" y2="18" />
              <line x1="6" y1="6" x2="18" y2="18" />
            </svg>
          </button>
        </div>

        <div v-if="importResult" class="p-3 rounded-md text-sm"
          :class="importResult.success ? 'bg-green-50 border border-green-200 text-green-800' : 'bg-red-50 border border-red-200 text-red-700'">
          <p class="font-medium">{{ importResult.message }}</p>
          <div v-if="importResult.status === 'processing'" class="mt-2 flex items-center gap-2 text-xs text-(--text-muted)">
            <span class="animate-spin w-3.5 h-3.5 border-2 border-(--primary) border-t-transparent rounded-full"></span>
            Memproses...
          </div>
          <div v-if="importResult.inserted !== undefined" class="mt-1 text-xs">
            {{ importResult.inserted }} ditambahkan · {{ importResult.replaced }} diperbarui ·
            {{ importResult.skipped }} dilewati · {{ importResult.total_errors }} error ·
            {{ importResult.total_warnings }} peringatan
          </div>
          <details v-if="importResult.errors?.length" class="mt-2">
            <summary class="cursor-pointer text-xs font-medium">Error ({{ importResult.total_errors }})</summary>
            <ul class="mt-1 max-h-40 overflow-auto text-xs list-disc pl-5 space-y-0.5">
              <li v-for="(e, i) in importResult.errors" :key="'e' + i">{{ e }}</li>
            </ul>
          </details>
          <details v-if="importResult.warnings?.length" class="mt-2">
            <summary class="cursor-pointer text-xs font-medium">Peringatan ({{ importResult.total_warnings }})</summary>
            <ul class="mt-1 max-h-40 overflow-auto text-xs list-disc pl-5 space-y-0.5">
              <li v-for="(w, i) in importResult.warnings" :key="'w' + i">{{ w }}</li>
            </ul>
          </details>
        </div>
      </div>
      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" @click="closeImportModal">Tutup</BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="importing" :disabled="!importFile || importing" @click="handleImport">
            <template #icon-left><i class="bx bx-upload text-base"></i></template>
            Import
          </BaseButton>
        </div>
      </template>
    </BaseModal>

    <!-- Export Modal -->
    <BaseModal :show="showExportModal" title="Export Consecutive Day" size="md" @close="showExportModal = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Pilih sumber data yang mau diexport:
        </p>

        <!-- Source options -->
        <div class="grid grid-cols-2 gap-3">
          <button
            type="button"
            @click="exportSource = 'leave'"
            class="flex flex-col items-start gap-1.5 px-3.5 py-3 rounded-lg border text-left transition-all"
            :class="exportSource === 'leave'
              ? 'border-(--primary) bg-(--primary)/10 text-(--primary)'
              : 'border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft)'"
          >
            <span class="text-sm font-semibold">Periode Cuti</span>
            <span class="text-xs text-(--text-muted)">Berdasarkan leave_periods</span>
          </button>
          <button
            type="button"
            @click="exportSource = 'pay'"
            class="flex flex-col items-start gap-1.5 px-3.5 py-3 rounded-lg border text-left transition-all"
            :class="exportSource === 'pay'
              ? 'border-(--primary) bg-(--primary)/10 text-(--primary)'
              : 'border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft)'"
          >
            <span class="text-sm font-semibold">Pay Period</span>
            <span class="text-xs text-(--text-muted)">Berdasarkan pay_periods</span>
          </button>
        </div>

        <!-- Period dropdown -->
        <div v-if="exportSource === 'leave'">
          <label class="block text-sm font-medium mb-1">Periode Cuti</label>
          <select
            v-model="exportLeavePeriodId"
            class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm"
          >
            <option v-if="loadingLeavePeriods" value="" disabled>Memuat periode cuti...</option>
            <option v-else-if="leavePeriods.length === 0" value="" disabled>Tidak ada periode cuti</option>
            <option v-for="p in leavePeriods" :key="p.id" :value="p.id">
              {{ p.name }} ({{ p.status }})
            </option>
          </select>
        </div>
        <div v-else>
          <label class="block text-sm font-medium mb-1">Pay Period</label>
          <select
            v-model="exportPayPeriodId"
            class="w-full px-3 py-2 border border-(--border-soft) rounded-lg bg-(--bg-card) text-sm"
          >
            <option v-if="isLoading" value="" disabled>Memuat pay period...</option>
            <option v-else-if="payPeriods.length === 0" value="" disabled>Tidak ada pay period</option>
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
        </div>

        <div v-if="filterType || filterEmployeeId" class="flex items-center gap-2 text-xs text-(--text-muted) bg-(--bg-elevated) rounded-md px-3 py-2">
          <i class="bx bx-filter-alt text-sm"></i>
          <span>
            Export mengikuti filter:
            <strong v-if="filterType" class="text-(--text-main)">{{ filterType === 'absent' ? 'Absen' : 'Hadir' }}</strong>
            <template v-if="filterType && filterEmployeeId"> + </template>
            <strong v-if="filterEmployeeId" class="text-(--text-main)">Karyawan terpilih</strong>
          </span>
        </div>
      </div>
      <template #footer>
        <div class="flex gap-3 w-full">
          <BaseButton variant="secondary" @click="showExportModal = false">Batal</BaseButton>
          <span class="flex-1"></span>
          <BaseButton variant="primary" :loading="exporting" @click="doExport">
            <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
            Export Excel
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, computed, watch, onUnmounted } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import BaseModal from '@/Components/BaseModal.vue'
import SearchableSelect from '@/Components/SearchableSelect.vue'
import { useApi } from '@/composables/useApi'
import { useAuth } from '@/composables/useAuth'
import { useNotification } from '@/composables/useNotification'

const { get, post, put, destroy } = useApi()
const auth = useAuth()
const notify = useNotification()

// ── State ──
const isLoading = ref(true)
const isSaving = ref(false)
const selectedPeriod = ref('current')
const filterType = ref('')
const filterEmployeeId = ref('')
const streaks = ref([])
const pagination = ref({ currentPage: 1, lastPage: 1 })
const payPeriods = ref([])
const employeeOptions = ref([])

// ── Export modal state ──
const showExportModal = ref(false)
const exportSource = ref('leave') // 'leave' | 'pay'
const exportLeavePeriodId = ref('')
const exportPayPeriodId = ref('')
const leavePeriods = ref([])
const loadingLeavePeriods = ref(false)
const exporting = ref(false)

// ── Import modal state ──
const showImportModal = ref(false)
const importInput = ref(null)
const importFile = ref(null)
const importMode = ref('create')
const importResult = ref(null)
const importing = ref(false)
const dragOver = ref(false)
let importPollTimer = null

function openImportModal() {
  importFile.value = null
  importMode.value = 'create'
  importResult.value = null
  dragOver.value = false
  showImportModal.value = true
}

function closeImportModal() {
  clearImportPolling()
  showImportModal.value = false
  importing.value = false
}

function triggerImportInput() { importInput.value?.click() }

function onImportFileSelect(e) {
  const file = e.target.files?.[0]
  if (file) {
    importFile.value = file
    importResult.value = null
  }
}

function onImportDrop(e) {
  dragOver.value = false
  const file = e.dataTransfer?.files?.[0]
  if (file) {
    importFile.value = file
    importResult.value = null
  }
}

function clearImportFile() {
  importFile.value = null
  importResult.value = null
  if (importInput.value) importInput.value.value = ''
}

async function handleImport() {
  if (!importFile.value || importing.value) return
  importing.value = true
  importResult.value = null
  try {
    const formData = new FormData()
    formData.append('file', importFile.value)
    formData.append('mode', importMode.value)
    const res = await post('/api/v1/attendance/consecutive/import', formData)
    importResult.value = { status: 'processing', message: res.message }
    startImportPolling(res.batch)
  } catch (e) {
    importResult.value = { success: false, message: e.message || 'Gagal mengimport file.' }
    importing.value = false
  }
}

function startImportPolling(batch) {
  clearImportPolling()
  importPollTimer = setInterval(async () => {
    try {
      const result = await get(`/api/v1/attendance/consecutive/import/status/${batch}`)
      if (result.status === 'completed' || result.status === 'failed') {
        importResult.value = result
        importing.value = false
        clearImportPolling()
        importFile.value = null
        if (importInput.value) importInput.value.value = ''
        if (result.status === 'completed') await fetchList()
      }
    } catch {
      // keep polling
    }
  }, 1500)
}

function clearImportPolling() {
  if (importPollTimer) {
    clearInterval(importPollTimer)
    importPollTimer = null
  }
}

onUnmounted(() => clearImportPolling())

// ── Watch filterEmployeeId → fetchList
watch(filterEmployeeId, () => fetchList())

// ── Modal ──
const showModal = ref(false)
const editingId = ref(null)
const deletingId = ref(null)
const form = ref({ employee_id: '', start_date: '', end_date: '', type: 'worked', notes: '' })

const computedDays = computed(() => {
  if (!form.value.start_date || !form.value.end_date) return 0
  const s = new Date(form.value.start_date), e = new Date(form.value.end_date)
  return Math.round((e - s) / 86400000) + 1
})

// Format employeeOptions untuk SearchableSelect: [{value, label}]
const employeeSelectOptions = computed(() =>
  employeeOptions.value.map(e => ({
    value: e.id,
    label: `${e.id} — ${e.name}`
  }))
)

// ── Fetch Pay Periods ──
async function fetchPayPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    payPeriods.value = (res.data || []).map(p => ({ id: p.id, start: p.start_date, end: p.end_date, label: `${p.name} (${p.start_date} — ${p.end_date})` }))
    if (payPeriods.value.length > 0 && selectedPeriod.value === 'current') selectedPeriod.value = payPeriods.value[0].id
  } catch (e) { console.error(e) }
}

// ── Fetch Leave Periods (untuk export) ──
async function fetchLeavePeriods() {
  loadingLeavePeriods.value = true
  try {
    const res = await get('/api/v1/leave/periods')
    leavePeriods.value = res.data || []
  } catch (e) {
    console.error('Gagal fetch leave periods:', e)
  } finally {
    loadingLeavePeriods.value = false
  }
}

// ── Export ──
function openExportModal() {
  exportSource.value = 'leave'
  exportLeavePeriodId.value = leavePeriods.value[0]?.id || ''
  exportPayPeriodId.value = selectedPeriod.value !== 'current' ? selectedPeriod.value : (payPeriods.value[0]?.id || '')
  showExportModal.value = true
}

async function doExport() {
  if (exporting.value) return
  const params = new URLSearchParams()
  if (exportSource.value === 'pay') {
    if (!exportPayPeriodId.value) {
      notify.warning('Pilih pay period dulu.')
      return
    }
    params.append('pay_period_id', exportPayPeriodId.value)
  } else {
    if (!exportLeavePeriodId.value) {
      notify.warning('Pilih periode cuti dulu.')
      return
    }
    params.append('leave_period_id', exportLeavePeriodId.value)
  }
  if (filterType.value) params.append('type', filterType.value)
  if (filterEmployeeId.value) params.append('employee_id', filterEmployeeId.value)

  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/attendance/consecutive/export?${params.toString()}`, {
      headers: { 'Authorization': `Bearer ${token}` }
    })
    if (!res.ok) throw new Error('Gagal export')
    const blob = await res.blob()
    const downloadUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = downloadUrl
    link.setAttribute('download', 'Consecutive_Day.xlsx')
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(downloadUrl)
    notify.success('Excel berhasil diunduh.')
    showExportModal.value = false
  } catch (err) {
    console.error('Error exporting', err)
    notify.error('Gagal export.')
  } finally {
    exporting.value = false
  }
}

function getPeriodDates() {
  const p = payPeriods.value.find(p => p.id == selectedPeriod.value)
  if (p) return p
  if (payPeriods.value.length > 0) return payPeriods.value[0]
  const now = new Date()
  return { start: new Date(now.getFullYear(), now.getMonth(), 1).toISOString().split('T')[0], end: now.toISOString().split('T')[0] }
}

// ── Fetch Employee Options ──
async function fetchEmployeeOptions() {
  try {
    // Pakai endpoint options — tanpa pagination, ambil semua karyawan aktif
    const res = await get('/api/v1/employees/options?active_only=1')
    employeeOptions.value = (res.data || []).map(e => ({ id: e.id, name: e.name, employee_code: e.employee_code }))
  } catch (e) {
    console.error('Gagal fetch employee options:', e)
  }
}

// ── Fetch List ──
async function fetchList(page = 1) {
  isLoading.value = true
  try {
    const { start, end } = getPeriodDates()
    const params = new URLSearchParams({ start_date: start, end_date: end, per_page: '50', page: String(page) })
    if (filterType.value) params.set('type', filterType.value)
    if (filterEmployeeId.value) params.set('employee_id', filterEmployeeId.value)
    const res = await get(`/api/v1/attendance/consecutive?${params}`)
    const p = res.data || {}
    streaks.value = p.data || []
    pagination.value = { currentPage: p.current_page || 1, lastPage: p.last_page || 1 }
  } catch (e) { console.error(e) }
  finally { isLoading.value = false }
}

function goToPage(page) { fetchList(page) }

// ── Modal Actions ──
function openAdd() {
  editingId.value = null
  form.value = { employee_id: '', start_date: '', end_date: '', type: 'worked', notes: '' }
  showModal.value = true
}
function openEdit(s) {
  editingId.value = s.id
  form.value = { employee_id: s.employee_id, start_date: s.start_date, end_date: s.end_date, type: s.type, notes: s.notes || '' }
  showModal.value = true
}
function closeModal() { showModal.value = false }

async function handleSave() {
  isSaving.value = true
  try {
    const payload = { ...form.value }
    if (editingId.value) {
      await put(`/api/v1/attendance/consecutive/${editingId.value}`, payload)
    } else {
      await post('/api/v1/attendance/consecutive', payload)
    }
    closeModal()
    await fetchEmployeeOptions()
    await fetchList()
  } catch (e) { console.error(e) }
  finally { isSaving.value = false }
}

function handleDelete(s) { deletingId.value = s.id }
async function confirmDelete() {
  isSaving.value = true
  try { await destroy(`/api/v1/attendance/consecutive/${deletingId.value}`); deletingId.value = null; await fetchList() }
  catch (e) { console.error(e) }
  finally { isSaving.value = false }
}

// ── Init ──
; (async () => {
  await fetchPayPeriods()
  await Promise.all([fetchList(), fetchEmployeeOptions(), fetchLeavePeriods()])
})()
</script>
