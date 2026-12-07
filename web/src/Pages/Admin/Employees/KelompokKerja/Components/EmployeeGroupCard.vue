<script setup>
/**
 * Kartu satu karyawan di Tab Pekerjaan.
 *
 * Bagian ditampilkan (bukan pekerjaan) karena kolomnya sudah menyatakan pekerjaan —
 * yang belum terbaca dari posisi kartu adalah karyawan ini berada di bagian mana.
 *
 * Sengaja tidak memakai `PlacementCard.vue` milik halaman Daftar Karyawan: kartu
 * itu membawa checkbox pilih-massal yang tidak dipakai di sini, dan menambah prop
 * ke komponen bersama berarti menyentuh halaman lain tanpa perlu.
 *
 * Klik di badan kartu ikut mencentang kartu itu — sama seperti kartu papan
 * Grouping Karyawan — supaya memilih beberapa karyawan tidak menuntut bidikan
 * tepat ke kotak centang kecil.
 */
const props = defineProps({
  employee: { type: Object, required: true },
  draggable: { type: Boolean, default: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
})

const emit = defineEmits(['dragstart', 'toggle'])

const initials = (name) => {
  if (!name) return '?'

  return name.split(' ').map((part) => part[0]).slice(0, 1).join('').toUpperCase()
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
  <article
    :draggable="draggable"
    class="flex items-center gap-2 rounded-md border bg-(--bg-card) p-2 shadow-sm transition-colors"
    :class="[
      draggable ? 'cursor-grab hover:border-(--primary)/50 active:cursor-grabbing' : 'cursor-default',
      selected ? 'border-(--primary) ring-1 ring-(--primary)/40' : 'border-(--border-soft)',
    ]"
    @dragstart="handleDragStart"
    @click="selectable && emit('toggle', employee.id)"
  >
    <!-- `mousedown.stop` supaya menekan kotak centang tidak memulai geseran kartu. -->
    <input
      v-if="selectable"
      type="checkbox"
      class="ui-checkbox shrink-0"
      :checked="selected"
      :aria-label="`Pilih ${employee.name}`"
      @mousedown.stop
      @click.stop
      @change="emit('toggle', employee.id)"
    >

    <div class="shrink-0">
      <img
        v-if="employee.photo_url"
        :src="employee.photo_url"
        :alt="employee.name"
        class="h-8 w-8 rounded-full border border-(--border-soft) object-cover"
      >
      <div
        v-else
        class="flex h-8 w-8 items-center justify-center rounded-full bg-(--primary)/10 text-[11px] font-bold text-(--primary)"
      >
        {{ initials(employee.name) }}
      </div>
    </div>

    <div class="min-w-0 flex-grow">
      <h4 class="truncate text-xs font-bold text-(--text-main)" :title="employee.name">
        {{ employee.name }}
      </h4>
      <p class="truncate text-[11px] text-(--text-muted)">
        {{ employee.department_name || 'Tanpa bagian' }}
      </p>
    </div>

    <span
      class="shrink-0 rounded-md border border-(--border-soft) bg-(--bg-elevated) px-1.5 py-0.5 text-[10px] font-semibold text-(--text-muted)"
    >
      {{ employee.employee_code || '-' }}
    </span>
  </article>
</template>
