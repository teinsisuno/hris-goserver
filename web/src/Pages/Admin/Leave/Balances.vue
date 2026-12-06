<template>
  <div class="space-y-6">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`).
         Wajib anak pertama root — varian `strip` memakai margin negatif untuk membatalkan
         padding halaman (uistyle.md §4.10). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Saldo Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">Informasi sisa jatah cuti karyawan per periode.</p>
      </div>
      <div class="w-72 flex items-center gap-2">
        <label class="text-sm font-medium text-(--text-main) shrink-0">Periode:</label>
        <select
          v-model="selectedPeriodId"
          class="w-full px-3 py-2 pr-10 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) hover:border-(--text-soft) focus:outline-none focus:ring-4 focus:ring-(--primary-glow) focus:border-(--primary) transition-all duration-300 h-10 appearance-none text-sm"
          @change="fetchBalances"
        >
          <option v-if="loadingPeriods" value="" disabled>Memuat periode...</option>
          <option v-else-if="periods.length === 0" value="" disabled>Tidak ada periode</option>
          <option v-for="period in periods" :key="period.id" :value="period.id">
            {{ period.name }} ({{ period.status }})
          </option>
        </select>
      </div>
    </div>

    <div class="flex items-center justify-end gap-2 mb-4">
      <BaseButton
        v-if="permission.canUpdate('leave_settings')"
        variant="outline"
        size="sm"
        @click="executeNormalizePeriod"
        :disabled="normalizing"
        title="Sesuaikan period_id leave_request dengan range tanggal periode terpilih"
      >
        <template #icon-left><i class="bx bx-sort text-base"></i></template>
        Normalisasi Period
      </BaseButton>
      <BaseButton
        v-if="permission.canUpdate('leave_settings')"
        variant="warning"
        size="sm"
        @click="showCalibrateDialog = true"
        :disabled="calibrating"
        title="Kalibrasi ulang saldo cuti berdasarkan data transaksi"
      >
        <template #icon-left><i class="bx bx-adjust text-base"></i></template>
        Kalibrasi Cuti
      </BaseButton>
      <BaseButton variant="secondary" size="sm" @click="exportExcel" title="Export Excel">
        <template #icon-left><i class="bx bx-spreadsheet text-base"></i></template>
      </BaseButton>
    </div>

    <!-- Cakupan tindakan: jalur tulis belum terikat buku (catatan work_base masih BELUM
         FINAL), jadi ini diberitahukan supaya tidak disangka ikut tersaring tab. -->
    <p v-if="workBase.hasMultipleWorkBases" class="text-xs text-(--text-muted) -mt-2 mb-4">
      <i class="bx bx-info-circle"></i>
      Kalibrasi &amp; Normalisasi Period berlaku untuk <strong>seluruh work base</strong> — tab di atas
      hanya menyaring daftar saldo, bukan cakupan tindakan itu.
    </p>

    <BaseCard>
      <DataTable
        :headers="headers"
        :items="balances"
        :loading="loading"
        emptyText="Tidak ada data saldo cuti untuk periode ini."
      >
        <template #item.entitlement="{ item }">
          <span v-if="item.not_generated" class="text-xs font-medium text-(--warning)">Belum di-generate</span>
          <span v-else class="font-medium text-(--primary)">{{ formatDays(item.entitlement) }} hari</span>
        </template>
        <template #item.used="{ value }">
          <span class="font-medium text-(--warning)">{{ formatDays(value) }} hari</span>
        </template>
        <template #item.pending="{ value }">
          <span :class="value > 0 ? 'font-medium text-(--warning)' : 'text-(--text-soft)'">
            {{ formatDays(value) }} hari
          </span>
        </template>
        <template #item.balance="{ value }">
          <span class="font-bold" :class="value > 0 ? 'text-(--success)' : 'text-(--text-soft)'">
            {{ formatDays(value) }} hari
          </span>
        </template>
        <template #item.available="{ value }">
          <span class="font-bold" :class="value > 0 ? 'text-(--primary)' : 'text-(--danger)'">
            {{ formatDays(value) }} hari
          </span>
        </template>
        <template #item.actions="{ item }">
          <BaseButton variant="ghost" size="sm" @click="openLedger(item)" title="Riwayat mutasi">
            <template #icon-left><i class="bx bx-history text-lg text-(--primary)"></i></template>
          </BaseButton>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Confirm Dialog Kalibrasi -->
    <ConfirmDialog
      :show="showCalibrateDialog"
      title="Kalibrasi Cuti"
      :message="'Proses ini akan menyelaraskan sisa saldo cuti (Cuti Tahunan) semua karyawan berdasarkan urutan transaksi yang ada. Semua data sisa cuti di pengajuan akan diperbarui. Lanjutkan?' + scopeNote"
      confirmText="Ya, Kalibrasi"
      cancelText="Batal"
      variant="warning"
      :loading="calibrating"
      @confirm="executeCalibrate"
      @cancel="showCalibrateDialog = false"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../Components/ConfirmDialog.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'
import { usePermission } from '../../../composables/usePermission'
import { useNotification } from '../../../composables/useNotification'
import PageTabs from '../../../Components/PageTabs.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const notify = useNotification()
const auth = useAuth()
const permission = usePermission()
const route = useRoute()
const router = useRouter()
const workBase = useWorkBaseStore()

// --- Tab work base: buku kerja yang sedang dipegang (dokumen 00 §13.1 S14) ---
const ready = ref(false)
const tabs = computed(() => {
  // Pita tampil begitu ada work base aktif, termasuk saat hanya satu (keputusan pemilik
  // produk 17 Okt 2026, menggantikan aturan lama "hanya bila >1" di dokumen 16 §5.3 butir 3).
  if (!ready.value || !workBase.hasTabs) return []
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
const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)
const activeWorkBaseLabel = computed(() => workBase.findByCode(activeKey.value)?.name ?? '')
// Jalur tulis (kalibrasi/normalisasi) belum terikat buku, jadi cakupannya diberitahukan.
const scopeNote = computed(() =>
  workBase.hasMultipleWorkBases
    ? ' Tindakan ini mencakup SELURUH work base, bukan hanya tab yang sedang dibuka.'
    : ''
)

const selectedPeriodId = ref('')
const periods = ref([])
const balances = ref([])
const loadingPeriods = ref(false)
const loading = ref(false)
const showCalibrateDialog = ref(false)
const calibrating = ref(false)
const normalizing = ref(false)

const headers = [
  { key: 'nip', label: 'NIP' },
  { key: 'employee_name', label: 'Nama Karyawan' },
  { key: 'department_name', label: 'Departemen' },
  { key: 'leave_type_name', label: 'Jenis Cuti' },
  { key: 'entitlement', label: 'Jatah Kuota' },
  { key: 'used', label: 'Terpakai' },
  { key: 'pending', label: 'Menunggu' },
  { key: 'balance', label: 'Sisa Saldo' },
  { key: 'available', label: 'Tersedia' },
  { key: 'actions', label: 'Riwayat', sortable: false },
]

/** Hari kini pecahan (mendukung setengah hari), jadi ditampilkan tanpa ekor nol. */
function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

function openLedger(item) {
  router.push({
    name: 'leave.ledger',
    query: { employee_id: item.employee_id, leave_type_id: item.leave_type_id, leave_period_id: selectedPeriodId.value },
  })
}

async function fetchPeriods() {
  loadingPeriods.value = true
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    const active = periods.value.find((p) => p.status === 'active')
    if (active) selectedPeriodId.value = active.id
    else if (periods.value.length > 0) selectedPeriodId.value = periods.value[0].id
  } catch (err) {
    notify.error('Gagal memuat daftar periode.')
  } finally {
    loadingPeriods.value = false
  }
}

async function fetchBalances() {
  if (!selectedPeriodId.value) return
  loading.value = true
  try {
    // Tab work base menyaring lewat penempatan karyawan pada rentang periode (server).
    const workBaseParam = activeWorkBaseId.value ? `&work_base_id=${activeWorkBaseId.value}` : ''
    const res = await api.get(`/api/v1/leave/balances?leave_period_id=${selectedPeriodId.value}${workBaseParam}`)
    balances.value = res.data || []
  } catch (err) {
    notify.error('Gagal memuat daftar saldo cuti.')
  } finally {
    loading.value = false
  }
}

function exportExcel() {
  if (!selectedPeriodId.value) {
    notify.error('Pilih periode terlebih dahulu.')
    return
  }
  const token = localStorage.getItem('token')
  // Ekspor mengikuti buku yang sedang dipegang.
  const workBaseParam = activeWorkBaseId.value ? `&work_base_id=${activeWorkBaseId.value}` : ''
  const url = `/api/v1/leave/export/balances?leave_period_id=${selectedPeriodId.value}${workBaseParam}`
  fetch(url, { headers: { 'Authorization': `Bearer ${token}` } })
    .then(async (r) => { if (!r.ok) throw new Error('export failed'); return r.blob() })
    .then(blob => {
      const downloadUrl = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = downloadUrl
      link.setAttribute('download', `Saldo_Cuti.xlsx`)
      document.body.appendChild(link)
      link.click()
      document.body.removeChild(link)
      URL.revokeObjectURL(downloadUrl)
    })
    .catch(() => notify.error('Gagal export Excel.'))
}

async function executeNormalizePeriod() {
  if (!selectedPeriodId.value) {
    notify.error('Pilih periode terlebih dahulu.')
    return
  }
  if (!confirm('Normalisasi period_id semua leave_request yang masuk range periode ini?' + scopeNote.value)) return
  normalizing.value = true
  try {
    const res = await api.post('/api/v1/leave/normalize-period', {
      leave_period_id: selectedPeriodId.value,
    })
    notify.success(res.message || 'Normalisasi periode berhasil.')
    await fetchBalances()
  } catch (err) {
    notify.error(err.message || 'Gagal normalisasi periode.')
  } finally {
    normalizing.value = false
  }
}

async function executeCalibrate() {
  calibrating.value = true
  try {
    const payload = {}
    if (selectedPeriodId.value) {
      payload.leave_period_id = selectedPeriodId.value
    }
    const res = await api.post('/api/v1/leave/calibrate', payload)
    notify.success(res.message || 'Kalibrasi cuti berhasil.')
    showCalibrateDialog.value = false
    await fetchBalances()
  } catch (err) {
    notify.error(err.message || 'Gagal melakukan kalibrasi cuti.')
  } finally {
    calibrating.value = false
  }
}

onMounted(async () => {
  // Daftar work base dimuat lebih dulu supaya pita tab tidak menormalkan URL ke
  // daftar yang belum lengkap (pola halaman Roster).
  await workBase.fetch()
  ready.value = true

  await fetchPeriods()
  fetchBalances()
})

// Pindah buku = pindah daftar. `old === null` dilewati karena itu normalisasi URL saat
// pemuatan pertama, bukan pergantian tab.
watch(activeWorkBaseId, (val, old) => {
  if (!ready.value || old === null) return
  fetchBalances()
})
</script>
