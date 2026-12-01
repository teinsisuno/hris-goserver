<template>
  <div ref="wrapperRef" class="ui-field">
    <label v-if="label" class="block text-sm font-medium text-(--text-main) mb-1">{{ label }}</label>
    <div class="relative">
      <!-- Chip + search input -->
      <div
        class="flex flex-wrap items-center gap-1 rounded-md border border-(--border-soft) bg-(--bg-card) px-1.5 py-1 transition-colors focus-within:border-(--primary) focus-within:ring-4 focus-within:ring-(--primary-glow)"
        :class="{ 'opacity-50 cursor-not-allowed': disabled }"
      >
        <span
          v-for="option in selectedOptions"
          :key="option.value"
          class="inline-flex items-center gap-1 rounded bg-(--bg-elevated) px-2 py-0.5 text-xs text-(--text-main)"
        >
          {{ option.label }}
          <button
            type="button"
            class="text-(--text-muted) hover:text-(--danger)"
            :disabled="disabled"
            :aria-label="'Hapus ' + option.label"
            @click.stop="removeValue(option.value)"
          >
            ×
          </button>
        </span>
        <input
          ref="inputRef"
          type="text"
          :value="query"
          :disabled="disabled"
          :placeholder="placeholder || 'Cari...'"
          autocomplete="off"
          class="min-w-32 flex-1 bg-transparent px-1 py-0.5 text-xs text-(--text-main) outline-none placeholder:text-(--text-muted)"
          @input="onInput"
          @focus="onFocus"
          @blur="onBlur"
          @keydown="onKeydown"
        />
      </div>

      <!-- Suggestions -->
      <Transition name="combobox-dropdown">
        <ul
          v-if="open && availableOptions.length > 0"
          class="absolute z-50 mt-1 w-full max-h-60 overflow-y-auto rounded-md border border-(--border-soft) bg-(--bg-card) shadow-lg py-1"
        >
          <li
            v-for="(option, idx) in availableOptions"
            :key="option.value"
            ref="optionRefs"
            :class="[
              'px-3 py-2 cursor-pointer text-sm transition-colors',
              idx === highlightedIndex
                ? 'bg-(--primary)/10 text-(--primary)'
                : 'text-(--text-main) hover:bg-(--bg-elevated)'
            ]"
            @mousedown.prevent="addOption(option)"
            @mouseenter="highlightedIndex = idx"
          >
            {{ option.label }}
          </li>
        </ul>
      </Transition>

      <!-- Empty state -->
      <Transition name="combobox-dropdown">
        <div
          v-if="open && query && availableOptions.length === 0"
          class="absolute z-50 mt-1 w-full rounded-md border border-(--border-soft) bg-(--bg-card) shadow-lg py-3 px-3 text-center text-sm text-(--text-muted)"
        >
          {{ emptyText }} untuk "{{ query }}"
        </div>
      </Transition>
    </div>
    <p v-if="error" class="text-xs text-(--danger) mt-1">{{ error }}</p>
    <p v-else-if="helper" class="text-xs text-(--text-muted) mt-1">{{ helper }}</p>
  </div>
</template>

<script setup>
import { ref, computed, nextTick, onMounted, onBeforeUnmount } from 'vue'

const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  options: { type: Array, required: true },
  label: { type: String, default: '' },
  placeholder: { type: String, default: 'Cari...' },
  disabled: { type: Boolean, default: false },
  error: { type: String, default: '' },
  helper: { type: String, default: '' },
  emptyText: { type: String, default: 'Tidak ada hasil' },
})

const emit = defineEmits(['update:modelValue'])

const wrapperRef = ref(null)
const inputRef = ref(null)
const optionRefs = ref([])

const open = ref(false)
const query = ref('')
const highlightedIndex = ref(-1)

// ID yang tersimpan tetapi tidak ada di daftar (mis. karyawan tidak termuat)
// tetap ditampilkan sebagai `#id` supaya tidak hilang saat disimpan ulang.
const selectedOptions = computed(() =>
  props.modelValue.map(
    (id) => props.options.find((option) => option.value === id) || { value: id, label: '#' + id },
  ),
)

const availableOptions = computed(() => {
  const q = query.value.trim().toLowerCase()
  return props.options.filter((option) => {
    if (props.modelValue.includes(option.value)) return false
    if (!q) return true
    return option.label.toLowerCase().includes(q)
  })
})

function addOption(option) {
  if (props.disabled || props.modelValue.includes(option.value)) return
  emit('update:modelValue', [...props.modelValue, option.value])
  query.value = ''
  highlightedIndex.value = -1
  open.value = true
  nextTick(() => inputRef.value?.focus())
}

function removeValue(value) {
  if (props.disabled) return
  emit('update:modelValue', props.modelValue.filter((v) => v !== value))
}

function onInput(event) {
  query.value = event.target.value
  open.value = true
  highlightedIndex.value = availableOptions.value.length ? 0 : -1
}

function onFocus() {
  if (props.disabled) return
  open.value = true
}

function onBlur() {
  // Tunda supaya mousedown pada opsi/× sempat diproses sebelum menutup.
  setTimeout(() => {
    if (wrapperRef.value && !wrapperRef.value.contains(document.activeElement)) {
      close()
    }
  }, 150)
}

function close() {
  open.value = false
  query.value = ''
  highlightedIndex.value = -1
}

function onKeydown(event) {
  switch (event.key) {
    case 'ArrowDown':
      open.value = true
      highlightedIndex.value = Math.min(
        highlightedIndex.value + 1,
        availableOptions.value.length - 1,
      )
      event.preventDefault()
      scrollToHighlighted()
      break
    case 'ArrowUp':
      highlightedIndex.value = Math.max(highlightedIndex.value - 1, 0)
      event.preventDefault()
      scrollToHighlighted()
      break
    case 'Enter':
      if (
        open.value &&
        highlightedIndex.value >= 0 &&
        highlightedIndex.value < availableOptions.value.length
      ) {
        addOption(availableOptions.value[highlightedIndex.value])
        event.preventDefault()
      }
      break
    case 'Escape':
      close()
      event.preventDefault()
      break
    case 'Backspace':
      if (query.value === '' && props.modelValue.length > 0) {
        removeValue(props.modelValue[props.modelValue.length - 1])
        event.preventDefault()
      }
      break
  }
}

function scrollToHighlighted() {
  nextTick(() => {
    optionRefs.value[highlightedIndex.value]?.scrollIntoView({ block: 'nearest' })
  })
}

// Tutup saat klik di luar pada mousedown, bukan click: memilih opsi memakai
// mousedown dan me-render ulang daftar, sehingga target `click` yang menyusul
// bisa jatuh ke luar wrapper dan menutup dropdown setelah menambah.
function onOutsidePointerDown(event) {
  if (wrapperRef.value && !wrapperRef.value.contains(event.target)) {
    close()
  }
}

onMounted(() => {
  document.addEventListener('mousedown', onOutsidePointerDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onOutsidePointerDown)
})
</script>

<style scoped>
.combobox-dropdown-enter-active {
  transition: opacity 0.15s ease, transform 0.15s ease;
}
.combobox-dropdown-leave-active {
  transition: opacity 0.1s ease, transform 0.1s ease;
}
.combobox-dropdown-enter-from {
  opacity: 0;
  transform: translateY(-6px);
}
.combobox-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}
</style>
