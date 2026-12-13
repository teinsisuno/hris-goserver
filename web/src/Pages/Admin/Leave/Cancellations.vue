<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`).
         Wajib anak pertama root — varian `strip` memakai margin negatif untuk membatalkan
         padding halaman (uistyle.md §4.10). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Pembatalan Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">Batalkan pengajuan cuti yang sudah disetujui atau masih pending. Kuota akan dikembalikan otomatis.</p>
      </div>
      <div class="w-72 flex items-center gap-2">
        <label class="text-sm font-medium text-(--text-main) shrink-0">Periode:</label>
        <select
          v-model="selectedPeriodId"
          class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          @change="fetchRequests"
        >
          <option v-if="loadingPeriods" value="" disabled>Memuat periode...</option>
          <option v-else-if="periods.length === 0" value="" disabled>Tidak ada periode</option>
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }} ({{ period.status }})
          </option>
        </select>
      </div>
    </div>

    <!-- Filter & Action Bar -->
    <div class="flex flex-col md:flex-row md:items-center justify-between gap-4 mb-4">
      <div class="flex flex-wrap gap-2 flex-1">
        <button
          @click="setViewMode('cancellable')"
          class="px-3 py-1.5 text-xs font-medium rounded-md transition-all border h-8 focus:outline-none"
          :class="viewMode === 'cancellable'
            ? 'bg-(--primary) text-white border-transparent'
            : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'"
        >
          <i class="bx bx-x-circle mr-1"></i>Bisa Dibatalkan
        </button>
        <button
          @click="setViewMode('history')"
          class="px-3 py-1.5 text-xs font-medium rounded-md transition-all border h-8 focus:outline-none"
          :class="viewMode === 'history'
            ? 'bg-(--primary) text-white border-transparent'
            : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'"
        >
          <i class="bx bx-history mr-1"></i>Riwayat Pembatalan
        </button>
        <template v-if="viewMode === 'cancellable'">
          <button
            v-for="opt in statusFilterOptions"
            :key="opt.value"
            @click="setStatusFilter(opt.value)"
            class="px-3 py-1.5 text-xs font-medium rounded-full transition-all border h-8 focus:outline-none"
            :class="[
              filters.status === opt.value
                ? 'bg-(--primary) text-white border-transparent'
                : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'
            ]"
          >
            {{ opt.label }}
          </button>
        </template>
        <div class="ml-auto w-full md:w-64 relative">
          <input
            type="text"
            v-model="filters.search"
            @input="handleSearch"
            placeholder="Cari NIP atau Nama..."
            class="w-full pl-9 pr-3 py-1.5 bg-(--bg-card) border border-(--border-soft) rounded-md text-(--text-main) text-sm focus:outline-none focus:ring-2 focus:ring-(--primary) focus:border-transparent transition-all h-8"
          />
          <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-muted)"></i>
        </div>
      </div>

      <div class="flex items-center gap-2">
        <BaseButton variant="secondary" size="sm" @click="exportExcel" title="Export Excel">
          <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
        </BaseButton>
        <BaseButton variant="secondary" size="sm" @click="exportPdf" title="Export PDF">
          <template #icon-left><i class="bx bxs-file-pdf text-base"></i></template>
        </BaseButton>
        <BaseButton
          v-if="viewMode === 'cancellable'"
          variant="danger"
          size="sm"
          @click="!canCancel ? null : toggleCancelMode()"
          :disabled="!canCancel"
          :class="{ 'ring-2 ring-(--danger)': cancelMode, 'opacity-50 cursor-not-allowed': !canCancel }"
        >
          <template #icon-left><i class="bx bx-x-circle text-base"></i></template>
          Batalkan
        </BaseButton>
      </div>
    </div>

    <!-- Bulk cancel bar -->
    <div v-if="selectedIds.length > 0 && cancelMode" class="flex items-center gap-3 mb-4 p-3 rounded-md bg-(--danger)/5 border border-(--danger)/20">
      <span class="text-sm font-medium text-(--text-main)">{{ selectedIds.length }} item terpilih</span>
      <BaseButton variant="danger" size="sm" @click="executeBulkCancel" :loading="bulkProcessing">
        Batalkan {{ selectedIds.length }} Pengajuan
      </BaseButton>
      <BaseButton variant="ghost" size="sm" @click="cancelBulkMode">Batal</BaseButton>
    </div>

    <!-- Data Table -->
    <BaseCard>
      <DataTable
        :headers="headers"
        :items="requests"
        :selectable="cancelMode"
        :selected="selectedIds"
        :loading="loadingRequests"
        @update:selected="selectedIds = $event"
        :emptyText="viewMode === 'history' ? 'Belum ada riwayat pembatalan.' : 'Tidak ada pengajuan yang bisa dibatalkan.'"
      >
        <template #item.employee_name="{ item }">
          <span class="font-medium text-(--text-main)">{{ item.employee?.name || '-' }}</span>
        </template>
        <template #item.nip="{ item }">
          <span class="font-mono text-xs text-(--text-muted)">{{ item.employee?.nip || '-' }}</span>
        </template>
        <template #item.department="{ item }">
          <span class="text-xs">{{ item.employee?.department?.name || '-' }}</span>
        </template>
        <template #item.leave_type="{ item }">
          <Badge variant="neutral">{{ item.leave_type?.name || '-' }}</Badge>
        </template>
        <template #item.date_range="{ item }">
          <span>{{ formatDate(item.start_date) }} - {{ formatDate(item.end_date) }}</span>
        </template>
        <template #item.days_requested="{ value }">
          <span class="font-semibold">{{ value }} hari</span>
        </template>
        <template #item.status="{ value }">
          <Badge :variant="statusBadgeVariant(value)">{{ statusLabel(value) }}</Badge>
        </template>
        <template #item.cancel_reason="{ item }">
          <span class="text-xs text-(--text-main)">{{ item.note?.cancel_reason || '-' }}</span>
        </template>
        <template #item.cancelled_at="{ value }">
          <span class="text-xs text-(--text-muted)">{{ value ? formatDate(value) : '-' }}</span>
        </template>
        <template #item.actions="{ item }">
          <div class="flex items-center gap-1">
            <BaseButton 
              variant="ghost" 
              size="sm" 
              @click="!canCancel ? null : singleCancel(item)" 
              title="Batalkan"
              :disabled="!canCancel"
              :class="!canCancel ? 'opacity-50 cursor-not-allowed text-gray-400' : ''"
            >
              <template #icon-left><i class="bx bx-x-circle text-lg" :class="!canCancel ? '' : 'text-(--danger)'"></i></template>
            </BaseButton>
          </div>
        </template>
      </DataTable>

      <div class="mt-4">
        <Pagination
          :current-page="pagination.currentPage"
          :total-pages="pagination.totalPages"
          :total="pagination.total"
          :per-page="pagination.perPage"
          @page-change="handlePageChange"
        />
      </div>
    </BaseCard>

    <!-- Modal alasan pembatalan (single & bulk) -->
    <BaseModal
      :show="showCancelModal"
      :title="cancelTarget.isBulk ? `Batalkan ${cancelTarget.count} Pengajuan` : 'Batalkan Pengajuan Cuti'"
      size="md"
      @close="showCancelModal = false"
    >
      <div class="space-y-3">
        <p v-if="!cancelTarget.isBulk" class="text-sm text-(--text-muted)">
          Pengajuan untuk <strong class="text-(--text-main)">{{ cancelTarget.employeeName }}</strong>.
          Kuota akan dikembalikan otomatis.
        </p>
        <p v-else class="text-sm text-(--text-muted)">
          {{ cancelTarget.count }} pengajuan terpilih. Kuota akan dikembalikan otomatis.
        </p>
        <label class="block text-sm font-medium text-(--text-main)">
          Alasan pembatalan <span class="text-(--danger)">*</span>
        </label>
        <textarea
          v-model="cancelReason"
          rows="3"
          class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:outline-none focus:ring-2 focus:ring-(--primary)"
          placeholder="Tulis alasan pembatalan..."
        ></textarea>
        <p v-if="cancelError" class="text-xs text-(--danger)">{{ cancelError }}</p>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showCancelModal = false">Batal</BaseButton>
        <BaseButton variant="danger" :loading="bulkProcessing" @click="submitCancel">Batalkan</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import Badge from '../../../Components/Badge.vue'
import BaseModal from '../../../Components/BaseModal.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import Pagination from '../../../Components/Table/Pagination.vue'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'
import { usePermission } from '../../../composables/usePermission'
import { useNotification } from '../../../composables/useNotification'
import PageTabs from '../../../Components/PageTabs.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const auth = useAuth()
const permission = usePermission()
const canCancel = computed(() => permission.canUpdate('leave'))
const notify = useNotification()
const route = useRoute()
const workBase = useWorkBaseStore()

// --- Tab work base: buku kerja yang sedang dipegang (dokumen 00 §13.1 S14) ---
const ready = ref(false)
const tabs = computed(() => {
  // Pita tampil begitu ada work base aktif, termasuk saat hanya satu (keputusan pemilik
  // produk 17 Okt 2026, menggantikan aturan lama "hanya bila >1" di dokumen 16 §5.3 butir 3).
  if (!ready.value || !workBase.hasTabs) return []
  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})
const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some((tab) => tab.key === value)) return value
  return tabs.value[0]?.key ?? null
})
const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)

// --- State ---
const selectedPeriodId = ref('')
const periods = ref([])
const requests = ref([])
const loadingPeriods = ref(false)
const loadingRequests = ref(false)
const bulkProcessing = ref(false)

const filters = reactive({ status: '', search: '' })
const pagination = reactive({ currentPage: 1, totalPages: 1, total: 0, perPage: 15 })

const viewMode = ref('cancellable') // 'cancellable' | 'history'
const cancelMode = ref(false)
const selectedIds = ref([])

const showCancelModal = ref(false)
const cancelReason = ref('')
const cancelError = ref('')
const cancelTarget = reactive({ isBulk: false, id: null, count: 0, employeeName: '' })

let searchTimeout = null

// --- Computed ---
const headers = computed(() => {
  const base = [
    { key: 'employee_name', label: 'Karyawan' },
    { key: 'nip', label: 'NIP' },
    { key: 'department', label: 'Departemen' },
    { key: 'leave_type', label: 'Tipe' },
    { key: 'date_range', label: 'Tanggal Cuti' },
    { key: 'days_requested', label: 'Total Durasi' },
    { key: 'status', label: 'Status' },
  ]
  if (viewMode.value === 'history') {
    return [...base, { key: 'cancel_reason', label: 'Alasan Pembatalan' }, { key: 'cancelled_at', label: 'Dibatalkan' }]
  }
  return [...base, { key: 'actions', label: 'Aksi', sortable: false }]
})

const statusFilterOptions = [
  { value: '', label: 'Semua (Pending & Disetujui)' },
  { value: 'pending', label: 'Pending' },
  { value: 'approved', label: 'Disetujui' },
]

// --- API ---
async function fetchPeriods() {
  loadingPeriods.value = true
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    const active = periods.value.find((p) => p.status === 'active')
    if (active) selectedPeriodId.value = active.id
    else if (periods.value.length > 0) selectedPeriodId.value = periods.value[0].id
  } catch (err) {
    notify.error('Gagal memuat daftar periode.')
  } finally {
    loadingPeriods.value = false
  }
}

async function fetchRequests() {
  if (!selectedPeriodId.value) return
  loadingRequests.value = true
  try {
    const searchParam = filters.search ? `&search=${encodeURIComponent(filters.search)}` : ''
    // Tab work base menyaring lewat penempatan karyawan pada rentang periode (server).
    const workBaseParam = activeWorkBaseId.value ? `&work_base_id=${activeWorkBaseId.value}` : ''
    // Filter status on the server so pagination and totals stay correct (C-01).
    // Tab riwayat hanya memuat yang sudah cancelled.
    const statusParam = viewMode.value === 'history' ? 'cancelled' : (filters.status || 'pending,approved')
    let url = `/api/v1/leave/requests?leave_period_id=${selectedPeriodId.value}${searchParam}${workBaseParam}&status=${encodeURIComponent(statusParam)}&page=${pagination.currentPage}`
    const res = await api.get(url)
    const dataEnv = res.paginated || res
    requests.value = dataEnv.data || []

    pagination.currentPage = dataEnv.current_page || 1
    pagination.totalPages = dataEnv.last_page || 1
    pagination.total = dataEnv.total || 0
    pagination.perPage = dataEnv.per_page || 15
  } catch (err) {
    notify.error('Gagal memuat daftar pengajuan.')
  } finally {
    loadingRequests.value = false
  }
}

// --- Filters ---
function setViewMode(mode) {
  if (viewMode.value === mode) return
  viewMode.value = mode
  filters.status = ''
  cancelBulkMode()
  pagination.currentPage = 1
  fetchRequests()
}

function setStatusFilter(status) {
  if (viewMode.value === 'history') return
  filters.status = status
  pagination.currentPage = 1
  fetchRequests()
}

function handleSearch() {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => { pagination.currentPage = 1; fetchRequests() }, 500)
}

function handlePageChange(page) {
  pagination.currentPage = page
  fetchRequests()
}

// --- Bulk mode ---
function toggleCancelMode() {
  cancelMode.value = !cancelMode.value
  selectedIds.value = []
}

function cancelBulkMode() {
  cancelMode.value = false
  selectedIds.value = []
}

function executeBulkCancel() {
  if (!selectedIds.value.length) return
  cancelTarget.isBulk = true
  cancelTarget.count = selectedIds.value.length
  cancelTarget.id = null
  cancelTarget.employeeName = ''
  cancelReason.value = ''
  cancelError.value = ''
  showCancelModal.value = true
}

// --- Single cancel ---
function singleCancel(item) {
  cancelTarget.isBulk = false
  cancelTarget.id = item.id
  cancelTarget.count = 0
  cancelTarget.employeeName = item.employee?.name || '-'
  cancelReason.value = ''
  cancelError.value = ''
  showCancelModal.value = true
}

async function submitCancel() {
  cancelError.value = ''
  if (cancelReason.value.trim().length < 3) {
    cancelError.value = 'Alasan pembatalan wajib diisi (minimal 3 karakter).'
    return
  }
  bulkProcessing.value = true
  try {
    const res = cancelTarget.isBulk
      ? await api.post('/api/v1/leave/requests/bulk-cancel', {
          ids: selectedIds.value.map((item) => item.id),
          reason: cancelReason.value.trim(),
        })
      : await api.post(`/api/v1/leave/requests/${cancelTarget.id}/cancel`, {
          reason: cancelReason.value.trim(),
        })
    notify.success(res.message || 'Pembatalan berhasil.')
    showCancelModal.value = false
    cancelBulkMode()
    fetchRequests()
  } catch (err) {
    cancelError.value = err.message || 'Gagal membatalkan pengajuan.'
  } finally {
    bulkProcessing.value = false
  }
}

// --- Export ---
function exportExcel() {
  const params = new URLSearchParams()
  if (selectedPeriodId.value) params.append('leave_period_id', selectedPeriodId.value)
  params.append('status', viewMode.value === 'history' ? 'cancelled' : (filters.status || 'pending,approved'))
  // Ekspor mengikuti buku yang sedang dipegang.
  if (activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)
  downloadExport(`/api/v1/leave/export/requests?${params.toString()}`, 'Pembatalan_Cuti.xlsx', 'Excel')
}

function exportPdf() {
  const params = new URLSearchParams()
  if (selectedPeriodId.value) params.append('leave_period_id', selectedPeriodId.value)
  params.append('status', viewMode.value === 'history' ? 'cancelled' : (filters.status || 'pending,approved'))
  if (activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)
  downloadExport(`/api/v1/leave/export/requests-pdf?${params.toString()}`, 'Pembatalan_Cuti.pdf', 'PDF')
}

function downloadExport(url, filename, label) {
  const token = localStorage.getItem('token')
  fetch(url, { headers: { 'Authorization': `Bearer ${token}` } })
    .then(async (response) => {
      if (!response.ok) throw new Error('export failed')
      return response.blob()
    })
    .then(blob => {
      const downloadUrl = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = downloadUrl
      link.setAttribute('download', filename)
      document.body.appendChild(link)
      link.click()
      document.body.removeChild(link)
      URL.revokeObjectURL(downloadUrl)
    })
    .catch(() => notify.error(`Gagal export ${label}.`))
}

// --- Helpers ---
function statusBadgeVariant(status) {
  const map = { pending: 'warning', approved: 'success', rejected: 'danger', cancelled: 'neutral' }
  return map[status] || 'neutral'
}

function statusLabel(status) {
  const map = { pending: 'Pending', approved: 'Disetujui', rejected: 'Ditolak', cancelled: 'Dibatalkan' }
  return map[status] || status
}

function formatDate(dateStr) {
  if (!dateStr) return '-'
  const d = new Date(dateStr)
  if (isNaN(d.getTime())) return dateStr
  return d.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

// --- Init ---
onMounted(async () => {
  // Daftar work base dimuat lebih dulu supaya pita tab tidak menormalkan URL ke
  // daftar yang belum lengkap (pola halaman Roster).
  await workBase.fetch()
  ready.value = true

  await fetchPeriods()
  fetchRequests()
})

// Pindah buku = pindah daftar: kembali ke halaman pertama lalu muat ulang. `old === null`
// dilewati karena itu normalisasi URL saat pemuatan pertama, bukan pergantian tab.
watch(activeWorkBaseId, (val, old) => {
  if (!ready.value || old === null) return
  pagination.currentPage = 1
  fetchRequests()
})
</script>
