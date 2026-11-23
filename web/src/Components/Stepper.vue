<script setup>
/**
 * Indikator langkah untuk form bertahap (wizard).
 *
 * Hanya menampilkan posisi, tidak mengatur isi langkah — pemanggil yang memegang
 * `currentStep` dan memutuskan boleh-tidaknya pindah langkah. `clickable` dipakai
 * untuk membolehkan kembali ke langkah yang **sudah dilewati**; langkah di depan
 * tidak bisa diklik, supaya validasi per langkah tidak bisa dilompati.
 *
 * Bentuknya memakai kelas `.ui-step*` yang sudah disiapkan di `app.css`
 * (uistyle.md §3: HTML mentah memakai kelas `.ui-*`, bukan utility Tailwind).
 */
const props = defineProps({
  // [{ label: 'Data Pribadi' }, ...] — nomor langkah diambil dari urutan.
  steps: { type: Array, required: true },
  currentStep: { type: Number, default: 1 },
  clickable: { type: Boolean, default: false },
})

const emit = defineEmits(['step-click'])

const isDone = (number) => number < props.currentStep
const isCurrent = (number) => number === props.currentStep
const canJump = (number) => props.clickable && number < props.currentStep

function dotClass(number) {
  if (isDone(number)) return 'ui-step-dot-done'
  if (isCurrent(number)) return 'ui-step-dot-active'
  return ''
}

function labelClass(number) {
  if (isCurrent(number)) return 'ui-step-label-active'
  if (isDone(number)) return 'ui-step-label-done'
  return ''
}

function jump(number) {
  if (canJump(number)) emit('step-click', number)
}
</script>

<template>
  <ol class="ui-steps">
    <li v-for="(step, index) in steps" :key="step.key ?? index" class="ui-step">
      <button
        type="button"
        class="ui-step-btn"
        :disabled="!canJump(index + 1)"
        @click="jump(index + 1)"
      >
        <span :class="['ui-step-dot', dotClass(index + 1)]">
          <i v-if="isDone(index + 1)" class="bx bx-check" />
          <template v-else>{{ index + 1 }}</template>
        </span>
        <span :class="['ui-step-label', labelClass(index + 1)]">{{ step.label }}</span>
      </button>

      <div
        v-if="index < steps.length - 1"
        :class="['ui-step-line', { 'ui-step-line-done': isDone(index + 1) }]"
      />
    </li>
  </ol>
</template>
