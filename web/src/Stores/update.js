import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { api } from '../composables/useApi'

// Status update otomatis dari /api/system/update (khusus superadmin).
// Lihat docs/sistem-update.md.
export const useUpdateStore = defineStore('update', () => {
  const status = ref(null)
  const busy = ref(false)
  const error = ref('')
  const applying = ref(false)
  const reloading = ref(false)

  let timer = null
  let polling = false

  const enabled = computed(() => !!status.value?.enabled)
  const hasUpdate = computed(() => !!status.value?.has_update)
  const phase = computed(() => status.value?.phase || 'idle')
  const ready = computed(() => phase.value === 'ready' && !!status.value?.ready_version)
  const progressPercent = computed(() => {
    const s = status.value
    if (!s || !s.total_bytes) return 0
    return Math.min(100, Math.round((s.progress_bytes / s.total_bytes) * 100))
  })

  function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms))
  }

  async function fetchStatus() {
    try {
      const res = await api('/api/system/update')
      status.value = res.data
    } catch (e) {
      const code = e?.response?.status
      if (code === 401 || code === 403) {
        stopPolling()
      }
    }
  }

  async function checkNow() {
    busy.value = true
    error.value = ''
    try {
      const res = await api('/api/system/update/check', { method: 'POST' })
      status.value = res.data
    } catch (e) {
      error.value = e.message || 'Gagal memeriksa update.'
    } finally {
      busy.value = false
      schedule()
    }
  }

  async function waitForRestart(targetVersion) {
    const started = Date.now()
    const timeoutMs = 120000
    await sleep(1500)
    while (Date.now() - started < timeoutMs) {
      try {
        const res = await fetch('/api/health', { cache: 'no-store' })
        if (res.ok) {
          const data = await res.json()
          if (!targetVersion || data.version === targetVersion) {
            window.location.reload()
            return
          }
        }
      } catch {
        // server masih restart
      }
      await sleep(1500)
    }
    applying.value = false
    reloading.value = false
    error.value = 'Server belum kembali. Muat ulang halaman secara manual beberapa saat lagi.'
  }

  async function applyUpdate() {
    if (!ready.value || applying.value) return
    applying.value = true
    reloading.value = true
    error.value = ''
    const targetVersion = status.value?.latest_version || status.value?.ready_version
    try {
      await api('/api/system/update/apply', { method: 'POST' })
      await waitForRestart(targetVersion)
    } catch (e) {
      applying.value = false
      reloading.value = false
      error.value = e.message || 'Gagal memasang update.'
    }
  }

  function schedule() {
    clearTimeout(timer)
    if (!polling) return
    const p = status.value?.phase
    const delay = p === 'downloading' || p === 'checking' || p === 'applying' ? 1000 : 60000
    timer = setTimeout(async () => {
      await fetchStatus()
      schedule()
    }, delay)
  }

  function startPolling() {
    if (polling) return
    polling = true
    fetchStatus().then(() => schedule())
  }

  function stopPolling() {
    polling = false
    clearTimeout(timer)
    timer = null
  }

  return {
    status,
    busy,
    error,
    applying,
    reloading,
    enabled,
    hasUpdate,
    phase,
    ready,
    progressPercent,
    fetchStatus,
    checkNow,
    applyUpdate,
    startPolling,
    stopPolling,
  }
})
