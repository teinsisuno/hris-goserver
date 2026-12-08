<script setup>
import { onMounted, ref, watch } from 'vue'

const props = defineProps({
  modelValue: { type: String, default: '' },
  height: { type: Number, default: 220 },
})
const emit = defineEmits(['update:modelValue'])

const canvas = ref(null)
let ctx = null
let drawing = false
let last = null
const history = []

function resize() {
  const el = canvas.value
  if (!el) return
  const ratio = window.devicePixelRatio || 1
  el.width = el.clientWidth * ratio
  el.height = props.height * ratio
  ctx = el.getContext('2d')
  ctx.scale(ratio, ratio)
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, el.clientWidth, props.height)
  ctx.strokeStyle = '#111827'
  ctx.lineWidth = 2
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  if (props.modelValue) {
    const img = new Image()
    img.onload = () => ctx.drawImage(img, 0, 0, el.clientWidth, props.height)
    img.src = props.modelValue
  }
}

function point(event) {
  const rect = canvas.value.getBoundingClientRect()
  return { x: event.clientX - rect.left, y: event.clientY - rect.top }
}

function start(event) {
  if (!ctx) return
  drawing = true
  last = point(event)
  canvas.value.setPointerCapture?.(event.pointerId)
  history.push(ctx.getImageData(0, 0, canvas.value.width, canvas.value.height))
}

function move(event) {
  if (!drawing || !ctx) return
  const next = point(event)
  ctx.beginPath()
  ctx.moveTo(last.x, last.y)
  ctx.lineTo(next.x, next.y)
  ctx.stroke()
  last = next
}

function end() {
  if (!drawing) return
  drawing = false
  emit('update:modelValue', canvas.value.toDataURL('image/png'))
}

function clear() {
  if (!ctx) return
  history.length = 0
  ctx.fillStyle = '#ffffff'
  ctx.fillRect(0, 0, canvas.value.clientWidth, props.height)
  emit('update:modelValue', '')
}

function undo() {
  if (!ctx || history.length === 0) return
  const previous = history.pop()
  ctx.putImageData(previous, 0, 0)
  emit('update:modelValue', canvas.value.toDataURL('image/png'))
}

watch(() => props.modelValue, (value) => {
  if (!ctx || value) return
  clear()
})

onMounted(resize)
</script>

<template>
  <div class="space-y-2">
    <canvas
      ref="canvas"
      class="w-full rounded-lg border border-(--border-strong) bg-white touch-none"
      :style="{ height: height + 'px' }"
      @pointerdown.prevent="start"
      @pointermove.prevent="move"
      @pointerup.prevent="end"
      @pointerleave="end"
    />
    <div class="flex gap-2">
      <button type="button" class="text-xs text-(--text-muted) hover:underline" @click="undo">Undo</button>
      <button type="button" class="text-xs text-(--danger) hover:underline" @click="clear">Hapus</button>
    </div>
  </div>
</template>
