<script setup>
import { computed } from 'vue'
import PlacementCard from './PlacementCard.vue'

/**
 * Satu kolom papan penempatan — mewakili sebuah work base, atau kolom penampung
 * "Belum Ditempatkan" (`isUnplaced`).
 *
 * Kotak centang di kepala kolom memilih **seluruh kartu yang sedang tampak** di
 * kolom itu (hasil pencarian ikut berlaku), karena itulah cara tercepat
 * memindahkan sekelompok karyawan ke work base yang sama.
 *
 * Kolom "Belum Ditempatkan" hanya wadah, bukan sasaran jatuh: papan ini untuk
 * penempatan, bukan untuk melepas penempatan.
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
})

const emit = defineEmits(['drop', 'dragstart', 'toggle', 'toggle-all'])

const selectedCount = computed(() =>
  props.employees.filter((employee) => props.selectedIds.has(employee.id)).length
)

const allSelected = computed(() =>
  props.employees.length > 0 && selectedCount.value === props.employees.length
)

// Sebagian terpilih — dipakai untuk keadaan "setengah" pada kotak centang.
const partlySelected = computed(() =>
  selectedCount.value > 0 && !allSelected.value
)

function handleDrop() {
  // "Belum Ditempatkan" is a container, not a drop target.
  if (props.column.isUnplaced) return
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
      :class="dragging && !column.isUnplaced
        ? 'border-(--primary) bg-(--primary)/5'
        : 'border-(--border-soft) bg-(--bg-elevated)/30'"
      style="max-height: calc(100dvh - 22rem);"
      @dragover.prevent
      @drop="handleDrop"
    >
      <PlacementCard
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
        <template v-else>{{ column.isUnplaced ? 'Semua karyawan sudah ditempatkan' : 'Belum ada karyawan' }}</template>
      </p>
    </div>
  </div>
</template>
