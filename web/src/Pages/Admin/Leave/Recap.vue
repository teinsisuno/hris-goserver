<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="flex flex-wrap items-center justify-between gap-4 mb-2">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Rekap Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">Laporan pemakaian cuti & izin dan penutupan periode.</p>
      </div>
      <div class="w-72 flex items-center gap-2">
        <label class="text-sm font-medium text-(--text-main) shrink-0">Periode:</label>
        <select
          v-model="selectedPeriodId"
          class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          @change="onPeriodChange"
        >
          <option v-if="loadingPeriods" value="" disabled>Memuat periode...</option>
          <option v-else-if="periods.length === 0" value="" disabled>Tidak ada periode</option>
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }} ({{ period.status }})
          </option>
        </select>
      </div>
    </div>

    <div class="flex gap-2 border-b border-(--border-soft)">
      <button
        v-for="t in innerTabs"
        :key="t.key"
        @click="tab = t.key"
        class="px-4 py-2 text-sm font-medium border-b-2 -mb-px transition-all"
        :class="tab === t.key ? 'border-(--primary) text-(--primary)' : 'border-transparent text-(--text-muted) hover:text-(--text-main)'"
      >
        <i class="bx mr-1.5" :class="t.icon"></i>{{ t.label }}
      </button>
    </div>

    <!-- ═══════════════════ LAPORAN ═══════════════════ -->
    <template v-if="tab === 'laporan'">
      <div class="flex flex-wrap items-end gap-2">
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Departemen</label>
          <select v-model="filters.department_id" class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10" @change="fetchReport">
            <option value="">Semua departemen</option>
            <option v-for="d in departments" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Kategori</label>
          <select v-model="filters.category" class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10" @change="fetchReport">
            <option value="">Semua</option>
            <option value="leave">Cuti & Sakit</option>
            <option value="permit">Izin</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Dari</label>
          <input v-model="filters.start_date" type="date" class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10" @change="fetchReport" />
        </div>
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Sampai</label>
          <input v-model="filters.end_date" type="date" class="px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10" @change="fetchReport" />
        </div>
        <div class="w-56">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari</label>
          <input v-model="filters.search" type="text" placeholder="Nama atau NIP..." class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10" @input="onSearch" />
        </div>
        <div class="ml-auto flex items-center gap-2">
          <BaseButton variant="secondary" size="sm" @click="exportReport('xlsx')" :loading="exporting" title="Export Excel">
            <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
            Excel
          </BaseButton>
          <BaseButton variant="secondary" size="sm" @click="exportReport('csv')" :disabled="exporting" title="Export CSV">
            <template #icon-left><i class="bx bx-file text-base"></i></template>
            CSV
          </BaseButton>
        </div>
      </div>

      <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Karyawan</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ report.totals?.employees ?? 0 }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Total Hari</p>
          <p class="text-2xl font-bold text-(--primary)">{{ formatDays(report.totals?.total_days ?? 0) }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Paid</p>
          <p class="text-2xl font-bold text-(--success)">{{ formatDays(report.totals?.paid_days ?? 0) }}</p>
        </BaseCard>
        <BaseCard>
          <p class="text-xs text-(--text-muted)">Unpaid (ITM)</p>
          <p class="text-2xl font-bold text-(--danger)">{{ formatDays(report.totals?.unpaid_days ?? 0) }}</p>
        </BaseCard>
      </div>

      <BaseCard>
        <template #title>Matriks Cuti & Izin per Karyawan</template>
        <DataTable
          :headers="reportHeaders"
          :items="tableRows"
          :loading="reportLoading"
          emptyText="Tidak ada data cuti/izin pada filter ini."
        >
          <template #item.name="{ item }">
            <span class="font-medium text-(--text-main)">{{ item.name }}</span>
            <span class="block text-[10px] text-(--text-muted)">{{ item.nip || '-' }}</span>
          </template>
          <template #item.department_name="{ value }">
            <span class="text-xs">{{ value || '-' }}</span>
          </template>
          <template #item.service_months="{ value }">
            <span class="text-xs">{{ value }} bln</span>
          </template>
          <template #item.entitlement="{ value }">{{ formatDays(value) }}</template>
          <template #item.balance="{ value }">{{ formatDays(value) }}</template>
          <template #item.used="{ value }">{{ formatDays(value) }}</template>
          <template #item.pending="{ value }">{{ formatDays(value) }}</template>
          <template #item.paid_days="{ value }">{{ formatDays(value) }}</template>
          <template #item.unpaid_days="{ value }">{{ formatDays(value) }}</template>
          <template #item.total_days="{ value }">
            <span class="font-semibold">{{ formatDays(value) }}</span>
          </template>
        </DataTable>
      </BaseCard>
    </template>

    <!-- ═══════════════════ TUTUP PERIODE ═══════════════════ -->
    <template v-else>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
        <BaseCard>
          <template #title>Informasi Periode</template>
          <div class="grid grid-cols-2 gap-2 text-sm">
            <span class="text-(--text-muted)">Periode:</span>
            <span class="font-bold text-(--text-main)">{{ activePeriodName }}</span>
            <span class="text-(--text-muted)">Status:</span>
            <Badge :variant="periodBadgeVariant(currentPeriodStatus)">{{ currentPeriodStatus }}</Badge>
            <span class="text-(--text-muted)">Carry Forward:</span>
            <span class="font-semibold" :class="activePeriodIsCarryForward ? 'text-(--success)' : 'text-(--danger)'">
              {{ activePeriodIsCarryForward ? 'Diaktifkan (Jatah Cuti Dibawa)' : 'Dinonaktifkan (Jatah Cuti Hangus)' }}
            </span>
          </div>
        </BaseCard>

        <BaseCard>
          <div class="space-y-2 text-sm">
            <h4 class="font-semibold flex items-center gap-2 text-(--warning)">
              <i class="bx bx-error-circle text-lg"></i>
              Perhatian Sebelum Menutup Periode:
            </h4>
            <p class="text-xs text-(--text-muted) leading-relaxed">
              Menutup periode cuti akan mengubah status menjadi <strong>closed</strong>.
            </p>
            <p class="text-xs text-(--text-muted) leading-relaxed" v-if="!activePeriodIsCarryForward">
              Karena <strong>Carry Forward Dinonaktifkan</strong>, sisa tidak dipindahkan dan tidak dihanguskan otomatis; HR harus menjalankan carry/expiry manual.
            </p>
            <p class="text-xs text-(--text-muted) leading-relaxed" v-else>
              Karena <strong>Carry Forward Diaktifkan</strong>, sisa dihitung ulang; sebesar allowance kebijakan dipindahkan sebagai entri baru ke periode berikutnya, sisanya dihanguskan.
            </p>
          </div>
        </BaseCard>
      </div>

      <div>
        <BaseButton
          variant="danger"
          @click="showConfirmRecap = true"
          :loading="recapping"
          :disabled="periods.length === 0 || !selectedPeriodId || currentPeriodStatus === 'closed' || !permission.canUpdate('leave_settings')"
        >
          <template #icon-left><i class="bx bx-archive text-base"></i></template>
          Akhiri & Tutup Periode
        </BaseButton>
        <p v-if="periods.length === 0" class="text-xs text-(--danger) mt-2">* Belum ada data periode cuti.</p>
        <p v-else-if="currentPeriodStatus === 'closed'" class="text-xs text-(--text-soft) mt-2">* Periode sudah ditutup.</p>
        <p v-else-if="workBase.hasMultipleWorkBases" class="text-xs text-(--warning) mt-2">
          <i class="bx bx-info-circle"></i>
          Menutup periode berlaku untuk <strong>seluruh work base</strong> — tab di atas hanya menyaring pratinjau, bukan cakupan tindakan ini.
        </p>
      </div>

      <BaseCard>
        <template #title>
          Preview Sisa Jatah Karyawan (Positif & Negatif)<span v-if="activeWorkBaseLabel"> — {{ activeWorkBaseLabel }}</span>
        </template>
        <DataTable
          :headers="headers"
          :items="recapBalances"
          :loading="loading"
          emptyText="Tidak ada karyawan dengan jatah cuti tersisa."
        >
          <template #item.entitlement="{ value }">{{ value }} hari</template>
          <template #item.used="{ value }">{{ value }} hari</template>
          <template #item.balance="{ value }">
            <span class="font-bold text-(--danger)">{{ value }} hari</span>
          </template>
        </DataTable>
      </BaseCard>
    </template>

    <ConfirmDialog
      :show="showConfirmRecap"
      title="Akhiri & Tutup Periode Cuti"
      :message="`Apakah Anda yakin ingin MENGAKHIRI & MENUTUP periode '${activePeriodName}'? Tindakan ini akan mengubah status periode menjadi closed. ${!activePeriodIsCarryForward ? 'Sisa jatah cuti akan DIHANGUSKAN.' : ''}${scopeNote}`"
      variant="danger"
      @confirm="executeRecap"
      @cancel="showConfirmRecap = false"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import Badge from '../../../Components/Badge.vue'
import ConfirmDialog from '../../../Components/ConfirmDialog.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import { useApi } from '../../../composables/useApi'
import { useNotification } from '../../../composables/useNotification'
import { usePermission } from '../../../composables/usePermission'
import PageTabs from '../../../Components/PageTabs.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const notify = useNotification()
const route = useRoute()
const workBase = useWorkBaseStore()
const permission = usePermission()

const innerTabs = [
  { key: 'laporan', label: 'Laporan', icon: 'bx bx-table' },
  { key: 'tutup', label: 'Tutup Periode', icon: 'bx bx-archive' },
]
const tab = ref('laporan')

// --- Tab work base ---
const ready = ref(false)
const tabs = computed(() => {
  if (!ready.value || !workBase.hasTabs) return []
  return workBase.activeItems.map((item) => ({ key: item.code, label: `${item.code} · ${item.name}`, icon: 'bx bx-map-pin' }))
})
const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some((tab) => tab.key === value)) return value
  return tabs.value[0]?.key ?? null
})
const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)
const activeWorkBaseLabel = computed(() => workBase.findByCode(activeKey.value)?.name ?? '')
const scopeNote = computed(() =>
  workBase.hasMultipleWorkBases
    ? ` Tindakan ini mencakup SELURUH work base, bukan hanya ${activeWorkBaseLabel.value || 'tab yang sedang dibuka'}.`
    : ''
)

const selectedPeriodId = ref('')
const periods = ref([])
const departments = ref([])
const loadingPeriods = ref(false)

// --- Laporan ---
const report = ref({ employees: [], months: [], codes: [], totals: {} })
const reportLoading = ref(false)
const exporting = ref(false)
const filters = reactive({ department_id: '', category: '', search: '', start_date: '', end_date: '' })

// --- Tutup periode ---
const balances = ref([])
const loading = ref(false)
const recapping = ref(false)
const showConfirmRecap = ref(false)

const headers = [
  { key: 'nip', label: 'NIP' },
  { key: 'employee_name', label: 'Nama Karyawan' },
  { key: 'department_name', label: 'Departemen' },
  { key: 'leave_type_name', label: 'Jenis Cuti' },
  { key: 'entitlement', label: 'Jatah Kuota' },
  { key: 'used', label: 'Terpakai' },
  { key: 'balance', label: 'Sisa Saldo' },
]

const activePeriodName = computed(() => periods.value.find((x) => x.id === selectedPeriodId.value)?.name || '-')
const currentPeriodStatus = computed(() => periods.value.find((x) => x.id === selectedPeriodId.value)?.status || 'active')
const activePeriodIsCarryForward = computed(() => !!periods.value.find((x) => x.id === selectedPeriodId.value)?.is_carry_forward)
const recapBalances = computed(() => balances.value.filter((x) => x.balance !== 0))

const nonCTCcodes = computed(() => (report.value.codes || []).filter((c) => c.code !== 'CT'))
const reportHeaders = computed(() => {
  const h = [
    { key: 'name', label: 'Karyawan' },
    { key: 'department_name', label: 'Divisi' },
    { key: 'service_months', label: 'Masa Kerja' },
    { key: 'entitlement', label: 'Hak Cuti' },
    { key: 'balance', label: 'Sisa' },
    { key: 'used', label: 'Terpakai' },
    { key: 'pending', label: 'Menunggu' },
  ]
  for (const m of report.value.months || []) {
    h.push({ key: `m_${m}`, label: monthLabel(m), sortable: false })
  }
  for (const c of nonCTCcodes.value) {
    h.push({ key: `c_${c.code}`, label: c.name, sortable: false })
  }
  h.push({ key: 'paid_days', label: 'Paid' })
  h.push({ key: 'unpaid_days', label: 'Unpaid' })
  h.push({ key: 'total_days', label: 'Total' })
  return h
})

const tableRows = computed(() => (report.value.employees || []).map((emp) => {
  const row = { ...emp, id: emp.employee_id }
  for (const m of report.value.months || []) row[`m_${m}`] = emp.monthly?.[m] ?? 0
  for (const c of nonCTCcodes.value) row[`c_${c.code}`] = emp.by_code?.[c.code]?.days ?? 0
  return row
}))

function monthLabel(ym) {
  if (!ym || ym.length < 7) return ym
  const names = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
  const idx = Number(ym.slice(5, 7)) - 1
  return `${names[idx] ?? ym} ${ym.slice(2, 4)}`
}

function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

function periodBadgeVariant(status) {
  return { active: 'success', recap: 'warning', closed: 'neutral' }[status] || 'neutral'
}

async function fetchPeriods() {
  loadingPeriods.value = true
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    const active = periods.value.find((p) => p.status === 'active')
    if (active) selectedPeriodId.value = active.id
    else if (periods.value.length > 0) selectedPeriodId.value = periods.value[0].id
  } catch {
    notify.error('Gagal memuat daftar periode.')
  } finally {
    loadingPeriods.value = false
  }
}

async function fetchDepartments() {
  try {
    const res = await api.get('/api/v1/departments/options')
    departments.value = res.data || []
  } catch {
    departments.value = []
  }
}

function reportParams() {
  const params = new URLSearchParams({ leave_period_id: selectedPeriodId.value })
  if (activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)
  if (filters.department_id) params.append('department_id', filters.department_id)
  if (filters.category) params.append('category', filters.category)
  if (filters.search.trim()) params.append('search', filters.search.trim())
  if (filters.start_date) params.append('start_date', filters.start_date)
  if (filters.end_date) params.append('end_date', filters.end_date)
  return params
}

async function fetchReport() {
  if (!selectedPeriodId.value) return
  reportLoading.value = true
  try {
    const res = await api.get(`/api/v1/leave/report/recap?${reportParams().toString()}`)
    report.value = res.data || { employees: [], months: [], codes: [], totals: {} }
  } catch (err) {
    notify.error(err.message || 'Gagal memuat laporan cuti.')
    report.value = { employees: [], months: [], codes: [], totals: {} }
  } finally {
    reportLoading.value = false
  }
}

async function fetchBalances() {
  if (!selectedPeriodId.value) return
  loading.value = true
  try {
    const workBaseParam = activeWorkBaseId.value ? `&work_base_id=${activeWorkBaseId.value}` : ''
    const res = await api.get(`/api/v1/leave/balances?leave_period_id=${selectedPeriodId.value}${workBaseParam}`)
    balances.value = res.data || []
  } catch {
    notify.error('Gagal memuat daftar saldo cuti.')
  } finally {
    loading.value = false
  }
}

function onPeriodChange() {
  if (tab.value === 'laporan') fetchReport()
  else fetchBalances()
}

let searchTimer = null
function onSearch() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(fetchReport, 400)
}

async function exportReport(format) {
  if (!selectedPeriodId.value) return
  exporting.value = true
  try {
    const params = reportParams()
    params.set('format', format)
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/leave/report/recap/export?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('export failed')
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Rekap_Cuti_${activePeriodName.value.replaceAll(' ', '_')}.${format}`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch {
    notify.error(`Gagal export ${format.toUpperCase()}.`)
  } finally {
    exporting.value = false
  }
}

async function executeRecap() {
  showConfirmRecap.value = false
  recapping.value = true
  try {
    const res = await api.post('/api/v1/leave/recap-period', { leave_period_id: selectedPeriodId.value })
    notify.success(res.message || 'Periode berhasil ditutup.')
    await fetchPeriods()
    await fetchBalances()
    await fetchReport()
  } catch (err) {
    notify.error(err.message || 'Gagal menutup periode.')
  } finally {
    recapping.value = false
  }
}

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  await Promise.all([fetchPeriods(), fetchDepartments()])
  await fetchReport()
})

watch(activeWorkBaseId, (val, old) => {
  if (!ready.value || old === null) return
  if (tab.value === 'laporan') fetchReport()
  else fetchBalances()
})

watch(tab, (value) => {
  if (value === 'tutup' && balances.value.length === 0) fetchBalances()
})
</script>
