<script setup>
/**
 * Kartu satu pekerjaan (posisi) di Tab Bagian.
 *
 * Jumlah pemegang jabatan ditampilkan karena itulah pertanyaan yang paling sering
 * muncul saat merestrukturisasi: memindahkan pekerjaan ke bagian lain membawa
 * serta orang-orangnya, jadi besar dampaknya harus terbaca sebelum kartunya
 * digeser — bukan setelah konfirmasi muncul.
 */
const props = defineProps({
  position: { type: Object, required: true },
  employeeCount: { type: Number, default: 0 },
  draggable: { type: Boolean, default: true },
  canRename: { type: Boolean, default: false },
})

const emit = defineEmits(['dragstart', 'rename'])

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
    class="flex items-center gap-2 rounded-md border border-(--border-soft) bg-(--bg-card) p-2 shadow-sm transition-colors"
    :class="draggable
      ? 'cursor-grab hover:border-(--primary)/50 active:cursor-grabbing'
      : 'cursor-default'"
    @dragstart="handleDragStart"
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
