<template>
  <div class="space-y-3">
    <!-- Bar atas: work base (kiri) + aksi kelompok / halaman (kanan) -->
    <div class="flex flex-wrap items-center gap-3 border-b border-(--border-soft) pb-2 print-hide">
      <div class="flex min-w-0 items-center gap-2">
        <span class="text-[11px] font-semibold uppercase tracking-wide text-(--text-muted)">Work Base</span>

        <select
          v-if="workBases.length > 0"
          :value="modelValue"
          class="ui-select w-60"
          aria-label="Work base"
          @change="$emit('update:modelValue', $event.target.value)"
        >
          <option v-for="wb in workBases" :key="wb.code" :value="wb.code">
            {{ wb.code }} — {{ wb.name }}
          </option>
        </select>

        <span v-else class="text-sm italic text-(--text-muted)">Belum ada work base</span>
      </div>

      <div class="ml-auto flex items-center gap-2">
        <BaseButton v-if="canManage" variant="secondary" size="sm" @click="$emit('open-settings')">
          <template #icon-left><i class="bx bx-cog text-base"></i></template>
          Pengaturan
        </BaseButton>

        <BaseButton v-if="group && showExportGroup" variant="secondary" size="sm" @click="$emit('export-group')">
          <template #icon-left><i class="bx bx-download text-base"></i></template>
          Export Grup
        </BaseButton>
      </div>
    </div>

    <div class="flex gap-4">
      <!-- Rail vertikal: satu ikon per halaman dalam kelompok -->
      <nav
        v-if="group && group.pages.length > 1"
        class="flex w-12 shrink-0 flex-col items-center gap-1 self-start rounded-md border border-(--border-soft) bg-(--bg-elevated) py-2 print-hide"
        :aria-label="group.label"
      >
        <button
          v-for="page in group.pages"
          :key="page.key"
          type="button"
          class="inline-flex h-9 w-9 items-center justify-center rounded-md transition-colors"
          :class="page.key === activePage
            ? 'bg-(--primary-soft) text-(--primary)'
            : 'text-(--text-muted) hover:bg-(--bg-hover) hover:text-(--text-main)'"
          :title="page.label"
          :aria-label="page.label"
          :aria-current="page.key === activePage ? 'page' : undefined"
          @click="$emit('navigate', page.key)"
        >
          <i :class="[page.icon || 'bx bx-file', 'text-xl']"></i>
        </button>
      </nav>

      <!-- Konten halaman -->
      <div class="min-w-0 flex-1">
        <slot />
      </div>
    </div>
  </div>
</template>

<script setup>
import BaseButton from '@/Components/BaseButton.vue'

defineProps({
  group: { type: Object, default: null },
  activePage: { type: String, default: '' },
  workBases: { type: Array, default: () => [] },
  modelValue: { type: String, default: '' },
  canManage: { type: Boolean, default: true },
  showExportGroup: { type: Boolean, default: true },
})

defineEmits(['update:modelValue', 'open-settings', 'export-group', 'navigate'])
</script>
