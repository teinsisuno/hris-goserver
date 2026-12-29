<template>
  <div class="space-y-3">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat rekap absensi staff.</p>
    </div>

    <div v-else-if="rows.length === 0 || dates.length === 0" class="ui-empty">
      <i class="bx bx-calendar-x"></i>
      <p>Tidak ada data rekap absensi staff pada periode ini.</p>
    </div>

    <template v-else>
      <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-(--text-muted) print-hide">
        <span>{{ summary.members ?? 0 }} karyawan staff</span>
        <span>·</span>
        <span>{{ summary.with_data ?? 0 }} punya data kehadiran</span>
        <span>·</span>
        <span>{{ summary.without_data ?? 0 }} belum ada data</span>
        <span class="ml-auto text-(--text-soft)">{{ dates.length }} hari</span>
      </div>

      <div class="flex flex-wrap gap-4 text-xs text-(--text-muted) print-hide">
        <span><b class="text-(--success)">H</b> Hadir</span>
        <span><b class="text-(--danger)">A</b> Absen</span>
        <span><b class="text-(--info)">L</b> Libur Masuk</span>
        <span><b class="text-(--text-soft)">Off</b> Libur</span>
        <span><b class="text-(--warning)">C</b> Cuti</span>
        <span><b class="text-purple-500">I</b> Izin</span>
        <span><b class="text-orange-500">S</b> Sakit</span>
        <span class="text-(--text-soft)">|</span>
        <span class="text-(--text-soft)">Jam = overtime hari kerja / LM Minggu &amp; libur</span>
      </div>

      <div class="overflow-hidden rounded-md border border-(--border-soft)">
        <div class="overflow-auto matrix-scroll" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[10px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left">NIP</th>
                <th rowspan="2" class="sticky-col-left-2">Nama</th>
                <th
                  v-for="date in dates"
                  :key="'h-' + date.date"
                  colspan="2"
                  class="text-center"
                  :class="date.is_weekend ? 'bg-(--danger)/10 text-(--danger)' : ''"
                  :title="date.day_name + ', ' + date.date"
                >
                  {{ date.day }}
                  <div class="text-[8px] font-normal leading-none">{{ date.day_name }}</div>
                </th>
                <th rowspan="2" class="ui-table-num">Total<br />Jam</th>
                <th rowspan="2" class="ui-table-num">Uang<br />Makan</th>
                <th v-if="showInsentif" rowspan="2" class="ui-table-num">Insentif</th>
              </tr>
              <tr>
                <template v-for="date in dates" :key="'sh-' + date.date">
                  <th class="text-center" :class="date.is_weekend ? 'bg-(--danger)/10' : ''">St</th>
                  <th class="ui-table-num" :class="date.is_weekend ? 'bg-(--danger)/10' : ''">
                    {{ date.is_weekend ? 'LM' : 'OT' }}
                  </th>
                </template>
              </tr>
            </thead>

            <tbody>
              <tr v-for="row in rows" :key="row.id">
                <td class="sticky-col-left font-mono text-(--text-muted)">{{ row.employee_code }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>

                <template v-for="date in dates" :key="'c-' + row.id + '-' + date.date">
                  <td
                    class="text-center"
                    :class="[
                      statusClass(row.attendance[date.date]?.status),
                      row.attendance[date.date]?.is_holiday ? 'bg-(--danger)/10' : '',
                    ]"
                    :title="dateTooltip(date, row.attendance[date.date])"
                  >
                    {{ row.attendance[date.date]?.status || '-' }}
                  </td>
                  <td
                    class="ui-table-num"
                    :class="row.attendance[date.date]?.is_holiday ? 'bg-(--danger)/10' : ''"
                  >
                    {{ row.attendance[date.date]?.jam ?? '-' }}
                  </td>
                </template>

                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_jam) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_uang_makan) }}</td>
                <td v-if="showInsentif" class="ui-table-num font-semibold">{{ formatNumber(row.total_insentif) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="2" class="sticky-col-left text-right uppercase text-xs">Total</td>
                <td v-for="date in dates" :key="'t-' + date.date" colspan="2"></td>
                <td class="ui-table-num">{{ formatNumber(totals.total_jam) }}</td>
                <td class="ui-table-num">{{ formatNumber(totals.total_uang_makan) }}</td>
                <td v-if="showInsentif" class="ui-table-num">{{ formatNumber(totals.total_insentif) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </template>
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

const dates = ref([])
const rows = ref([])
const totals = ref({})
const summary = ref({})
const showInsentif = ref(false)
const loading = ref(false)

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(number)
}

function statusClass(status) {
  switch (status) {
    case 'H': return 'font-bold text-(--success)'
    case 'L': return 'font-bold text-(--info)'
    case 'A': return 'font-bold text-(--danger)'
    case 'C': return 'font-bold text-(--warning)'
    case 'I': return 'font-bold text-purple-500'
    case 'S': return 'font-bold text-orange-500'
    case 'Off': return 'text-(--text-soft)'
    default: return 'text-(--text-main)'
  }
}

function dateTooltip(date, cell) {
  const base = `${date.day_name}, ${date.date}`
  return cell?.holiday_name ? `${base} — ${cell.holiday_name}` : base
}

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    dates.value = []
    rows.value = []
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/rekap-absensi-staff?${params.toString()}`)
    dates.value = res.dates || []
    rows.value = res.data || []
    totals.value = res.totals || {}
    summary.value = res.summary || {}
    showInsentif.value = Boolean(res.show_insentif)
  } catch (error) {
    console.error('Gagal memuat rekap absensi staff', error)
    dates.value = []
    rows.value = []
    totals.value = {}
    summary.value = {}
    showInsentif.value = false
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
  const res = await fetch(`/api/v1/laporan/rekap-absensi-staff/export?${params.toString()}`, {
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
  link.setAttribute('download', 'Rekap_Absensi_Staff.xlsx')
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
.sticky-col-left {
  position: sticky;
  left: 0;
  z-index: 2;
  background: var(--bg-card);
  min-width: 96px;
}

.sticky-col-left-2 {
  position: sticky;
  left: 96px;
  z-index: 2;
  background: var(--bg-card);
  min-width: 190px;
}

thead .sticky-col-left,
thead .sticky-col-left-2 {
  z-index: 3;
  background: var(--bg-elevated);
}

@media print {
  .print-hide {
    display: none !important;
  }

  .matrix-scroll {
    max-height: none !important;
    overflow: visible !important;
  }
}
</style>
