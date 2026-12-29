<template>
  <div class="space-y-3">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat resume UM staff.</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-list-ol"></i>
      <p>Tidak ada karyawan staff pada periode ini.</p>
    </div>

    <div v-else class="rounded-md border border-(--border-soft) bg-(--bg-card) p-4 sm:p-6">
      <div class="text-center text-lg font-semibold text-(--text-main) sm:text-xl">
        {{ company }}
      </div>
      <div class="mt-3 text-xs font-medium text-(--text-muted)">
        {{ periodLabel }}
      </div>
      <div class="mt-4 text-sm font-semibold text-(--text-main)">
        {{ section }}
      </div>

      <div class="mt-2 overflow-x-auto">
        <table class="ui-table text-[11px] whitespace-nowrap">
          <thead>
            <tr>
              <th class="text-center">No</th>
              <th class="text-left">BAGIAN</th>
              <th class="ui-table-num text-center">UANG MAKAN</th>
              <th class="ui-table-num text-center">LEMBUR SABTU/TANGGAL MERAH</th>
              <th class="ui-table-num text-center">LEMBUR MINGGU</th>
              <th class="ui-table-num text-center">REVISI</th>
              <th class="ui-table-num text-center">TOTAL</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.no" class="um-row">
              <td class="text-center text-(--text-muted)">{{ row.no }}</td>
              <td class="font-medium text-(--text-main)">{{ row.bagian }}</td>
              <td class="ui-table-num" :class="moneyClass(row.uang_makan)">{{ formatMoney(row.uang_makan) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.lembur_sabtu)">{{ formatMoney(row.lembur_sabtu) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.lembur_minggu)">{{ formatMoney(row.lembur_minggu) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.revisi)">{{ formatMoney(row.revisi) }}</td>
              <td class="ui-table-num font-bold text-(--primary)">{{ formatMoney(row.total) }}</td>
            </tr>
          </tbody>
          <tfoot>
            <tr class="font-bold bg-(--bg-elevated)">
              <td></td>
              <td class="text-center uppercase text-xs">TOTAL BULANAN</td>
              <td class="ui-table-num">{{ formatMoney(totals.uang_makan) }}</td>
              <td class="ui-table-num">{{ formatMoney(totals.lembur_sabtu) }}</td>
              <td class="ui-table-num">{{ formatMoney(totals.lembur_minggu) }}</td>
              <td class="ui-table-num">{{ formatMoney(totals.revisi) }}</td>
              <td class="ui-table-num font-bold text-(--primary)">{{ formatMoney(totals.total) }}</td>
            </tr>
          </tfoot>
        </table>
      </div>

      <div class="mt-4 ml-auto max-w-md space-y-1 text-xs">
        <div class="flex items-center justify-between gap-6 border-b border-(--border-soft) pb-1">
          <span class="text-(--text-muted)">Total UM &amp; Lembur Staff</span>
          <span class="font-semibold text-(--text-main)">{{ formatMoney(staffTotal) }}</span>
        </div>
        <div class="flex items-center justify-between gap-6">
          <span class="text-(--text-muted)">Selisih</span>
          <span class="font-semibold" :class="Number(difference) === 0 ? 'text-(--success)' : 'text-red-600'">
            {{ Number(difference) === 0 ? '0' : formatMoney(difference) }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()

const rows = ref([])
const totals = ref({})
const company = ref('')
const periodLabel = ref('')
const section = ref('')
const staffTotal = ref(0)
const difference = ref(0)
const loading = ref(false)

function formatMoney(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(number)
}

function moneyClass(value) {
  return Number(value) > 0 ? 'font-semibold text-(--success)' : 'text-(--text-soft)'
}

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    rows.value = []
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/resume-um-staff?${params.toString()}`)
    rows.value = res.data || []
    totals.value = res.totals || {}
    company.value = res.company || ''
    periodLabel.value = res.period_label || ''
    section.value = res.section || ''
    staffTotal.value = Number(res.staff_total) || 0
    difference.value = Number(res.difference) || 0
  } catch (error) {
    console.error('Gagal memuat resume UM staff', error)
    rows.value = []
    totals.value = {}
  } finally {
    loading.value = false
  }
}

watch(() => [props.workBaseId, props.periodId], fetchData, { immediate: true })

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  const token = localStorage.getItem('token')
  const params = new URLSearchParams()
  params.append('work_base_id', props.workBaseId)
  params.append('period_id', props.periodId)
  const res = await fetch(`/api/v1/laporan/resume-um-staff/export?${params.toString()}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) {
    let message = 'Gagal export Excel'
    try {
      const data = await res.json()
      if (data?.message) message = data.message
    } catch {}
    throw new Error(message)
  }
  const blob = await res.blob()
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = downloadUrl
  link.setAttribute('download', 'Resume_UM_Staff.xlsx')
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(downloadUrl)
}

function reload() {
  return fetchData()
}

defineExpose({ reload, exportData })
</script>

<style scoped>
.um-row:hover td {
  background-color: var(--bg-hover);
}
</style>
