import { ref } from 'vue'
import { useApi } from './useApi'

/**
 * Opsi laporan dari `/api/v1/reports/options`.
 *
 * Halaman Report memakai ini untuk pita work base dan pilihan periode/grup,
 * sehingga tidak lagi bergantung pada store Organization/Payroll dan hanya
 * menampilkan buku kerja yang boleh diakses user.
 */
export function useReportOptions(scope = '') {
  const { get } = useApi()

  const workBases = ref([])
  const payrollPeriods = ref([])
  const leavePeriods = ref([])
  const groups = ref([])
  const loaded = ref(false)

  async function load() {
    try {
      const query = scope ? `?scope=${scope}` : ''
      const res = await get(`/api/v1/reports/options${query}`)
      workBases.value = res.work_bases || []
      payrollPeriods.value = res.payroll_periods || []
      leavePeriods.value = res.leave_periods || []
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

  return { workBases, payrollPeriods, leavePeriods, groups, loaded, load, findByCode }
}
