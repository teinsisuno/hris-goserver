<template>
  <BaseCard padding="p-0">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!hasData" class="ui-empty">
      <i class="bx bx-table"></i>
      <p>Tidak ada data rekap uang makan untuk periode &amp; buku ini.</p>
    </div>

    <div v-else class="overflow-auto" style="max-height: var(--table-max-h)">
      <template v-for="section in sections" :key="section.key">
        <div class="sticky left-0 px-4 py-2 bg-(--bg-soft) border-y border-(--border-soft) flex flex-wrap items-center gap-2">
          <span class="font-bold text-sm text-(--text-main) uppercase">{{ section.label }}</span>
          <span class="ui-badge ui-badge-neutral">{{ section.data.length }} karyawan</span>
          <span class="text-xs text-(--text-soft)">
            uang makan {{ formatNumber(section.totals?.nominals?.uang_makan) }} ·
            lembur {{ formatNumber((section.totals?.nominals?.lembur_sabtu || 0) + (section.totals?.nominals?.lembur_minggu || 0)) }} ·
            total {{ formatNumber(section.totals?.total) }}
          </span>
        </div>

        <table class="ui-table text-[11px] whitespace-nowrap">
          <thead>
            <tr>
              <th rowspan="2" class="sticky-col-left text-center">No</th>
              <th rowspan="2" class="sticky-col-left-2">Nama</th>
              <th rowspan="2">Jabatan</th>
              <th colspan="5" class="text-center bg-(--bg-elevated)">Lembur (hari)</th>
              <th rowspan="2" class="ui-table-num">Uang<br>Makan</th>
              <th rowspan="2" class="ui-table-num">Lbr<br>Sabtu</th>
              <th rowspan="2" class="ui-table-num">Lbr<br>Minggu</th>
              <th rowspan="2" class="ui-table-num">Insentif</th>
              <th rowspan="2" class="ui-table-num">PBLT</th>
              <th rowspan="2" class="ui-table-num">Revisi</th>
              <th rowspan="2" class="ui-table-num">TOTAL</th>
            </tr>
            <tr>
              <th class="text-center">UM</th>
              <th class="text-center">DUA</th>
              <th class="text-center">FULL</th>
              <th class="text-center">1/2 HK</th>
              <th class="text-center">FULL D</th>
            </tr>
          </thead>

          <tbody>
            <tr v-for="(row, index) in section.data" :key="section.key + '-' + row.id">
              <td class="sticky-col-left text-center text-(--text-muted)">{{ index + 1 }}</td>
              <td class="sticky-col-left-2 font-medium text-(--text-main)">{{ row.name }}</td>
              <td class="text-(--text-muted)">{{ row.jabatan || '-' }}</td>

              <td class="text-center ui-table-num" :class="row.counts.UM ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts.UM || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts['2'] ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts['2'] || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts.FULL ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts.FULL || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts.HALF ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.counts.HALF || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts.FULL_D ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.counts.FULL_D || '-' }}</td>

              <td class="ui-table-num" :class="moneyClass(row.nominals.uang_makan)">{{ formatNumber(row.nominals.uang_makan) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.nominals.lembur_sabtu)">{{ formatNumber(row.nominals.lembur_sabtu) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.nominals.lembur_minggu)">{{ formatNumber(row.nominals.lembur_minggu) }}</td>
              <td class="ui-table-num text-(--text-muted)">{{ formatNumber(row.nominals.insentif) }}</td>
              <td class="ui-table-num text-(--text-soft)">{{ formatNumber(row.nominals.pblt) }}</td>
              <td class="ui-table-num text-(--text-soft)">{{ formatNumber(row.nominals.revisi) }}</td>
              <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total) }}</td>
            </tr>
          </tbody>

          <tfoot>
            <tr class="font-bold bg-(--bg-elevated)">
              <td :colspan="3" class="sticky-col-left text-right uppercase text-xs">Total {{ section.label }}</td>
              <td class="text-center ui-table-num">{{ section.totals?.counts?.UM || 0 }}</td>
              <td class="text-center ui-table-num">{{ section.totals?.counts?.['2'] || 0 }}</td>
              <td class="text-center ui-table-num">{{ section.totals?.counts?.FULL || 0 }}</td>
              <td class="text-center ui-table-num">{{ section.totals?.counts?.HALF || 0 }}</td>
              <td class="text-center ui-table-num">{{ section.totals?.counts?.FULL_D || 0 }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.uang_makan) }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.lembur_sabtu) }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.lembur_minggu) }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.insentif) }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.pblt) }}</td>
              <td class="ui-table-num">{{ formatNumber(section.totals?.nominals?.revisi) }}</td>
              <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals?.total) }}</td>
            </tr>
          </tfoot>
        </table>
      </template>
    </div>

    <div v-if="!loading && hasData"
      class="flex flex-wrap items-center justify-end gap-6 px-4 py-3 border-t-2 border-(--primary) bg-(--primary)/5 text-sm font-bold">
      <span class="mr-auto text-xs uppercase text-(--text-muted)">
        Total keseluruhan · {{ totals.employees ?? 0 }} karyawan
      </span>
      <span>Uang makan: {{ formatNumber(totals.nominals?.uang_makan) }}</span>
      <span>Lbr Sabtu: {{ formatNumber(totals.nominals?.lembur_sabtu) }}</span>
      <span>Lbr Minggu: {{ formatNumber(totals.nominals?.lembur_minggu) }}</span>
      <span>Insentif: {{ formatNumber(totals.nominals?.insentif) }}</span>
      <span class="text-(--primary)">Total: {{ formatNumber(totals.total) }}</span>
    </div>
  </BaseCard>
</template>

<script setup>
import { computed } from 'vue'
import BaseCard from '@/Components/BaseCard.vue'

const props = defineProps({
  sections: { type: Array, default: () => [] },
  totals: { type: Object, default: () => ({}) },
  loading: { type: Boolean, default: false },
})

const hasData = computed(() => props.sections.some((section) => (section.data || []).length > 0))

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'

  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(number)
}

function moneyClass(value) {
  return Number(value) > 0 ? 'font-semibold text-(--success)' : 'text-(--text-soft)'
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
  min-width: 200px;
}

thead .sticky-col-left,
thead .sticky-col-left-2 {
  z-index: 3;
  background: var(--bg-elevated);
}

@media print {
  .overflow-auto {
    max-height: none !important;
    overflow: visible !important;
  }
}
</style>
