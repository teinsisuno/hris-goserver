<script setup>
/**
 * Kartu satu pekerjaan (posisi) di Tab Bagian.
 *
 * Jumlah pemegang jabatan ditampilkan karena itulah pertanyaan yang paling sering
 * muncul saat merestrukturisasi: memindahkan pekerjaan ke bagian lain membawa
 * serta orang-orangnya, jadi besar dampaknya harus terbaca sebelum kartunya
 * digeser — bukan setelah konfirmasi muncul.
 *
 * Pilih-banyak memakai kotak centang seperti kartu karyawan di Tab Pekerjaan:
 * memindahkan beberapa pekerjaan sekaligus adalah pekerjaan yang sama bentuknya
 * dengan memindahkan beberapa karyawan sekaligus. Klik di badan kartu juga
 * mencentang kartu itu, sama seperti kartu papan Grouping Karyawan.
 */
const props = defineProps({
  position: { type: Object, required: true },
  employeeCount: { type: Number, default: 0 },
  draggable: { type: Boolean, default: true },
  canRename: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
})

const emit = defineEmits(['dragstart', 'rename', 'toggle'])

function handleDragStart(event) {
  if (!props.draggable) {
    event.preventDefault()

    return
  }

  emit('dragstart', props.position.id)
}
</script>

<template>
  <article
    :draggable="draggable"
    class="flex items-center gap-2 rounded-md border bg-(--bg-card) p-2 shadow-sm transition-colors"
    :class="[
      draggable
        ? 'cursor-grab hover:border-(--primary)/50 active:cursor-grabbing'
        : 'cursor-default',
      selected ? 'border-(--primary) ring-1 ring-(--primary)/40' : 'border-(--border-soft)',
    ]"
    @dragstart="handleDragStart"
    @click="selectable && emit('toggle', position.id)"
  >
    <!-- `mousedown.stop` supaya menekan kotak centang tidak memulai geseran kartu. -->
    <input
      v-if="selectable"
      type="checkbox"
      class="ui-checkbox shrink-0"
      :checked="selected"
      :aria-label="`Pilih ${position.name}`"
      @mousedown.stop
      @click.stop
      @change="emit('toggle', position.id)"
    >

    <div class="min-w-0 flex-grow">
      <p v-if="position.code" class="text-[10px] font-semibold uppercase tracking-wide text-(--text-soft)">
        {{ position.code }}
      </p>
      <h4 class="truncate text-xs font-bold text-(--text-main)" :title="position.name">
        {{ position.name }}
      </h4>
    </div>

    <span
      class="shrink-0 text-[10px] font-semibold text-(--text-muted)"
      :title="`${employeeCount} karyawan menjabat pekerjaan ini`"
    >
      <i class="bx bx-user text-xs" aria-hidden="true"></i>
      {{ employeeCount }}
    </span>

    <button
      v-if="canRename"
      type="button"
      class="ui-row-action ui-row-action-primary shrink-0"
      :aria-label="`Ganti nama pekerjaan ${position.name}`"
      title="Ganti nama pekerjaan"
      @click.stop="emit('rename', position)"
    >
      <i class="bx bx-pencil text-sm" aria-hidden="true"></i>
    </button>
  </article>
</template>
