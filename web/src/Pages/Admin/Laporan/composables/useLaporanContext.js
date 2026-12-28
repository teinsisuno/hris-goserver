import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

const STORAGE_KEY = 'hris:laporan:work_base'

/**
 * Konteks work base untuk halaman Laporan.
 *
 * Work base adalah penanda laporan milik work base mana; user bebas
 * menggantinya. Nilai disimpan di query `?work_base=KODE` agar tautan/
 * bookmark tetap menunjuk laporan work base yang sama, dengan fallback
 * pilihan terakhir di localStorage.
 */
export function useLaporanContext() {
  const route = useRoute()
  const router = useRouter()
  const workBase = ref('')

  function readStored() {
    try {
      return localStorage.getItem(STORAGE_KEY) || ''
    } catch {
      return ''
    }
  }

  function writeStored(code) {
    try {
      if (code) localStorage.setItem(STORAGE_KEY, code)
      else localStorage.removeItem(STORAGE_KEY)
    } catch {
      // localStorage bisa diblokir (mode privat) — abaikan.
    }
  }

  function replaceQuery(code) {
    const nextQuery = { ...route.query }
    if (code) nextQuery.work_base = code
    else delete nextQuery.work_base
    router.replace({ query: nextQuery })
  }

  function setWorkBase(code) {
    workBase.value = code || ''
    writeStored(workBase.value)
    replaceQuery(workBase.value)
  }

  /**
   * Panggil saat daftar work base tersedia: pakai query dulu, lalu
   * localStorage, lalu `fallbackCode`. Bila `validCodes` diberikan, kode di
   * luar daftar diabaikan.
   */
  function syncFromQuery(fallbackCode = '', validCodes = null) {
    const isValid = (code) => !!code && (!validCodes || validCodes.includes(code))

    const queryCode = typeof route.query.work_base === 'string' ? route.query.work_base : ''
    if (isValid(queryCode)) {
      workBase.value = queryCode
      writeStored(queryCode)
      return
    }

    const stored = readStored()
    if (isValid(stored)) {
      workBase.value = stored
      replaceQuery(stored)
      return
    }

    if (isValid(fallbackCode)) {
      workBase.value = fallbackCode
      replaceQuery(fallbackCode)
      return
    }

    workBase.value = ''
  }

  return { workBase, setWorkBase, syncFromQuery, STORAGE_KEY }
}
