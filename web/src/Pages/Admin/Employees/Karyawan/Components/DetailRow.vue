<script setup>
/**
 * Satu baris data karyawan: label di kiri, nilai di kanan.
 *
 * Saat `editing`, bentuknya berubah jadi label di atas + slot (kontrol) —
 * kolom kanan halaman Detail Karyawan hanya sekitar 350px, jadi label sebaris
 * dengan input akan menghabiskan tempat ketikan.
 */
defineProps({
  label: { type: String, required: true },
  value: { type: [String, Number], default: null },
  editing: { type: Boolean, default: false },
  required: { type: Boolean, default: false },
})
</script>

<template>
  <div v-if="editing" class="space-y-1">
    <dt class="ui-label" :class="{ 'ui-label-required': required }">{{ label }}</dt>
    <dd><slot /></dd>
  </div>

  <div v-else class="flex items-start justify-between gap-4">
    <dt class="text-sm text-(--text-muted) shrink-0">{{ label }}</dt>
    <dd class="text-sm text-(--text-main) text-right break-words">{{ value || '-' }}</dd>
  </div>
</template>
