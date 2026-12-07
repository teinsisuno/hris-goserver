<script setup>
/**
 * Tab Pekerjaan — kolom adalah pekerjaan, kartu adalah karyawan.
 *
 * Filter Work Base menyaring **kartu**, bukan kolom: daftar pekerjaan tidak terikat
 * pada work base mana pun, jadi menyembunyikan kolom kosong hanya akan membuat
 * pekerjaan yang belum diisi orang tidak bisa dijangkau. Penyaringan dikerjakan di
 * sisi klien karena seluruh kartu sudah ada di memori.
 *
 * Kolom "Belum Berposisi" hanya boleh jadi **sumber**, bukan tujuan geser: mesin
 * masa kerja memperlakukan nilai kosong sebagai "warisi dari periode sebelumnya",
 * jadi mengosongkan jabatan lewat papan tidak punya arti yang jelas. Karyawan tetap
 * bisa ditarik keluar dari kolom itu.
 *
 * Seperti Tab Bagian, menggeser hanya menyiapkan perubahan — database baru
 * tersentuh setelah Simpan dan konfirmasi.
 */
import { computed, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseButton from '../../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import HorizontalScroller from '../../../../../Components/HorizontalScroller.vue'
import BoardColumn from './BoardColumn.vue'
import EmployeeGroupCard from './EmployeeGroupCard.vue'
import RenameModal from './RenameModal.vue'

const props = defineProps({
  positions: { type: Array, default: () => [] },
  departments: { type: Array, default: () => [] },
  workBases: { type: Array, default: () => [] },
  employees: { type: Array, default: () => [] },
  canRename: { type: Boolean, default: true },
})

const emit = defineEmits(['saved'])

const { post } = useApi()
const notification = useNotificationStore()

const UNASSIGNED = 'unassigned'
const INACTIVE = 'inactive'

const localPlacement = ref({})
const draggedId = ref(null)
const showConfirm = ref(false)
const saving = ref(false)
const renameTarget = ref(null)
const renameLoading = ref(false)
const workBaseFilter = ref('')
const search = ref('')
// Karyawan yang dicentang. Kartu yang digeser saat tercentang membawa seluruh pilihan.
const selectedIds = ref(new Set())

const departmentName = (id) => props.departments.find((d) => d.id === id)?.name ?? ''

// Urutan kolom mengikuti bagian lalu nama pekerjaan supaya pekerjaan sebidang
// berdampingan — papan ini dipakai membaca struktur, bukan sekadar mencari satu kartu.
const orderedPositions = computed(() =>
  [...props.positions].sort((a, b) => {
    const byDepartment = departmentName(a.department_id).localeCompare(departmentName(b.department_id))
    if (byDepartment !== 0) return byDepartment

    return a.name.localeCompare(b.name)
  })
)

const knownPositions = computed(() => new Set(orderedPositions.value.map((position) => position.id)))

const effectivePosition = (employee) =>
  localPlacement.value[employee.id] ?? employee.position_id

const visibleEmployees = computed(() => {
  const term = search.value.trim().toLowerCase()

  return props.employees.filter((employee) => {
    if (workBaseFilter.value !== '' && String(employee.work_base_id ?? '') !== workBaseFilter.value) {
      return false
    }

    if (term === '') return true

    return [employee.name, employee.employee_code, employee.nip, employee.nik]
      .some((field) => (field ?? '').toLowerCase().includes(term))
  })
})

const employeesByPosition = computed(() => {
  const grouped = {}

  for (const employee of visibleEmployees.value) {
    const key = effectivePosition(employee)
    // Pekerjaan yang tidak ada di daftar (mis. sudah dinonaktifkan) dipisahkan dari
    // "belum berposisi": orangnya jelas punya jabatan, datanya yang tidak ikut termuat.
    const bucket = key == null
      ? UNASSIGNED
      : knownPositions.value.has(key) ? key : INACTIVE

    if (!grouped[bucket]) grouped[bucket] = []
    grouped[bucket].push(employee)
  }

  return grouped
})

const columnEmployees = (positionId) => employeesByPosition.value[positionId] || []
const unassignedEmployees = computed(() => employeesByPosition.value[UNASSIGNED] || [])
const inactiveEmployees = computed(() => employeesByPosition.value[INACTIVE] || [])

// Sengaja dihitung dari **seluruh** karyawan, bukan yang sedang tampak: setelah
// digeser, HR bisa mengganti filter Work Base atau kata kunci, dan perubahan yang
// sudah disiapkan tidak boleh ikut hilang begitu saja dari hitungan.
const pendingChanges = computed(() =>
  props.employees
    .filter((employee) => effectivePosition(employee) !== employee.position_id)
    .map((employee) => ({ employee, to: effectivePosition(employee) }))
)

const hasChanges = computed(() => pendingChanges.value.length > 0)

const selectedCount = computed(() => selectedIds.value.size)

const isSelected = (employeeId) => selectedIds.value.has(employeeId)

const columnSelectedCount = (positionId) =>
  columnEmployees(positionId).filter((employee) => isSelected(employee.id)).length

function toggleSelection(employeeId) {
  const next = new Set(selectedIds.value)

  if (next.has(employeeId)) next.delete(employeeId)
  else next.add(employeeId)

  selectedIds.value = next
}

// Memilih seluruh kartu yang sedang tampak di kolom itu — termasuk kolom
// "Belum Berposisi", karena kartu di sana justru yang paling sering dipindahkan.
function toggleAllInColumn(positionId) {
  const ids = columnEmployees(positionId).map((employee) => employee.id)
  const next = new Set(selectedIds.value)
  const allSelected = ids.length > 0 && ids.every((id) => next.has(id))

  for (const id of ids) {
    if (allSelected) next.delete(id)
    else next.add(id)
  }

  selectedIds.value = next
}

function clearSelection() {
  selectedIds.value = new Set()
}

const positionLabel = (id) => {
  const position = props.positions.find((item) => item.id === id)

  return position ? `${position.code} — ${position.name}` : 'Pekerjaan Tidak Aktif'
}

const confirmMessage = computed(() => {
  const changes = pendingChanges.value
  if (!changes.length) return ''

  // Diringkas per tujuan: daftar nama akan jadi satu baris panjang yang sulit dibaca.
  const perTarget = {}
  for (const change of changes) {
    perTarget[change.to] = (perTarget[change.to] || 0) + 1
  }

  const parts = Object.entries(perTarget).map(([id, count]) =>
    `${count} ke ${positionLabel(Number(id))}`
  )

  return `${changes.length} karyawan akan dipindah pekerjaannya: ${parts.join(', ')}. `
    + 'Periode kerja baru dicatat per hari ini dan masa kerja tetap berjalan. Lanjutkan?'
})

function onDragStart(employeeId) {
  if (!props.canRename) return
  draggedId.value = employeeId
}

function onDrop(positionId) {
  if (!props.canRename) return
  const sourceId = draggedId.value
  draggedId.value = null

  if (sourceId == null) return

  // Kartu yang digeser sambil tercentang berarti "bawa semua yang tercentang";
  // menggeser kartu yang tidak tercentang hanya memindahkan kartu itu sendiri.
  const movingIds = selectedIds.value.has(sourceId) ? [...selectedIds.value] : [sourceId]

  for (const employeeId of movingIds) {
    const employee = props.employees.find((item) => item.id === employeeId)
    if (!employee) continue

    if (employee.position_id === positionId) {
      delete localPlacement.value[employeeId]
    } else {
      localPlacement.value[employeeId] = positionId
    }
  }
}

function cancelChanges() {
  localPlacement.value = {}
  clearSelection()
}

async function saveChanges() {
  saving.value = true

  try {
    // Kolom "Belum Berposisi" tidak bisa jadi tujuan, jadi `to` selalu berisi id.
    const changes = pendingChanges.value
      .filter((change) => change.to != null)
      .map((change) => ({ employee_id: change.employee.id, position_id: change.to }))

    const res = await post('/api/v1/employees/working-groups/employees', { changes })
    const summary = res.data?.summary ?? {}

    if ((summary.failed ?? 0) > 0) {
      const first = (res.data?.results ?? []).find((row) => row.status === 'failed')?.message ?? ''

      notification.addNotification(
        `${summary.updated ?? 0} karyawan dipindah, ${summary.failed} gagal. ${first}`,
        'warning'
      )
    } else {
      notification.addNotification('Kelompok kerja disimpan.', 'success')
    }

    cancelChanges()
    emit('saved')
  } catch (error) {
    notification.addNotification(error.message || 'Gagal menyimpan kelompok kerja.', 'error')
  } finally {
    saving.value = false
    showConfirm.value = false
  }
}

async function submitRename(name) {
  renameLoading.value = true

  try {
    await post('/api/v1/employees/working-groups/rename', {
      type: 'position',
      id: renameTarget.value.id,
      name,
    })

    notification.addNotification('Nama pekerjaan diperbarui.', 'success')
    renameTarget.value = null
    emit('saved')
  } catch (error) {
    notification.addNotification(error.message || 'Gagal mengganti nama pekerjaan.', 'error')
  } finally {
    renameLoading.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="ui-toolbar justify-between">
      <div class="ui-toolbar">
        <label class="ui-field">
          <span class="ui-label">Work Base</span>
          <select v-model="workBaseFilter" class="ui-select">
            <option value="">Semua Work Base</option>
            <option v-for="base in workBases" :key="base.id" :value="String(base.id)">
              {{ base.code }} — {{ base.name }}
            </option>
          </select>
        </label>

        <label class="ui-field">
          <span class="ui-label">Cari</span>
          <input
            v-model="search"
            type="search"
            class="ui-input"
            placeholder="Nama, NIK, atau NIP"
          >
        </label>
      </div>

      <div class="ui-toolbar">
        <template v-if="selectedCount > 0">
          <span class="text-sm font-semibold text-(--text-main)">{{ selectedCount }} dipilih</span>
          <BaseButton variant="ghost" size="sm" @click="clearSelection">Bersihkan</BaseButton>
        </template>

        <BaseButton v-if="hasChanges" variant="secondary" :disabled="saving" @click="cancelChanges">
          Batal
        </BaseButton>
        <BaseButton
          v-if="hasChanges"
          variant="success"
          :loading="saving"
          @click="showConfirm = true"
        >
          <template #icon-left>
            <i class="bx bx-save text-base" aria-hidden="true"></i>
          </template>
          Simpan Perubahan
        </BaseButton>
      </div>
    </div>

    <!-- Kolom berjajar mendatar; gulirannya lewat `HorizontalScroller` supaya
         palangnya berada di atas papan dan tepi kiri/kanan bisa dipakai untuk
         menggeser — sama dengan papan Grouping Karyawan. -->
    <HorizontalScroller>
      <BoardColumn
        v-for="position in orderedPositions"
        :key="position.id"
        :title="position.name"
        :code="position.code"
        icon="bx-briefcase"
        unit="orang"
        :count="columnEmployees(position.id).length"
        :dragging="draggedId !== null"
        selectable
        :selected-count="columnSelectedCount(position.id)"
        empty-text="Belum ada karyawan"
        @drop="onDrop(position.id)"
        @toggle-all="toggleAllInColumn(position.id)"
      >
        <template #actions>
          <button
            v-if="canRename"
            type="button"
            class="ui-row-action ui-row-action-primary shrink-0"
            :aria-label="`Ganti nama pekerjaan ${position.name}`"
            title="Ganti nama pekerjaan"
            @click="renameTarget = position"
          >
            <i class="bx bx-pencil text-sm" aria-hidden="true"></i>
          </button>
        </template>

        <EmployeeGroupCard
          v-for="employee in columnEmployees(position.id)"
          :key="employee.id"
          :employee="employee"
          selectable
          :selected="isSelected(employee.id)"
          @dragstart="onDragStart"
          @toggle="toggleSelection"
        />
      </BoardColumn>

      <!-- Hanya jadi sumber: mengosongkan jabatan tidak punya arti di mesin masa kerja. -->
      <BoardColumn
        title="Belum Berposisi"
        icon="bx-help-circle"
        unit="orang"
        :count="unassignedEmployees.length"
        muted
        :droppable="false"
        :dragging="draggedId !== null"
        selectable
        :selected-count="columnSelectedCount(UNASSIGNED)"
        empty-text="Semua karyawan sudah berposisi"
        @toggle-all="toggleAllInColumn(UNASSIGNED)"
      >
        <EmployeeGroupCard
          v-for="employee in unassignedEmployees"
          :key="employee.id"
          :employee="employee"
          selectable
          :selected="isSelected(employee.id)"
          @dragstart="onDragStart"
          @toggle="toggleSelection"
        />
      </BoardColumn>

      <BoardColumn
        v-if="inactiveEmployees.length"
        title="Pekerjaan Tidak Aktif"
        icon="bx-block"
        unit="orang"
        :count="inactiveEmployees.length"
        muted
        :droppable="false"
        :dragging="draggedId !== null"
        selectable
        :selected-count="columnSelectedCount(INACTIVE)"
        empty-text="Tidak ada"
        @toggle-all="toggleAllInColumn(INACTIVE)"
      >
        <EmployeeGroupCard
          v-for="employee in inactiveEmployees"
          :key="employee.id"
          :employee="employee"
          selectable
          :selected="isSelected(employee.id)"
          @dragstart="onDragStart"
          @toggle="toggleSelection"
        />
      </BoardColumn>
    </HorizontalScroller>

    <ConfirmDialog
      :show="showConfirm"
      title="Simpan perubahan kelompok kerja?"
      :message="confirmMessage"
      confirm-text="Ya, Simpan"
      variant="warning"
      :loading="saving"
      @confirm="saveChanges"
      @cancel="showConfirm = false"
    />

    <RenameModal
      :show="renameTarget !== null"
      type="position"
      :item="renameTarget"
      :loading="renameLoading"
      @close="renameTarget = null"
      @submit="submitRename"
    />
  </div>
</template>
