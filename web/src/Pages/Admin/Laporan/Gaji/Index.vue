<template>
  <div class="space-y-3">
    <!-- Filter pencarian + segmen (bila periode split) + ringkasan -->
    <div class="flex flex-wrap items-center gap-3 print-hide">
      <div class="relative w-full sm:w-64">
        <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
        <input
          v-model="searchQuery"
          type="text"
          class="ui-input pl-8"
          placeholder="Cari nama, NIK, bagian..."
        />
      </div>

      <div v-if="period?.is_split" class="flex items-center gap-1">
        <BaseButton
          v-for="seg in ['A', 'B']"
          :key="seg"
          size="sm"
          :variant="segment === seg ? 'primary' : 'secondary'"
          @click="switchSegment(seg)"
        >
          Seg-{{ seg === 'A' ? '1' : '2' }}
        </BaseButton>
      </div>

      <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-(--text-muted)">
        <span>{{ filteredRows.length }} karyawan</span>
        <span>·</span>
        <span>Bruto {{ formatCurrency(grandTotals.total, true) }}</span>
        <span>·</span>
        <span class="font-semibold text-(--primary)">Terima {{ formatCurrency(grandTotals.gaji_bersih, true) }}</span>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat laporan gaji.</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-file"></i>
      <p>Belum ada data gaji untuk periode ini.</p>
    </div>

    <template v-else>
      <div
        v-for="section in sectionsView"
        :key="section.key"
        class="overflow-hidden rounded-md border border-(--border-soft)"
      >
        <div class="flex items-center justify-between gap-2 border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2">
          <span class="text-sm font-bold uppercase text-(--text-main)">{{ section.label }}</span>
          <span class="text-xs text-(--text-muted)">{{ section.data.length }} karyawan</span>
        </div>

        <div class="overflow-auto payroll-scroll" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap payroll-table">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col text-center">No</th>
                <th rowspan="2" class="sticky-col-2 text-center">ID No</th>
                <th rowspan="2" class="sticky-col-3 text-left">NAMA KARYAWAN</th>
                <th rowspan="2" class="text-center">L/P</th>
                <th rowspan="2" class="text-left">MASA KERJA</th>
                <th rowspan="2" class="text-left">BAGIAN</th>
                <th rowspan="2" class="text-left">JABATAN</th>
                <th rowspan="2" class="text-center">THN MSK</th>
                <th rowspan="2" class="text-center">STATUS</th>
                <th colspan="8" class="text-center font-bold text-(--primary) bg-(--primary)/5">{{ periodLabel }}</th>
                <th rowspan="2" class="ui-table-num">REVISI</th>
                <th rowspan="2" class="ui-table-num">TUNJANGAN</th>
                <th rowspan="2" class="ui-table-num">PR. HADIR</th>
                <th rowspan="2" class="ui-table-num">INSENTIF</th>
                <th rowspan="2" class="ui-table-num">PBLT</th>
                <th rowspan="2" class="ui-table-num font-bold">TOTAL</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">BPJS TK</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">BPJS KES</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">BPJS PEN</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">CASH BON</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">PPH</th>
                <th rowspan="2" class="ui-table-num text-(--danger)">POT BANK</th>
                <th rowspan="2" class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">TRIMA</th>
              </tr>
              <tr>
                <th class="ui-table-num">PREMI</th>
                <th class="ui-table-num">GAJI POKOK</th>
                <th class="ui-table-num">TJ. MK</th>
                <th class="text-center">HK</th>
                <th class="text-center">L/M</th>
                <th class="text-center">LBR JAM</th>
                <th class="ui-table-num">GAJI</th>
                <th class="ui-table-num">LEMBUR</th>
              </tr>
            </thead>

            <tbody>
              <tr v-if="section.data.length === 0">
                <td colspan="30" class="px-4 py-6 text-center text-sm italic text-(--text-muted)">
                  Tidak ada data di section ini.
                </td>
              </tr>
              <tr
                v-for="(record, idx) in section.data"
                :key="record.id"
                class="payroll-row"
              >
                <td class="sticky-col text-center text-(--text-muted)">{{ idx + 1 }}</td>
                <td class="sticky-col-2 text-center font-mono text-(--text-muted)">{{ record.employee_code }}</td>
                <td class="sticky-col-3 font-semibold text-(--text-main)">{{ record.name }}</td>
                <td class="text-center text-(--text-muted)">{{ record.gender }}</td>
                <td>{{ record.is_extra ? '-' : (record.masa_kerja + ' bln') }}</td>
                <td>{{ record.department }}</td>
                <td>{{ record.position }}</td>
                <td class="text-center text-(--text-muted)">{{ record.join_year }}</td>
                <td class="text-center text-(--text-muted)">{{ record.status_ptkp }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.premi) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.gaji_pokok) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.tj_masa_kerja) }}</td>
                <td class="text-center font-medium">{{ record.hari_kerja }}</td>
                <td class="text-center text-(--text-muted)">{{ formatHours(record.lm_count) }}</td>
                <td class="text-center text-(--text-muted)">{{ formatHours(record.lembur_count) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.gaji) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.upah_lembur) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.revisi) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.tunjangan) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.premi_hadir) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.insentif) }}</td>
                <td class="ui-table-num">{{ formatCurrency(record.pblt) }}</td>
                <td class="ui-table-num font-bold">{{ formatCurrency(record.total) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.bpjs_ks) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.bpjs_pen) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.cashbon) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.pph) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(record.pot_bank) }}</td>
                <td class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">{{ formatCurrency(record.gaji_bersih) }}</td>
              </tr>
            </tbody>

            <tfoot v-if="section.data.length > 0">
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="9" class="sticky-col-total text-right uppercase">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.premi, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.gaji_pokok, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.tj_masa_kerja, true) }}</td>
                <td class="text-center">{{ section.totals.hari_kerja }}</td>
                <td class="text-center">{{ formatHours(section.totals.lm_count) }}</td>
                <td class="text-center">{{ formatHours(section.totals.lembur_count) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.gaji, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.upah_lembur, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.revisi, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.tunjangan, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.premi_hadir, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.insentif, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.pblt, true) }}</td>
                <td class="ui-table-num">{{ formatCurrency(section.totals.total, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.bpjs_tk, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.bpjs_ks, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.bpjs_pen, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.cashbon, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.pph, true) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatCurrency(section.totals.pot_bank, true) }}</td>
                <td class="ui-table-num text-(--primary) bg-(--primary)/5">{{ formatCurrency(section.totals.gaji_bersih, true) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>

      <div
        v-if="sectionsView.some((section) => section.data.length > 0)"
        class="flex flex-wrap items-center justify-end gap-6 rounded-md border border-(--primary)/20 bg-(--primary)/5 px-3 py-2 text-sm font-bold"
      >
        <span class="uppercase text-(--primary)">Total Keseluruhan</span>
        <span class="text-(--text-main)">{{ filteredRows.length }} Karyawan</span>
        <span class="text-(--text-main)">{{ formatCurrency(grandTotals.gaji_bersih, true) }}</span>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import { useApi } from '@/composables/useApi'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()

const rows = ref([])
const sections = ref([])
const loading = ref(false)
const searchQuery = ref('')
const segment = ref('')

const sumKeys = [
  'premi', 'gaji_pokok', 'tj_masa_kerja', 'hari_kerja', 'lm_count', 'lembur_count',
  'gaji', 'upah_lembur', 'revisi', 'tunjangan', 'premi_hadir', 'insentif', 'pblt', 'total',
  'bpjs_tk', 'bpjs_ks', 'bpjs_pen', 'cashbon', 'pph', 'pot_bank', 'gaji_bersih',
]

function totalsOf(list) {
  const out = {}
  for (const key of sumKeys) {
    out[key] = list.reduce((acc, row) => acc + (parseFloat(row[key]) || 0), 0)
  }
  return out
}

function formatCurrency(value, showZero = false) {
  if (!value && value !== 0) return '-'
  if (parseFloat(value) === 0 && !showZero) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 0 }).format(value)
}

function formatHours(minutes) {
  const value = Number(minutes) || 0
  if (value <= 0) return '-'
  return (value / 60).toFixed(1).replace('.', ',') + 'j'
}

const periodLabel = computed(() => {
  const p = props.period
  if (!p || !p.start_date || !p.end_date) return 'PERIODE'
  const months = ['JANUARI', 'FEBRUARI', 'MARET', 'APRIL', 'MEI', 'JUNI', 'JULI', 'AGUSTUS', 'SEPTEMBER', 'OKTOBER', 'NOVEMBER', 'DESEMBER']
  const start = new Date(p.start_date)
  const end = new Date(p.end_date)
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) return 'PERIODE'
  return `${start.getDate()} ${months[start.getMonth()]} - ${end.getDate()} ${months[end.getMonth()]} ${String(end.getFullYear()).slice(-2)}`
})

const filteredRows = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return rows.value
  return rows.value.filter((row) => {
    const haystack = `${row.name || ''} ${row.employee_code || ''} ${row.department || ''} ${row.position || ''}`.toLowerCase()
    return haystack.includes(q)
  })
})

const sectionsView = computed(() => {
  const list = sections.value || []
  const buckets = new Map(list.map((section) => [section.key, []]))
  for (const row of filteredRows.value) {
    let match = null
    if (row.section_key) {
      match = list.find((section) => section.key === row.section_key)
    } else {
      const groups = row.groups || []
      match = list.find((section) => (section.groups || []).some((code) => groups.includes(code)))
    }
    if (match) buckets.get(match.key).push(row)
  }
  return list.map((section) => {
    const data = buckets.get(section.key) || []
    return { ...section, data, totals: totalsOf(data) }
  })
})

const grandTotals = computed(() => totalsOf(filteredRows.value))

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    rows.value = []
    sections.value = []
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    if (segment.value) params.append('segment', segment.value)
    const res = await get(`/api/v1/laporan/gaji?${params.toString()}`)
    rows.value = res.data || []
    sections.value = res.sections || []
  } catch (error) {
    console.error('Gagal memuat laporan gaji', error)
    rows.value = []
    sections.value = []
  } finally {
    loading.value = false
  }
}

function switchSegment(seg) {
  if (segment.value === seg) return
  segment.value = seg
  fetchData()
}

watch(
  () => [props.workBaseId, props.periodId],
  () => {
    segment.value = props.period?.is_split ? 'A' : ''
    fetchData()
  },
  { immediate: true },
)

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  const token = localStorage.getItem('token')
  const params = new URLSearchParams()
  params.append('work_base_id', props.workBaseId)
  params.append('period_id', props.periodId)
  if (segment.value) params.append('segment', segment.value)
  const res = await fetch(`/api/v1/laporan/gaji/export?${params.toString()}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) throw new Error('Gagal export Excel')
  const blob = await res.blob()
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = downloadUrl
  link.setAttribute('download', `Laporan_Gaji_Karyawan_${segment.value ? 'Segmen_' + segment.value : 'Periode'}.xlsx`)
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
.payroll-scroll .sticky-col,
.payroll-scroll .sticky-col-2,
.payroll-scroll .sticky-col-3,
.payroll-scroll .sticky-col-total {
  position: sticky;
  z-index: 2;
  background-color: var(--bg-card);
}
.payroll-scroll .sticky-col {
  left: 0;
  width: 36px;
  min-width: 36px;
}
.payroll-scroll .sticky-col-2 {
  left: 36px;
  min-width: 72px;
}
.payroll-scroll .sticky-col-3,
.payroll-scroll .sticky-col-total {
  left: 108px;
  min-width: 170px;
  border-right: 2px solid var(--border-soft);
  box-shadow: 4px 0 8px -4px rgba(0, 0, 0, 0.08);
}
.payroll-scroll thead .sticky-col,
.payroll-scroll thead .sticky-col-2,
.payroll-scroll thead .sticky-col-3 {
  z-index: 3;
  background-color: var(--bg-elevated);
}
.payroll-scroll tfoot .sticky-col-total {
  background-color: var(--bg-elevated);
}
.payroll-row:hover td {
  background-color: var(--bg-hover);
}
</style>
