import { onMounted, onUnmounted } from 'vue'
import { usePageSettingStore } from '../Stores/pageSetting'

/**
 * Daftarkan panel pengaturan untuk halaman saat ini.
 *
 * Pemakaian di halaman:
 *
 *   const pageSetting = usePageSetting({
 *     defaults: { visible_columns: ['code', 'name'] },
 *     width: 'half', // opsional: panel selebar setengah layar
 *   })
 *
 *   <Teleport to="#page-setting-panel">
 *     <label><input type="checkbox" v-model="pageSetting.settings.xxx" /> ...</label>
 *   </Teleport>
 *
 * Store-nya otomatis:
 * - memuat nilai dari API berdasarkan page_key halaman (nama route, mis. "admin.departments"),
 * - menampilkan tombol gear di Topbar (via `hasPanel`),
 * - menyediakan `settings`, `save()`, `reset()`, `canManage`, `isSaving`.
 */
export function usePageSetting(options = {}) {
  const store = usePageSettingStore()

  onMounted(() => {
    store.registerPanel({
      defaults: options.defaults || {},
      pageKey: options.pageKey || null,
      width: options.width || null,
    })
  })

  onUnmounted(() => {
    store.unregisterPanel()
  })

  return store
}
