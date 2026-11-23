<template>
  <div class="space-y-4">
    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <span class="text-xs text-(--text-soft)">
          Ringkasan per jabatan dalam tiap Group Karyawan — dijumlah dari tab Detail.
        </span>
        <span class="ml-auto text-xs text-(--text-soft)">{{ dates.length }} tanggal</span>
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
            <span class="ui-badge ui-badge-neutral">{{ section.data.length }} bagian</span>
          </div>

          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col-left text-center">No</th>
                <th rowspan="2" class="sticky-col-left-2">Bagian</th>
                <th colspan="2" class="text-center bg-(--bg-elevated)">Jml Karyawan</th>
                <th v-for="date in dates" :key="'h-' + section.key + '-' + date" :colspan="3"
                  class="text-center bg-(--bg-elevated)">
                  {{ formatDateHeader(date) }}
                </th>
                <th rowspan="2" class="ui-table-num">Total<br>Hari Kerja</th>
                <th rowspan="2" class="ui-table-num">Total<br>Overtime</th>
                <th rowspan="2" class="ui-table-num">Total<br>U.Makan</th>
                <th rowspan="2" class="ui-table-num">Total<br>Terima</th>
              </tr>
              <tr>
                <th class="text-center">L</th>
                <th class="text-center">P</th>
                <template v-for="date in dates" :key="'sh-' + section.key + '-' + date">
                  <th class="ui-table-num">Hari Kerja</th>
                  <th class="ui-table-num">Overtime</th>
                  <th class="ui-table-num">U.Makan</th>
                </template>
              </tr>
            </thead>

            <tbody>
              <tr v-for="(row, index) in section.data" :key="section.key + '-' + index">
                <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.bagian }}</td>
                <td class="text-center">{{ row.l || '-' }}</td>
                <td class="text-center">{{ row.p || '-' }}</td>

                <template v-for="date in dates" :key="'c-' + section.key + '-' + index + '-' + date">
                  <td class="ui-table-num">{{ formatNumber(row.days?.[date]?.hari_kerja) }}</td>
                  <td class="ui-table-num">{{ formatNumber(row.days?.[date]?.overtime) }}</td>
                  <td class="ui-table-num">{{ formatNumber(row.days?.[date]?.uang_makan) }}</td>
                </template>

                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_hari_kerja) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_overtime) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_uang_makan) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total_terima) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td :colspan="2" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
                <td class="text-center">{{ sectionTotals(section).l || '-' }}</td>
                <td class="text-center">{{ sectionTotals(section).p || '-' }}</td>
                <template v-for="date in dates" :key="'t-' + section.key + '-' + date">
                  <td class="ui-table-num">{{ formatNumber(sectionTotals(section).days[date]?.hari_kerja) }}</td>
                  <td class="ui-table-num">{{ formatNumber(sectionTotals(section).days[date]?.overtime) }}</td>
                  <td class="ui-table-num">{{ formatNumber(sectionTotals(section).days[date]?.uang_makan) }}</td>
                </template>
                <td class="ui-table-num">{{ formatNumber(sectionTotals(section).total_hari_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(sectionTotals(section).total_overtime) }}</td>
                <td class="ui-table-num">{{ formatNumber(sectionTotals(section).total_uang_makan) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(sectionTotals(section).total_terima) }}</td>
              </tr>
            </tfoot>
          </table>
        </template>
      </div>

      <div v-if="!loading && hasData"
        class="flex flex-wrap items-center justify-end gap-6 px-4 py-3 border-t-2 border-(--primary) bg-(--primary)/5 text-sm font-bold">
        <span class="mr-auto text-xs uppercase text-(--text-muted)">
          Total keseluruhan · {{ grand.count }} karyawan
        </span>
        <span>Hari kerja: {{ formatNumber(grand.total_hari_kerja) }}</span>
        <span>Overtime: {{ formatNumber(grand.total_overtime) }}</span>
        <span>U. Makan: {{ formatNumber(grand.total_uang_makan) }}</span>
        <span class="text-(--primary)">Terima: {{ formatNumber(grand.total_terima) }}</span>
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
  loading: { type: Boolean, default: false },
})

const hasData = computed(() => props.sections.some((section) => (section.data || []).length > 0))

/** Grand total = jumlah baris jabatan dari semua section (bukan totals server, agar L/P ikut). */
const grand = computed(() => {
  const rows = props.sections.flatMap((section) => section.data || [])
  return {
    count: rows.reduce((sum, row) => sum + (row.l || 0) + (row.p || 0), 0),
    total_hari_kerja: rows.reduce((sum, row) => sum + Number(row.total_hari_kerja || 0), 0),
    total_overtime: rows.reduce((sum, row) => sum + Number(row.total_overtime || 0), 0),
    total_uang_makan: rows.reduce((sum, row) => sum + Number(row.total_uang_makan || 0), 0),
    total_terima: rows.reduce((sum, row) => sum + Number(row.total_terima || 0), 0),
  }
})

function sectionTotals(section) {
  const rows = section.data || []
  const days = {}

  for (const date of props.dates) {
    days[date] = {
      hari_kerja: rows.reduce((sum, row) => sum + Number(row.days?.[date]?.hari_kerja || 0), 0),
      overtime: rows.reduce((sum, row) => sum + Number(row.days?.[date]?.overtime || 0), 0),
      uang_makan: rows.reduce((sum, row) => sum + Number(row.days?.[date]?.uang_makan || 0), 0),
    }
  }

  return {
    l: rows.reduce((sum, row) => sum + (row.l || 0), 0),
    p: rows.reduce((sum, row) => sum + (row.p || 0), 0),
    days,
    total_hari_kerja: rows.reduce((sum, row) => sum + Number(row.total_hari_kerja || 0), 0),
    total_overtime: rows.reduce((sum, row) => sum + Number(row.total_overtime || 0), 0),
    total_uang_makan: rows.reduce((sum, row) => sum + Number(row.total_uang_makan || 0), 0),
    total_terima: rows.reduce((sum, row) => sum + Number(row.total_terima || 0), 0),
  }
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
  min-width: 160px;
}

thead .sticky-col-left,
thead .sticky-col-left-2 {
  z-index: 3;
  background: var(--bg-elevated);
}
</style>
