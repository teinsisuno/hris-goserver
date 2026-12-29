<template>
  <div class="space-y-3">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat laporan UM dan lembur staff.</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-food-menu"></i>
      <p>Tidak ada karyawan staff pada periode ini.</p>
    </div>

    <template v-else>
      <div class="flex flex-wrap items-center gap-3 print-hide">
        <div class="relative w-full sm:w-64">
          <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
          <input
            v-model="searchQuery"
            type="text"
            class="ui-input pl-8"
            placeholder="Cari nama, jabatan, bagian..."
          />
        </div>

        <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-(--text-muted)">
          <span>{{ filteredRows.length }} karyawan</span>
          <span>·</span>
          <span class="font-semibold text-(--primary)">Total {{ formatRupiah(filteredTotals.total) }}</span>
        </div>
      </div>

      <div class="overflow-hidden rounded-md border border-(--border-soft)">
        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="text-center">No</th>
                <th rowspan="2" class="text-left">NAMA</th>
                <th rowspan="2" class="text-left">JABATAN</th>
                <th rowspan="2" class="text-left">BAGIAN</th>
                <th rowspan="2" class="text-center">UM</th>
                <th colspan="2" class="text-center">LEMBUR SABTU</th>
                <th colspan="2" class="text-center">LEMBUR MINGGU</th>
                <th rowspan="2" class="ui-table-num">UANG MAKAN</th>
                <th rowspan="2" class="ui-table-num">LEMBUR SABTU</th>
                <th rowspan="2" class="ui-table-num">LEMBUR MINGGU</th>
                <th rowspan="2" class="ui-table-num">REVISI</th>
                <th rowspan="2" class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">TOTAL</th>
              </tr>
              <tr>
                <th class="text-center">DUA</th>
                <th class="text-center">FULL</th>
                <th class="text-center">1/2 HK</th>
                <th class="text-center">L</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in filteredRows" :key="row.id" class="um-row">
                <td class="text-center text-(--text-muted)">{{ row.no }}</td>
                <td class="font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="text-(--text-muted)">{{ row.jabatan || '-' }}</td>
                <td class="text-(--text-muted)">{{ row.bagian || '-' }}</td>
                <td class="text-center ui-table-num" :class="row.um ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.um || 0 }}</td>
                <td class="text-center ui-table-num" :class="row.sabtu_dua ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.sabtu_dua || 0 }}</td>
                <td class="text-center ui-table-num" :class="row.sabtu_full ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.sabtu_full || 0 }}</td>
                <td class="text-center ui-table-num" :class="row.minggu_half ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.minggu_half || 0 }}</td>
                <td class="text-center ui-table-num" :class="row.minggu_l ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.minggu_l || 0 }}</td>
                <td class="ui-table-num" :class="moneyClass(row.uang_makan)">{{ formatMoney(row.uang_makan) }}</td>
                <td class="ui-table-num" :class="moneyClass(row.lembur_sabtu)">{{ formatMoney(row.lembur_sabtu) }}</td>
                <td class="ui-table-num" :class="moneyClass(row.lembur_minggu)">{{ formatMoney(row.lembur_minggu) }}</td>
                <td class="ui-table-num" :class="moneyClass(row.revisi)">{{ formatMoney(row.revisi) }}</td>
                <td class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">{{ formatMoney(row.total) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="4" class="text-right uppercase text-xs">Total</td>
                <td class="text-center ui-table-num">{{ filteredTotals.um }}</td>
                <td class="text-center ui-table-num">{{ filteredTotals.sabtu_dua }}</td>
                <td class="text-center ui-table-num">{{ filteredTotals.sabtu_full }}</td>
                <td class="text-center ui-table-num">{{ filteredTotals.minggu_half }}</td>
                <td class="text-center ui-table-num">{{ filteredTotals.minggu_l }}</td>
                <td class="ui-table-num">{{ formatMoney(filteredTotals.uang_makan) }}</td>
                <td class="ui-table-num">{{ formatMoney(filteredTotals.lembur_sabtu) }}</td>
                <td class="ui-table-num">{{ formatMoney(filteredTotals.lembur_minggu) }}</td>
                <td class="ui-table-num">{{ formatMoney(filteredTotals.revisi) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatMoney(filteredTotals.total) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()

const rows = ref([])
const loading = ref(false)
const searchQuery = ref('')

const filteredRows = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return rows.value
  return rows.value.filter((row) =>
    `${row.name || ''} ${row.jabatan || ''} ${row.bagian || ''}`.toLowerCase().includes(q),
  )
})

const filteredTotals = computed(() => {
  const totals = {
    um: 0, sabtu_dua: 0, sabtu_full: 0, minggu_half: 0, minggu_l: 0,
    uang_makan: 0, lembur_sabtu: 0, lembur_minggu: 0, revisi: 0, total: 0,
  }
  for (const row of filteredRows.value) {
    totals.um += Number(row.um) || 0
    totals.sabtu_dua += Number(row.sabtu_dua) || 0
    totals.sabtu_full += Number(row.sabtu_full) || 0
    totals.minggu_half += Number(row.minggu_half) || 0
    totals.minggu_l += Number(row.minggu_l) || 0
    totals.uang_makan += Number(row.uang_makan) || 0
    totals.lembur_sabtu += Number(row.lembur_sabtu) || 0
    totals.lembur_minggu += Number(row.lembur_minggu) || 0
    totals.revisi += Number(row.revisi) || 0
    totals.total += Number(row.total) || 0
  }
  return totals
})

function formatMoney(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(number)
}

function formatRupiah(value) {
  const number = Number(value) || 0
  return `Rp ${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(number)}`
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
    const res = await get(`/api/v1/laporan/lembur-staff?${params.toString()}`)
    rows.value = res.data || []
  } catch (error) {
    console.error('Gagal memuat laporan UM dan lembur staff', error)
    rows.value = []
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
  const res = await fetch(`/api/v1/laporan/lembur-staff/export?${params.toString()}`, {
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
  link.setAttribute('download', 'Lembur_Staff.xlsx')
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
