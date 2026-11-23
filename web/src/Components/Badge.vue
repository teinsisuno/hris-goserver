<template>
  <span :class="badgeClasses">
    <slot />
  </span>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  variant: { type: String, default: 'primary' },
  size: { type: String, default: 'sm' },
})

// Resep dasar ada di app.css (.ui-badge). Utility di sini menimpa untuk size md.
const sizeClasses = {
  sm: '',
  md: 'h-6 px-2.5 text-sm',
}

const variantClasses = {
  primary: 'ui-badge-primary',
  success: 'ui-badge-success',
  warning: 'ui-badge-warning',
  danger: 'ui-badge-danger',
  info: 'ui-badge-primary',
  neutral: 'ui-badge-neutral',
}

const badgeClasses = computed(() => {
  return `ui-badge ${sizeClasses[props.size] ?? sizeClasses.sm} ${variantClasses[props.variant] || variantClasses.primary}`
})
</script>
