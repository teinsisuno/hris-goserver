<script setup>
/**
 * Tab Bagian — kolom adalah bagian, kartu adalah pekerjaan.
 *
 * Menggeser kartu **hanya** menulis ke `localPlacement` (staging); database baru
 * tersentuh setelah HR menekan Simpan dan menyetujui konfirmasi. Salah geser tidak
 * langsung merusak data.
 *
 * Yang perlu disadari saat menggeser: memindahkan pekerjaan ke bagian lain ikut
 * mencatat karyawan yang menjabatnya sebagai pindah bagian (periode kerja baru per
 * hari ini). Karena itu jumlah karyawan ditampilkan di kartu **dan** disebut di
 * dialog konfirmasi — dampaknya harus terbaca sebelum disetujui, bukan sesudahnya.
 */
import { computed, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseButton from '../../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import HorizontalScroller from '../../../../../Components/HorizontalScroller.vue'
import BoardColumn from './BoardColumn.vue'
import PositionCard from './PositionCard.vue'
import RenameModal from './RenameModal.vue'

const props = defineProps({
  departments: { type: Array, default: () => [] },
  positions: { type: Array, default: () => [] },
  employees: { type: Array, default: () => [] },
  canRename: { type: Boolean, default: true },
})

const emit = defineEmits(['saved'])

const { post } = useApi()
const notification = useNotificationStore()

// Hanya berisi penyimpangan dari data server: { [positionId]: departmentId }.
const localPlacement = ref({})
const draggedId = ref(null)
const showConfirm = ref(false)
const saving = ref(false)
const renameTarget = ref(null)
const renameLoading = ref(false)
// Pekerjaan yang dicentang. Kartu yang digeser saat tercentang membawa seluruh pilihan.
const selectedIds = ref(new Set())

const effectiveDepartment = (position) =>
  localPlacement.value[position.id] ?? position.department_id

const employeesByPosition = computed(() => {
  const grouped = {}

  for (const employee of props.employees) {
    if (employee.position_id == null) continue

    grouped[employee.position_id] = (grouped[employee.position_id] || 0) + 1
  }

  return grouped
})

const employeeCount = (position) => employeesByPosition.value[position.id] || 0

const positionsByDepartment = computed(() => {
  const grouped = {}

  for (const position of props.positions) {
    const key = effectiveDepartment(position)
    if (!grouped[key]) grouped[key] = []
    grouped[key].push(position)
  }

  return grouped
})

// Pekerjaan yang bagiannya tidak ada di daftar (mis. bagiannya dinonaktifkan) tetap
// ditampilkan supaya tidak hilang diam-diam dari papan.
const orphanPositions = computed(() => {
  const known = new Set(props.departments.map((department) => department.id))

  return props.positions.filter((position) => !known.has(effectiveDepartment(position)))
})

const pendingChanges = computed(() =>
  props.positions
    .filter((position) => effectiveDepartment(position) !== position.department_id)
    .map((position) => ({
      position,
      to: effectiveDepartment(position),
    }))
)

const hasChanges = computed(() => pendingChanges.value.length > 0)

const selectedCount = computed(() => selectedIds.value.size)

const isSelected = (positionId) => selectedIds.value.has(positionId)

const columnSelectedCount = (positions) =>
  positions.filter((position) => isSelected(position.id)).length

function toggleSelection(positionId) {
  const next = new Set(selectedIds.value)

  if (next.has(positionId)) next.delete(positionId)
  else next.add(positionId)

  selectedIds.value = next
}

// Memilih seluruh kartu yang sedang tampak di kolom itu — termasuk kolom
// "Tanpa Bagian", karena pekerjaan di sana justru yang paling sering dipindahkan.
function toggleAll(positions) {
  const ids = positions.map((position) => position.id)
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

const departmentName = (id) => {
  if (id == null) return 'Tanpa Bagian'

  return props.departments.find((department) => department.id === id)?.name ?? 'Tanpa Bagian'
}

// Berapa karyawan yang ikut tercatat pindah bagian kalau perubahan ini disimpan.
const affectedEmployees = computed(() =>
  pendingChanges.value.reduce((total, change) => total + employeeCount(change.position), 0)
)

const confirmMessage = computed(() => {
  const changes = pendingChanges.value
  if (!changes.length) return ''

  const parts = changes.map((change) =>
    `"${change.position.name}" → ${departmentName(change.to)}`
  )

  const affected = affectedEmployees.value
  const tail = affected > 0
    ? ` ${affected} karyawan yang menjabatnya juga akan dicatat pindah bagian (periode kerja baru per hari ini).`
    : ' Tidak ada karyawan yang menjabat pekerjaan itu.'

  return `${changes.length} pekerjaan akan dipindah: ${parts.join(', ')}.${tail} Lanjutkan?`
})

function onDragStart(positionId) {
  if (!props.canRename) return
  draggedId.value = positionId
}

function onDrop(departmentId) {
  if (!props.canRename) return
  const sourceId = draggedId.value
  draggedId.value = null

  if (sourceId == null) return

  // Kartu yang digeser sambil tercentang berarti "bawa semua yang tercentang";
  // menggeser kartu yang tidak tercentang hanya memindahkan kartu itu sendiri.
  const movingIds = selectedIds.value.has(sourceId) ? [...selectedIds.value] : [sourceId]

  for (const positionId of movingIds) {
    const position = props.positions.find((item) => item.id === positionId)
    if (!position) continue

    if (position.department_id === departmentId) {
      delete localPlacement.value[positionId]
    } else {
      localPlacement.value[positionId] = departmentId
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
    const changes = pendingChanges.value.map((change) => ({
      position_id: change.position.id,
      department_id: change.to,
    }))

    const res = await post('/api/v1/employees/working-groups/positions', { changes })
    const summary = res.data?.summary ?? {}
    const employeeFailures = (res.data?.results ?? [])
      .flatMap((row) => row.employees?.results ?? [])
      .filter((row) => row.status === 'failed')

    if ((summary.failed ?? 0) > 0 || employeeFailures.length > 0) {
      const first = employeeFailures[0]?.message ?? 'Sebagian pekerjaan gagal dipindah.'
      notification.addNotification(
        `${summary.updated ?? 0} pekerjaan dipindah, ${summary.failed ?? 0} gagal, `
          + `${employeeFailures.length} karyawan gagal dicatat. ${first}`,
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

const isRenamingDepartment = computed(() => renameTarget.value?.type === 'department')

async function submitRename(name) {
  renameLoading.value = true

  try {
    await post('/api/v1/employees/working-groups/rename', {
      type: isRenamingDepartment.value ? 'department' : 'position',
      id: renameTarget.value.id,
      name,
    })

    notification.addNotification(
      isRenamingDepartment.value ? 'Nama bagian diperbarui.' : 'Nama pekerjaan diperbarui.',
      'success'
    )
    renameTarget.value = null
    emit('saved')
  } catch (error) {
    notification.addNotification(error.message || 'Gagal mengganti nama.', 'error')
  } finally {
    renameLoading.value = false
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="ui-toolbar justify-between">
      <p class="text-sm text-(--text-muted)">
        Geser pekerjaan ke bagian lain, lalu simpan. Centang beberapa kartu untuk memindahkannya
        sekaligus. Perubahan belum tersimpan sebelum ditekan Simpan.
      </p>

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
         palangnya berada di atas papan — sama dengan papan Grouping Karyawan. -->
    <HorizontalScroller>
      <BoardColumn
        v-for="department in departments"
        :key="department.id"
        :title="department.name"
        :code="department.code"
        :count="(positionsByDepartment[department.id] || []).length"
        :dragging="draggedId !== null"
        selectable
        :selected-count="columnSelectedCount(positionsByDepartment[department.id] || [])"
        empty-text="Belum ada pekerjaan"
        @drop="onDrop(department.id)"
        @toggle-all="toggleAll(positionsByDepartment[department.id] || [])"
      >
        <template #actions>
          <button
            v-if="canRename"
            type="button"
            class="ui-row-action ui-row-action-primary shrink-0"
            :aria-label="`Ganti nama bagian ${department.name}`"
            title="Ganti nama bagian"
            @click="renameTarget = { ...department, type: 'department' }"
          >
            <i class="bx bx-pencil text-sm" aria-hidden="true"></i>
          </button>
        </template>

        <PositionCard
          v-for="position in positionsByDepartment[department.id] || []"
          :key="position.id"
          :position="position"
          :employee-count="employeeCount(position)"
          :can-rename="canRename"
          selectable
          :selected="isSelected(position.id)"
          @dragstart="onDragStart"
          @toggle="toggleSelection"
          @rename="renameTarget = { ...$event, type: 'position' }"
        />
      </BoardColumn>

      <BoardColumn
        v-if="orphanPositions.length"
        title="Tanpa Bagian"
        icon="bx-help-circle"
        :count="orphanPositions.length"
        muted
        selectable
        :selected-count="columnSelectedCount(orphanPositions)"
        empty-text="Belum ada pekerjaan"
        @drop="onDrop(null)"
        @toggle-all="toggleAll(orphanPositions)"
      >
        <PositionCard
          v-for="position in orphanPositions"
          :key="position.id"
          :position="position"
          :employee-count="employeeCount(position)"
          :can-rename="canRename"
          selectable
          :selected="isSelected(position.id)"
          @dragstart="onDragStart"
          @toggle="toggleSelection"
          @rename="renameTarget = { ...$event, type: 'position' }"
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
      :type="isRenamingDepartment ? 'department' : 'position'"
      :item="renameTarget"
      :loading="renameLoading"
      @close="renameTarget = null"
      @submit="submitRename"
    />
  </div>
</template>
