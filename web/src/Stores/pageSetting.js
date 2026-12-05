import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../composables/useApi'
import { useAuthStore } from './auth'
import { useNotificationStore } from './notification'

const ENDPOINT = '/api/v1/settings/page-settings'

/**
 * Pengaturan per halaman (global, satu record per page_key).
 *
 * - Semua user boleh membaca (nilai ikut berlaku untuk halaman itu).
 * - Hanya superadmin & hrmanager yang boleh menyimpan / reset.
 *
 * Halaman mendaftarkan panel-nya lewat composable `usePageSetting()`,
 * lalu isi panel di-teleport ke `#page-setting-panel` di PageSettingOffcanvas.
 */
export const usePageSettingStore = defineStore('pageSetting', () => {
  const auth = useAuthStore()
  const route = useRoute()
  const notification = useNotificationStore()
  const { get, put, destroy } = useApi()

  const isOpen = ref(false)
  const isLoading = ref(false)
  const isSaving = ref(false)
  const isLoaded = ref(false)
  const hasPanel = ref(false)
  /** Lebar panel: null = bawaan (w-96), 'half' = setengah layar. */
  const panelWidth = ref(null)
  const settings = ref({})
  const defaults = ref({})
  const explicitKey = ref(null)
  const meta = ref({ updated_by: null, updated_at: null })

  // Penentu = scope V/C/U/D, bukan nama role.
  const canRead = computed(() => auth.canView('settings'))
  const canManage = computed(() => auth.canUpdate('settings'))

  /**
   * Kunci halaman yang stabil, mis. "admin.departments" / "supervisor.employee".
   * Diprioritaskan: pageKey eksplisit -> route.meta.pageKey -> nama route (di-prefix scope admin/supervisor).
   */
  const pageKey = computed(() => {
    if (explicitKey.value) return explicitKey.value
    if (route.meta?.pageKey) return route.meta.pageKey

    const scope = route.path.split('/').filter(Boolean)[0] || 'app'
    const raw = route.name
      ? String(route.name)
      : route.path.replace(/^\//, '').replace(/\//g, '.')

    return raw.startsWith(`${scope}.`) ? raw : `${scope}.${raw}`
  })

  const saved = ref({})

  const isDirty = computed(() => {
    return JSON.stringify(settings.value) !== JSON.stringify({ ...defaults.value, ...saved.value })
  })

  function endpoint() {
    return `${ENDPOINT}/${encodeURIComponent(pageKey.value)}`
  }

  function applyMeta(payload = {}) {
    meta.value = {
      updated_by: payload.updated_by || null,
      updated_at: payload.updated_at || null,
    }
  }

  async function load() {
    isLoading.value = true
    try {
      const res = await get(endpoint())
      const data = res.data && typeof res.data === 'object' ? res.data : {}
      saved.value = { ...data }
      settings.value = { ...defaults.value, ...data }
      applyMeta(res)
    } catch (error) {
      // Belum ada record / gagal ambil: pakai nilai default halaman.
      saved.value = {}
      settings.value = { ...defaults.value }
      applyMeta({})
      if (error.response?.status && error.response.status !== 404) {
        notification.error('Gagal memuat pengaturan halaman')
      }
    } finally {
      isLoading.value = false
      isLoaded.value = true
    }
  }

  async function save() {
    if (!canManage.value) {
      notification.error('Anda tidak punya izin mengubah pengaturan halaman')
      return false
    }

    isSaving.value = true
    try {
      const res = await put(endpoint(), { settings: { ...settings.value } })
      saved.value = { ...(res.data || {}) }
      settings.value = { ...defaults.value, ...saved.value }
      applyMeta(res)
      notification.success('Pengaturan halaman disimpan')
      return true
    } catch (error) {
      notification.error(error.response?.data?.message || 'Gagal menyimpan pengaturan halaman')
      return false
    } finally {
      isSaving.value = false
    }
  }

  async function reset() {
    if (!canManage.value) {
      notification.error('Anda tidak punya izin mereset pengaturan halaman')
      return false
    }

    isSaving.value = true
    try {
      await destroy(endpoint())
      saved.value = {}
      settings.value = { ...defaults.value }
      applyMeta({})
      notification.success('Pengaturan halaman direset ke default')
      return true
    } catch (error) {
      notification.error(error.response?.data?.message || 'Gagal mereset pengaturan halaman')
      return false
    } finally {
      isSaving.value = false
    }
  }

  /** Dipanggil halaman lewat usePageSetting() saat panelnya di-mount. */
  function registerPanel(options = {}) {
    hasPanel.value = true
    panelWidth.value = options.width || null
    defaults.value = { ...(options.defaults || {}) }
    explicitKey.value = options.pageKey || null
    settings.value = { ...defaults.value }
    return load()
  }

  /** Dipanggil saat halaman ditinggalkan. */
  function unregisterPanel() {
    hasPanel.value = false
    isOpen.value = false
    isLoaded.value = false
    panelWidth.value = null
    settings.value = {}
    saved.value = {}
    defaults.value = {}
    explicitKey.value = null
    applyMeta({})
  }

  function open() {
    if (!canRead.value) return
    isOpen.value = true
  }

  function close() {
    isOpen.value = false
  }

  function toggle() {
    isOpen.value = !isOpen.value
  }

  /** Helper untuk field: set('per_page', 50) */
  function set(key, value) {
    settings.value = { ...settings.value, [key]: value }
  }

  return {
    // state
    isOpen,
    isLoading,
    isSaving,
    isLoaded,
    isDirty,
    hasPanel,
    panelWidth,
    settings,
    defaults,
    meta,
    // getters
    canRead,
    canManage,
    pageKey,
    // actions
    load,
    save,
    reset,
    set,
    open,
    close,
    toggle,
    registerPanel,
    unregisterPanel,
  }
})
