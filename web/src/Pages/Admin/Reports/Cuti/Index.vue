<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />

    <div class="flex flex-wrap items-center justify-between gap-4 mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Laporan Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">
          Rekap pemakaian, sisa saldo agregat, dan pola pemakaian cuti.
        </p>
      </div>

      <div class="flex items-center gap-2">
        <select
          v-model="filters.leave_period_id"
          class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
          @change="load"
        >
          <option v-for="p in periods" :key="p.id" :value="p.id">{{ p.name }} ({{ p.status }})</option>
        </select>

        <select
          v-if="tab === 'rekap'"
          v-model="filters.group_by"
          class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
          @change="load"
        >
          <option value="department">Per Bagian</option>
          <option value="work_base">Per Buku Kerja</option>
          <option value="leave_type">Per Jenis Cuti</option>
          <option value="employee">Per Karyawan</option>
        </select>

        <select
          v-model="filters.work_base_id"
          class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
          @change="load"
        >
          <option value="">Semua buku kerja</option>
          <option v-for="b in reportOptions.workBases.value" :key="b.id" :value="b.id">{{ b.code }} · {{ b.name }}</option>
        </select>

        <BaseButton variant="secondary" size="sm" @click="exportReport" :loading="exporting" title="Export Excel">
          <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
          Export
        </BaseButton>
      </div>
    </div>

    <!-- Tab -->
    <div class="flex gap-2 border-b border-(--border-soft)">
      <button
        v-for="t in tabs"
        :key="t.id"
        @click="tab = t.id; load()"
        class="px-4 py-2 text-sm font-medium border-b-2 -mb-px transition-all"
        :class="tab === t.id
          ? 'border-(--primary) text-(--primary)'
          : 'border-transparent text-(--text-muted) hover:text-(--text-main)'"
      >
        <i class="bx mr-1.5" :class="t.icon"></i>{{ t.label }}
      </button>
    </div>

    <div v-if="loading" class="py-16 text-center text-(--text-muted)">
      <i class="bx bx-loader-alt bx-spin text-2xl"></i>
      <p class="text-sm mt-2">Memuat laporan...</p>
    </div>

    <!-- ═══ REKAP ═══ -->
    <template v-else-if="tab === 'rekap'">
      <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Total Pengajuan</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ rekap.totals?.total_requests ?? 0 }}</p>
          <p class="text-xs text-(--text-muted) mt-1">{{ rekap.totals?.employees ?? 0 }} karyawan</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Hari Dipotong</p>
          <p class="text-2xl font-bold text-(--primary)">{{ formatDays(rekap.totals?.days_charged) }}</p>
          <p class="text-xs text-(--text-muted) mt-1">dari {{ formatDays(rekap.totals?.days_calendar) }} hari kalender</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Disetujui</p>
          <p class="text-2xl font-bold text-(--success)">{{ rekap.totals?.approved ?? 0 }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Pending / Ditolak</p>
          <p class="text-2xl font-bold text-(--warning)">
            {{ rekap.totals?.pending ?? 0 }} <span class="text-(--danger)">/ {{ rekap.totals?.rejected ?? 0 }}</span>
          </p>
        </BaseCard>
      </div>

      <BaseCard>
        <template #title>Rekap Pemakaian Cuti — {{ groupByLabel }}</template>
        <DataTable :headers="rekapHeaders" :items="rekap.rows || []" emptyText="Tidak ada pengajuan pada periode ini.">
          <template #item.label="{ item }">
            <span class="font-medium text-(--text-main)">{{ item.label }}</span>
            <span v-if="item.employees" class="block text-xs text-(--text-muted)">{{ item.employees }} karyawan</span>
          </template>
          <template #item.days_charged="{ value }">
            <span class="font-bold text-(--primary)">{{ formatDays(value) }}</span>
          </template>
          <template #item.days_calendar="{ value }">
            <span class="text-(--text-muted)">{{ formatDays(value) }}</span>
          </template>
          <template #item.average_days="{ value }">
            <span class="text-xs">{{ formatDays(value) }}</span>
          </template>
          <template #item.by_type="{ item }">
            <div class="flex flex-wrap gap-1">
              <span
                v-for="(days, name) in item.by_type"
                :key="name"
                class="text-[10px] px-1.5 py-0.5 rounded bg-(--bg-elevated) text-(--text-muted)"
              >{{ name }}: {{ formatDays(days) }}</span>
            </div>
          </template>
        </DataTable>
      </BaseCard>
    </template>

    <!-- ═══ SALDO ═══ -->
    <template v-else-if="tab === 'saldo'">
      <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Karyawan Bersaldo</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ saldo.totals?.employees ?? 0 }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Total Terpakai</p>
          <p class="text-2xl font-bold text-(--warning)">{{ formatDays(saldo.totals?.total_used) }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Total Sisa</p>
          <p class="text-2xl font-bold text-(--success)">{{ formatDays(saldo.totals?.total_balance) }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Saldo Habis</p>
          <p class="text-2xl font-bold text-(--danger)">{{ saldo.totals?.zero_balance ?? 0 }}</p>
        </BaseCard>
      </div>

      <BaseCard>
        <template #title>Sisa Saldo Cuti per Karyawan</template>
        <DataTable :headers="saldoHeaders" :items="saldo.rows || []" emptyText="Belum ada saldo cuti pada periode ini.">
          <template #item.employee_name="{ item }">
            <span class="font-medium text-(--text-main)">{{ item.employee_name }}</span>
            <span class="block text-xs text-(--text-muted)">{{ item.department_name }}</span>
          </template>
          <template #item.types="{ item }">
            <div class="space-y-0.5">
              <div v-for="t in item.types" :key="t.leave_type_id" class="text-xs flex items-center gap-2">
                <span class="text-(--text-muted) w-32 truncate">{{ t.leave_type_name }}</span>
                <span class="font-mono text-(--text-main)">{{ formatDays(t.balance) }}</span>
                <span v-if="t.pending > 0" class="text-(--warning)">({{ formatDays(t.pending) }} menunggu)</span>
              </div>
            </div>
          </template>
          <template #item.total_balance="{ value }">
            <span class="font-bold" :class="value > 0 ? 'text-(--success)' : 'text-(--danger)'">{{ formatDays(value) }}</span>
          </template>
        </DataTable>
      </BaseCard>
    </template>

    <!-- ═══ TREN ═══ -->
    <template v-else>
      <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Pengajuan Hidup</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ tren.insights?.live_requests ?? 0 }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Menempel Hari Libur</p>
          <p class="text-2xl font-bold text-(--danger)">{{ tren.insights?.holiday_adjacent_count ?? 0 }}</p>
          <p class="text-xs text-(--text-muted) mt-1">{{ tren.insights?.holiday_adjacent_rate ?? 0 }}% dari pengajuan</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Menyentuh Jumat / Senin</p>
          <p class="text-2xl font-bold text-(--warning)">{{ tren.insights?.friday_monday_count ?? 0 }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Bulan Terpadat</p>
          <p class="text-lg font-bold text-(--primary)">{{ tren.insights?.busiest_month?.label ?? '—' }}</p>
          <p class="text-xs text-(--text-muted) mt-1">{{ formatDays(tren.insights?.busiest_month?.days_charged) }} hari</p>
        </BaseCard>
      </div>

      <BaseCard>
        <template #title>Pemakaian per Bulan</template>
        <DataTable :headers="trenHeaders" :items="tren.months || []" emptyText="Belum ada pemakaian cuti.">
          <template #item.days_charged="{ value }">
            <div class="flex items-center gap-2">
              <div class="flex-1 h-2 rounded-full bg-(--bg-elevated) overflow-hidden max-w-40">
                <div class="h-full bg-(--primary)" :style="{ width: barWidth(value) }"></div>
              </div>
              <span class="font-semibold text-(--text-main) text-xs w-10 text-right">{{ formatDays(value) }}</span>
            </div>
          </template>
        </DataTable>
      </BaseCard>

      <BaseCard v-if="(tren.adjacent_requests || []).length">
        <template #title>Pengajuan yang Menempel Hari Libur</template>
        <p class="text-xs text-(--text-muted) mb-3">
          Salah satu harinya berbatasan langsung dengan hari libur nasional atau perusahaan.
          Berguna untuk memeriksa pola pemakaian — bukan untuk menuduh.
        </p>
        <DataTable :headers="adjacentHeaders" :items="tren.adjacent_requests">
          <template #item.date_range="{ item }">
            <span class="text-xs">{{ formatDate(item.start_date) }} — {{ formatDate(item.end_date) }}</span>
          </template>
          <template #item.days_charged="{ value }">
            <span class="font-semibold">{{ formatDays(value) }}</span>
          </template>
        </DataTable>
      </BaseCard>
    </template>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import PageTabs from '../../../../Components/PageTabs.vue'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useReportOptions } from '../../../../composables/useReportOptions'

const route = useRoute()
const api = useApi()
const notify = useNotification()
const reportOptions = useReportOptions()

// Pita work base: tab aktif menentukan buku kerja yang dibaca. Filter buku di
// atas tetap ada supaya laporan lintas buku (group_by=work_base) masih mungkin.
const workBaseTabs = computed(() => reportOptions.workBases.value.map((item) => ({
  key: item.code,
  label: `${item.code} · ${item.name}`,
  icon: 'bx bx-map-pin',
})))

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const tabs = [
  { id: 'rekap', label: 'Rekap Pemakaian', icon: 'bx-bar-chart' },
  { id: 'saldo', label: 'Sisa Saldo', icon: 'bx-wallet' },
  { id: 'tren', label: 'Tren & Analisis', icon: 'bx-line-chart' },
]

const tab = ref('rekap')
const loading = ref(false)
const exporting = ref(false)
const periods = ref([])
const rekap = ref({})
const saldo = ref({})
const tren = ref({})

const filters = reactive({ leave_period_id: '', work_base_id: '', group_by: 'department' })

const groupByLabel = computed(() => ({
  department: 'per Bagian',
  work_base: 'per Buku Kerja',
  leave_type: 'per Jenis Cuti',
  employee: 'per Karyawan',
}[filters.group_by] || ''))

const rekapHeaders = [
  { key: 'label', label: 'Kelompok' },
  { key: 'total_requests', label: 'Pengajuan' },
  { key: 'approved', label: 'Disetujui' },
  { key: 'pending', label: 'Pending' },
  { key: 'rejected', label: 'Ditolak' },
  { key: 'days_charged', label: 'Hari Dipotong' },
  { key: 'days_calendar', label: 'Hari Kalender' },
  { key: 'average_days', label: 'Rata-rata' },
  { key: 'by_type', label: 'Rincian Jenis', sortable: false },
]

const saldoHeaders = [
  { key: 'employee_name', label: 'Karyawan' },
  { key: 'nip', label: 'NIP' },
  { key: 'work_base_name', label: 'Buku Kerja' },
  { key: 'types', label: 'Saldo per Jenis', sortable: false },
  { key: 'total_used', label: 'Terpakai' },
  { key: 'total_balance', label: 'Total Sisa' },
]

const trenHeaders = [
  { key: 'label', label: 'Bulan' },
  { key: 'requests', label: 'Pengajuan' },
  { key: 'days_charged', label: 'Hari Dipotong' },
  { key: 'employees', label: 'Karyawan' },
  { key: 'average_days', label: 'Rata-rata Hari' },
]

const adjacentHeaders = [
  { key: 'employee_name', label: 'Karyawan' },
  { key: 'leave_type', label: 'Jenis Cuti' },
  { key: 'date_range', label: 'Tanggal' },
  { key: 'days_charged', label: 'Hari' },
]

function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

function formatDate(value) {
  if (!value) return '-'
  const d = new Date(value)
  return isNaN(d.getTime()) ? value : d.toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

function barWidth(value) {
  const max = Math.max(...(tren.value.months || []).map((m) => m.days_charged), 1)
  return `${Math.min(100, (Number(value) / max) * 100)}%`
}

function queryParams() {
  const params = new URLSearchParams({ leave_period_id: filters.leave_period_id })
  if (filters.work_base_id) params.append('work_base_id', filters.work_base_id)
  if (tab.value === 'rekap') params.append('group_by', filters.group_by)
  return params
}

async function load() {
  if (!filters.leave_period_id) return

  loading.value = true
  try {
    const res = await api.get(`/api/v1/laporan/cuti/${tab.value}?${queryParams().toString()}`)
    if (tab.value === 'rekap') rekap.value = res.data || {}
    else if (tab.value === 'saldo') saldo.value = res.data || {}
    else tren.value = res.data || {}
  } catch (err) {
    notify.error(err.message || 'Gagal memuat laporan cuti.')
  } finally {
    loading.value = false
  }
}

async function exportReport() {
  if (!filters.leave_period_id) return
  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/laporan/cuti/${tab.value}/export?${queryParams().toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('Gagal export')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Laporan_Cuti_${tab.value}.xlsx`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
    notify.success('Laporan diunduh.')
  } catch (err) {
    notify.error('Gagal export laporan.')
  } finally {
    exporting.value = false
  }
}

onMounted(async () => {
  await reportOptions.load()
  // Tab work base menentukan buku yang dibaca (filter buku tetap bisa dilepas).
  const active = reportOptions.findByCode(activeKey.value)
  if (active) filters.work_base_id = active.id

  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    const period = periods.value.find((p) => p.status === 'active') ?? periods.value[0]
    if (period) filters.leave_period_id = period.id
  } catch {
    notify.error('Gagal memuat daftar periode.')
  }
  load()
})

// Pindah pita buku = pindah filter buku, lalu muat ulang.
watch(activeKey, (code) => {
  const book = reportOptions.findByCode(code)
  filters.work_base_id = book?.id ?? ''
  if (filters.leave_period_id) load()
})
</script>
