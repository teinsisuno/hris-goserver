/**
 * Sumber config lima tab Pengaturan — memakai endpoint generik
 * `GET/PUT /api/v1/attendance/configs/{page}`.
 *
 * Kontraknya sama dengan composable mock fase UI: `load(page)` dan
 * `save(page, config)`, keduanya async, sehingga komponen tab tidak berubah.
 */
import { useApi } from '@/composables/useApi'
import { normalizeSettings } from './settingsDefaults.js'

export function useSettingsConfig() {
  const { get, put } = useApi()

  async function load(page) {
    const res = await get(`/api/v1/attendance/configs/${page}`)
    const cfg = res.data?.config || res.config || {}
    return normalizeSettings(page, cfg)
  }

  async function save(page, config) {
    const res = await put(`/api/v1/attendance/configs/${page}`, { config })
    return { success: true, message: res.message || 'Pengaturan tersimpan.' }
  }

  return { load, save }
}
