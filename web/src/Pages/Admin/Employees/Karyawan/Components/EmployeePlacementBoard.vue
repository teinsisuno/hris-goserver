<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import { usePermissionStore } from '../../../../../Stores/permission'
import BaseButton from '../../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import PlacementColumn from './PlacementColumn.vue'

/**
 * Papan penempatan karyawan (kanban).
 *
 * Menggeser kartu hanya mengubah tampilan dulu (staging) — database baru tersentuh
 * setelah HR menekan Simpan dan menyetujui konfirmasi. Ini disengaja: salah geser
 * tidak langsung merusak data. Pemindahan banyak kartu sekaligus (centang → pilih
 * tujuan → Pindahkan) mengikuti aturan yang sama: hanya menyiapkan perubahan.
 *
 * Papan ini hanya untuk **penempatan pertama**. Selama riwayat karyawan belum
 * punya work base, `work_base_id` diisi pada periode yang ada (atau periode
 * baru dibuat bila belum ada riwayat sama sekali) tanpa melihat status aktif.
 * Kalau work base sudah pernah tercatat, pemindahannya adalah tugas
 * **Pengelolaan Karyawan** (Pergerakan), jadi papan ini menolaknya.
 */
const notification = useNotificationStore()
const permission = usePermissionStore()
const { get, post } = useApi()

const loading = ref(false)
const saving = ref(false)
const columns = ref([])
const employees = ref([])

// Hanya berisi penyimpangan dari data server: { [employeeId]: columnKey }.
const localPlacement = ref({})
const draggedId = ref(null)
const showConfirm = ref(false)

// Papan bisa memuat ratusan kartu (seluruh karyawan satu instansi), jadi pencarian
// dan pemilihan banyak disaring di sisi klien — datanya sudah ada di memori.
const search = ref('')
const selectedIds = ref(new Set())
const bulkTarget = ref('')

const canEdit = computed(() => permission.canUpdate('employees'))

const effectiveKey = (employee) => localPlacement.value[employee.id] ?? employee.placement_key

const visibleEmployees = computed(() => {
  const term = search.value.trim().toLowerCase()

  if (term === '') return employees.value

  return employees.value.filter((employee) =>
    [employee.name, employee.employee_code, employee.nip, employee.nik, employee.position_name]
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
    .filter((employee) => effectiveKey(employee) !== employee.placement_key)
    .map((employee) => ({
      employee,
      from: employee.placement_key,
      to: effectiveKey(employee),
    }))
)

const hasChanges = computed(() => pendingChanges.value.length > 0)

const columnLabel = (key) => {
  if (key === 'unplaced') return 'Belum Ditempatkan'
  const column = columns.value.find((c) => c.key === key)
  return column ? `${column.code} — ${column.name}` : key
}

// Diringkas per tujuan, bukan daftar nama — pesan konfirmasi dirender dalam satu
// paragraf, jadi daftar panjang hanya akan jadi satu baris yang sulit dibaca.
const confirmMessage = computed(() => {
  const changes = pendingChanges.value
  if (!changes.length) return ''

  const perTarget = {}
  for (const change of changes) {
    perTarget[change.to] = (perTarget[change.to] || 0) + 1
  }

  const parts = Object.entries(perTarget).map(([key, count]) =>
    key === 'unplaced'
      ? `${count} dilepas dari penempatan`
      : `${count} ke ${columnLabel(key)}`
  )

  return `Penempatan ${changes.length} karyawan akan diubah: ${parts.join(', ')}. Lanjutkan?`
})

// ========== API ==========

async function fetchBoard() {
  loading.value = true
  try {
    const res = await get('/api/v1/employees/placement')
    columns.value = res.data?.columns || []
    employees.value = res.data?.employees || []
    localPlacement.value = {}
    selectedIds.value = new Set()
  } catch (e) {
    columns.value = []
    employees.value = []
    notification.addNotification(e.message || 'Gagal memuat papan penempatan.', 'error')
  } finally {
    loading.value = false
  }
}

// ========== PEMILIHAN BANYAK ==========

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
 * Hanya menyentuh `localPlacement` — sama seperti menggeser kartu, perubahan baru
 * benar-benar tersimpan setelah menekan Simpan Perubahan.
 */
function applyBulkMove() {
  if (!bulkTarget.value || bulkTarget.value === 'unplaced' || selectedIds.value.size === 0) return

  const next = { ...localPlacement.value }
  let moved = 0

  for (const employee of employees.value) {
    if (!selectedIds.value.has(employee.id)) continue

    if (bulkTarget.value === employee.placement_key) {
      delete next[employee.id]
    } else {
      next[employee.id] = bulkTarget.value
    }

    moved++
  }

  localPlacement.value = next
  clearSelection()

  notification.addNotification(
    `${moved} karyawan disiapkan pindah ke ${columnLabel(bulkTarget.value)}. Tekan Simpan Perubahan untuk menyimpan.`,
    'info'
  )
}

// ========== DRAG & STAGING ==========

function onDragStart(employeeId) {
  draggedId.value = employeeId
}

function onDrop(columnKey) {
  const employeeId = draggedId.value
  draggedId.value = null

  // "Belum Ditempatkan" bukan tujuan: papan ini hanya menempatkan, tidak melepas.
  if (columnKey === 'unplaced') return
  if (!employeeId || !canEdit.value) return

  const employee = employees.value.find((e) => e.id === employeeId)
  if (!employee) return

  if (columnKey === employee.placement_key) {
    delete localPlacement.value[employeeId]
    return
  }

  localPlacement.value = { ...localPlacement.value, [employeeId]: columnKey }
}

function cancelChanges() {
  localPlacement.value = {}
  clearSelection()
  notification.addNotification('Perubahan penempatan dibatalkan.', 'info')
}

// ========== SIMPAN ==========

function askSave() {
  if (!hasChanges.value) return
  showConfirm.value = true
}

async function saveChanges() {
  saving.value = true
  try {
    const changes = pendingChanges.value.map(({ employee, to }) => ({
      employee_id: employee.id,
      work_base_id: to === 'unplaced' ? null : Number(to),
    }))

    const res = await post('/api/v1/employees/placement', { changes })
    const summary = res.data?.summary || {}
    const failed = (res.data?.results || []).filter((row) => row.status === 'failed')

    notification.addNotification(
      `Penempatan disimpan: ${summary.updated ?? 0} diubah, ${summary.created ?? 0} periode dibuat, ${summary.unchanged ?? 0} tidak berubah${summary.failed ? `, ${summary.failed} gagal` : ''}.`,
      summary.failed ? 'warning' : 'success'
    )

    if (failed.length) {
      notification.addNotification(
        `Gagal: ${failed.slice(0, 3).map((row) => row.message).join(' | ')}`,
        'error'
      )
    }

    showConfirm.value = false
    await fetchBoard()
  } catch (e) {
    notification.addNotification(e.message || 'Gagal menyimpan penempatan.', 'error')
  } finally {
    saving.value = false
  }
}

onMounted(fetchBoard)
</script>

<template>
  <div class="space-y-4">
    <!-- Toolbar -->
    <div class="flex flex-wrap items-center gap-3">
      <div class="relative w-full sm:w-72">
        <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <i class="bx bx-search text-lg"></i>
        </div>
        <input
          v-model="search"
          type="text"
          class="ui-input ui-input-icon"
          placeholder="Cari nama, NIK, NIP, atau kode..."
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

        <select v-model="bulkTarget" class="ui-select w-52">
          <option value="" disabled>Pindahkan ke...</option>
          <option
            v-for="column in columns.filter((item) => item.key !== 'unplaced')"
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

    <div class="flex flex-wrap items-center justify-between gap-3">
      <p class="text-xs text-(--text-muted)">
        Geser kartu, atau centang beberapa lalu pindahkan sekaligus. Perubahan baru tersimpan setelah menekan
        <span class="font-medium text-(--text-main)">Simpan Perubahan</span>.
        <span class="block mt-0.5 text-(--text-soft)">
          Papan ini hanya untuk penempatan pertama. Memindahkan atau melepas work base dilakukan di Pengelolaan Karyawan.
        </span>
      </p>

      <div v-if="canEdit" class="flex items-center gap-2">
        <BaseButton v-if="hasChanges" variant="ghost" :disabled="saving" @click="cancelChanges">
          Batalkan
        </BaseButton>
        <BaseButton variant="primary" :disabled="!hasChanges" :loading="saving" @click="askSave">
          <template #icon-left>
            <i class="bx bx-save text-lg"></i>
          </template>
          Simpan Perubahan{{ hasChanges ? ` (${pendingChanges.length})` : '' }}
        </BaseButton>
      </div>
    </div>

    <!-- Loading -->
    <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
      <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
      <p class="text-(--text-muted)">Memuat papan penempatan...</p>
    </div>

    <!-- Papan -->
    <div v-else class="flex gap-3 overflow-x-auto pb-2">
      <PlacementColumn
        v-for="column in columns"
        :key="column.key"
        :column="{ ...column, isUnplaced: column.key === 'unplaced' }"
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
      title="Simpan Penempatan"
      :message="confirmMessage"
      confirm-text="Ya, Simpan"
      cancel-text="Batal"
      :loading="saving"
      @confirm="saveChanges"
      @cancel="showConfirm = false"
    />
  </div>
</template>
