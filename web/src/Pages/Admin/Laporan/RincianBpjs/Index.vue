<template>
  <div class="space-y-3">
    <!-- Filter: Group Karyawan + ringkasan (seperti Laporan BPJS lama) -->
    <div class="rounded-md border border-(--border-soft) bg-(--bg-card) p-3 print-hide space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">Group Karyawan</span>

        <label
          v-for="group in groups"
          :key="group.code"
          class="flex cursor-pointer select-none items-center gap-2 text-sm"
          :class="{ 'opacity-50': !selectedCodes.includes(group.code) }"
        >
          <input
            type="checkbox"
            class="ui-checkbox"
            :checked="selectedCodes.includes(group.code)"
            @change="toggleGroup(group.code, $event)"
          />
          <span class="font-medium text-(--text-main)">{{ group.label }}</span>
          <span class="text-xs text-(--text-soft)">{{ group.count }}</span>
        </label>

        <span v-if="groups.length === 0" class="text-sm italic text-(--text-muted)">
          Belum ada Group Karyawan di buku ini.
        </span>

        <BaseButton class="ml-auto" variant="secondary" size="sm" :disabled="!hasData" @click="printPage">
          <template #icon-left><i class="bx bx-printer text-base"></i></template>
          Print
        </BaseButton>
      </div>

      <div class="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-(--border-soft) pt-2 text-xs text-(--text-muted)">
        <span>{{ summary.members ?? 0 }} karyawan periode</span>
        <span>·</span>
        <span>{{ summary.computed ?? 0 }} sudah dihitung</span>
        <span>·</span>
        <span>{{ summary.not_computed ?? 0 }} belum</span>
        <span>·</span>
        <span>perusahaan {{ formatNumber(summary.employer_total) }}</span>
        <span>·</span>
        <span>karyawan {{ formatNumber(summary.employee_total) }}</span>
        <span class="ml-auto font-bold text-(--primary)">Total {{ formatNumber(summary.grand_total) }}</span>
      </div>

      <p v-if="(summary.not_computed ?? 0) > 0" class="text-xs text-(--warning)">
        {{ summary.not_computed }} karyawan belum punya iuran dihitung untuk periode ini —
        jalankan <strong>Generate Iuran</strong> di halaman Iuran BPJS agar angkanya terisi.
      </p>

      <p v-if="groups.length > 0 && selectedCodes.length === 0" class="text-xs text-(--warning)">
        Semua Group Karyawan dilepas — tabel akan kosong. Centang minimal satu grup.
      </p>
    </div>

    <!-- Konfigurasi BPJS yang dipakai -->
    <div
      v-if="config"
      class="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-md border border-(--border-soft) bg-(--bg-card) px-3 py-2 text-xs text-(--text-muted) print-hide"
    >
      <span class="font-semibold text-(--text-main)">Konfigurasi {{ formatDate(config.effective_date) }}</span>
      <span>JHT {{ formatPercent(config.jht_employer) }} / {{ formatPercent(config.jht_employee) }}</span>
      <span>JKK {{ formatPercent(config.jkk) }}</span>
      <span>JKM {{ formatPercent(config.jkm) }}</span>
      <span>JP {{ formatPercent(config.jp_employer) }} / {{ formatPercent(config.jp_employee) }}</span>
      <span>KES {{ formatPercent(config.kesehatan_employer) }} / {{ formatPercent(config.kesehatan_employee) }}</span>
      <span>Batas upah {{ formatNumber(config.max_wage_cap) }}</span>
      <span class="text-(--text-soft)">(P / K = porsi perusahaan / karyawan)</span>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat rincian BPJS.</p>
    </div>

    <div v-else-if="!hasData" class="ui-empty">
      <i class="bx bx-table"></i>
      <p>Tidak ada karyawan yang cocok dengan filter.</p>
    </div>

    <template v-else>
      <div
        v-for="section in sections"
        :key="section.key"
        class="overflow-hidden rounded-md border border-(--border-soft)"
      >
        <div class="flex flex-wrap items-center gap-2 border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2">
          <span class="text-sm font-bold uppercase text-(--text-main)">{{ section.label }}</span>
          <span class="ui-badge ui-badge-neutral">{{ section.totals.count }} karyawan</span>
          <span class="text-xs text-(--text-soft)">total {{ formatNumber(section.totals.grand_total) }}</span>
        </div>

        <div class="overflow-auto matrix-scroll" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[10px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="sticky-col text-center">No</th>
                <th rowspan="2" class="text-center">ID No</th>
                <th rowspan="2" class="sticky-col-2 text-left">NAMA</th>
                <th rowspan="2" class="text-center">L/P</th>
                <th rowspan="2" class="text-center">THN KONTRAK<br />KARYAWAN</th>
                <th rowspan="2" class="text-center">MASA<br />KERJA</th>
                <th rowspan="2" class="ui-table-num">GAJI<br />POKOK</th>
                <th rowspan="2" class="ui-table-num">TUNJ<br />MASA KERJA</th>
                <th rowspan="2" class="ui-table-num">TUNJANGAN</th>
                <th rowspan="2" class="text-center">KTP</th>
                <th rowspan="2" class="text-center">NOMOR KPJ<br />BPJS TENAGAKERJA</th>
                <th rowspan="2" class="text-center">NOMOR KARTU<br />BPJS KESEHATAN</th>
                <th rowspan="2" class="ui-table-num">TOTAL<br />GAJI</th>
                <th colspan="6" class="bg-(--bg-elevated) text-center">BPJS DIBAYAR PERUSAHAAN</th>
                <th colspan="3" class="bg-(--bg-elevated) text-center">BPJS DIBAYAR KARYAWAN</th>
                <th colspan="4" class="bg-(--bg-elevated) text-center">TOTAL BPJS</th>
              </tr>
              <tr>
                <th class="ui-table-num">BPJS TK<br />(JHT)</th>
                <th class="ui-table-num">BPJS TK<br />(JKK)</th>
                <th class="ui-table-num">BPJS TK<br />(JKM)</th>
                <th class="ui-table-num">TOTAL<br />(JKK JKM)</th>
                <th class="ui-table-num">BPJS TK<br />PENSIUN</th>
                <th class="ui-table-num">BPJS<br />KESEHATAN</th>
                <th class="ui-table-num">BPJS TK</th>
                <th class="ui-table-num">BPJS TK<br />PENSIUN</th>
                <th class="ui-table-num">BPJS<br />KESEHATAN</th>
                <th class="ui-table-num">BPJS TK</th>
                <th class="ui-table-num">BPJS TK<br />PENSIUN</th>
                <th class="ui-table-num">TOTAL<br />BPJS TK</th>
                <th class="ui-table-num">BPJS<br />KESEHATAN</th>
              </tr>
            </thead>

            <tbody>
              <tr
                v-for="(row, index) in section.data"
                :key="section.key + '-' + row.employee_id"
                :class="{ 'opacity-60': !row.computed }"
              >
                <td class="sticky-col text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="text-center text-(--text-muted)">{{ row.employee_code || '-' }}</td>
                <td class="sticky-col-2 font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="text-center">{{ row.gender || '-' }}</td>
                <td class="text-center text-(--text-muted)">{{ row.join_date || '-' }}</td>
                <td class="text-center">{{ row.masa_kerja }}</td>
                <td class="ui-table-num">{{ formatNumber(row.gaji_pokok) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.tj_masa_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.tunjangan) }}</td>
                <td class="text-center font-mono text-(--text-soft)">{{ row.nik || '-' }}</td>
                <td class="text-center font-mono text-(--text-soft)">{{ row.kpj_tk || '-' }}</td>
                <td class="text-center font-mono text-(--text-soft)">{{ row.kpj_ks || '-' }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_gaji) }}</td>

                <td class="ui-table-num">{{ formatNumber(row.employer_jht) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employer_jkk) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employer_jkm) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employer_jkk_jkm) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employer_jp) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employer_kesehatan) }}</td>

                <td class="ui-table-num">{{ formatNumber(row.employee_jht) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employee_jp) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.employee_kesehatan) }}</td>

                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_bpjs_tk_employer) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(row.total_bpjs_tk_employee) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total_bpjs_tk) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(row.total_bpjs_kesehatan) }}</td>
              </tr>
            </tbody>

            <tfoot>
              <tr class="bg-(--bg-elevated) font-bold">
                <td colspan="6" class="text-right text-xs uppercase">Total {{ section.label }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.gaji_pokok) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.tj_masa_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.tunjangan) }}</td>
                <td></td>
                <td></td>
                <td></td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_gaji) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_jht) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_jkk) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_jkm) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_jkk_jkm) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_jp) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employer_kesehatan) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employee_jht) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employee_jp) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.employee_kesehatan) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_bpjs_tk_employer) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_bpjs_tk_employee) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.total_bpjs_tk) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.total_bpjs_kesehatan) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>

      <div
        class="flex flex-wrap items-center justify-end gap-6 rounded-md border-t-2 border-(--primary) bg-(--primary)/5 px-4 py-3 text-sm font-bold"
      >
        <span class="mr-auto text-xs uppercase text-(--text-muted)">
          Total keseluruhan · {{ summary.computed ?? 0 }} dari {{ summary.members ?? 0 }} karyawan dihitung
        </span>
        <span class="text-(--danger)">Perusahaan: {{ formatNumber(summary.employer_total) }}</span>
        <span>Karyawan: {{ formatNumber(summary.employee_total) }}</span>
        <span class="text-(--primary)">Total: {{ formatNumber(summary.grand_total) }}</span>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import BaseButton from '@/Components/BaseButton.vue'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()
const notification = useNotification()

const loading = ref(false)
const groups = ref([])
const selectedCodes = ref([])
const sections = ref([])
const summary = ref({})
const config = ref(null)

const hasData = computed(() => sections.value.some((section) => (section.data || []).length > 0))

function params() {
  const search = new URLSearchParams()
  search.set('work_base_id', props.workBaseId ?? '')
  search.set('period_id', props.periodId ?? '')
  if (selectedCodes.value.length > 0) {
    selectedCodes.value.forEach((code) => search.append('group_codes[]', code))
  }
  return search
}

let suppressGroupWatch = false
let filterInitialized = false

async function loadData() {
  if (!props.workBaseId || !props.periodId) {
    groups.value = []
    sections.value = []
    summary.value = {}
    config.value = null
    return
  }

  if (groups.value.length > 0 && selectedCodes.value.length === 0) {
    sections.value = []
    return
  }

  loading.value = true
  try {
    const response = await get(`/api/v1/laporan/rincian-bpjs?${params().toString()}`)
    groups.value = response.groups || []
    sections.value = response.sections || []
    summary.value = response.summary || {}
    config.value = response.config ?? null

    const codes = groups.value.map((group) => group.code)
    const next = filterInitialized ? selectedCodes.value.filter((code) => codes.includes(code)) : codes
    filterInitialized = true

    if (next.join('|') !== selectedCodes.value.join('|')) {
      suppressGroupWatch = true
      selectedCodes.value = next
      suppressGroupWatch = false
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rincian BPJS.')
    sections.value = []
    summary.value = {}
  } finally {
    loading.value = false
  }
}

function toggleGroup(code, event) {
  if (event.target.checked) {
    if (!selectedCodes.value.includes(code)) selectedCodes.value = [...selectedCodes.value, code]
  } else {
    selectedCodes.value = selectedCodes.value.filter((item) => item !== code)
  }
}

watch(
  () => [props.workBaseId, props.periodId],
  ([workBaseId, periodId], [prevWorkBaseId]) => {
    if (!workBaseId || !periodId) {
      loadData()
      return
    }
    if (workBaseId !== prevWorkBaseId) {
      selectedCodes.value = []
      filterInitialized = false
      groups.value = []
    }
    loadData()
  },
)

watch(selectedCodes, () => {
  if (suppressGroupWatch) return
  loadData()
})

onMounted(loadData)

function printPage() {
  window.print()
}

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  const response = await fetch(`/api/v1/laporan/rincian-bpjs/export?${params().toString()}`, {
    headers: {
      Authorization: `Bearer ${localStorage.getItem('token')}`,
      Accept: 'application/json',
    },
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => ({}))
    throw new Error(payload.message || 'Gagal mengekspor rincian BPJS.')
  }
  const disposition = response.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?([^";]+)"?/i)
  const filename = match?.[1] || 'Rincian_BPJS.xlsx'
  const url = URL.createObjectURL(await response.blob())
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function reload() {
  return loadData()
}

defineExpose({ reload, exportData })

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(number)
}

function formatPercent(value) {
  return `${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(Number(value) || 0)}%`
}

function formatDate(value) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', year: 'numeric' }).format(date)
}
</script>

<style scoped>
.sticky-col {
  position: sticky;
  left: 0;
  z-index: 2;
  background: var(--bg-card);
  min-width: 44px;
}

.sticky-col-2 {
  position: sticky;
  left: 44px;
  z-index: 2;
  background: var(--bg-card);
  min-width: 190px;
}

thead .sticky-col,
thead .sticky-col-2 {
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
