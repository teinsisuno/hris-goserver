<script setup>
import Badge from '../../../../../Components/Badge.vue'

/**
 * Kartu karyawan di papan Pengelolaan Pola Kerja.
 *
 * Sengaja ringkas — papan bisa memuat seluruh karyawan satu work base, jadi hanya
 * identitas yang perlu terbaca saat kartunya digeser.
 *
 * Penanda "Tanpa jadwal" penting di sini: karyawan yang belum punya satu baris pun
 * (`roster_rows === 0`) tetap muncul di kolom "Tanpa Pola", dan justru merekalah yang
 * perlu dipindah — penyimpanannya sekaligus membuat jadwalnya untuk periode terpilih.
 */
const props = defineProps({
  employee: { type: Object, required: true },
  draggable: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
})

const emit = defineEmits(['dragstart', 'toggle'])

const getInitials = (name) => {
  if (!name) return '?'
  return name.split(' ').map((n) => n[0]).slice(0, 1).join('').toUpperCase()
}

function handleDragStart(event) {
  if (!props.draggable) {
    event.preventDefault()
    return
  }

  emit('dragstart', props.employee.id)
}
</script>

<template>
  <div
    :draggable="draggable"
    :class="[
      'flex items-center gap-2 p-2 rounded-md border bg-(--bg-card) shadow-sm transition-colors',
      selected ? 'border-(--primary) ring-1 ring-(--primary)/40' : 'border-(--border-soft)',
      draggable ? 'cursor-grab active:cursor-grabbing hover:border-(--primary)/50' : 'cursor-default',
    ]"
    @dragstart="handleDragStart"
  >
    <input
      v-if="selectable"
      type="checkbox"
      class="ui-checkbox shrink-0"
      :checked="selected"
      :aria-label="`Pilih ${employee.name}`"
      @change="emit('toggle', employee.id)"
    >

    <div
      class="w-9 h-9 shrink-0 rounded-full bg-(--primary)/10 text-(--primary) flex items-center justify-center font-bold text-xs"
    >
      {{ getInitials(employee.name) }}
    </div>

    <div class="min-w-0 flex-grow">
      <h4 class="text-xs font-bold text-(--text-main) truncate">{{ employee.name }}</h4>
      <p class="text-[11px] text-(--text-muted) truncate">{{ employee.department || 'Tanpa bagian' }}</p>
    </div>

    <div class="shrink-0 flex flex-col items-end gap-1">
      <span class="text-[10px] font-semibold px-1.5 py-0.5 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted)">
        {{ employee.employee_code || '-' }}
      </span>
      <Badge v-if="employee.roster_rows === 0" variant="warning">Tanpa jadwal</Badge>
    </div>
  </div>
</template>
