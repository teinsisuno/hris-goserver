<template>
  <div class="space-y-4">
    <!-- Kepala halaman: judul + penanda work base (kiri), periode + aksi (kanan) -->
    <div class="flex flex-wrap items-center gap-3">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="ui-page-title">{{ title }}</h1>
          <span v-if="workBaseLabel" class="ui-badge ui-badge-neutral">{{ workBaseLabel }}</span>
        </div>
      </div>

      <div class="ml-auto flex flex-wrap items-center gap-2 print-hide">
        <select
          v-if="periods.length > 0"
          :value="periodId"
          class="ui-select w-48"
          aria-label="Periode"
          @change="$emit('update:periodId', $event.target.value)"
        >
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }}
          </option>
        </select>
        <span v-else class="text-sm italic text-(--text-muted)">Belum ada periode</span>

        <slot name="actions" />

        <BaseButton v-if="!hideExport" variant="primary" :disabled="exportDisabled" :loading="exporting" @click="$emit('export')">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export
        </BaseButton>
      </div>
    </div>

    <div v-if="$slots.filters" class="print-hide">
      <slot name="filters" />
    </div>

    <slot />
  </div>
</template>

<script setup>
import BaseButton from '@/Components/BaseButton.vue'

defineProps({
  title: { type: String, default: 'Laporan' },
  workBaseLabel: { type: String, default: '' },
  periods: { type: Array, default: () => [] },
  periodId: { type: [String, Number], default: '' },
  exportDisabled: { type: Boolean, default: false },
  exporting: { type: Boolean, default: false },
  hideExport: { type: Boolean, default: false },
})

defineEmits(['update:periodId', 'export'])
</script>
