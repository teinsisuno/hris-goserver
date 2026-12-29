<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center gap-3 print-hide">
      <div class="relative w-full sm:w-64">
        <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
        <input v-model="searchQuery" type="text" class="ui-input pl-8" placeholder="Cari nama, account no..." />
      </div>
      <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-(--text-muted)">
        <span>{{ filteredRows.length }} karyawan</span>
        <span>·</span>
        <span>Total Gaji {{ formatNumber(totals.total_gaji) }}</span>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat rekap gaji.</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-table"></i>
      <p>Tidak ada data rekap gaji pada periode ini.</p>
    </div>

    <div v-else class="overflow-hidden rounded-md border border-(--border-soft)">
      <div class="overflow-auto" style="max-height: var(--table-max-h)">
        <table class="ui-table text-[11px] whitespace-nowrap">
          <thead>
            <tr>
              <th class="text-center">No</th>
              <th class="text-left">NAMA</th>
              <th class="text-center">ACCOUNT NO</th>
              <th class="text-center">STATUS</th>
              <th class="text-center">L/P</th>
              <th class="ui-table-num">GAJI<br>{{ (periodName || '').toUpperCase() }}</th>
              <th class="ui-table-num">TOTAL GAJI</th>
              <th class="ui-table-num">BPJS TK<br><span class="text-[9px] font-normal">(JKK,JKM)</span></th>
              <th class="ui-table-num">BPJS KESEHATAN</th>
              <th class="ui-table-num">UM</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(r, idx) in filteredRows" :key="r.id">
              <td class="text-center text-(--text-muted)">{{ idx + 1 }}</td>
              <td class="font-medium text-(--text-main)">{{ r.name }}</td>
              <td class="text-center font-mono text-(--text-muted)">{{ r.account_no }}</td>
              <td class="text-center text-(--text-muted)">{{ r.status }}</td>
              <td class="text-center">{{ r.gender }}</td>
              <td class="ui-table-num">{{ formatNumber(r.gaji) }}</td>
              <td class="ui-table-num font-semibold">{{ formatNumber(r.total_gaji) }}</td>
              <td class="ui-table-num">{{ r.bpjs_tk ? formatNumber(r.bpjs_tk) : '-' }}</td>
              <td class="ui-table-num">{{ r.bpjs_ks ? formatNumber(r.bpjs_ks) : '-' }}</td>
              <td class="ui-table-num">{{ r.uang_makan ? formatNumber(r.uang_makan) : '-' }}</td>
            </tr>
          </tbody>
          <tfoot>
            <tr class="font-bold bg-(--bg-elevated)">
              <td colspan="5" class="text-center uppercase">TOTAL</td>
              <td class="ui-table-num">{{ formatNumber(totals.gaji) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.total_gaji) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.bpjs_tk) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.bpjs_ks) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.uang_makan) }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>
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
const totals = ref({})
const loading = ref(false)
const searchQuery = ref('')
const periodName = ref('')

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 2 }).format(number)
}

const filteredRows = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return rows.value
  return rows.value.filter((r) =>
    `${r.name || ''} ${r.account_no || ''} ${r.status || ''}`.toLowerCase().includes(q),
  )
})

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    rows.value = []
    totals.value = {}
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/rekap-gaji?${params.toString()}`)
    rows.value = res.data || []
    totals.value = res.totals || {}
    periodName.value = res.period_name || props.period?.name || ''
  } catch (error) {
    console.error('Gagal memuat rekap gaji', error)
    rows.value = []
    totals.value = {}
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.workBaseId, props.periodId],
  fetchData,
  { immediate: true },
)

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  const token = localStorage.getItem('token')
  const params = new URLSearchParams()
  params.append('work_base_id', props.workBaseId)
  params.append('period_id', props.periodId)
  const res = await fetch(`/api/v1/laporan/rekap-gaji/export?${params.toString()}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) throw new Error('Gagal export Excel')
  const blob = await res.blob()
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = downloadUrl
  link.setAttribute('download', 'Rekap_Gaji.xlsx')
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
