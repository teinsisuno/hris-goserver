import { ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'

const FIELDS = [
  'employment_status', 'contract_type', 'payroll_cycle',
  'start_date', 'end_date', 'actual_end', 'tenure_start_date',
]

export function emptyPeriodEditForm(item = {}) {
  return {
    employment_status: item.employment_status ?? '',
    contract_type: item.contract_type ?? '',
    payroll_cycle: item.payroll_cycle ?? '',
    start_date: item.start_date ?? '',
    end_date: item.end_date ?? '',
    actual_end: item.actual_end ?? '',
    tenure_start_date: item.tenure_start_date ?? '',
    periode_aktif: !!item.periode_aktif,
  }
}

export function periodEditPayload(item, form) {
  const payload = {}
  for (const field of FIELDS) {
    const next = form[field] ?? ''
    const current = item[field] ?? ''
    if (next !== current) {
      payload[field] = next === '' ? null : next
    }
  }
  if (!!form.periode_aktif !== !!item.periode_aktif) {
    payload.periode_aktif = form.periode_aktif
  }
  return payload
}

export function usePeriodInlineEdit({ employeeId, reload }) {
  const { patch } = useApi()
  const notification = useNotificationStore()
  const editingId = ref(null)
  const form = ref(emptyPeriodEditForm())
  const errors = ref({})
  const saving = ref(false)

  function start(item) {
    editingId.value = item.id
    errors.value = {}
    form.value = emptyPeriodEditForm(item)
  }

  function cancel() {
    editingId.value = null
    errors.value = {}
    form.value = emptyPeriodEditForm()
  }

  async function save(item) {
    const payload = periodEditPayload(item, form.value)
    if (Object.keys(payload).length === 0) {
      cancel()
      return
    }

    saving.value = true
    errors.value = {}
    try {
      const res = await patch(
        `/api/v1/employees/${employeeId}/work-histories/${item.id}/repair`,
        payload,
      )
      notification.success(res.message || 'Periode kerja diperbarui.')
      editingId.value = null
      await reload()
    } catch (e) {
      if (e.response?.status === 422) {
        errors.value = e.response.data?.errors || {}
        notification.error('Periksa kembali isian yang ditandai.')
      } else {
        notification.error(e.message || 'Gagal memperbarui periode kerja.')
      }
    } finally {
      saving.value = false
    }
  }

  return { editingId, form, errors, saving, start, cancel, save }
}
