<script setup>
import { computed, ref, watch, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import { usePermissionStore } from '../../../../../Stores/permission'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import StatusBadge from '../../../../../Components/StatusBadge.vue'
import Pagination from '../../../../../Components/Table/Pagination.vue'

/**
 * Daftar karyawan satu work base — isi tab work base di halaman Daftar Karyawan.
 *
 * Bentuk kartunya sengaja dipertahankan seperti halaman sebelumnya. Data diambil
 * dari `GET /api/v1/employees?work_base_id=…` yang membaca **penempatan terakhir**
 * (`Employee::latestInWorkBase`): karyawan yang sudah resign tetap muncul di buku
 * tempat ia terakhir ditempatkan. Default daftar = **Aktif**, yang sejak keputusan
 * pemilik produk 18 Nov 2026 berarti **anggota Karyawan Periode** (`is_active=1`
 * dibaca sebagai keanggotaan `employee_period_members`, bukan status akun).
 * Karyawan yang bukan anggota muncul lewat filter "Bukan anggota periode" atau
 * "Semua". Papan penempatan tetap memakai penempatan berjalan.
 *
 * `meta.membership` dari API dipakai untuk memberi tahu HR ketika periode acuan
 * belum ditandai: daftar memakai periode terakhir yang berisi (carry forward
 * baca-saja), dan HR diberi tautan untuk menentukannya.
 *
 * Tab aktif dikirim lewat prop `workBaseId` (dari `?tab=CODE`), bukan dibaca dari
 * route di sini — supaya komponen ini tidak terikat pada bentuk URL.
 */
const props = defineProps({
  workBaseId: { type: [Number, String], default: null },
  workBaseLabel: { type: String, default: '' },
  // Kode buku untuk tautan ke Pengelolaan Gaji (`?tab=CODE`), supaya HR mendarat
  // di buku yang sedang dibuka, bukan buku pertama.
  workBaseCode: { type: String, default: '' },
})

/**
 * Kode `employment_status` yang berarti hubungan kerja sudah berakhir.
 *
 * Penanda di kartu memakai ini — bukan `employees.is_active` — karena daftar
 * disaring menurut keanggotaan Karyawan Periode, sedangkan status akun tidak lagi
 * sejalan dengannya (karyawan yang diakhiri tetap anggota sampai HR melepasnya).
 */
const TERMINAL_STATUSES = ['resign', 'fired', 'contract_end', 'retirement', 'death', 'other']

function hasEnded(employee) {
  return Boolean(employee.employment_end_date) || TERMINAL_STATUSES.includes(employee.employment_status)
}

// Tautan alert: periode acuan + buku yang sedang dibuka.
const membershipLink = computed(() => {
  const params = new URLSearchParams({ period: membership.value?.period_code || '' })
  if (props.workBaseCode) params.set('tab', props.workBaseCode)

  return `/admin/employees/salaries?${params.toString()}`
})

const route = useRoute()
const router = useRouter()
const notification = useNotificationStore()
const permission = usePermissionStore()
const { get } = useApi()

const loading = ref(false)
const employees = ref([])
const stats = ref({ total: 0, active: 0, permanent: 0, contract: 0 })
const pagination = ref({ current_page: 1, last_page: 1, per_page: 15, total: 0 })
// Periode acuan "aktif" + apakah ia sudah ditandai HR (`meta.membership`).
const membership = ref(null)

const searchQuery = ref('')
const filterDepartment = ref('')
// Default **Aktif**: yang dicari HR sehari-hari adalah anggota periode berjalan.
// `''` (semua) dan `0` (bukan anggota periode) harus dipilih sendiri.
const filterStatus = ref('1')
const filterEmploymentStatus = ref('')
const currentPage = ref(1)

const departments = ref([])
const employmentStatusOptions = ref([])

// ========== API ==========

function baseParams() {
  const params = new URLSearchParams()
  if (props.workBaseId) params.set('work_base_id', props.workBaseId)
  return params
}

/**
 * Parameter kartu statistik = parameter daftar.
 *
 * `is_active` ikut dikirim supaya kartu "Total" tidak lebih besar dari jumlah baris
 * yang sedang tampil saat filter status dipakai (mis. hanya karyawan resign).
 */
function statsParams() {
  const params = baseParams()
  if (filterStatus.value !== '') params.set('is_active', filterStatus.value)
  return params
}

async function fetchEmployees() {
  loading.value = true
  try {
    const params = baseParams()
    params.set('page', currentPage.value)
    if (searchQuery.value) params.set('search', searchQuery.value)
    if (filterDepartment.value) params.set('department_id', filterDepartment.value)
    if (filterEmploymentStatus.value) params.set('employment_status', filterEmploymentStatus.value)
    if (filterStatus.value !== '') params.set('is_active', filterStatus.value)

    const res = await get(`/api/v1/employees?${params}`)
    employees.value = res.data || []
    pagination.value = res.meta || {}
    // Alert "tentukan Karyawan Periode" dibaca dari sini, tanpa request kedua.
    membership.value = res.meta?.membership || null
  } catch (e) {
    employees.value = []
    notification.addNotification(e.message || 'Gagal memuat data karyawan.', 'error')
  } finally {
    loading.value = false
  }
}

async function fetchStats() {
  try {
    const res = await get(`/api/v1/employees/stats?${statsParams()}`)
    stats.value = res.data || { total: 0, active: 0, permanent: 0, contract: 0 }
  } catch (e) {
    notification.addNotification(e.message || 'Gagal memuat statistik karyawan.', 'error')
  }
}

async function fetchOptions() {
  try {
    const res = await get('/api/v1/employees/options')
    departments.value = res.data?.departments || []
    employmentStatusOptions.value = res.data?.employment_statuses || []
  } catch (e) {
    notification.addNotification(e.message || 'Gagal memuat pilihan filter.', 'error')
  }
}

// ========== FILTER ==========

let searchTimeout = null
watch(searchQuery, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    fetchEmployees()
  }, 400)
})

watch([filterDepartment, filterStatus, filterEmploymentStatus], () => {
  currentPage.value = 1
  fetchEmployees()
  fetchStats()
})

// Pindah tab work base = memuat ulang pada konteks baru.
watch(() => props.workBaseId, () => {
  currentPage.value = 1
  resetFilters(false)
  fetchEmployees()
  fetchStats()
})

function handlePageChange(page) {
  currentPage.value = page
  fetchEmployees()
}

function resetFilters(refetch = true) {
  searchQuery.value = ''
  filterDepartment.value = ''
  filterStatus.value = '1'
  filterEmploymentStatus.value = ''
  currentPage.value = 1
  if (refetch) fetchEmployees()
}

// ========== HELPERS ==========

const getInitials = (name) => {
  if (!name) return '?'
  return name.split(' ').map((n) => n[0]).slice(0, 1).join('').toUpperCase()
}

const calculateMasaKerja = (joinDate) => {
  if (!joinDate) return '-'
  const start = new Date(joinDate)
  const today = new Date()

  let years = today.getFullYear() - start.getFullYear()
  let months = today.getMonth() - start.getMonth()
  let days = today.getDate() - start.getDate()

  if (days < 0) {
    months -= 1
    days += new Date(today.getFullYear(), today.getMonth(), 0).getDate()
  }
  if (months < 0) {
    years -= 1
    months += 12
  }

  const result = []
  if (years > 0) result.push(`${years} thn`)
  if (months > 0) result.push(`${months} bln`)

  return result.length > 0 ? result.join(' ') : 'Baru bergabung'
}

/**
 * Tanggal keluar untuk karyawan yang periodenya sudah ditutup.
 *
 * `employment_end_date` hanya terisi kalau penempatan terakhirnya berakhir (resign,
 * PHK, habis kontrak); karyawan yang masih bekerja menerima `null`.
 */
function formatDate(value) {
  if (!value) return '-'
  return new Date(`${value}T00:00:00`).toLocaleDateString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
  })
}

function viewEmployee(id) {
  router.push(`/admin/employees/${id}`)
}

onMounted(() => {
  fetchOptions()
  fetchEmployees()
  fetchStats()
})
</script>

<template>
  <div class="space-y-4">
    <!-- Periode belum ditentukan: daftar memakai carry forward, HR diberi tautan -->
    <BaseCard v-if="membership && !membership.determined" padding="p-3" class="border-(--border-soft)">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="flex items-start gap-2 text-sm text-(--text-main)">
          <i class="bx bx-error-circle text-lg text-(--warning) shrink-0"></i>
          <span v-if="membership.carried_from">
            Karyawan Periode <strong>{{ membership.period_label }}</strong> belum ditentukan.
            Daftar Aktif masih memakai anggota <strong>{{ membership.carried_from }}</strong>.
            Tentukan di Pengelolaan Gaji → Karyawan Periode.
          </span>
          <span v-else-if="membership.period_label">
            Karyawan Periode <strong>{{ membership.period_label }}</strong> belum ditentukan,
            jadi belum ada karyawan aktif. Tentukan dulu di Pengelolaan Gaji → Karyawan Periode.
          </span>
          <span v-else>
            Belum ada periode gaji yang berjalan, jadi daftar karyawan aktif belum bisa ditentukan.
          </span>
        </p>
        <BaseButton
          v-if="membership.period_code"
          variant="secondary"
          @click="router.push(membershipLink)"
        >
          Tentukan Karyawan Periode
        </BaseButton>
      </div>
    </BaseCard>

    <!-- Stats Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <BaseCard class="border-(--border-soft) shadow-sm relative overflow-hidden group">
        <div class="absolute right-0 top-0 w-24 h-24 bg-(--primary)/5 rounded-bl-full -mr-4 -mt-4 transition-transform group-hover:scale-110"></div>
        <div class="flex items-center justify-between relative z-10">
          <div>
            <p class="text-sm font-medium text-(--text-muted)">Total Karyawan</p>
            <p class="text-3xl font-bold text-(--text-main) mt-1">{{ stats.total }}</p>
          </div>
          <div class="w-12 h-12 bg-(--primary)/10 text-(--primary) rounded-md flex items-center justify-center">
            <i class="bx bx-group text-2xl"></i>
          </div>
        </div>
      </BaseCard>

      <BaseCard class="border-(--border-soft) shadow-sm relative overflow-hidden group">
        <div class="absolute right-0 top-0 w-24 h-24 bg-emerald-500/5 rounded-bl-full -mr-4 -mt-4 transition-transform group-hover:scale-110"></div>
        <div class="flex items-center justify-between relative z-10">
          <div>
            <p class="text-sm font-medium text-(--text-muted)">Karyawan Aktif</p>
            <p class="text-3xl font-bold text-emerald-600 dark:text-emerald-400 mt-1">{{ stats.active }}</p>
          </div>
          <div class="w-12 h-12 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 rounded-md flex items-center justify-center">
            <i class="bx bx-user-check text-2xl"></i>
          </div>
        </div>
      </BaseCard>

      <BaseCard class="border-(--border-soft) shadow-sm relative overflow-hidden group">
        <div class="absolute right-0 top-0 w-24 h-24 bg-blue-500/5 rounded-bl-full -mr-4 -mt-4 transition-transform group-hover:scale-110"></div>
        <div class="flex items-center justify-between relative z-10">
          <div>
            <p class="text-sm font-medium text-(--text-muted)">Karyawan Tetap</p>
            <p class="text-3xl font-bold text-blue-600 dark:text-blue-400 mt-1">{{ stats.permanent }}</p>
          </div>
          <div class="w-12 h-12 bg-blue-500/10 text-blue-600 dark:text-blue-400 rounded-md flex items-center justify-center">
            <i class="bx bx-badge-check text-2xl"></i>
          </div>
        </div>
      </BaseCard>

      <BaseCard class="border-(--border-soft) shadow-sm relative overflow-hidden group">
        <div class="absolute right-0 top-0 w-24 h-24 bg-amber-500/5 rounded-bl-full -mr-4 -mt-4 transition-transform group-hover:scale-110"></div>
        <div class="flex items-center justify-between relative z-10">
          <div>
            <p class="text-sm font-medium text-(--text-muted)">Karyawan Kontrak</p>
            <p class="text-3xl font-bold text-amber-600 dark:text-amber-400 mt-1">{{ stats.contract }}</p>
          </div>
          <div class="w-12 h-12 bg-amber-500/10 text-amber-600 dark:text-amber-400 rounded-md flex items-center justify-center">
            <i class="bx bx-time text-2xl"></i>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Search & Filters Toolbar -->
    <BaseCard padding="p-2" class="border-(--border-soft) shadow-sm bg-(--bg-card)">
      <div class="flex flex-wrap gap-2">
        <div class="flex-1 min-w-[200px] relative">
          <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
            <i class="bx bx-search text-lg"></i>
          </div>
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari nama, NIK, atau email..."
            class="ui-input ui-input-icon"
          >
        </div>

        <div class="w-40">
          <select v-model="filterDepartment" class="ui-select">
            <option value="">Semua Bagian</option>
            <option v-for="dept in departments" :key="dept.id" :value="dept.id">{{ dept.name }}</option>
          </select>
        </div>

        <div class="w-44">
          <select v-model="filterEmploymentStatus" class="ui-select">
            <option value="">Semua Status</option>
            <option v-for="opt in employmentStatusOptions" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
          </select>
        </div>

        <div class="w-44">
          <select v-model="filterStatus" class="ui-select">
            <option value="1">Aktif (anggota periode)</option>
            <option value="0">Bukan anggota periode</option>
            <option value="">Semua (Aktif + Resign)</option>
          </select>
        </div>

        <BaseButton variant="ghost" class="px-3" title="Reset Filter" @click="resetFilters()">
          <i class="bx bx-filter-alt text-lg text-(--text-muted)"></i>
        </BaseButton>
      </div>
    </BaseCard>

    <!-- Loading -->
    <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
      <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
      <p class="text-(--text-muted)">Memuat data karyawan...</p>
    </div>

    <!-- Card Grid -->
    <div v-else-if="employees.length > 0" class="space-y-4">
      <div class="grid grid-cols-1 xl:grid-cols-2 gap-4">
        <div
          v-for="emp in employees"
          :key="emp.id"
          class="bg-(--bg-card) rounded-md border border-(--border-soft) p-4 hover:border-(--primary)/50 hover:shadow-md transition-all duration-300 group flex gap-4 relative"
        >
          <!-- Foto -->
          <div class="relative shrink-0 w-24 h-24 sm:w-28 sm:h-28">
            <div class="w-full h-full rounded-md border border-(--border-soft) overflow-hidden bg-(--bg-elevated) shadow-sm">
              <img v-if="emp.photo_url" :src="emp.photo_url" :alt="emp.name" class="w-full h-full object-cover">
              <div v-else class="w-full h-full flex items-center justify-center bg-(--primary)/10 text-(--primary) font-bold text-3xl">
                {{ getInitials(emp.name) }}
              </div>
            </div>
            <div
              class="absolute -top-2 -right-2 w-6 h-6 bg-(--bg-card) rounded-full flex items-center justify-center border-2 shadow-sm"
              :class="hasEnded(emp) ? 'border-red-500' : 'border-emerald-500'"
              :title="hasEnded(emp)
                ? `Sudah keluar${emp.employment_end_date ? ` (${emp.employment_end_date})` : ''}`
                : 'Masih bekerja'"
            >
              <i
                class="bx text-sm font-bold"
                :class="hasEnded(emp) ? 'bx-power-off text-red-500' : 'bx-check text-emerald-500'"
              ></i>
            </div>
          </div>

          <!-- Detail -->
          <div class="flex-grow flex flex-col justify-between min-w-0">
            <div>
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <h3 class="font-bold text-base text-(--text-main) leading-tight truncate">{{ emp.name }}</h3>
                  <div class="flex items-center gap-2 mt-1">
                    <span class="text-xs font-semibold px-2 py-0.5 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted)">{{ emp.employee_code || 'Tanpa kode' }}</span>
                    <span class="text-sm text-(--primary) font-medium truncate">{{ emp.position?.name || 'Tidak ada jabatan' }}</span>
                  </div>
                </div>
                <div class="shrink-0 flex items-center">
                  <BaseButton variant="secondary" size="sm" @click="viewEmployee(emp.id)">
                    <template #icon-left>
                      <i class="bx bx-show text-base"></i>
                    </template>
                    PROFILE
                  </BaseButton>
                </div>
              </div>

              <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 mt-3">
                <div class="flex items-center text-(--text-muted) text-sm min-w-0">
                  <i class="bx bx-envelope text-(--text-soft) mr-2 text-base"></i>
                  <span class="truncate">{{ emp.email || '-' }}</span>
                </div>
                <div class="flex items-center text-(--text-muted) text-sm min-w-0">
                  <i class="bx bx-phone text-(--text-soft) mr-2 text-base"></i>
                  <span class="truncate">{{ emp.phone || '-' }}</span>
                </div>
              </div>
            </div>

            <div class="mt-3 pt-3 border-t border-(--border-soft) flex items-center justify-between">
              <div class="flex items-center gap-2">
                <StatusBadge
                  :label="emp.employment_status_label"
                  :warna="emp.employment_status_warna"
                  class="px-2 py-0.5 text-[11px]"
                />
                <span
                  v-if="emp.employment_end_date"
                  class="text-[12px] text-(--text-soft) flex items-center gap-1"
                  :title="`Penempatan terakhir berakhir ${formatDate(emp.employment_end_date)}`"
                >
                  <i class="bx bx-log-out"></i> Keluar {{ formatDate(emp.employment_end_date) }}
                </span>
                <span v-else class="text-[12px] text-(--text-soft) flex items-center gap-1">
                  <i class="bx bx-time-five"></i> {{ calculateMasaKerja(emp.join_date) }}
                </span>
              </div>
              <span v-if="emp.department?.name" class="text-[12px] text-(--text-soft) truncate">{{ emp.department.name }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Pagination -->
      <BaseCard padding="p-4" class="border-(--border-soft) shadow-sm bg-(--bg-card)">
        <Pagination
          :current-page="pagination.current_page ?? 1"
          :total-pages="pagination.last_page ?? 1"
          :total="pagination.total ?? 0"
          :per-page="pagination.per_page ?? 15"
          @page-change="handlePageChange"
        />
      </BaseCard>
    </div>

    <!-- Empty State -->
    <div v-else class="bg-(--bg-card) rounded-md border border-(--border-soft) p-16 text-center shadow-sm">
      <div class="w-20 h-20 bg-(--primary)/5 rounded-full flex items-center justify-center mx-auto mb-4 text-(--primary)/40">
        <i class="bx bx-user-x text-4xl"></i>
      </div>
      <h3 class="text-lg font-semibold text-(--text-main)">Tidak ada data karyawan</h3>
      <p class="text-(--text-muted) mt-2 max-w-sm mx-auto">
        Tidak ada karyawan yang cocok dengan filter pada
        <span v-if="workBaseLabel" class="font-medium text-(--text-main)">{{ workBaseLabel }}</span>
        <span v-else>work base ini</span>.
      </p>
      <div class="mt-6 flex justify-center">
        <BaseButton variant="ghost" @click="resetFilters()">Reset Filter</BaseButton>
      </div>
    </div>
  </div>
</template>
