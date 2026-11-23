<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useScheduleStore } from '../../../../Stores/schedule'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'
import BaseButton from '../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import PageTabs from '../../../../Components/PageTabs.vue'
import PatternColumn from './Components/PatternColumn.vue'

/**
 * Pengelolaan Pola Kerja — papan kanban karyawan per pola kerja.
 *
 * Sumber kebenarannya **tabel `sch_employee_shift_rosters`**: pola seorang karyawan adalah
 * `work_pattern_id` pada baris roster-nya di periode terpilih, bukan tabel penugasan
 * tersendiri. Karena itu memindahkan kartu berarti menulis ulang baris roster karyawan
 * tersebut di periode itu — `work_pattern_id` + `work_pattern_type` diganti, sedangkan
 * **sel hariannya dikosongkan** (`shift_id`, `shift_code`, `external_code`) karena jadwal
 * pola barunya belum ada (keputusan pemilik produk 14 Okt 2026). Jadwalnya menyusul lewat
 * halaman Generate/Import; sampai itu dijalankan, sel di grid roster tampil kosong.
 *
 * Menggeser kartu hanya menyiapkan perubahan; database baru tersentuh setelah menekan
 * Simpan dan menyetujui konfirmasi yang menyebutkan cakupannya (work base, jumlah
 * karyawan, periode) — operasi massal yang salah tidak boleh berjalan diam-diam.
 */
const route = useRoute()
const router = useRouter()
const store = useScheduleStore()
const workBase = useWorkBaseStore()
const notification = useNotificationStore()
const permission = usePermissionStore()
const auth = useAuth()
const { get, post } = useApi()

// ─── Konteks work_base ───────────────────────
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti halaman Roster & Data
// Karyawan. `ready` menahan daftar tab sampai work base selesai dimuat, supaya
// PageTabs tidak menormalkan URL ke daftar yang belum lengkap.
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

// ─── Periode ─────────────────────────────────
// Periode roster = cut-off 25 s/d 24 bulan berikutnya. Yang ditulis hanya baris di
// dalam periode ini — dan salah periode berarti salah tulis — jadi periodenya
// ditampilkan di kepala halaman, disebut lagi di konfirmasi, dan bisa dibawa dari
// halaman Roster lewat `?period=YYYY-MM`.
const now = new Date()
const defaultPeriod = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`

const queryPeriod = computed(() => {
  const raw = route.query.period
  const value = Array.isArray(raw) ? raw[0] : raw
  return /^\d{4}-\d{2}$/.test(value ?? '') ? value : null
})

const monthFilter = ref(queryPeriod.value ?? defaultPeriod)

const selectedYear = computed(() => Number(monthFilter.value?.split('-')[0]) || now.getFullYear())
const selectedMonth = computed(() => Number(monthFilter.value?.split('-')[1]) || now.getMonth() + 1)

const period = ref(null)

const periodLabel = computed(() => {
  if (!period.value) return ''
  return `${formatDate(period.value.start)} – ${formatDate(period.value.end)}`
})

function formatDate(value) {
  if (!value) return '-'
  const date = new Date(`${String(value).slice(0, 10)}T00:00:00`)
  return date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

// ─── Papan ───────────────────────────────────
const employees = ref([])
const loading = ref(false)
const saving = ref(false)
const search = ref('')
const selectedIds = ref(new Set())
const bulkTarget = ref('')
const draggedId = ref(null)
const showConfirm = ref(false)

// Hanya berisi penyimpangan dari data server: { [employeeId]: patternId }.
const localAssignment = ref({})

const canEdit = computed(() => !auth.isReadOnly && permission.can('manage rosters'))

const patternList = computed(() =>
  store.workPatterns.filter((pattern) => pattern.is_active !== false && pattern.is_active !== 0)
)

/**
 * Kolom papan: satu kolom penampung + satu kolom per pola kerja aktif.
 *
 * Semua pola aktif ditampilkan walau kosong — papan ini juga alat untuk melihat pola mana
 * yang belum dipakai. Siklus pola tidak dibutuhkan di sini (perpindahan pola tidak
 * membangun jadwal harian), jadi semua kolom pola bisa menerima kartu.
 */
const columns = computed(() => [
  {
    key: 'unplaced',
    id: null,
    code: null,
    name: 'Tanpa Pola',
    isUnplaced: true,
  },
  ...patternList.value.map((pattern) => ({
    key: String(pattern.id),
    id: pattern.id,
    code: pattern.code,
    name: pattern.name,
    employeeType: pattern.employee_type,
    isUnplaced: false,
  })),
])

const currentKeyOf = (employee) =>
  employee.work_pattern_id == null ? 'unplaced' : String(employee.work_pattern_id)

const effectiveKey = (employee) => {
  const override = localAssignment.value[employee.id]
  return override == null ? currentKeyOf(employee) : String(override)
}

const visibleEmployees = computed(() => {
  const term = search.value.trim().toLowerCase()
  if (term === '') return employees.value

  return employees.value.filter((employee) =>
    [employee.name, employee.employee_code, employee.department]
      .some((field) => (field ?? '').toLowerCase().includes(term))
  )
})

const isSearching = computed(() => search.value.trim() !== '')

const employeesByColumn = computed(() => {
  const grouped = {}
  for (const column of columns.value) grouped[column.key] = []

  for (const employee of visibleEmployees.value) {
    const key = effectiveKey(employee)
    if (!grouped[key]) grouped[key] = []
    grouped[key].push(employee)
  }

  return grouped
})

const allVisibleSelected = computed(() =>
  visibleEmployees.value.length > 0
  && visibleEmployees.value.every((employee) => selectedIds.value.has(employee.id))
)

const partlyVisibleSelected = computed(() =>
  !allVisibleSelected.value && selectedIds.value.size > 0
)

const pendingChanges = computed(() =>
  employees.value
    .filter((employee) => effectiveKey(employee) !== currentKeyOf(employee))
    .map((employee) => ({
      employee,
      from: currentKeyOf(employee),
      to: effectiveKey(employee),
    }))
)

const hasChanges = computed(() => pendingChanges.value.length > 0)

const columnLabel = (key) => {
  if (key === 'unplaced') return 'Tanpa Pola'
  const column = columns.value.find((item) => item.key === key)
  return column ? `${column.code} — ${column.name}` : key
}

// Diringkas per tujuan, bukan daftar nama: pesan konfirmasi dirender dalam satu
// paragraf, jadi daftar panjang hanya akan jadi satu baris yang sulit dibaca.
// Cakupan (work base + periode) disebut lebih dulu — inilah yang dikerjakan operasi ini.
const confirmMessage = computed(() => {
  const changes = pendingChanges.value
  if (!changes.length) return ''

  const perTarget = {}
  for (const change of changes) {
    perTarget[change.to] = (perTarget[change.to] || 0) + 1
  }

  const parts = Object.entries(perTarget).map(([key, count]) => `${count} ke ${columnLabel(key)}`)

  const scope = [
    activeKey.value || 'semua work base',
    `${periodLabel.value}`,
  ].filter(Boolean).join(' · ')

  return `Pola kerja ${changes.length} karyawan akan diubah — ${parts.join(', ')}. `
    + `Seluruh baris jadwal mereka pada periode ${scope} berganti pola dan sel hariannya dikosongkan `
    + '(hari yang bertanda cuti dipertahankan). Jadwal hariannya diisi lagi lewat Generate/Import. Lanjutkan?'
})

// ─── API ─────────────────────────────────────

async function fetchBoard() {
  loading.value = true
  try {
    const params = new URLSearchParams({
      year: String(selectedYear.value),
      month: String(selectedMonth.value),
    })
    if (activeWorkBaseId.value) params.set('work_base_id', String(activeWorkBaseId.value))

    const res = await get(`/api/schedule/work-pattern-assignments?${params.toString()}`)
    employees.value = res.data?.employees || []
    period.value = res.data?.period || null
    localAssignment.value = {}
    selectedIds.value = new Set()
    bulkTarget.value = ''
  } catch (e) {
    employees.value = []
    period.value = null
    notification.addNotification(e.message || 'Gagal memuat papan pola kerja.', 'error')
  } finally {
    loading.value = false
  }
}

// Penjaga agar papan tidak diminta dua kali saat pertama dimuat: URL selalu
// dinormalkan ke tab pertama, dan itu terlihat seperti perpindahan tab.
let lastFetched = null

function reload(force = false) {
  const signature = `${selectedYear.value}-${selectedMonth.value}-${activeWorkBaseId.value ?? 'all'}`
  if (!force && signature === lastFetched) return
  lastFetched = signature
  return fetchBoard()
}

onMounted(async () => {
  store.fetchWorkPatterns()

  await workBase.fetch()
  ready.value = true
  await reload(true)
})

watch([selectedYear, selectedMonth, activeWorkBaseId], () => {
  if (ready.value) reload()
})

// Periode ikut hidup di alamat halaman supaya muat ulang dan tautan yang dibagikan
// menampilkan periode yang sama (pola yang sama dengan tab work_base).
watch(monthFilter, (value) => {
  if (value && value !== queryPeriod.value) {
    router.replace({ query: { ...route.query, period: value } })
  }
})

// ─── Pemilihan banyak ────────────────────────

function toggleOne(employeeId) {
  const next = new Set(selectedIds.value)
  next.has(employeeId) ? next.delete(employeeId) : next.add(employeeId)
  selectedIds.value = next
}

/** Memilih/membatalkan seluruh kartu yang **sedang tampak** (hasil pencarian ikut). */
function toggleAllVisible() {
  selectedIds.value = allVisibleSelected.value
    ? new Set()
    : new Set(visibleEmployees.value.map((employee) => employee.id))
}

function toggleColumn(columnKey) {
  const inColumn = employeesByColumn.value[columnKey] || []
  if (inColumn.length === 0) return

  const next = new Set(selectedIds.value)
  const allInColumn = inColumn.every((employee) => next.has(employee.id))

  for (const employee of inColumn) {
    allInColumn ? next.delete(employee.id) : next.add(employee.id)
  }

  selectedIds.value = next
}

function clearSelection() {
  selectedIds.value = new Set()
}

/**
 * Menyiapkan perpindahan seluruh kartu terpilih ke satu kolom.
 *
 * Hanya menyentuh `localAssignment` — sama seperti menggeser kartu, perubahan baru
 * benar-benar tersimpan setelah menekan Simpan.
 */
function applyBulkMove() {
  if (!bulkTarget.value || selectedIds.value.size === 0) return

  const next = { ...localAssignment.value }
  let moved = 0

  for (const employee of employees.value) {
    if (!selectedIds.value.has(employee.id)) continue

    if (bulkTarget.value === currentKeyOf(employee)) {
      delete next[employee.id]
    } else {
      next[employee.id] = Number(bulkTarget.value)
    }

    moved++
  }

  localAssignment.value = next
  clearSelection()

  notification.addNotification(
    `${moved} karyawan disiapkan pindah ke ${columnLabel(bulkTarget.value)}. Tekan Simpan untuk menyimpan.`,
    'info'
  )
}

// ─── Geser & staging ─────────────────────────

function onDragStart(employeeId) {
  draggedId.value = employeeId
}

function onDrop(columnKey) {
  const employeeId = draggedId.value
  draggedId.value = null

  if (!employeeId || !canEdit.value) return

  // Kolom "Tanpa Pola" bukan tujuan: menulis "tanpa pola" berarti menghapus pola
  // karyawannya, dan itu bukan urusan papan ini.
  if (columnKey === 'unplaced') {
    notification.addNotification(
      'Kolom "Tanpa Pola" bukan tujuan — pindahkan kartu ke salah satu kolom pola kerja.',
      'warning'
    )
    return
  }

  const employee = employees.value.find((item) => item.id === employeeId)
  if (!employee) return

  if (columnKey === currentKeyOf(employee)) {
    delete localAssignment.value[employeeId]
    return
  }

  localAssignment.value = { ...localAssignment.value, [employeeId]: Number(columnKey) }
}

function cancelChanges() {
  localAssignment.value = {}
  clearSelection()
  notification.addNotification('Perubahan pola kerja dibatalkan.', 'info')
}

// ─── Simpan ──────────────────────────────────

function askSave() {
  if (!hasChanges.value) return
  showConfirm.value = true
}

async function saveChanges() {
  saving.value = true
  try {
    const assignments = pendingChanges.value
      .filter((change) => change.to !== 'unplaced')
      .map((change) => ({
        employee_id: change.employee.id,
        work_pattern_id: Number(change.to),
      }))

    if (assignments.length === 0) {
      showConfirm.value = false
      return
    }

    const res = await post('/api/schedule/work-pattern-assignments', {
      year: selectedYear.value,
      month: selectedMonth.value,
      // Buku yang dipegang ikut dikirim: server memeriksa keanggotaan periode di buku
      // yang sama dengan yang ditampilkan papan (S15).
      work_base_id: activeWorkBaseId.value || undefined,
      assignments,
    })

    notification.addNotification(res.message || 'Pola kerja disimpan.', 'success')
    showConfirm.value = false
    await reload(true)
  } catch (e) {
    notification.addNotification(e.message || 'Gagal menyimpan pola kerja.', 'error')
  } finally {
    saving.value = false
  }
}

function goToRoster() {
  router.push({ name: 'schedule.roster' })
}
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Judul + aksi. Tombol Simpan berdiri di sini karena seluruh papan adalah satu
         perubahan yang disimpan sekaligus. -->
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Pengelolaan Pola Kerja</h1>
        <p class="ui-page-sub">
          Kelompokkan karyawan per pola kerja. Pola tersimpan pada baris roster periode
          <span v-if="periodLabel" class="font-medium text-(--text-main)">{{ periodLabel }}</span>
          <span v-else>terpilih</span>.
        </p>
      </div>

      <div class="ui-toolbar">
        <input
          v-model="monthFilter"
          type="month"
          class="ui-input w-40"
          aria-label="Periode roster"
        >

        <BaseButton variant="ghost" @click="goToRoster">
          <template #icon-left>
            <i class="bx bx-left-arrow-alt text-lg"></i>
          </template>
          Kembali ke Roster
        </BaseButton>

        <BaseButton v-if="canEdit && hasChanges" variant="ghost" :disabled="saving" @click="cancelChanges">
          Batalkan
        </BaseButton>

        <BaseButton
          v-if="canEdit"
          variant="primary"
          :disabled="!hasChanges"
          :loading="saving"
          @click="askSave"
        >
          <template #icon-left>
            <i class="bx bx-save text-lg"></i>
          </template>
          Simpan{{ hasChanges ? ` (${pendingChanges.length})` : '' }}
        </BaseButton>
      </div>
    </div>

    <!-- Toolbar papan -->
    <div class="flex flex-wrap items-center gap-3">
      <div class="relative w-full sm:w-72">
        <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <i class="bx bx-search text-lg"></i>
        </div>
        <input
          v-model="search"
          type="text"
          class="ui-input ui-input-icon"
          placeholder="Cari nama, NIK, atau bagian..."
        >
      </div>

      <label v-if="canEdit" class="flex items-center gap-2 text-sm text-(--text-main)">
        <input
          type="checkbox"
          class="ui-checkbox"
          :checked="allVisibleSelected"
          :indeterminate="partlyVisibleSelected"
          @change="toggleAllVisible"
        >
        Pilih semua ({{ visibleEmployees.length }})
      </label>

      <span v-if="isSearching" class="text-xs text-(--text-muted)">
        Menampilkan {{ visibleEmployees.length }} dari {{ employees.length }} karyawan
      </span>

      <div v-if="canEdit && selectedIds.size > 0" class="flex flex-wrap items-center gap-3">
        <span class="text-sm font-medium text-(--primary)">
          {{ selectedIds.size }} dipilih
        </span>

        <select v-model="bulkTarget" class="ui-select w-56">
          <option value="" disabled>Pindahkan ke...</option>
          <option
            v-for="column in columns.filter((item) => !item.isUnplaced)"
            :key="column.key"
            :value="column.key"
          >
            {{ columnLabel(column.key) }}
          </option>
        </select>

        <BaseButton :disabled="!bulkTarget" @click="applyBulkMove">
          <template #icon-left>
            <i class="bx bx-move text-lg"></i>
          </template>
          Pindahkan
        </BaseButton>

        <BaseButton variant="ghost" @click="clearSelection">
          Kosongkan Pilihan
        </BaseButton>
      </div>
    </div>

    <p class="text-xs text-(--text-muted)">
      Geser kartu, atau centang beberapa lalu pindahkan sekaligus. Perubahan baru tersimpan setelah menekan
      <span class="font-medium text-(--text-main)">Simpan</span> dan menyetujui konfirmasinya.
      <span class="block mt-0.5 text-(--text-soft)">
        Menyimpan berarti mengganti pola karyawan itu di seluruh baris roster periode terpilih; sel
        hariannya dikosongkan dan diisi lagi lewat Generate/Import. Kolom "Tanpa Pola" hanya penampung —
        karyawan di sana belum punya baris jadwal pada periode ini.
      </span>
    </p>

    <!-- Memuat -->
    <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
      <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
      <p class="text-(--text-muted)">Memuat papan pola kerja...</p>
    </div>

    <!-- Papan -->
    <div v-else class="flex gap-3 overflow-x-auto pb-2">
      <PatternColumn
        v-for="column in columns"
        :key="column.key"
        :column="column"
        :employees="employeesByColumn[column.key] || []"
        :draggable="canEdit"
        :dragging="draggedId !== null"
        :selectable="canEdit"
        :selected-ids="selectedIds"
        :filtered="isSearching"
        @dragstart="onDragStart"
        @drop="onDrop"
        @toggle="toggleOne"
        @toggle-all="toggleColumn"
      />
    </div>

    <ConfirmDialog
      :show="showConfirm"
      title="Simpan Pola Kerja"
      :message="confirmMessage"
      confirm-text="Ya, Simpan"
      cancel-text="Batal"
      :loading="saving"
      @confirm="saveChanges"
      @cancel="showConfirm = false"
    />
  </div>
</template>
