<template>
  <Badge :variant="variant" :size="size">{{ label }}</Badge>
</template>

<script setup>
import { computed } from 'vue'
import Badge from './Badge.vue'

/**
 * Badge status kepegawaian — satu tempat merender label + warna status.
 *
 * Label dan warnanya datang dari API (`employment_status_label`,
 * `employment_status_warna`) yang membacanya dari tabel `konstanta`. Komponen
 * ini sengaja tidak menyimpan daftar status apa pun, jadi menambah status baru
 * di halaman Konstanta langsung terpakai di sini tanpa mengubah kode — dulu ada
 * lima salinan daftar status yang tersebar di Vue.
 */
const props = defineProps({
  label: { type: String, default: null },
  warna: { type: String, default: null },
  kode: { type: String, default: null },
  size: { type: String, default: 'sm' },
})

// Varian yang dikenal Badge.vue. Nilai asing dari Konstanta jatuh ke 'neutral',
// bukan diam-diam jadi 'primary' — supaya salah tulis di data tidak menipu.
const VARIAN = ['primary', 'success', 'warning', 'danger', 'info', 'neutral']

const variant = computed(() => (VARIAN.includes(props.warna) ? props.warna : 'neutral'))

const label = computed(() => props.label || props.kode || 'Tanpa Status')
</script>
