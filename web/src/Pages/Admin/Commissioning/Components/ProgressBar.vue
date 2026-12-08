<script setup>
import { computed } from 'vue'

const props = defineProps({
  label: { type: String, default: '' },
  done: { type: Number, default: 0 },
  total: { type: Number, default: 0 },
})

const percent = computed(() => {
  if (!props.total) return 0
  return Math.min(100, Math.round((props.done / props.total) * 100))
})
</script>

<template>
  <div class="space-y-1">
    <div class="flex items-center justify-between text-xs">
      <span class="font-medium text-(--text-main)">{{ label }}</span>
      <span class="text-(--text-muted)">{{ done }}/{{ total }} · {{ percent }}%</span>
    </div>
    <div class="h-2 rounded-full bg-(--bg-elevated) overflow-hidden">
      <div class="h-full rounded-full bg-(--primary) transition-all" :style="{ width: percent + '%' }"></div>
    </div>
  </div>
</template>
