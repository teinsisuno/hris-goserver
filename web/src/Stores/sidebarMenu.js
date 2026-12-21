import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useApi } from '../composables/useApi'

/**
 * Daftar route submenu sidebar admin yang disembunyikan (pengaturan global,
 * instance-wide). Dibaca semua user terautentikasi; default kosong = semua tampil.
 */
export const useSidebarMenuStore = defineStore('sidebarMenu', () => {
  const { get } = useApi()

  const hiddenRoutes = ref([])
  const loaded = ref(false)
  let pending = null

  async function load(force = false) {
    if (loaded.value && !force) return
    if (pending && !force) return pending
    pending = get('/api/v1/settings/sidebar-hidden-menus')
      .then((res) => {
        const list = res?.data?.hidden_routes
        hiddenRoutes.value = Array.isArray(list) ? list : []
        loaded.value = true
      })
      .catch(() => {
        hiddenRoutes.value = []
      })
      .finally(() => {
        pending = null
      })
    return pending
  }

  function setHiddenRoutes(routes) {
    hiddenRoutes.value = Array.isArray(routes) ? [...routes] : []
  }

  return { hiddenRoutes, loaded, load, setHiddenRoutes }
})
