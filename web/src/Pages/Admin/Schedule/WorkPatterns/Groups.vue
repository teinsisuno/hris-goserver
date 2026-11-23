<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import BaseButton from '../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import PageTabs from '../../../../Components/PageTabs.vue'
import PatternColumn from './Components/PatternColumn.vue'

/**
 * Group Pola Kerja — papan kanban karyawan per pola kerja.
 *
 * Kolomnya **pola kerja aktif** (`sch_work_patterns`), bukan tabel grup: menambah
 * pola langsung menambah kolom, dan grup sistem (`employee_group_masters` dengan
 * `work_pattern_id` terisi) baru dibuat server saat ada karyawan yang ditarik.
 *
 * Ini penugasan **tanpa periode**: group berlaku lintas periode, dan yang ditulis
 * hanyalah keanggotaan group — bukan baris roster. Jadwal harian tetap diisi lewat
 * Generate/Import. Halaman "Pengelolaan Pola Kerja" (turunan baris roster) tetap ada
 * berdampingan; papan ini yang bisa mengisi pola sebelum roster lahir.
 *
 * Menggeser kartu hanya menyiapkan perubahan; database baru tersentuh setelah
 * menekan Simpan dan menyetujui konfirmasi yang menyebut cakupannya (work base,
 * jumlah karyawan, tujuan) — operasi massal yang salah tidak boleh berjalan diam-diam.
 */
const ENDPOINT = '/api/schedule/work-pattern-groups'

const route = useRoute()
const router = useRouter()
const { get, post } = useApi()
const auth = useAuth()
const notification = useNotificationStore()
const permission = usePermissionStore()
const workBase = useWorkBaseStore()

// ─── Konteks work_base ───────────────────────
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti papan Roster &
// Pengelolaan Pola Kerja. `ready` menahan daftar tab sampai work base selesai
// dimuat, supaya PageTabs tidak menormalkan URL ke daftar yang belum lengkap.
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

// ─── Papan ───────────────────────────────────
const employees = ref([])
const patterns = ref([])
const loading = ref(false)
const saving = ref(false)
const search = ref('')
const selectedIds = ref(new Set())
const bulkTarget = ref('')
const draggedId = ref(null)
const showConfirm = ref(false)

// Hanya berisi penyimpangan dari data server: { [employeeId]: 'unplaced' | patternId }.
const localAssignment = ref({})

const canEdit = computed(() => !auth.isReadOnly && permission.can('manage rosters'))

/**
 * Kolom papan: satu penampung "Tanpa Group" + satu kolom per pola kerja aktif.
 *
 * Semua pola aktif ditampilkan walau kosong — papan ini juga alat melihat pola mana
 * yang belum punya anggota.
 */
const columns = computed(() => [
  {
    key: 'unplaced',
    id: null,
    code: null,
    name: 'Tanpa Group',
    isUnplaced: true,
  },
  ...patterns.value.map((pattern) => ({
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

const partlyVisibleSelected = computed(() => !allVisibleSelected.value && selectedIds.value.size > 0)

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
  if (key === 'unplaced') return 'Tanpa Group'
  const column = columns.value.find((item) => item.key === key)
  return column ? `${column.code} — ${column.name}` : key
}

// Diringkas per tujuan, bukan daftar nama: pesan konfirmasi dirender dalam satu
// paragraf, jadi daftar panjang hanya akan jadi satu baris yang sulit dibaca.
const confirmMessage = computed(() => {
  const changes = pendingChanges.value
  if (!changes.length) return ''

  const perTarget = {}
  for (const change of changes) {
    perTarget[change.to] = (perTarget[change.to] || 0) + 1
  }

  const parts = Object.entries(perTarget).map(([key, count]) => `${count} ke ${columnLabel(key)}`)
  const scope = activeKey.value ? `buku ${activeKey.value}` : 'buku terpilih'

  return `${changes.length} karyawan dipindah — ${parts.join(', ')} pada ${scope}. `
    + 'Group pola kerja hanya menetapkan pola karyawan (tanpa periode); jadwal hariannya '
    + 'tetap diisi lewat Generate/Import. Lanjutkan?'
})

// ─── API ─────────────────────────────────────

async function fetchBoard() {
  loading.value = true
  try {
    const params = new URLSearchParams()
    if (activeWorkBaseId.value) params.set('work_base_id', String(activeWorkBaseId.value))

    const query = params.toString()
    const res = await get(`${ENDPOINT}${query ? `?${query}` : ''}`)
    employees.value = res.data?.employees || []
    patterns.value = res.data?.patterns || []
    localAssignment.value = {}
    selectedIds.value = new Set()
    bulkTarget.value = ''
  } catch (e) {
    employees.value = []
    patterns.value = []
    notification.addNotification(e.message || 'Gagal memuat group pola kerja.', 'error')
  } finally {
    loading.value = false
  }
}

// Penjaga agar papan tidak diminta dua kali saat pertama dimuat: URL selalu
// dinormalkan ke tab pertama, dan itu terlihat seperti perpindahan tab.
let lastFetched = null

function reload(force = false) {
  const signature = String(activeWorkBaseId.value ?? 'all')
  if (!force && signature === lastFetched) return
  lastFetched = signature
  return fetchBoard()
}

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  await reload(true)
})

watch(activeWorkBaseId, () => {
  if (ready.value) reload()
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
 * benar-benar tersimpan setelah menekan Simpan. `unplaced` berarti melepas dari
 * group pola kerja.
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
      next[employee.id] = bulkTarget.value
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

  const employee = employees.value.find((item) => item.id === employeeId)
  if (!employee) return

  if (columnKey === currentKeyOf(employee)) {
    delete localAssignment.value[employeeId]
    return
  }

  // "Tanpa Group" sah sebagai tujuan: melepas karyawan dari group pola kerja.
  localAssignment.value = { ...localAssignment.value, [employeeId]: columnKey }
}

function cancelChanges() {
  localAssignment.value = {}
  clearSelection()
  notification.addNotification('Perubahan group pola kerja dibatalkan.', 'info')
}

// ─── Simpan ──────────────────────────────────

function askSave() {
  if (!hasChanges.value) return
  showConfirm.value = true
}

async function saveChanges() {
  if (!activeWorkBaseId.value) {
    notification.addNotification('Pilih work base terlebih dahulu.', 'error')
    showConfirm.value = false
    return
  }

  saving.value = true
  try {
    const changes = pendingChanges.value.map((change) => ({
      employee_id: change.employee.id,
      work_pattern_id: change.to === 'unplaced' ? null : Number(change.to),
    }))

    if (changes.length === 0) {
      showConfirm.value = false
      return
    }

    const res = await post(`${ENDPOINT}/bulk-update`, {
      work_base_id: activeWorkBaseId.value,
      changes,
    })

    const summary = res.data?.summary || {}
    notification.addNotification(
      `${res.message || 'Group pola kerja disimpan.'} `
      + `${summary.updated ?? 0} diperbarui, ${summary.removed ?? 0} dilepas`
      + (summary.failed ? `, ${summary.failed} gagal` : '')
      + '.',
      summary.failed ? 'warning' : 'success'
    )

    showConfirm.value = false
    await reload(true)
  } catch (e) {
    notification.addNotification(e.message || 'Gagal menyimpan group pola kerja.', 'error')
  } finally {
    saving.value = false
  }
}

function goToWorkPatterns() {
  router.push({ name: 'schedule.work-patterns' })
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
        <h1 class="ui-page-title">Group Pola Kerja</h1>
        <p class="ui-page-sub">
          Kelompokkan karyawan per pola kerja sebagai grup sistem modul Jadwal — dipakai
          sebelum jadwal periode mana pun dibuat.
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="goToWorkPatterns">
          <template #icon-left>
            <i class="bx bx-left-arrow-alt text-lg"></i>
          </template>
          Kembali ke Pola Kerja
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
          <option v-for="column in columns" :key="column.key" :value="column.key">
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
      Geser kartu ke kolom mana pun, atau centang beberapa lalu pindahkan sekaligus. Perubahan baru
      tersimpan setelah menekan <span class="font-medium text-(--text-main)">Simpan</span> dan
      menyetujui konfirmasinya.
      <span class="block mt-0.5 text-(--text-soft)">
        Group ini tidak terikat periode: menarik kartu ke <em>Tanpa Group</em> berarti melepas karyawan
        dari group pola kerja. Yang disimpan hanya susunan group — jadwal harian tetap dibangun lewat
        Generate/Import.
      </span>
    </p>

    <!-- Memuat -->
    <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
      <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
      <p class="text-(--text-muted)">Memuat group pola kerja...</p>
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
        :empty-message="column.isUnplaced ? 'Semua karyawan sudah masuk group pola kerja' : 'Belum ada karyawan'"
        allow-unplaced-drop
        @dragstart="onDragStart"
        @drop="onDrop"
        @toggle="toggleOne"
        @toggle-all="toggleColumn"
      />
    </div>

    <ConfirmDialog
      :show="showConfirm"
      title="Simpan Group Pola Kerja"
      :message="confirmMessage"
      confirm-text="Ya, Simpan"
      cancel-text="Batal"
      :loading="saving"
      @confirm="saveChanges"
      @cancel="showConfirm = false"
    />
  </div>
</template>
