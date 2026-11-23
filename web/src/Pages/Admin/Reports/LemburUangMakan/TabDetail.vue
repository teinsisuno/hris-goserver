<template>
  <div class="space-y-4">
    <BaseCard padding="p-0">
      <!-- Pita alat: keterangan kolom -->
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <span class="text-xs text-(--text-soft)">
          Kode · H/A · L/M (lembur) · Lbr (jam) · Nominal — satu blok per Group Karyawan
        </span>
        <span class="hidden md:inline text-xs text-(--text-soft)">
          {{ dates.length }} tanggal
        </span>
      </div>

      <!-- Belum ada baris employee_overtime -->
      <div v-if="!loading && !hasRows" class="px-4 py-3 border-b border-(--border-soft) bg-(--warning)/10 text-xs text-(--warning)">
        Belum ada data lembur & uang makan untuk periode ini di buku ini.
        Hitung dulu di halaman <strong>Hitung Lembur &amp; Uang Makan</strong>.
      </div>

      <div v-if="loading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat data…</p>
      </div>

      <div v-else-if="!hasData" class="ui-empty">
        <i class="bx bx-table"></i>
        <p>Tidak ada karyawan yang cocok dengan filter.</p>
      </div>

      <div v-else class="overflow-auto" style="max-height: var(--table-max-h)">
        <template v-for="section in sections" :key="section.key">
          <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex items-center gap-2">
            <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
            <span class="ui-badge ui-badge-neutral">{{ section.data.length }} karyawan</span>
            <span class="ui-badge" :class="section.type === 'uang_makan' ? 'ui-badge-info' : 'ui-badge-warning'">
              {{ ruleLabel(section.rule) }}
            </span>
          </div>

          <table class="ui-table text-[10px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left text-center">No</th>
                <th rowspan="2" class="sticky-col-left-2">Nama</th>
                <th rowspan="2">Jabatan</th>
                <th rowspan="2" class="text-center">L/P</th>
                <th rowspan="2" class="ui-table-num">Tj. MK</th>
                <th rowspan="2" class="ui-table-num">Tunjangan</th>
                <th rowspan="2" class="ui-table-num">Upah/Hari</th>
                <th rowspan="2" class="ui-table-num">Upah Lbr/Jam</th>
                <th v-for="date in dates" :key="'h-' + section.key + '-' + date" :colspan="5"
                  class="text-center bg-(--bg-elevated)">
                  {{ formatDateHeader(date) }}
                </th>
                <th rowspan="2" class="ui-table-num">Total<br>Hari Kerja</th>
                <th rowspan="2" class="ui-table-num">Total<br>Overtime</th>
                <th rowspan="2" class="ui-table-num">Total<br>U.Mkn+Ins</th>
                <th rowspan="2" class="ui-table-num">Total<br>Terima</th>
              </tr>
              <tr>
                <template v-for="date in dates" :key="'sh-' + section.key + '-' + date">
                  <th class="text-center">Kode</th>
                  <th class="text-center">H/A</th>
                  <th class="ui-table-num">L/M</th>
                  <th class="ui-table-num">Lbr</th>
                  <th class="ui-table-num">Nominal</th>
                </template>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-' + row.id">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">
                  {{ row.name }}
                  <div class="text-[10px] text-(--text-soft)">{{ row.nip }}</div>
                </td>
                <td>{{ row.jabatan || '-' }}</td>
                <td class="text-center">{{ row.gender }}</td>
                <td class="ui-table-num">{{ formatNumber(row.tj_mk) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.tunjangan) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.upah_per_hari) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.upah_lembur_per_jam) }}</td>

                <template v-for="date in dates" :key="'c-' + section.key + '-' + row.id + '-' + date">
                  <td class="text-center" :class="cellClass(row.days[date]?.kode)">{{ row.days[date]?.kode || '-' }}</td>
                  <td class="text-center" :class="cellClass(row.days[date]?.ha, true)">{{ row.days[date]?.ha || '-' }}</td>
                  <td class="ui-table-num">{{ row.days[date]?.lm !== '' && row.days[date]?.lm !== undefined ? formatNumber(row.days[date].lm) : '-' }}</td>
                  <td class="ui-table-num">{{ row.days[date]?.lembur || '-' }}</td>
                  <td class="ui-table-num font-medium" :class="amountClass(row.days[date]?.nominal)">{{ formatNumber(row.days[date]?.nominal) }}</td>
                </template>

                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_hari_kerja) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_overtime) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_uang_makan) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total_terima) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="8" class="sticky-col-left text-right uppercase text-xs">
                  Total {{ section.label }}
                </td>
                <template v-for="date in dates" :key="'t-' + section.key + '-' + date">
                  <td></td>
                  <td></td>
                  <td></td>
                  <td class="ui-table-num">{{ dailySums[section.key]?.[date]?.lembur > 0 ? formatNumber(dailySums[section.key][date].lembur) : '' }}</td>
                  <td class="ui-table-num">{{ dailySums[section.key]?.[date]?.nominal > 0 ? formatNumber(dailySums[section.key][date].nominal) : '' }}</td>
                </template>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_hari_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_overtime) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_uang_makan) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.total_terima) }}</td>
              </tr>
            </tfoot>
          </table>
        </template>
      </div>

      <!-- Grand total -->
      <div v-if="!loading && hasData && grandTotals"
        class="flex flex-wrap items-center justify-end gap-6 px-4 py-3 border-t-2 border-(--primary) bg-(--primary)/5 text-sm font-bold">
        <span class="mr-auto text-xs uppercase text-(--text-muted)">
          Total keseluruhan · {{ grandTotals.count }} karyawan
        </span>
        <span>Hari kerja: {{ formatNumber(grandTotals.total_hari_kerja) }}</span>
        <span>Overtime: {{ formatNumber(grandTotals.total_overtime) }}</span>
        <span>U. Makan+Ins: {{ formatNumber(grandTotals.total_uang_makan) }}</span>
        <span class="text-(--primary)">Terima: {{ formatNumber(grandTotals.total_terima) }}</span>
      </div>
    </BaseCard>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import BaseCard from '@/Components/BaseCard.vue'

const props = defineProps({
  sections: { type: Array, default: () => [] },
  dates: { type: Array, default: () => [] },
  grandTotals: { type: Object, default: null },
  summary: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
  hasRows: { type: Boolean, default: false },
})

const hasData = computed(() => props.sections.some((section) => (section.data || []).length > 0))

/** Nominal per tanggal per section — untuk baris TOTAL. */
const dailySums = computed(() => {
  const result = {}
  for (const section of props.sections) {
    const sums = {}
    for (const date of props.dates) {
      let lembur = 0
      let nominal = 0
      for (const row of section.data || []) {
        const day = row.days?.[date]
        if (!day) continue
        lembur += Number(day.lembur) || 0
        nominal += Number(day.nominal) || 0
      }
      sums[date] = { lembur, nominal }
    }
    result[section.key] = sums
  }
  return result
})

const ruleLabels = {
  jkt: 'Uang Makan — Jakarta',
  allin: 'Uang Makan — All In',
  tkn: 'Uang Makan — Teknisi',
  printing: 'Lembur — Produksi',
  spc: 'Lembur — Spesifik',
  spr: 'Lembur — Sopir',
}

function ruleLabel(rule) {
  return ruleLabels[rule] || rule || '-'
}

function formatNumber(value) {
  const number = Number(value)
  if (!Number.isFinite(number) || number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(number)
}

function formatDateHeader(date) {
  const parsed = new Date(date + 'T00:00:00')
  return new Intl.DateTimeFormat('id-ID', { weekday: 'short', day: '2-digit', month: 'short' }).format(parsed).toUpperCase()
}

function cellClass(value, allowDash = false) {
  if (!value || value === '-') return 'text-(--text-soft)'
  return allowDash ? 'font-medium text-(--text-main)' : 'font-medium text-(--info)'
}

function amountClass(value) {
  return Number(value) > 0 ? 'text-(--success)' : 'text-(--text-soft)'
}
</script>

<style scoped>
.sticky-col-left {
  position: sticky;
  left: 0;
  z-index: 2;
  background: var(--bg-card);
  min-width: 44px;
}

.sticky-col-left-2 {
  position: sticky;
  left: 44px;
  z-index: 2;
  background: var(--bg-card);
  min-width: 180px;
}

thead .sticky-col-left,
thead .sticky-col-left-2 {
  z-index: 3;
  background: var(--bg-elevated);
}
</style>
