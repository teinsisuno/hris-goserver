<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`).
         Diletakkan paling atas tanpa syarat, mengikuti pola halaman Data Karyawan
         (`Pages/Admin/Employees/Karyawan/Index.vue`), supaya pitanya tetap tampil
         walau instance baru punya satu work base. -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Page Header -->
    <div class="sm:flex sm:justify-between sm:items-end border-b border-(--border-soft) pb-6">
      <div>
        <h1 class="text-xl font-semibold text-(--text-main)">Roster Shift Kerja</h1>
        <p class="text-xs text-(--text-muted) mt-1 flex items-center gap-2">
          <span class="inline-block w-2 h-2 rounded-full bg-emerald-500 animate-pulse"></span>
          Periode Roster: <span class="font-bold text-(--text-main)">25 {{ monthLabels[prevMonthIndex] }} {{ prevMonthYear }}</span> s/d <span class="font-bold text-(--text-main)">24 {{ monthLabels[selectedMonth - 1] }} {{ selectedYear }}</span>
        </p>
      </div>

      <!-- Header Actions & Filters -->
      <div class="flex flex-col sm:flex-row items-center gap-3 w-full sm:w-auto mt-4 sm:mt-0">
        <!-- Pengelolaan Pola Kerja — papan kanban karyawan per pola kerja untuk periode
             yang sedang dilihat. Ini jalur tulis roster (pola + jadwal harian ditulis
             ulang), jadi tombolnya memakai permission halaman roster, bukan permission
             master pola kerja. -->
        <BaseButton
          v-if="canOpenPatternBoard"
          variant="secondary"
          size="md"
          @click="openPatternBoard"
        >
          <template #icon-left>
            <i class="bx bx-grid-alt text-lg"></i>
          </template>
          Kelola WP
        </BaseButton>

        <!-- Month Select -->
        <div>
          <input
            type="month"
            v-model="monthFilter"
            @change="handleMonthChange"
            class="h-10 px-3 rounded-md bg-(--bg-card) border border-(--border-strong) text-sm text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
          />
        </div>

        <!-- Department Filter -->
        <div>
          <select
            v-model="departmentFilter"
            class="h-10 px-3 rounded-md bg-(--bg-card) border border-(--border-strong) text-sm text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
          >
            <option :value="null">Semua Departemen</option>
            <option v-for="dept in departments" :key="dept.id" :value="dept.id">{{ dept.name }}</option>
          </select>
        </div>
      </div>
    </div>

    <!-- Action Bar -->
    <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3 flex gap-3 items-center flex-wrap justify-between">
      <div class="flex items-center gap-2 border-r border-(--border-soft) pr-3">
        <button
          @click="!canCreateRoster ? null : (showImportModal = true)"
          :disabled="!canCreateRoster"
          class="h-10 px-4 font-semibold rounded-md flex items-center text-xs transition-colors"
          :class="!canCreateRoster ? 'bg-emerald-50/50 text-emerald-600/50 cursor-not-allowed dark:bg-emerald-500/5 dark:text-emerald-400/50' : 'bg-emerald-50 text-emerald-600 hover:bg-emerald-100 dark:bg-emerald-500/10 dark:text-emerald-400'"
        >
          Import Excel
        </button>

        <button
          @click="exportRoster"
          :disabled="exporting"
          class="h-10 px-4 font-semibold rounded-md flex items-center text-xs transition-colors bg-sky-50 text-sky-600 hover:bg-sky-100 disabled:opacity-50 dark:bg-sky-500/10 dark:text-sky-400"
        >
          <span v-if="exporting" class="inline-block w-4 h-4 border-2 border-sky-600 border-t-transparent rounded-full animate-spin mr-2"></span>
          {{ exporting ? 'Mengekspor...' : 'Export Excel' }}
        </button>

        <button
          @click="canUpdateRoster ? updateRosterCuti() : null"
          :disabled="!canUpdateRoster || updatingCuti"
          class="h-10 px-4 font-semibold rounded-md flex items-center text-xs transition-colors"
          :class="!canUpdateRoster || updatingCuti ? 'bg-amber-50/50 text-amber-600/50 cursor-not-allowed dark:bg-amber-500/5 dark:text-amber-400/50' : 'bg-amber-50 text-amber-600 hover:bg-amber-100 dark:bg-amber-500/10 dark:text-amber-400'"
        >
          <span v-if="updatingCuti" class="inline-block w-4 h-4 border-2 border-amber-600 border-t-transparent rounded-full animate-spin mr-2"></span>
          {{ updatingCuti ? 'Mengupdate...' : 'Update Cuti' }}
        </button>

      </div>

      <!-- Search Input -->
      <div class="flex-1 max-w-xs relative">
        <input
          type="text"
          v-model="searchQuery"
          placeholder="Cari nama atau NIK..."
          class="w-full h-10 pl-3 pr-4 rounded-md bg-(--bg-card) border border-(--border-strong) text-xs text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
        />
      </div>

      <!-- Legend dibangun dari master shift supaya kode & warmanya selalu cocok dengan sel.
           Sebelumnya kode di sini ditulis tetap (PG/SG/ML/L) dan tidak ada satu pun yang cocok
           dengan master shift (`P-R`, `S-R`, `P-F`, …). -->
      <div class="flex items-center gap-3 overflow-x-auto py-1 no-scrollbar text-xs">
        <div
          v-for="s in store.shifts"
          :key="s.id"
          class="flex items-center gap-1 bg-(--bg-elevated) px-2 py-1 rounded shrink-0"
        >
          <span
            class="w-4 h-4 rounded text-white flex items-center justify-center font-bold text-[8px]"
            :style="{ backgroundColor: s.color }"
          >{{ s.code }}</span>
          <span class="text-(--text-muted)">{{ s.name }}</span>
        </div>
      </div>
    </div>

    <!-- Main Schedule Table Card -->
    <div class="bg-(--bg-card) border border-(--border-soft) rounded-md overflow-hidden relative">
      <div class="overflow-x-auto scrollbar-thin max-h-[500px]">
        <table class="w-full border-collapse text-left text-xs table-fixed" :style="{ minWidth: (250 + (daysInMonthRange.length * 40)) + 'px' }">
          <thead class="bg-(--bg-elevated) border-b border-(--border-soft) sticky top-0 z-20">
            <tr>
              <th class="w-48 px-4 py-3 bg-(--bg-elevated) sticky left-0 z-30 shadow-[1px_0_0_0_rgba(0,0,0,0.05)] dark:shadow-[1px_0_0_0_rgba(255,255,255,0.05)]">
                Karyawan & Organisasi
              </th>
              
              <!-- Daily headers -->
              <th
                v-for="(day, idx) in daysInMonthRange"
                :key="idx"
                class="w-[40px] px-0 py-2 text-center border-r border-(--border-soft)/50"
              >
                <div class="flex flex-col items-center">
                  <span class="text-[9px] text-(--text-muted)" :class="{ 'text-red-500': day.dow === 0 }">
                    {{ dayNameAbbr[day.dow] }}
                  </span>
                  <span class="font-bold text-xs" :class="{ 'text-red-500': day.dow === 0 }">
                    {{ day.day }}
                  </span>
                </div>
              </th>
            </tr>
          </thead>

          <tbody class="divide-y divide-(--border-soft)">
            <tr v-if="filteredRoster.length === 0">
              <td :colspan="daysInMonthRange.length + 1" class="py-16 text-center text-(--text-muted)">
                Belum ada data roster untuk periode ini
              </td>
            </tr>

            <tr v-for="emp in filteredRoster" :key="emp.id" class="hover:bg-(--bg-elevated)/20 transition-colors group">
              <!-- Employee Sticky Column -->
              <td class="px-4 py-3 bg-(--bg-card) group-hover:bg-(--bg-elevated)/10 sticky left-0 z-10 shadow-[1px_0_0_0_rgba(0,0,0,0.05)] dark:shadow-[1px_0_0_0_rgba(255,255,255,0.05)] truncate">
                <div class="font-bold text-(--text-main)">{{ emp.name }}</div>
                <div class="text-[10px] text-(--text-muted) flex items-center gap-1 mt-0.5">
                  <span class="font-mono bg-(--bg-elevated) px-1 rounded">{{ emp.nik }}</span>
                  <span class="truncate">{{ emp.department }}</span>
                </div>
              </td>

              <!-- Daily Shift Cells -->
              <td
                v-for="(day, idx) in daysInMonthRange"
                :key="idx"
                @click="openOverrideModal(emp, day, idx)"
                class="px-0 py-1 text-center border-r border-(--border-soft)/30 transition-colors"
                :class="!canUpdateRoster ? 'cursor-default' : 'cursor-pointer hover:bg-(--primary-glow)/10'"
              >
                <div class="flex justify-center items-center h-8">
                  <span
                    v-if="emp.schedule[idx]"
                    class="w-[28px] h-[28px] rounded flex items-center justify-center font-bold text-[9px] shadow-sm"
                    :style="getShiftStyle(emp.schedule[idx])"
                  >
                    {{ emp.schedule[idx].external_code }}
                  </span>
                  <span v-else class="text-gray-300">-</span>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Table Footer Stats -->
      <div class="px-4 py-3 bg-(--bg-elevated)/20 border-t border-(--border-soft) flex items-center justify-between text-xs text-(--text-muted)">
        <div>
          Menampilkan <span class="font-bold text-(--text-main)">{{ filteredRoster.length }}</span> karyawan roster.
        </div>
      </div>
    </div>

    <!-- ====== IMPORT MODAL ====== -->
    <BaseModal
      :show="showImportModal"
      title="Import Roster Excel"
      size="md"
      :closeable="!importing"
      body-class="p-6 space-y-4"
      footer-class="px-6 py-4 border-t border-(--border-soft) flex justify-end gap-3"
      @close="closeImportModal"
    >
            <div>
              <h4 class="text-sm font-semibold text-(--text-main) mb-1">Format File</h4>
              <p class="text-xs text-(--text-muted)">
                Upload file Excel (.xlsx) format matriks roster. <strong>Baris 2</strong> header: NIP, WP, 1-31.
              </p>
              <button type="button" class="mt-1 text-xs text-(--primary) hover:underline" @click="downloadTemplate">
                Download template CSV
              </button>
            </div>

            <!-- Periode -->
            <div class="grid grid-cols-2 gap-4">
              <div>
                <label class="block text-sm font-medium text-(--text-main) mb-1">Bulan</label>
                <select
                  v-model.number="importMonth"
                  class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main)"
                >
                  <option v-for="(m, i) in monthLabels" :key="i" :value="i + 1">{{ m }}</option>
                </select>
              </div>
              <div>
                <label class="block text-sm font-medium text-(--text-main) mb-1">Tahun</label>
                <input
                  v-model.number="importYear"
                  type="number"
                  class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main)"
                  min="2020" max="2050"
                />
              </div>
            </div>

            <!-- Drop Zone -->
            <div
              class="border-2 border-dashed border-(--border-soft) rounded-md p-6 text-center cursor-pointer hover:border-(--primary)/50 hover:bg-(--primary)/5 transition-colors"
              :class="{ 'border-(--primary) bg-(--primary)/5': importDragOver }"
              @click="triggerImportInput"
              @dragover.prevent="importDragOver = true"
              @dragleave.prevent="importDragOver = false"
              @drop.prevent="handleImportDrop"
            >
              <input ref="importFileInput" type="file" accept=".xlsx,.csv" class="hidden" @change="handleImportFile" />
              <svg xmlns="http://www.w3.org/2000/svg" class="w-10 h-10 mx-auto mb-2 text-(--text-muted)" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                <polyline points="17 8 12 3 7 8" />
                <line x1="12" y1="3" x2="12" y2="15" />
              </svg>
              <p class="text-sm text-(--text-main)">
                Seret file ke sini, atau <span class="text-(--primary) font-medium">klik untuk pilih</span>
              </p>
              <p class="text-xs text-(--text-muted) mt-1">Format: .xlsx, .csv</p>
            </div>

            <!-- Selected File -->
            <div v-if="importFile" class="flex items-center gap-3 p-3 rounded-md bg-(--bg-elevated)">
              <svg xmlns="http://www.w3.org/2000/svg" class="w-5 h-5 text-(--primary) shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M14 2H6a2 2 0 0 0 2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 8z" />
                <polyline points="14 2 14 8 20 8" />
              </svg>
              <div class="flex-1 min-w-0">
                <p class="text-sm font-medium text-(--text-main) truncate">{{ importFile.name }}</p>
                <p class="text-xs text-(--text-muted)">{{ formatBytes(importFile.size) }}</p>
              </div>
              <button class="text-(--text-muted) hover:text-(--danger) transition-colors" @click="clearImportFile" :disabled="importing">
                <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <line x1="18" y1="6" x2="6" y2="18" />
                  <line x1="6" y1="6" x2="18" y2="18" />
                </svg>
              </button>
            </div>

            <!-- Import Result -->
            <div
              v-if="importResult"
              class="p-3 rounded-md text-sm"
              :class="importResult.success ? 'bg-green-50 border border-green-200 text-green-700' : 'bg-red-50 border border-red-200 text-red-700'"
            >
              <p class="font-medium">{{ importResult.message }}</p>
              <p v-if="importResult.inserted !== undefined" class="mt-1 text-xs opacity-80">
                {{ importResult.inserted }} baru, {{ importResult.updated }} diperbarui
              </p>
              <div v-if="importResult.errors && importResult.errors.length" class="mt-2 max-h-32 overflow-y-auto">
                <p class="text-xs font-medium mb-1">Peringatan ({{ importResult.errors.length }}):</p>
                <p v-for="(err, ei) in importResult.errors.slice(0, 5)" :key="ei" class="text-xs opacity-70">— {{ err }}</p>
                <p v-if="importResult.errors.length > 5" class="text-xs opacity-50">...dan {{ importResult.errors.length - 5 }} lainnya</p>
              </div>
            </div>

      <template #footer>
        <button
          class="px-4 py-2 text-sm font-medium rounded-md border border-(--border-soft) text-(--text-main) hover:bg-(--bg-elevated) transition-colors"
          @click="closeImportModal"
          :disabled="importing"
        >Batal</button>
        <button
          class="px-4 py-2 text-sm font-medium rounded-md bg-(--primary) text-white hover:bg-(--primary-hover) transition-colors flex items-center gap-2"
          :disabled="!importFile || !importMonth || !importYear || importing"
          @click="handleImport"
        >
          <span v-if="importing" class="inline-block w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin"></span>
          {{ importing ? 'Mengimport...' : 'Upload & Import' }}
        </button>
      </template>
    </BaseModal>

    <!-- Overlay Loading (full screen) -->
    <Transition
      enter-active-class="transition duration-300 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="importing"
        class="fixed inset-0 z-50 bg-gray-900/70 backdrop-blur-sm flex items-center justify-center"
      >
        <div class="bg-(--bg-card) rounded-xl p-8 shadow-2xl flex flex-col items-center gap-4">
          <span class="inline-block w-12 h-12 border-4 border-(--primary) border-t-transparent rounded-full animate-spin"></span>
          <p class="text-sm font-semibold text-(--text-main)">Sedang mengimport data...</p>
          <p class="text-xs text-(--text-muted)">Memproses file roster, mohon tunggu sebentar</p>
        </div>
      </div>
    </Transition>

    <!-- Override Shift Cell Modal -->
    <BaseModal :show="showModal" title="Update Jadwal Kerja" size="sm" @close="showModal = false">
      <div class="space-y-4" v-if="editingCell">
        <div class="bg-(--bg-elevated)/50 p-3 rounded-md border border-(--border-soft)">
          <div class="font-bold text-sm text-(--text-main)">{{ editingCell.employeeName }}</div>
          <div class="text-xs text-(--text-muted) mt-0.5">NIK: {{ editingCell.employeeNik }}</div>
          <div class="text-xs font-semibold text-(--primary) mt-1">
            {{ formatDateLabel(editingCell.date) }}
          </div>
        </div>

        <div>
          <label class="block text-xs font-semibold text-(--text-main) mb-2">Pilih Shift Pengganti</label>

          <p
            v-if="editingCell.workPatternId === null"
            class="text-[10px] text-amber-600 mb-2"
          >
            Karyawan ini belum punya baris jadwal pada periode tersebut, jadi pola kerjanya belum
            diketahui — semua shift aktif ditampilkan.
          </p>

          <div class="grid grid-cols-2 gap-2">
            <button
              v-for="s in availableShifts"
              :key="s.id"
              @click="applyOverride(s)"
              class="flex flex-col items-center justify-center p-3 rounded-md border border-(--border-soft) hover:border-(--primary) hover:bg-(--primary-glow)/5 transition-all text-center"
            >
              <span class="w-6 h-6 rounded flex items-center justify-center text-[10px] font-bold text-white shadow-sm" :style="{ backgroundColor: s.color }">
                {{ s.code }}
              </span>
              <span class="text-[10px] font-bold text-(--text-main) mt-1.5">{{ s.name }}</span>
            </button>

            <div
              v-if="availableShifts.length === 0"
              class="col-span-2 text-center py-4 text-xs text-(--text-muted) italic"
            >
              Tidak ada shift yang cocok untuk pola kerja karyawan ini.
            </div>

            <button
              @click="applyOverride({ code: 'L', name: 'Libur', is_off: true })"
              class="flex flex-col items-center justify-center p-3 rounded-md border-2 border-rose-100 bg-rose-50/40 hover:bg-rose-50 hover:border-rose-300 transition-all col-span-2 text-center"
            >
              <span class="w-6 h-6 rounded flex items-center justify-center text-[10px] font-bold text-white bg-rose-500 shadow-sm">
                L
              </span>
              <span class="text-[10px] font-bold text-rose-700 mt-1.5">LIBUR (OFF DAY)</span>
            </button>
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showModal = false" class="w-full">Batal</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useScheduleStore } from '../../../../Stores/schedule'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { usePermissionStore } from '../../../../Stores/permission'
import { useApi } from '../../../../composables/useApi'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import PageTabs from '../../../../Components/PageTabs.vue'

const store = useScheduleStore()
const router = useRouter()
const permission = usePermissionStore()
const canCreateRoster = computed(() => permission.canCreate('rosters'))
const canUpdateRoster = computed(() => permission.canUpdate('rosters'))

// Tombol "Kelola WP" menuju halaman Pengelolaan Pola Kerja — halaman yang bisa dibaca
// siapa pun yang boleh melihat roster, tetapi hanya bisa ditulis dengan `manage rosters`
// (ditegakkan lagi di halaman itu dan di endpoint-nya).
const canOpenPatternBoard = computed(() => permission.canUpdate('rosters'))

// Periode awal mengikuti bulan berjalan. Sebelumnya ditulis tetap '2026-06', sehingga halaman
// selalu membuka Juni 2026 apa pun tanggal hari ini.
const now = new Date()
const monthFilter = ref(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`)
const selectedYear = ref(now.getFullYear())
const selectedMonth = ref(now.getMonth() + 1)

// ─── Konteks work_base ───────────────────────
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti pola Daftar Karyawan
// (Pages/Admin/Employees/Karyawan/Index.vue). `ready` menahan daftar tab sampai work
// base selesai dimuat, supaya PageTabs tidak menormalkan URL ke daftar yang belum lengkap.
const route = useRoute()
const workBase = useWorkBaseStore()
const ready = ref(false)

const tabs = computed(() => {
  if (!ready.value) return []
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

/**
 * Buka papan Pengelolaan Pola Kerja pada buku kerja **dan** periode yang sedang dilihat.
 *
 * Periodenya ikut dikirim karena papan itu jalur tulis: kalau ia membuka bulan lain,
 * kartu yang digeser akan menulis jadwal di periode yang tidak sedang ditatap HR.
 */
function openPatternBoard() {
  router.push({
    name: 'schedule.work-pattern-assignments',
    query: { ...route.query, period: monthFilter.value },
  })
}

// Penjaga agar halaman tidak meminta data dua kali saat pertama dimuat: URL selalu
// dinormalkan ke tab pertama, dan itu terlihat seperti perpindahan tab.
let lastFetched = null

function reload(force = false) {
  const signature = `${selectedYear.value}-${selectedMonth.value}-${activeWorkBaseId.value ?? 'all'}`
  if (!force && signature === lastFetched) return
  lastFetched = signature
  return store.fetchRosterForPeriod(selectedYear.value, selectedMonth.value, activeWorkBaseId.value)
}

onMounted(async () => {
  store.fetchShifts()

  await workBase.fetch()
  ready.value = true
  reload(true)

  try {
    const { get } = useApi()
    const res = await get('/api/organization/departments/options')
    departments.value = res.data || []
  } catch (error) {
    console.error('Failed to fetch departments', error)
  }
})

watch([selectedYear, selectedMonth, activeWorkBaseId], () => {
  if (ready.value) reload()
})

const searchQuery = ref('')
const departmentFilter = ref(null)

const showModal = ref(false)
const editingCell = ref(null)

// Shift yang boleh dipilih untuk sel yang sedang dibuka: milik pola kerja karyawan itu, ditambah
// shift lintas-pola (`work_pattern_id === null`, artinya berlaku untuk semua pola). Aturannya
// sama dengan penyaring di halaman Pola Kerja. Sebelumnya seluruh master shift ditampilkan,
// sehingga shift dari pola kerja lain bisa terpilih untuk karyawan ini.
const availableShifts = computed(() => {
  const patternId = editingCell.value?.workPatternId ?? null

  return store.shifts.filter((s) => {
    if (!s.is_active || s.is_dayoff) return false
    if (patternId === null) return true
    return s.work_pattern_id === patternId || s.work_pattern_id === null
  })
})

// ─── Import State ────────────────────────────
const showImportModal = ref(false)
const importFileInput = ref(null)
const importFile = ref(null)
const importDragOver = ref(false)
const importMonth = ref(new Date().getMonth() + 1)
const importYear = ref(new Date().getFullYear())
const importing = ref(false)
const importResult = ref(null)

// ─── Update Cuti State ───────────────────────
const updatingCuti = ref(false)
const exporting = ref(false)

const monthLabels = [
  'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
  'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'
]
const dayNameAbbr = ['Mg', 'Sn', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']

const departments = ref([])

const prevMonthIndex = computed(() => {
  return selectedMonth.value === 1 ? 11 : selectedMonth.value - 2
})

const prevMonthYear = computed(() => {
  return selectedMonth.value === 1 ? selectedYear.value - 1 : selectedYear.value
})

const daysInMonthRange = computed(() => {
  return store.getDaysInMonthRange(selectedYear.value, selectedMonth.value)
})

const rosterList = computed(() => {
  return store.getRosterForPeriod(selectedYear.value, selectedMonth.value, activeWorkBaseId.value)
})

const filteredRoster = computed(() => {
  return rosterList.value.filter(emp => {
    const matchesSearch = String(emp.name || '').toLowerCase().includes(searchQuery.value.toLowerCase()) || 
                          String(emp.nik || '').toLowerCase().includes(searchQuery.value.toLowerCase())
    const matchesDept = !departmentFilter.value || emp.department_id === departmentFilter.value
    return matchesSearch && matchesDept
  })
})

function handleMonthChange() {
  if (!monthFilter.value) return
  const [y, m] = monthFilter.value.split('-')
  selectedYear.value = parseInt(y)
  selectedMonth.value = parseInt(m)
}

function getShiftStyle(scheduleDay) {
  if (scheduleDay.is_off) {
    return { backgroundColor: '#ef4444', color: '#ffffff' } // red
  }
  // Lookup shift in store to get color
  const shift = store.shifts.find(s => s.id === scheduleDay.shift_id)
  return {
    backgroundColor: shift ? shift.color : '#64748b',
    color: '#ffffff'
  }
}

function openOverrideModal(employee, dayInfo, dayIndex) {
  if (!canUpdateRoster.value) return

  const cell = employee.schedule[dayIndex]

  editingCell.value = {
    employeeId: employee.id,
    employeeName: employee.name,
    employeeNik: employee.nik,
    date: dayInfo.date,
    dayIndex,
    currentShift: cell,
    // Pola kerja hari itu bila barisnya ada; kalau selnya kosong, pakai pola karyawan pada
    // periode tersebut. Inilah yang menyaring pilihan shift di dialog ini.
    workPatternId: cell?.work_pattern_id ?? employee.work_pattern_id ?? null,
  }
  showModal.value = true
}

async function applyOverride(newShift) {
  if (!editingCell.value) return
  
  const d = editingCell.value.date
  const dateStr = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

  const payload = {
    employee_id: editingCell.value.employeeId,
    date: dateStr,
    shift_id: newShift.id || null,
    is_off: !!newShift.is_off,
    work_base_id: activeWorkBaseId.value || null,
  }

  try {
    await store.overrideRosterCell(payload)
    // Refresh data dari server — lebih reliable daripada local patch
    await reload(true)
  } catch (error) {
    alert('Gagal mengupdate jadwal: ' + (error.message || 'Unknown error'))
  }
  
  showModal.value = false
  editingCell.value = null
}

function formatDateLabel(date) {
  return date.toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
}

// ─── Import Functions ────────────────────────
function closeImportModal() {
  if (importing.value) return
  showImportModal.value = false
  importFile.value = null
  importResult.value = null
}

function triggerImportInput() {
  importFileInput.value?.click()
}

function handleImportDrop(e) {
  importDragOver.value = false
  const file = e.dataTransfer.files[0]
  if (file) { importFile.value = file; importResult.value = null }
}

function handleImportFile(e) {
  const file = e.target.files[0]
  if (file) { importFile.value = file; importResult.value = null }
}

function clearImportFile() {
  importFile.value = null
  importResult.value = null
  if (importFileInput.value) importFileInput.value.value = ''
}

async function handleImport() {
  if (!importFile.value) return
  if (!activeWorkBaseId.value) {
    importResult.value = { success: false, message: 'Pilih work base terlebih dahulu.' }
    return
  }

  importing.value = true
  importResult.value = null

  try {
    const formData = new FormData()
    formData.append('file', importFile.value)
    formData.append('month', importMonth.value)
    formData.append('year', importYear.value)
    // Importer hanya menerima karyawan di daftar Karyawan Periode buku ini (S15).
    if (activeWorkBaseId.value) formData.append('work_base_id', activeWorkBaseId.value)

    const { post } = useApi()
    const response = await post('/api/schedule/roster/import', formData)

    importResult.value = {
      success: true,
      message: response.message || 'Import berhasil!',
      inserted: response.inserted,
      updated: response.updated,
      errors: response.errors || [],
    }

    // Refresh data
    await reload(true)
  } catch (err) {
    importResult.value = {
      success: false,
      message: err.message || 'Gagal mengimport file.',
    }
  } finally {
    importing.value = false
  }
}

function formatBytes(bytes) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1048576).toFixed(1) + ' MB'
}

async function downloadTemplate() {
  const params = new URLSearchParams({
    year: importYear.value,
    month: importMonth.value,
  })
  const token = localStorage.getItem('token')
  try {
    const base = import.meta.env.VITE_API_URL || ''
    const res = await fetch(`${base}/api/schedule/roster/import/template?${params.toString()}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!res.ok) throw new Error('Template gagal diunduh.')
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `template-roster-${importYear.value}-${String(importMonth.value).padStart(2, '0')}.csv`
    link.click()
    URL.revokeObjectURL(url)
  } catch (error) {
    alert(error.message || 'Template gagal diunduh.')
  }
}

// ─── Export Excel ────────────────────────────
async function exportRoster() {
  if (exporting.value) return
  exporting.value = true
  try {
    const params = new URLSearchParams({
      year: selectedYear.value,
      month: selectedMonth.value,
    })
    if (activeWorkBaseId.value) params.set('work_base_id', activeWorkBaseId.value)
    const token = localStorage.getItem('token')
    const base = import.meta.env.VITE_API_URL || ''
    const res = await fetch(`${base}/api/schedule/roster/export?${params.toString()}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!res.ok) {
      let msg = 'Gagal mengekspor jadwal.'
      try {
        const data = await res.json()
        if (data.message) msg = data.message
      } catch {}
      throw new Error(msg)
    }
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    const disposition = res.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^"]+)"?/)
    link.download = match?.[1] || `Jadwal ${monthLabels[selectedMonth.value - 1]} ${selectedYear.value}.xlsx`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    alert(error.message || 'Gagal mengekspor jadwal.')
  } finally {
    exporting.value = false
  }
}

// ─── Update Cuti ─────────────────────────────
async function updateRosterCuti() {
  if (!confirm(`Update cuti untuk periode ${monthLabels[prevMonthIndex.value]} ${prevMonthYear.value} s/d ${monthLabels[selectedMonth.value - 1]} ${selectedYear.value}?`)) return

  updatingCuti.value = true

  try {
    const { post } = useApi()
    const response = await post('/api/schedule/roster/update-cuti', {
      year: selectedYear.value,
      month: selectedMonth.value,
      work_base_id: activeWorkBaseId.value || null,
    })

    alert(response.message || 'Update cuti berhasil!')
    await reload(true)
  } catch (error) {
    alert('Gagal update cuti: ' + (error.message || 'Unknown error'))
  } finally {
    updatingCuti.value = false
  }
}
</script>
