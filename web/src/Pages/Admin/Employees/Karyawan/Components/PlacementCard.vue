<script setup>
/**
 * Kartu karyawan di papan penempatan.
 *
 * Sengaja ringkas: papan memuat ratusan kartu sekaligus, jadi hanya identitas
 * yang perlu terbaca saat menggeser. Jabatan dipakai sebagai pembeda utama.
 *
 * Kotak centang dipakai untuk memilih banyak kartu sekaligus — papan ini sering
 * dipakai memindahkan ratusan karyawan yang baru diimpor, dan menggeser satu per
 * satu tidak masuk akal. Kartu yang tercentang disorot supaya jelas mana saja
 * yang akan ikut berpindah.
 */
import Badge from '../../../../../Components/Badge.vue'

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

    <div class="shrink-0">
      <img
        v-if="employee.photo_url"
        :src="employee.photo_url"
        :alt="employee.name"
        class="w-9 h-9 rounded-full object-cover border border-(--border-soft)"
      >
      <div
        v-else
        class="w-9 h-9 rounded-full bg-(--primary)/10 text-(--primary) flex items-center justify-center font-bold text-xs"
      >
        {{ getInitials(employee.name) }}
      </div>
    </div>

    <div class="min-w-0 flex-grow">
      <h4 class="text-xs font-bold text-(--text-main) truncate">{{ employee.name }}</h4>
      <p class="text-[11px] text-(--text-muted) truncate">
        {{ employee.position_name || employee.employment_status_label || 'Tanpa jabatan' }}
      </p>
      <Badge v-if="!employee.is_active" variant="danger" class="mt-0.5">Non-aktif</Badge>
    </div>

    <span class="shrink-0 text-[10px] font-semibold px-1.5 py-0.5 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted)">
      {{ employee.employee_code || '-' }}
    </span>
  </div>
</template>
