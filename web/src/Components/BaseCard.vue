<template>
  <div :class="cardClasses">
    <div v-if="$slots.header || $slots.title || $slots.subtitle || $slots.actions" class="ui-card-header">
      <div v-if="$slots.header">
        <slot name="header" />
      </div>
      <template v-else>
        <div>
          <h3 v-if="$slots.title" class="text-base font-semibold text-(--text-main)">
            <slot name="title" />
          </h3>
          <p v-if="$slots.subtitle" class="text-xs text-(--text-muted)">
            <slot name="subtitle" />
          </p>
        </div>
        <div v-if="$slots.actions">
          <slot name="actions" />
        </div>
      </template>
    </div>

    <slot />

    <div v-if="$slots.footer" class="border-t border-(--border-soft) pt-3 mt-3">
      <slot name="footer" />
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  // Default p-4 (16px). Utility Tailwind yang dioper akan menimpa .ui-card.
  padding: { type: String, default: 'p-4' },
  hoverable: { type: Boolean, default: false },
})

const cardClasses = computed(() => {
  const base = `ui-card transition-all duration-300 ${props.padding}`
  if (props.hoverable) {
    return `${base} hover:shadow-lg hover:-translate-y-1 hover:border-(--primary)/50 cursor-pointer`
  }
  return base
})
</script>
