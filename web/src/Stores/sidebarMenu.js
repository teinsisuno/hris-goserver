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
  const failed = ref(false)
  let pending = null

  async function load(force = false) {
    if (loaded.value && !force) return
    if (pending && !force) return pending
    pending = get('/api/v1/settings/sidebar-hidden-menus')
      .then((res) => {
        const list = res?.data?.hidden_routes
        hiddenRoutes.value = Array.isArray(list) ? list : []
        loaded.value = true
        failed.value = false
      })
      .catch(() => {
        // Jangan tandai loaded: penyimpanan umum tidak boleh menimpa
        // konfigurasi tersimpan dengan daftar kosong hasil fetch gagal.
        failed.value = true
      })
      .finally(() => {
        pending = null
      })
    return pending
  }

  function setHiddenRoutes(routes) {
    hiddenRoutes.value = Array.isArray(routes) ? [...routes] : []
  }

  return { hiddenRoutes, loaded, failed, load, setHiddenRoutes }
})
