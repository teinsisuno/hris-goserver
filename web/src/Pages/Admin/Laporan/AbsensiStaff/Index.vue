<template>
  <div class="space-y-3">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat laporan absensi staff.</p>
    </div>

    <div v-else-if="employees.length === 0" class="ui-empty">
      <i class="bx bx-id-card"></i>
      <p>Tidak ada karyawan staff (OFFICE STAFF / OFFICE STAFF PRODUKSI) pada periode ini.</p>
    </div>

    <template v-else>
      <!-- Tabel referensi tarif (sama seperti header docs/absensi staff.xlsx) -->
      <div class="overflow-hidden rounded-md border border-(--border-soft)">
        <div class="overflow-x-auto">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th rowspan="2" class="text-center">JABATAN</th>
                <th rowspan="2" class="text-center">
                  UM<br /><span class="font-normal">(11 JAM KERJA)</span>
                </th>
                <th colspan="2" class="text-center">LEMBUR SABTU/ TANGGAL MERAH</th>
                <th colspan="2" class="text-center">LEMBUR MINGGU</th>
              </tr>
              <tr>
                <th class="text-center">2 (8 JAM KERJA)</th>
                <th class="text-center">FULL (10 JAM KERJA)</th>
                <th class="text-center">1/2 HR (4 JAM KERJA)</th>
                <th class="text-center">L (8 JAM KERJA)</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="rate in rates" :key="rate.bucket">
                <td class="font-medium text-(--text-main)">{{ rate.jabatan }}</td>
                <td class="ui-table-num">{{ formatRupiah(rate.um) }}</td>
                <td class="ui-table-num">{{ formatRupiah(rate.sabtu_dua) }}</td>
                <td class="ui-table-num">{{ formatRupiah(rate.sabtu_full) }}</td>
                <td class="ui-table-num">{{ formatRupiah(rate.minggu_half) }}</td>
                <td class="ui-table-num">{{ formatRupiah(rate.minggu_full) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="border-t border-(--border-soft) px-3 py-1.5 text-[11px] font-bold text-red-600">
          TOLERANSI MAKSIMAL 10 MENIT
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-3 print-hide">
        <div class="relative w-full sm:w-64">
          <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
          <input
            v-model="searchQuery"
            type="text"
            class="ui-input pl-8"
            placeholder="Cari nama, NIK, jabatan..."
          />
        </div>

        <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-(--text-muted)">
          <span>{{ filteredEmployees.length }} karyawan</span>
          <span>·</span>
          <span class="font-semibold text-(--primary)">Total {{ formatRupiah(filteredTotal) }}</span>
        </div>
      </div>

      <div v-if="filteredEmployees.length === 0" class="ui-empty">
        <i class="bx bx-user"></i>
        <p>Tidak ada karyawan yang cocok dengan pencarian.</p>
      </div>

      <div
        v-for="emp in filteredEmployees"
        :key="emp.id"
        class="overflow-hidden rounded-md border border-(--border-soft)"
      >
        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="text-center">NO</th>
                <th class="text-center">NIK</th>
                <th class="text-left">Nama</th>
                <th class="text-left">Jabatan</th>
                <th class="text-center">Tanggal</th>
                <th class="text-center">Scan Masuk</th>
                <th class="text-center">Scan Pulang</th>
                <th class="text-center">Ket(Um,Dua,Full,1/2 Hk,L)</th>
                <th class="text-center">Total Jam</th>
                <th class="ui-table-num">Nominal</th>
                <th class="text-left">Keterangan</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="day in emp.rows" :key="day.date" class="um-row">
                <td class="text-center text-(--text-muted)">{{ emp.no }}</td>
                <td class="text-center">{{ emp.nik || '-' }}</td>
                <td class="font-medium text-(--text-main)">{{ emp.name }}</td>
                <td class="text-(--text-muted)">{{ emp.jabatan || '-' }}</td>
                <td class="text-center">{{ day.date }}</td>
                <td class="text-center">{{ day.scan_in || '-' }}</td>
                <td class="text-center">{{ day.scan_out || '-' }}</td>
                <td
                  class="text-center font-semibold"
                  :class="day.ket ? 'text-(--warning)' : 'text-(--text-soft)'"
                >
                  {{ day.ket || '-' }}
                </td>
                <td class="text-center">{{ day.total_jam }}</td>
                <td
                  class="ui-table-num font-semibold"
                  :class="Number(day.nominal) > 0 ? 'text-(--success)' : 'text-(--text-soft)'"
                >
                  {{ formatNumber(day.nominal) }}
                </td>
                <td class="text-left text-(--text-muted)">{{ day.keterangan || '' }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="8"></td>
                <td class="text-center">TOTAL</td>
                <td class="ui-table-num">{{ formatNumber(emp.total_nominal) }}</td>
                <td></td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </template>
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

const employees = ref([])
const rates = ref([])
const totalNominal = ref(0)
const loading = ref(false)
const searchQuery = ref('')

const filteredEmployees = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return employees.value
  return employees.value.filter((emp) =>
    `${emp.name || ''} ${emp.nik || ''} ${emp.jabatan || ''}`.toLowerCase().includes(q),
  )
})

const filteredTotal = computed(() =>
  filteredEmployees.value.reduce((sum, emp) => sum + (Number(emp.total_nominal) || 0), 0),
)

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(number)
}

function formatRupiah(value) {
  const number = Number(value) || 0
  return `Rp ${new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(number)}`
}

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    employees.value = []
    rates.value = []
    totalNominal.value = 0
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/absensi-staff?${params.toString()}`)
    employees.value = res.data || []
    rates.value = res.rates || []
    totalNominal.value = Number(res.total_nominal) || 0
  } catch (error) {
    console.error('Gagal memuat laporan absensi staff', error)
    employees.value = []
    rates.value = []
    totalNominal.value = 0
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
  const res = await fetch(`/api/v1/laporan/absensi-staff/export?${params.toString()}`, {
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
  link.setAttribute('download', 'Absensi_Staff.xlsx')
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
.um-row:hover td {
  background-color: var(--bg-hover);
}
</style>
