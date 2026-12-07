<script setup>
/**
 * Cangkang satu kolom papan kelompok kerja.
 *
 * Dipakai kedua tab: kolom Bagian berisi kartu pekerjaan, kolom Pekerjaan berisi
 * kartu karyawan. Isinya diserahkan lewat slot supaya kolom tidak perlu tahu apa
 * yang sedang dikelompokkan.
 *
 * Bentuknya mengikuti kolom papan Grouping Karyawan (`Grouping/Components/
 * KanbanColumn.vue`): kepala berikon, jumlah isi sebagai baris "N orang", dan
 * tinggi isi dibatasi token `--table-max-h` dengan gulirannya sendiri. Papan
 * kelompok kerja bisa memuat puluhan kartu per kolom, jadi tanpa batas itu satu
 * kolom memanjang jauh ke bawah dan kolom lain tidak lagi sejajar dengannya.
 *
 * Kolom tetap boleh kosong dan tetap bisa jadi sasaran geser — tinggi minimum
 * drop zone diatur lewat CSS scoped, bukan class Tailwind, karena token spacing
 * proyek ini tidak punya ukuran untuk keperluan itu.
 */
import { computed } from 'vue'

const props = defineProps({
  title: { type: String, required: true },
  code: { type: String, default: null },
  // Nama ikon Boxicon tanpa awalan `bx` — kepala kolom menambahkannya sendiri.
  icon: { type: String, default: 'bx-folder' },
  // Jumlah kartu di dalam kolom — juga penentu kapan teks kosong ditampilkan.
  count: { type: Number, default: 0 },
  // Satuan isi kolom: "orang" untuk kartu karyawan, "pekerjaan" untuk kartu posisi.
  unit: { type: String, default: 'pekerjaan' },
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
  <section class="flex w-60 shrink-0 flex-col">
    <!-- Kepala kolom — bentuknya sama dengan papan Grouping Karyawan. -->
    <header
      class="mb-2 flex items-center justify-between gap-2 rounded-md border-t-2 px-3 py-2"
      :class="muted
        ? 'border-t-(--text-soft) bg-(--bg-elevated)'
        : 'border-t-(--primary) bg-(--bg-elevated)'"
    >
      <div class="flex min-w-0 items-center gap-2">
        <div
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-(--border-soft) bg-(--bg-card)"
          :class="muted ? 'text-(--text-muted)' : 'text-(--primary)'"
        >
          <i :class="['bx', icon, 'text-lg']" aria-hidden="true"></i>
        </div>

        <div class="min-w-0">
          <p
            v-if="code"
            class="truncate text-[10px] font-semibold uppercase tracking-wide text-(--text-soft)"
          >
            {{ code }}
          </p>
          <h3 class="truncate text-xs font-bold text-(--text-main)" :title="title">{{ title }}</h3>
          <p class="text-xs text-(--text-muted)">{{ count }} {{ unit }}</p>
        </div>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <input
          v-if="selectable"
          type="checkbox"
          class="ui-checkbox shrink-0"
          :checked="allSelected"
          :indeterminate="partlySelected"
          :aria-label="`Pilih semua di ${title}`"
          @change="emit('toggle-all')"
        >

        <slot name="actions" />
      </div>
    </header>

    <div
      class="board-drop flex flex-1 flex-col gap-2 overflow-y-auto rounded-md border-2 border-dashed p-2 transition-colors"
      :class="[
        dragging && droppable
          ? 'border-(--primary) bg-(--primary-soft)'
          : 'border-(--border-soft) bg-(--bg-elevated)',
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
/* Sama seperti papan Grouping Karyawan (`uistyle.md` §10.2 butir 6): tinggi area
   jatuh dibatasi token yang juga dipakai area gulir tabel, dan kolom yang lebih
   panjang menggulir sendiri alih-alih memanjangkan halaman. */
.board-drop {
  min-height: 5rem;
  max-height: var(--table-max-h);
}
</style>
