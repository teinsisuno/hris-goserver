<script setup>
/**
 * Cangkang satu kolom papan kelompok kerja.
 *
 * Dipakai kedua tab: kolom Bagian berisi kartu pekerjaan, kolom Pekerjaan berisi
 * kartu karyawan. Isinya diserahkan lewat slot supaya kolom tidak perlu tahu apa
 * yang sedang dikelompokkan.
 *
 * Tinggi minimum drop zone diatur lewat CSS scoped, bukan class Tailwind: kolom
 * kosong tanpa tinggi sama sekali tidak bisa jadi sasaran geser, dan token
 * spacing proyek ini tidak punya ukuran untuk keperluan itu.
 *
 * Sengaja **tanpa** `max-height`/`overflow-y` sendiri (uistyle.md §10.6/§10.8) —
 * yang menggulir adalah dokumen, dan satu-satunya scroller baru di halaman ini
 * adalah strip horizontal di papan.
 */
import { computed } from 'vue'

const props = defineProps({
  title: { type: String, required: true },
  code: { type: String, default: null },
  // Jumlah kartu di dalam kolom — juga penentu kapan teks kosong ditampilkan.
  count: { type: Number, default: 0 },
  // Kolom penampung (mis. "Belum Berposisi") diberi warna netral, bukan aksen.
  muted: { type: Boolean, default: false },
  // Kolom yang tidak boleh menerima kartu tetap menampilkan isinya, tapi diam saat digeser.
  droppable: { type: Boolean, default: true },
  dragging: { type: Boolean, default: false },
  emptyText: { type: String, default: 'Belum ada isi' },
  // Pilih-banyak: kotak centang di kepala kolom memilih semua kartu yang tampak.
  selectable: { type: Boolean, default: false },
  selectedCount: { type: Number, default: 0 },
})

const emit = defineEmits(['drop', 'toggle-all'])

const allSelected = computed(() => props.count > 0 && props.selectedCount === props.count)
// Keadaan "sebagian" pada kotak centang kepala kolom.
const partlySelected = computed(() => props.selectedCount > 0 && !allSelected.value)

function handleDrop() {
  if (!props.droppable) return

  emit('drop')
}
</script>

<template>
  <section class="flex w-64 shrink-0 flex-col gap-2">
    <header
      class="flex items-center gap-2 rounded-md border border-(--border-soft) border-t-2 bg-(--bg-card) px-3 py-2"
      :class="muted ? 'border-t-(--text-soft)' : 'border-t-(--primary)'"
    >
      <input
        v-if="selectable"
        type="checkbox"
        class="ui-checkbox shrink-0"
        :checked="allSelected"
        :indeterminate="partlySelected"
        :aria-label="`Pilih semua di ${title}`"
        @change="emit('toggle-all')"
      >

      <div class="min-w-0 flex-grow">
        <p v-if="code" class="text-[10px] font-semibold uppercase tracking-wide text-(--text-soft)">
          {{ code }}
        </p>
        <h3 class="truncate text-sm font-bold text-(--text-main)" :title="title">{{ title }}</h3>
      </div>

      <span class="ui-badge ui-badge-neutral shrink-0">{{ count }}</span>

      <slot name="actions" />
    </header>

    <div
      class="board-drop flex flex-col gap-2 rounded-md border-2 border-dashed p-2 transition-colors"
      :class="[
        dragging && droppable
          ? 'border-(--primary) bg-(--primary-glow)'
          : 'border-(--border-soft) bg-(--bg-elevated)/30',
        dragging && !droppable ? 'opacity-60' : '',
      ]"
      @dragover.prevent
      @drop="handleDrop"
    >
      <slot />

      <p v-if="count === 0" class="px-2 py-4 text-center text-[11px] text-(--text-soft)">
        {{ emptyText }}
      </p>
    </div>
  </section>
</template>

<style scoped>
/* Kolom kosong harus tetap punya tinggi agar bisa jadi sasaran geser. */
.board-drop {
  min-height: 5rem;
}
</style>
