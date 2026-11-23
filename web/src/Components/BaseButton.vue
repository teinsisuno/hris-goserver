<template>
  <button
    :type="type"
    :disabled="disabled || loading"
    :class="buttonClasses"
    v-bind="$attrs"
  >
    <span v-if="loading" class="inline-flex">
      <svg class="animate-spin h-4 w-4" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
        <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
        <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
      </svg>
    </span>
    <span v-if="$slots['icon-left'] && !loading" class="inline-flex">
      <slot name="icon-left" />
    </span>
    <slot />
    <span v-if="$slots['icon-right'] && !loading" class="inline-flex">
      <slot name="icon-right" />
    </span>
  </button>
</template>

<script setup>
import { computed } from 'vue'

defineOptions({ inheritAttrs: false })

const props = defineProps({
  variant: { type: String, default: 'primary' },
  size: { type: String, default: 'md' },
  loading: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  type: { type: String, default: 'button' },
})

// Resep ada di resources/css/app.css (@layer components).
// uistyle.md: sm = h-8/px-2, md = h-9/px-3, lg & xl = md.
// `hero` hanya untuk landing/marketing.
const sizeClasses = {
  sm: 'ui-btn-sm',
  md: 'ui-btn-md',
  lg: 'ui-btn-md',
  xl: 'ui-btn-md',
  hero: 'ui-btn-hero',
}

const variantClasses = {
  primary: 'ui-btn-primary',
  secondary: 'ui-btn-secondary',
  danger: 'ui-btn-danger',
  success: 'ui-btn-success',
  warning: 'ui-btn-warning',
  ghost: 'ui-btn-ghost',
}

const buttonClasses = computed(() => {
  const size = sizeClasses[props.size] || sizeClasses.md
  const variant = variantClasses[props.variant] || variantClasses.primary
  return `ui-btn ${size} ${variant}`
})
</script>
