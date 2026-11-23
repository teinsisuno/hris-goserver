<script setup>
import { computed } from 'vue'
import PatternCard from './PatternCard.vue'

/**
 * Satu kolom papan Pengelolaan Pola Kerja — mewakili sebuah pola kerja, atau kolom
 * penampung "Tanpa Pola" (`isUnplaced`) untuk karyawan yang belum punya baris roster.
 *
 * Perpindahan pola tidak membangun jadwal harian, jadi tidak ada siklus yang perlu dipilih
 * di sini: semua kolom pola boleh menerima kartu, termasuk pola yang belum punya siklus.
 *
 * Kolom "Tanpa Pola" **tidak** bisa menjadi tujuan: menulis "tanpa pola" berarti menghapus
 * pola karyawannya, dan itu bukan tugas papan ini. Kartu dari kolom ini justru yang perlu
 * ditarik keluar.
 */
const props = defineProps({
  column: { type: Object, required: true },
  employees: { type: Array, default: () => [] },
  draggable: { type: Boolean, default: false },
  dragging: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selectedIds: { type: Object, default: () => new Set() },
  // Sedang ada pencarian aktif — supaya kolom kosong tidak salah dikatakan
  // "belum ada karyawan" padahal isinya hanya tersaring.
  filtered: { type: Boolean, default: false },
  // Teks kolom kosong. Kosong = pakai bawaan papan pola kerja.
  emptyMessage: { type: String, default: '' },
  // Izinkan kartu dilepas ke kolom penampung. Papan pola kerja melarangnya
  // (menulis "tanpa pola" berarti menghapus pola); papan Group Pola Kerja
  // memperbolehkannya karena melepas keanggotaan group justru aksi yang sah.
  allowUnplacedDrop: { type: Boolean, default: false },
})

const emit = defineEmits(['drop', 'dragstart', 'toggle', 'toggle-all'])

/** Kolom ini boleh menerima kartu? Kolom penampung hanya bila diizinkan. */
const isDropTarget = computed(() => props.allowUnplacedDrop || !props.column.isUnplaced)

const selectedCount = computed(() =>
  props.employees.filter((employee) => props.selectedIds.has(employee.id)).length
)

const allSelected = computed(() =>
  props.employees.length > 0 && selectedCount.value === props.employees.length
)

const partlySelected = computed(() => selectedCount.value > 0 && !allSelected.value)

function handleDrop() {
  emit('drop', props.column.key)
}
</script>

<template>
  <div class="flex flex-col w-72 shrink-0">
    <!-- Kepala kolom -->
    <div
      class="flex items-center justify-between gap-2 px-3 py-2 mb-2 rounded-md border-t-2"
      :class="column.isUnplaced
        ? 'border-t-(--text-soft) bg-(--bg-elevated)'
        : 'border-t-(--primary) bg-(--bg-elevated)'"
    >
      <div class="flex items-center gap-2 min-w-0">
        <input
          v-if="selectable"
          type="checkbox"
          class="ui-checkbox shrink-0"
          :checked="allSelected"
          :indeterminate="partlySelected"
          :aria-label="`Pilih semua di ${column.code || column.name}`"
          @change="emit('toggle-all', column.key)"
        >
        <div class="min-w-0">
          <p class="text-xs font-bold text-(--text-main) truncate">
            {{ column.code || column.name }}
          </p>
          <p v-if="column.code" class="text-[11px] text-(--text-muted) truncate">{{ column.name }}</p>
        </div>
      </div>
      <span class="shrink-0 text-[11px] font-semibold px-2 py-0.5 rounded-md bg-(--bg-card) border border-(--border-soft) text-(--text-muted)">
        {{ employees.length }}
      </span>
    </div>

    <!-- Area jatuh -->
    <div
      class="flex-1 space-y-2 p-2 rounded-md border-2 border-dashed transition-colors overflow-y-auto"
      :class="dragging && isDropTarget
        ? 'border-(--primary) bg-(--primary)/5'
        : 'border-(--border-soft) bg-(--bg-elevated)/30'"
      style="max-height: calc(100dvh - 22rem);"
      @dragover.prevent
      @drop="handleDrop"
    >
      <PatternCard
        v-for="employee in employees"
        :key="employee.id"
        :employee="employee"
        :draggable="draggable"
        :selectable="selectable"
        :selected="selectedIds.has(employee.id)"
        @dragstart="emit('dragstart', $event)"
        @toggle="emit('toggle', $event)"
      />

      <p v-if="employees.length === 0" class="py-8 text-center text-[11px] text-(--text-soft) italic">
        <template v-if="filtered">Tidak ada yang cocok</template>
        <template v-else-if="emptyMessage">{{ emptyMessage }}</template>
        <template v-else>{{ column.isUnplaced ? 'Semua karyawan sudah punya pola' : 'Belum ada karyawan' }}</template>
      </p>
    </div>
  </div>
</template>
