<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-300 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div v-if="show" class="fixed inset-0 z-40 bg-(--bg-scrim) backdrop-blur-sm" @click.self="handleBackdropClick" />
    </Transition>
    
    <Transition
      enter-active-class="transition duration-300 ease-out"
      enter-from-class="transform scale-95 opacity-0 translate-y-4"
      enter-to-class="transform scale-100 opacity-100 translate-y-0"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="transform scale-100 opacity-100 translate-y-0"
      leave-to-class="transform scale-95 opacity-0 translate-y-4"
    >
      <div v-if="show" class="fixed inset-0 z-50 flex items-center justify-center pointer-events-none p-4">
        <div :class="panelClasses">
          <div class="flex justify-between items-center px-4 py-3 border-b border-(--border-soft) shrink-0">
            <slot name="header">
              <h3 class="text-base font-semibold text-(--text-main)">{{ title }}</h3>
            </slot>
            <button
              v-if="closeable"
              class="ui-row-action shrink-0"
              @click="close"
            >
              <svg xmlns="http://www.w3.org/2000/svg" class="h-5 w-5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <line x1="18" y1="6" x2="6" y2="18" />
                <line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>

          <div :class="bodyClasses">
            <slot />
          </div>

          <div v-if="$slots.footer" :class="footerClasses">
            <slot name="footer" />
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script>
// Stack modal yang sedang terbuka, agar scroll-lock dan Escape tetap benar
// ketika dua modal tampil bersamaan (mis. daftar + form/konfirmasi).
let modalStack = []
let instanceSeq = 0
</script>

<script setup>
import { computed, watch, onBeforeUnmount } from 'vue'

const uid = ++instanceSeq

const props = defineProps({
  show: { type: Boolean, default: false },
  title: { type: String, default: '' },
  size: { type: String, default: 'md' },
  closeable: { type: Boolean, default: true },
  // Kelas tambahan untuk body; ganti padding bawaan bila perlu.
  bodyClass: { type: String, default: '' },
  // Kelas footer; bila diisi, menggantikan kelas bawaan sepenuhnya.
  footerClass: { type: String, default: '' },
})

const emit = defineEmits(['close'])

const sizeClasses = {
  sm: 'max-w-sm',
  md: 'max-w-lg',
  lg: 'max-w-2xl',
  xl: 'max-w-4xl',
}

const panelClasses = computed(() => {
  return `bg-(--bg-card) rounded-md shadow-2xl w-full pointer-events-auto ${sizeClasses[props.size] || sizeClasses.md} max-h-[90vh] flex flex-col`
})

// Header & footer tetap di tempat; hanya body yang bisa di-scroll.
const bodyClasses = computed(() => {
  return `flex-1 min-h-0 overflow-y-auto ${props.bodyClass || 'p-4'}`
})

const footerClasses = computed(() => {
  return `shrink-0 ${props.footerClass || 'px-4 py-3 border-t border-(--border-soft) flex justify-end gap-2'}`
})

function close() {
  emit('close')
}

function handleBackdropClick() {
  if (props.closeable) {
    close()
  }
}

function handleEscape(e) {
  // Hanya modal paling atas yang merespons Escape.
  if (e.key === 'Escape' && props.show && props.closeable && modalStack[modalStack.length - 1] === uid) {
    close()
  }
}

watch(() => props.show, (val) => {
  if (val) {
    if (!modalStack.includes(uid)) modalStack.push(uid)
    if (modalStack.length === 1) document.body.style.overflow = 'hidden'
    document.addEventListener('keydown', handleEscape)
  } else {
    modalStack = modalStack.filter((id) => id !== uid)
    if (modalStack.length === 0) document.body.style.overflow = ''
    document.removeEventListener('keydown', handleEscape)
  }
}, { immediate: true })

onBeforeUnmount(() => {
  modalStack = modalStack.filter((id) => id !== uid)
  if (modalStack.length === 0) document.body.style.overflow = ''
  document.removeEventListener('keydown', handleEscape)
})
</script>
