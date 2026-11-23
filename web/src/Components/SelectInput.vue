<template>
  <div class="ui-field">
    <label v-if="label" class="ui-label" :class="{ 'ui-label-required': required }">
      {{ label }}
    </label>
    <select
      :value="modelValue"
      :disabled="disabled"
      :required="required"
      :class="selectClasses"
      @change="$emit('update:modelValue', $event.target.value)"
    >
      <option v-if="placeholder" value="" disabled>{{ placeholder }}</option>
      <option
        v-for="option in options"
        :key="option.value"
        :value="option.value"
      >
        {{ option.label }}
      </option>
    </select>
    <p v-if="error" class="ui-error">{{ error }}</p>
    <p v-else-if="helper" class="ui-help">{{ helper }}</p>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  modelValue: { type: [String, Number], default: '' },
  label: { type: String, default: '' },
  options: { type: Array, required: true },
  placeholder: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  error: { type: String, default: '' },
  helper: { type: String, default: '' },
  required: { type: Boolean, default: false },
})

defineEmits(['update:modelValue'])

const selectClasses = computed(() => {
  const classes = ['ui-select']
  if (props.error) classes.push('ui-select-error')
  return classes.join(' ')
})
</script>
