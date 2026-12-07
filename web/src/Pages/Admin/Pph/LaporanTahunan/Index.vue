<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useCurrency } from '../../../../composables/useCurrency'
import { useNotification } from '../../../../composables/useNotification'
import { usePermission } from '../../../../composables/usePermission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'

/**
 * **Laporan Pajak Tahunan** — matriks karyawan × 12 bulan dari baris `employee_pph`.
 *
 * Bentuknya mengikuti laporan PPh 21 yang sudah dipakai HR: klik satu karyawan
 * untuk melihat rincian bulanan dan panel **PPh FINAL Desember** (tarif
 * progresif). Tidak ada pengaturan group karyawan di sini — penyaringnya tab
 * work base, jadi tidak ada yang ditulis ke `report_configs`.
 */
const api = useApi()
const route = useRoute()
const notification = useNotification()
const { format: formatRupiah } = useCurrency()
const { canView } = usePermission()
const workBase = useWorkBaseStore()

const ready = ref(false)
const loading = ref(false)
const exporting = ref(false)
const years = ref([])
const year = ref(new Date().getFullYear())
const search = ref('')
const rows = ref([])
const stats = ref({ total_karyawan: 0, total_pph_payroll: 0, total_pph_report: 0 })
const monthNames = ref([])
const selectedEmployeeId = ref(null)
const detailEmployee = ref(null)
const monthlyDetail = ref({})
const decemberBreakdown = ref(null)
const nonEmployee = ref(null)

const tabs = computed(() => {
  if (!ready.value) return []

  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && tabs.value.some((tab) => tab.key === value)) return value

  return tabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))
const canExport = computed(() => canView('pph_export'))

const yearOptions = computed(() => years.value.map((value) => ({ value: String(value), label: String(value) })))

const hasDetail = computed(() => !!detailEmployee.value)
const dec = computed(() => decemberBreakdown.value ?? {})
const decIsComplete = computed(() => dec.value?.is_complete ?? false)
const decMonthsCount = computed(() => dec.value?.months_with_data ?? 0)

const breakdownIncome = [
  { field: 'gaji_pokok', label: 'Gaji pokok' },
  { field: 'tunjangan', label: 'Uang tunjangan' },
  { field: 'lembur_bonus_thr', label: 'Komisi/lembur/bonus/THR' },
  { field: 'jkk', label: 'JKK (Jaminan Kecelakaan Kerja)' },
  { field: 'jkm', label: 'JKM (Jaminan Kematian)' },
  { field: 'bpjs_kes_perusahaan', label: 'BPJS Kesehatan perusahaan' },
  { field: 'gross_income', label: 'Penghasilan bruto', bold: true },
]

const breakdownTax = [
  { field: 'pph_rate', label: 'Tarif pajak', isPct: true },
  { field: 'pph_report', label: 'PPh 21', bold: true },
]

const breakdownDeduction = [
  { field: 'jht_karyawan', label: 'JHT (Jaminan Hari Tua)' },
  { field: 'jp_karyawan', label: 'JP (Jaminan Pensiun)' },
  { field: 'bpjs_kes_karyawan', label: 'BPJS Kesehatan karyawan' },
  { field: 'net_salary', label: 'Penghasilan netto', bold: true },
]

function fmt(value) {
  if (value === null || value === undefined) return '–'

  return formatRupiah(value)
}

function fmtShort(value) {
  const number = Number(value || 0)
  if (number >= 1_000_000) return `Rp${(number / 1_000_000).toFixed(1)}jt`
  if (number >= 1_000) return `Rp${Math.round(number / 1_000)}rb`

  return `Rp${number}`
}

function fmtPct(value) {
  if (value === null || value === undefined) return '–'

  return `${Number(value).toFixed(2)}%`
}

function monthTotal(month) {
  return rows.value.reduce((sum, row) => {
    const cell = row.monthly_pph?.[month]
    if (!cell?.has_data) return sum

    return sum + (cell.report || 0)
  }, 0)
}

async function load() {
  if (!activeWorkBase.value?.id) return

  loading.value = true

  try {
    const params = new URLSearchParams({
      year: String(year.value),
      work_base_id: activeWorkBase.value.id,
    })
    if (search.value) params.set('search', search.value)
    if (selectedEmployeeId.value) params.set('employee_id', selectedEmployeeId.value)

    const response = await api.get(`/api/v1/pph/annual?${params}`)

    rows.value = response.rows || []
    stats.value = response.stats || { total_karyawan: 0, total_pph_payroll: 0, total_pph_report: 0 }
    monthNames.value = response.monthNames || []
    years.value = (response.availableYears || []).map(Number)
    detailEmployee.value = response.detailEmployee || null
    monthlyDetail.value = response.monthlyDetail || {}
    decemberBreakdown.value = response.december_breakdown || null
    nonEmployee.value = response.non_employee || null

    if (!years.value.includes(Number(year.value)) && years.value.length > 0) {
      year.value = years.value[0]
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat laporan PPh.')
    rows.value = []
  } finally {
    loading.value = false
  }
}

function resetFilter() {
  search.value = ''
  selectedEmployeeId.value = null
  detailEmployee.value = null
  monthlyDetail.value = {}
  decemberBreakdown.value = null
  load()
}

function selectEmployee(row) {
  selectedEmployeeId.value = selectedEmployeeId.value === row.employee_id ? null : row.employee_id
  load()
}

async function exportExcel() {
  if (!activeWorkBase.value?.id) return

  exporting.value = true

  try {
    const params = new URLSearchParams({
      year: String(year.value),
      work_base_id: activeWorkBase.value.id,
    })
    if (search.value) params.set('search', search.value)

    const token = localStorage.getItem('token')
    const response = await fetch(`/api/v1/pph/annual/export?${params}`, {
      headers: {
        Authorization: `Bearer ${token}`,
        Accept: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      },
    })

    if (!response.ok) throw new Error('Export gagal')

    const blob = await response.blob()
    const link = document.createElement('a')
    link.href = URL.createObjectURL(blob)
    link.download = `Laporan_PPh21_${year.value}.xlsx`
    document.body.appendChild(link)
    link.click()
    URL.revokeObjectURL(link.href)
    link.remove()
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor laporan.')
  } finally {
    exporting.value = false
  }
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    selectedEmployeeId.value = null
    load()
  }, 400)
})

watch([year, () => activeWorkBase.value?.id], () => {
  selectedEmployeeId.value = null
  load()
})

onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Laporan Pajak Tahunan</h1>
        <p class="ui-page-sub">
          Rekap PPh 21 per karyawan per bulan
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="outline" :disabled="!canExport || exporting || rows.length === 0" @click="exportExcel">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          {{ exporting ? 'Menyiapkan…' : 'Export Excel' }}
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-3">
      <div class="flex flex-wrap items-end gap-3">
        <SelectInput v-model="year" label="Tahun" class="w-32" :options="yearOptions" />

        <div class="min-w-[200px] flex-1">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari karyawan</label>
          <input v-model="search" type="search" class="ui-input w-full" placeholder="Nama atau kode karyawan…" />
        </div>

        <BaseButton variant="ghost" @click="resetFilter">Reset</BaseButton>
      </div>
    </BaseCard>

    <div class="grid grid-cols-1 gap-2 md:grid-cols-3">
      <div class="ui-card">
        <div class="text-xs text-(--text-muted)">Karyawan</div>
        <div class="text-xl font-semibold text-(--text-main)">{{ stats.total_karyawan ?? 0 }}</div>
      </div>
      <div class="ui-card">
        <div class="text-xs text-(--text-muted)">PPh dipotong (potong gaji)</div>
        <div class="text-xl font-semibold text-(--danger)">{{ fmt(stats.total_pph_payroll ?? 0) }}</div>
      </div>
      <div class="ui-card">
        <div class="text-xs text-(--text-muted)">PPh laporan</div>
        <div class="text-xl font-semibold text-(--primary)">{{ fmt(stats.total_pph_report ?? 0) }}</div>
      </div>
    </div>

    <div v-if="loading" class="ui-card text-center py-12 text-(--text-muted)">
      <i class="bx bx-loader-alt animate-spin text-3xl block mb-2"></i>
      Memuat laporan…
    </div>

    <BaseCard v-else padding="p-0">
      <div v-if="!rows.length" class="text-center py-12 text-(--text-muted)">
        <i class="bx bx-receipt text-3xl block mb-2 opacity-30"></i>
        Belum ada data PPh untuk tahun ini di work base ini.
      </div>

      <template v-else>
        <div class="flex flex-wrap items-center gap-4 border-b border-(--border-soft) bg-(--bg-elevated) px-4 py-2 text-xs">
          <span class="font-semibold text-(--text-muted)">Klik karyawan untuk melihat rincian:</span>
          <span class="flex items-center gap-1.5">
            <span class="h-3 w-3 rounded-sm border border-(--success) bg-(--success)/15"></span>
            <span class="text-(--text-muted)">DTP (Ditanggung Pemerintah)</span>
          </span>
          <span class="flex items-center gap-1.5">
            <span class="h-3 w-3 rounded-sm border border-(--danger) bg-(--danger)/15"></span>
            <span class="text-(--text-muted)">PPh dipotong</span>
          </span>
        </div>

        <div class="max-h-[52vh] overflow-auto">
          <table class="ui-table border-collapse">
            <thead class="sticky top-0 z-20">
              <tr>
                <th class="sticky left-0 z-30 min-w-[220px] bg-(--bg-elevated)">Karyawan</th>
                <th v-for="(name, index) in monthNames" :key="index" class="text-right whitespace-nowrap">{{ name }}</th>
                <th class="text-right whitespace-nowrap">Total</th>
              </tr>
            </thead>

            <tbody>
              <tr
                v-for="row in rows"
                :key="row.employee_id"
                class="cursor-pointer"
                :class="{ 'bg-(--primary)/5': row.employee_id === selectedEmployeeId }"
                @click="selectEmployee(row)"
              >
                <td
                  class="sticky left-0 z-10 bg-(--bg-card)"
                  :class="{ 'bg-(--primary)/5': row.employee_id === selectedEmployeeId }"
                >
                  <div class="font-medium text-(--text-main)">{{ row.employee_name }}</div>
                  <div class="text-xs text-(--text-muted) flex items-center gap-1.5">
                    {{ row.employee_code }}
                    <span class="px-1 py-0.5 rounded bg-(--bg-elevated) font-mono text-[10px]">{{ row.ptkp_status }}</span>
                    <i v-if="!row.has_npwp" class="bx bx-id-card text-(--danger)" title="Non-NPWP"></i>
                  </div>
                </td>

                <td
                  v-for="month in 12"
                  :key="month"
                  class="ui-table-num text-xs whitespace-nowrap"
                  :class="{
                    'text-(--success)': row.monthly_pph[month]?.is_dtp && row.monthly_pph[month]?.has_data,
                    'text-(--text-main)': !row.monthly_pph[month]?.is_dtp && row.monthly_pph[month]?.has_data,
                  }"
                >
                  <template v-if="row.monthly_pph[month]?.has_data">
                    {{ fmtShort(row.monthly_pph[month].report) }}
                  </template>
                  <span v-else class="text-(--text-soft)">–</span>
                </td>

                <td class="ui-table-num font-semibold text-(--primary) whitespace-nowrap">
                  {{ fmtShort(row.total_pph_report) }}
                </td>
              </tr>
            </tbody>

            <tfoot class="sticky bottom-0 z-20 bg-(--bg-elevated)">
              <tr class="border-t-2 border-(--border-soft)">
                <td class="sticky bottom-0 left-0 z-30 bg-(--bg-elevated) px-3 py-2 text-right text-xs font-bold text-(--text-muted)">
                  TOTAL
                </td>
                <td v-for="month in 12" :key="month" class="ui-table-num text-xs font-bold">
                  {{ fmtShort(monthTotal(month)) }}
                </td>
                <td class="ui-table-num text-xs font-bold text-(--primary)">{{ fmtShort(stats.total_pph_report ?? 0) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </template>
    </BaseCard>

    <BaseCard v-if="nonEmployee && nonEmployee.stats?.count" padding="p-0">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-(--border-soft) bg-(--bg-elevated) px-4 py-2">
        <div>
          <p class="text-sm font-semibold text-(--text-main)">Non Karyawan</p>
          <p class="text-xs text-(--text-muted)">
            Ditarik dari modul Non Karyawan (freelance, intern, komisaris) — tidak mengurangi angka karyawan.
          </p>
        </div>
        <router-link
          to="/admin/non-employee/laporan"
          class="ui-btn ui-btn-sm ui-btn-secondary"
        >
          Buka laporan
        </router-link>
      </div>

      <div class="grid grid-cols-2 gap-2 p-3 md:grid-cols-4">
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Penerima</div>
          <div class="text-base font-semibold text-(--text-main)">{{ nonEmployee.stats.count }}</div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Bruto</div>
          <div class="text-base font-semibold text-(--text-main)">{{ fmtShort(nonEmployee.stats.total_bruto) }}</div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">PPh</div>
          <div class="text-base font-semibold text-(--danger)">{{ fmtShort(nonEmployee.stats.total_pph) }}</div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Dipotong</div>
          <div class="text-base font-semibold text-(--primary)">{{ fmtShort(nonEmployee.stats.total_dipotong) }}</div>
        </div>
      </div>

      <div class="overflow-x-auto px-3 pb-3">
        <table class="ui-table text-xs">
          <thead>
            <tr>
              <th>Nama</th>
              <th>Kategori</th>
              <th class="ui-table-num">Bruto</th>
              <th class="ui-table-num">PPh</th>
              <th class="ui-table-num">Dipotong</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in nonEmployee.rows" :key="row.non_employee_id">
              <td>
                <span class="font-medium text-(--text-main)">{{ row.name }}</span>
                <span class="ml-1.5 font-mono text-[10px] text-(--text-muted)">{{ row.code }}</span>
              </td>
              <td>{{ row.category_label }}</td>
              <td class="ui-table-num">{{ fmtShort(row.gross_income) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.pph_amount) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.pph_deducted) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <div v-if="hasDetail" class="grid grid-cols-1 gap-3 xl:grid-cols-3">
      <BaseCard padding="p-0" class="xl:col-span-2 overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-(--border-soft) bg-(--bg-elevated) px-4 py-2">
          <div class="text-sm">
            <span class="font-semibold text-(--text-main)">{{ detailEmployee.employee_name }}</span>
            <span class="ml-2 text-xs text-(--text-muted)">{{ detailEmployee.employee_code }}</span>
            <span class="ml-2 rounded bg-(--bg-card) px-1.5 py-0.5 font-mono text-[10px] text-(--text-muted)">
              {{ detailEmployee.ptkp_status }}
            </span>
            <i v-if="!detailEmployee.has_npwp" class="bx bx-id-card ml-2 text-(--danger)" title="Non-NPWP"></i>
          </div>
          <span class="text-xs text-(--text-muted)">Rincian bulanan {{ year }}</span>
        </div>

        <div class="overflow-x-auto">
          <table class="ui-table border-collapse text-xs">
            <thead class="sticky top-0 z-10">
              <tr>
                <th class="sticky left-0 z-20 min-w-[200px] bg-(--bg-elevated)">Komponen</th>
                <th v-for="(name, index) in monthNames" :key="index" class="text-right whitespace-nowrap">{{ name }}</th>
              </tr>
            </thead>

            <tbody>
              <tr class="bg-(--warning)/10">
                <td colspan="13" class="sticky left-0 text-[11px] font-bold tracking-wide text-(--text-warning)">PENGHASILAN</td>
              </tr>
              <tr v-for="line in breakdownIncome" :key="line.field" :class="{ 'font-semibold': line.bold }">
                <td class="sticky left-0 z-10 bg-(--bg-card)">{{ line.label }}</td>
                <td v-for="month in 12" :key="month" class="ui-table-num whitespace-nowrap">
                  <template v-if="monthlyDetail[month]?.has_data">{{ fmt(monthlyDetail[month][line.field]) }}</template>
                  <span v-else class="text-(--text-soft)">–</span>
                </td>
              </tr>

              <tr class="bg-(--primary)/10">
                <td colspan="13" class="sticky left-0 text-[11px] font-bold tracking-wide text-(--primary)">PAJAK</td>
              </tr>
              <tr v-for="line in breakdownTax" :key="line.field" :class="{ 'font-semibold': line.bold }">
                <td class="sticky left-0 z-10 bg-(--bg-card)">{{ line.label }}</td>
                <td v-for="month in 12" :key="month" class="ui-table-num whitespace-nowrap">
                  <template v-if="monthlyDetail[month]?.has_data">
                    <span v-if="line.isPct">{{ fmtPct(monthlyDetail[month][line.field]) }}</span>
                    <span v-else>{{ fmt(monthlyDetail[month][line.field]) }}</span>
                  </template>
                  <span v-else class="text-(--text-soft)">–</span>
                </td>
              </tr>

              <tr class="bg-(--success)/10">
                <td colspan="13" class="sticky left-0 text-[11px] font-bold tracking-wide text-(--success)">PENGURANG</td>
              </tr>
              <tr v-for="line in breakdownDeduction" :key="line.field" :class="{ 'font-semibold': line.bold }">
                <td class="sticky left-0 z-10 bg-(--bg-card)">{{ line.label }}</td>
                <td v-for="month in 12" :key="month" class="ui-table-num whitespace-nowrap">
                  <template v-if="monthlyDetail[month]?.has_data">{{ fmt(monthlyDetail[month][line.field]) }}</template>
                  <span v-else class="text-(--text-soft)">–</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <BaseCard v-if="dec" padding="p-0" class="overflow-hidden">
        <div class="flex items-start justify-between gap-2 border-b border-(--border-soft) bg-(--warning)/10 px-4 py-2">
          <div>
            <h3 class="text-sm font-semibold text-(--text-main)">PPh FINAL</h3>
            <p class="text-xs text-(--text-muted)">Desember — tarif progresif</p>
          </div>
          <span
            class="whitespace-nowrap rounded px-1.5 py-0.5 text-[10px] font-semibold"
            :class="decIsComplete ? 'bg-(--success)/15 text-(--success)' : 'bg-(--warning)/15 text-(--text-warning)'"
          >
            {{ decIsComplete ? '✓ Lengkap' : `${decMonthsCount}/12 bln` }}
          </span>
        </div>

        <div class="text-xs">
          <div class="bg-(--warning)/15 px-3 py-1.5 text-[11px] font-bold text-(--text-warning)">PENGHASILAN</div>
          <div class="divide-y divide-(--border-soft)">
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">Gaji pokok setahun</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.gaji_pokok_setahun) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">Uang tunjangan setahun</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.tunjangan_setahun) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">Komisi/lembur/bonus/THR</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.lembur_bonus_thr) }}</span>
            </div>
            <div class="flex justify-between bg-(--warning)/10 px-3 py-1.5 font-semibold">
              <span class="text-(--text-main)">Bruto setahun</span>
              <span class="text-(--text-main)">{{ fmt(dec.bruto_setahun) }}</span>
            </div>
          </div>

          <div class="bg-(--success)/15 px-3 py-1.5 text-[11px] font-bold text-(--success)">PENGURANG</div>
          <div class="divide-y divide-(--border-soft)">
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">Biaya jabatan (maks 6 jt)</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.biaya_jabatan) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">JHT tahunan</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.jht_tahunan) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">JP tahunan</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.jp_tahunan) }}</span>
            </div>
            <div class="flex justify-between bg-(--success)/10 px-3 py-1.5 font-semibold">
              <span class="text-(--text-main)">Netto setahun</span>
              <span class="text-(--text-main)">{{ fmt(dec.netto_setahun) }}</span>
            </div>
          </div>

          <div class="bg-(--success)/20 px-3 py-1.5 text-[11px] font-bold text-(--text-main)">Perhitungan pajak setahun</div>
          <div class="divide-y divide-(--border-soft)">
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">PTKP</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.ptkp_value) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">PKP (dibulatkan ribuan)</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.pkp) }}</span>
            </div>
            <div class="flex justify-between bg-(--warning)/10 px-3 py-1.5 font-semibold">
              <span class="text-(--text-main)">PPh 21 setahun</span>
              <span class="text-(--text-main)">{{ fmt(dec.pph_setahun) }}</span>
            </div>
          </div>

          <div class="divide-y divide-(--border-soft) border-t border-(--border-soft)">
            <div class="flex justify-between px-3 py-1.5">
              <span class="text-(--text-muted)">PPh dibayar Jan–Nov</span>
              <span class="font-medium text-(--text-main)">{{ fmt(dec.pph_jan_nov) }}</span>
            </div>
            <div class="flex justify-between px-3 py-1.5 font-bold" :class="decIsComplete ? 'bg-(--warning)/10' : 'bg-(--bg-elevated)'">
              <span class="text-(--text-main)">
                PPh Desember
                <span v-if="!decIsComplete" class="text-[10px] font-normal">(estimasi)</span>
              </span>
              <span class="text-(--text-main)">{{ fmt(dec.pph_desember) }}</span>
            </div>
          </div>
        </div>
      </BaseCard>

      <div v-if="detailEmployee.nik" class="ui-card text-xs xl:col-span-3">
        <div class="mb-1 font-medium text-(--text-muted)">No. NPWP (NIK)</div>
        <div class="font-mono tracking-wider text-(--text-main)">{{ detailEmployee.nik }}</div>
      </div>
    </div>
  </div>
</template>
