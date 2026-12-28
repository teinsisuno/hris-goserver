import { ref } from 'vue'
import { useApi } from '@/composables/useApi'

/**
 * Opsi modul Laporan baru dari `/api/v1/laporan/options`:
 * work base, periode payroll, dan Group Karyawan.
 */
export function useLaporanOptions(scope = 'payroll') {
  const { get } = useApi()

  const workBases = ref([])
  const payrollPeriods = ref([])
  const groups = ref([])
  const loaded = ref(false)

  async function load() {
    try {
      const query = scope ? `?scope=${scope}` : ''
      const res = await get(`/api/v1/laporan/options${query}`)
      workBases.value = res.work_bases || []
      payrollPeriods.value = res.payroll_periods || []
      groups.value = res.groups || []
    } catch (error) {
      console.error('Gagal memuat opsi laporan', error)
    } finally {
      loaded.value = true
    }
  }

  function findByCode(code) {
    return workBases.value.find((item) => item.code === code) || null
  }

  return { workBases, payrollPeriods, groups, loaded, load, findByCode }
}
