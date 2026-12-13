<template>
  <div class="ui-field">
    <label v-if="label" class="ui-label" :class="{ 'ui-label-required': required }">
      {{ label }}
    </label>
    <div class="relative">
      <div v-if="$slots.icon" class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
        <slot name="icon" />
      </div>
      <input
        :type="type"
        :value="modelValue"
        :placeholder="placeholder"
        :disabled="disabled"
        :required="required"
        :min="min"
        :class="inputClasses"
        @input="$emit('update:modelValue', $event.target.value)"
      />
    </div>
    <p v-if="error" class="ui-error">{{ error }}</p>
    <p v-else-if="helper" class="ui-help">{{ helper }}</p>
  </div>
</template>

<script setup>
import { computed, useSlots } from 'vue'

const props = defineProps({
  modelValue: { type: [String, Number], default: '' },
  label: { type: String, default: '' },
  type: { type: String, default: 'text' },
  placeholder: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  error: { type: String, default: '' },
  helper: { type: String, default: '' },
  required: { type: Boolean, default: false },
  min: { type: [String, Number], default: undefined },
})

defineEmits(['update:modelValue'])

const slots = useSlots()

const inputClasses = computed(() => {
  const classes = ['ui-input']
  if (slots.icon) classes.push('ui-input-icon')
  if (props.error) classes.push('ui-input-error')
  return classes.join(' ')
})
</script>
