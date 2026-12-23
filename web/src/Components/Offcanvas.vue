<script setup>
/**
 * Panel samping (slide-over) generik — meluncur dari kanan.
 *
 * Bedanya dari `BaseModal` bukan sekadar animasi: modal menutup pandangan ke
 * tengah layar dan lebarnya dibatasi (`max-w-sm…xl`), sedangkan panel ini
 * dipakai untuk pekerjaan yang isinya panjang dan berkelanjutan — mis. mengelola
 * daftar master sambil halaman di belakangnya tetap terlihat. Karena itu
 * tingginya penuh (`h-screen`) dan lebarnya bisa dilebarkan lewat `size`.
 *
 * `PageSettingOffcanvas.vue` adalah satu-satunya slide-over lain di aplikasi ini,
 * tetapi ia terikat `usePageSettingStore()` (tanpa props, slot, maupun emit),
 * jadi tidak bisa dipakai ulang di luar pengaturan halaman. Komponen ini
 * mengambil strukturnya — Teleport, dua `<Transition>`, kunci gulir body,
 * tombol Esc — dengan dua perbaikan: lebar mengikuti prop `size`, dan backdrop
 * memakai token `--bg-scrim`, bukan warna hitam hardcode (uistyle §0/§7).
 *
 * Contoh:
 *   <Offcanvas :show="isOpen" title="Pengaturan Grouping" size="lg" @close="isOpen = false">
 *     isi panel
 *     <template #footer>…</template>
 *   </Offcanvas>
 */
import { computed, onBeforeUnmount, watch } from 'vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  // sm = panel sempit (form ringkas), md = bawaan, lg = tabel/form lebar.
  size: { type: String, default: 'md' },
  // right = meluncur dari kanan (bawaan), left = meluncur dari kiri.
  side: { type: String, default: 'right' },
  closeable: { type: Boolean, default: true },
})

const emit = defineEmits(['close'])

const sizeClasses = {
  sm: 'w-80',
  md: 'w-96',
  lg: 'w-[56rem]',
}

const isLeft = computed(() => props.side === 'left')

const panelClasses = computed(
  () => `fixed top-0 z-50 h-screen max-w-[92vw] ${sizeClasses[props.size] || sizeClasses.md}
         bg-(--bg-card) ${isLeft.value ? 'left-0 border-r' : 'right-0 border-l'} border-(--border-soft) shadow-2xl flex flex-col`,
)

function close() {
  if (props.closeable) emit('close')
}

function handleEscape(event) {
  if (event.key === 'Escape' && props.show) close()
}

// Gulir halaman di belakang dikunci selama panel terbuka; tanpa itu roda mouse
// menembus backdrop dan halaman ikut bergeser saat panelnya digulir.
watch(
  () => props.show,
  (isOpen) => {
    document.body.style.overflow = isOpen ? 'hidden' : ''
    document.removeEventListener('keydown', handleEscape)
    if (isOpen) document.addEventListener('keydown', handleEscape)
  },
)

onBeforeUnmount(() => {
  document.body.style.overflow = ''
  document.removeEventListener('keydown', handleEscape)
})
</script>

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
      <div
        v-if="show"
        class="fixed inset-0 z-40 bg-(--bg-scrim) backdrop-blur-[2px]"
        @click.self="close"
      />
    </Transition>

    <Transition
      enter-active-class="transition duration-300 ease-out"
      :enter-from-class="isLeft ? '-translate-x-full' : 'translate-x-full'"
      enter-to-class="translate-x-0"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="translate-x-0"
      :leave-to-class="isLeft ? '-translate-x-full' : 'translate-x-full'"
    >
      <aside v-if="show" :class="panelClasses" role="dialog" aria-modal="true">
        <div class="h-14 shrink-0 px-4 border-b border-(--border-soft) flex items-center gap-3">
          <div class="min-w-0 flex-1">
            <h3 class="text-base font-semibold text-(--text-main) truncate">{{ title }}</h3>
            <p v-if="subtitle" class="text-xs text-(--text-muted) truncate">{{ subtitle }}</p>
          </div>

          <slot name="header-actions" />

          <button v-if="closeable" type="button" class="ui-row-action" title="Tutup" @click="close">
            <i class="bx bx-x text-xl"></i>
          </button>
        </div>

        <div class="flex-1 overflow-y-auto p-4 space-y-4">
          <slot />
        </div>

        <div v-if="$slots.footer" class="shrink-0 px-4 py-3 border-t border-(--border-soft) flex justify-end gap-2">
          <slot name="footer" />
        </div>
      </aside>
    </Transition>
  </Teleport>
</template>
