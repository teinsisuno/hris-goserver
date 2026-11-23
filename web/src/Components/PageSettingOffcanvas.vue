<script setup>
import { computed, watch, onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import { usePageSettingStore } from '../Stores/pageSetting'
import BaseButton from './BaseButton.vue'

/**
 * Offcanvas pengaturan halaman (kanan).
 *
 * Wadah global: konten pengaturan diisi tiap halaman lewat
 * <Teleport to="#page-setting-panel"> ... </Teleport>.
 */
const store = usePageSettingStore()
const route = useRoute()

const pageTitle = computed(() => route.meta?.title || 'Halaman')

// Lebar panel: bawaan 384px. Halaman yang isinya lebar (mis. tabel rate
// uang makan) boleh meminta panel setengah layar lewat `usePageSetting({ width: 'half' })`.
const panelWidthClass = computed(() =>
  store.panelWidth === 'half' ? 'w-full sm:w-1/2' : 'w-96',
)

const updatedLabel = computed(() => {
  const at = store.meta.updated_at
  if (!at) return null

  const date = new Date(at)
  if (Number.isNaN(date.getTime())) return null

  const label = date.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })

  return store.meta.updated_by ? `${label} oleh ${store.meta.updated_by}` : label
})

function handleEscape(event) {
  if (event.key === 'Escape' && store.isOpen) {
    store.close()
  }
}

watch(
  () => store.isOpen,
  (open) => {
    document.body.style.overflow = open ? 'hidden' : ''

    if (open) {
      document.addEventListener('keydown', handleEscape)
    } else {
      document.removeEventListener('keydown', handleEscape)
    }
  }
)

onBeforeUnmount(() => {
  document.body.style.overflow = ''
  document.removeEventListener('keydown', handleEscape)
})
</script>

<template>
  <Teleport to="body">
    <!-- Backdrop -->
    <Transition
      enter-active-class="transition duration-300 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-show="store.isOpen"
        class="fixed inset-0 z-40 bg-black/40 backdrop-blur-[2px]"
        @click="store.close()"
      />
    </Transition>

    <!-- Panel kanan -->
    <Transition
      enter-active-class="transition duration-300 ease-out"
      enter-from-class="translate-x-full"
      enter-to-class="translate-x-0"
      leave-active-class="transition duration-200 ease-in"
      leave-from-class="translate-x-0"
      leave-to-class="translate-x-full"
    >
      <aside
        v-show="store.isOpen"
        class="fixed top-0 right-0 z-50 h-screen max-w-[92vw] bg-(--bg-card) border-l border-(--border-soft) shadow-2xl flex flex-col"
        :class="panelWidthClass"
      >
        <!-- Header -->
        <header class="shrink-0 h-14 px-4 border-b border-(--border-soft) flex items-center justify-between gap-2">
          <div class="flex items-center gap-3 min-w-0">
            <div class="w-8 h-8 shrink-0 rounded-md bg-(--primary-soft) text-(--primary) flex items-center justify-center">
              <i class="bx bx-cog text-lg"></i>
            </div>
            <div class="min-w-0">
              <h3 class="text-sm font-semibold text-(--text-main) truncate">Pengaturan Halaman</h3>
              <p class="text-xs text-(--text-muted) truncate">{{ pageTitle }}</p>
            </div>
          </div>

          <button
            type="button"
            class="w-8 h-8 shrink-0 flex items-center justify-center rounded-md text-(--text-muted) hover:text-(--text-main) hover:bg-(--bg-elevated) transition-colors"
            title="Tutup"
            @click="store.close()"
          >
            <i class="bx bx-x text-xl"></i>
          </button>
        </header>

        <!-- Body : target teleport dari halaman -->
        <div class="flex-1 overflow-y-auto p-4 space-y-4">
          <div v-if="store.isLoading" class="flex items-center gap-3 text-sm text-(--text-muted)">
            <span class="w-4 h-4 border-2 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin"></span>
            Memuat pengaturan...
          </div>

          <div
            v-if="!store.isLoading && !store.hasPanel"
            class="p-4 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-sm text-(--text-muted)"
          >
            Halaman ini belum memiliki pengaturan.
          </div>

          <!-- Konten pengaturan halaman (di-teleport ke sini). Selalu ada di DOM
               supaya target Teleport halaman tidak pernah hilang. -->
          <div
            id="page-setting-panel"
            class="space-y-4"
            :class="!store.canManage && 'pointer-events-none opacity-60'"
          ></div>

          <p
            v-if="store.hasPanel && !store.canManage"
            class="p-3 rounded-md bg-(--accent-soft) text-(--accent) text-xs"
          >
            Hanya <strong>Superadmin</strong> &amp; <strong>HR Manager</strong> yang bisa mengubah pengaturan ini.
          </p>
        </div>

        <!-- Footer -->
        <footer
          v-if="store.hasPanel && store.canManage"
          class="shrink-0 px-4 py-4 border-t border-(--border-soft) space-y-2"
        >
          <div class="flex items-center gap-2">
            <BaseButton
              variant="secondary"
              size="md"
              class="flex-1"
              :disabled="store.isSaving"
              @click="store.reset()"
            >
              <template #icon-left>
                <i class="bx bx-reset text-lg"></i>
              </template>
              Reset
            </BaseButton>

            <BaseButton
              variant="primary"
              size="md"
              class="flex-1"
              :loading="store.isSaving"
              @click="store.save()"
            >
              <template #icon-left>
                <i v-if="!store.isSaving" class="bx bx-save text-lg"></i>
              </template>
              Simpan
            </BaseButton>
          </div>

          <p v-if="updatedLabel" class="text-xs text-(--text-soft) text-center">
            Terakhir diubah {{ updatedLabel }}
          </p>
        </footer>
      </aside>
    </Transition>
  </Teleport>
</template>
