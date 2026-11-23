import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '../composables/useApi'

/**
 * Daftar work_base untuk tab di halaman pengelolaan karyawan
 * (dokumen 02 §4.6 & §4.7, dokumen 00 §5).
 *
 * work_base hanya mengelompokkan karyawan — bukan atribut user, bukan pembatas
 * akses, dan bukan dimensi config. Tab aktif adalah bagian dari alamat halaman
 * (`?tab=CODE`), bukan state yang disimpan di server: muat ulang, tombol
 * kembali, dan tautan yang dibagikan menampilkan hal yang sama.
 */
export const useWorkBaseStore = defineStore('workBase', () => {
  const items = ref([])
  const loading = ref(false)
  const loaded = ref(false)

  const activeItems = computed(() => items.value.filter((item) => item.is_active !== false))

  // Pita tab tampil begitu instance punya work base aktif — termasuk saat hanya satu
  // (keputusan pemilik produk 17 Okt 2026, menggantikan aturan lama "hanya bila >1" di
  // dokumen 16 §5.3 butir 3 & 02 §4.7).
  const hasTabs = computed(() => activeItems.value.length > 0)

  // Peringatan cakupan tindakan massal ("berlaku untuk SELURUH work base") hanya masuk akal
  // bila work base memang lebih dari satu.
  const hasMultipleWorkBases = computed(() => activeItems.value.length > 1)

  async function fetch() {
    if (loaded.value || loading.value) return
    loading.value = true
    try {
      const response = await api('/api/organization/work-bases?active_only=1')
      items.value = response?.data ?? []
      loaded.value = true
    } catch {
      items.value = []
    } finally {
      loading.value = false
    }
  }

  function findByCode(code) {
    return activeItems.value.find((item) => item.code === code) ?? null
  }

  /** Tab pertama dipakai bila URL tidak menyebut tab (dokumen 02 §4.7 poin 4). */
  function resolveCode(code) {
    if (! activeItems.value.length) return null
    return (findByCode(code) ?? activeItems.value[0]).code
  }

  return { items, activeItems, loading, loaded, hasTabs, hasMultipleWorkBases, fetch, findByCode, resolveCode }
})
