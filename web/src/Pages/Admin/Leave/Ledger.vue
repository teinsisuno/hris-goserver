<template>
  <div class="space-y-6">
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Riwayat Mutasi Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">
          Catatan setiap penambahan dan pengurangan saldo cuti — jawaban untuk "kenapa saldonya segini?".
        </p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton v-if="canAdjust" variant="warning" size="sm" @click="openAdjustment">
          <template #icon-left><i class="bx bx-slider-alt text-base"></i></template>
          Koreksi Saldo
        </BaseButton>
        <BaseButton variant="ghost" size="sm" @click="$router.back()">
          <template #icon-left><i class="bx bx-arrow-back text-base"></i></template>
          Kembali
        </BaseButton>
      </div>
    </div>

    <!-- Pemilih -->
    <BaseCard>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <SearchableSelect
          v-model="filters.employee_id"
          label="Karyawan"
          :options="employeeOptions"
          placeholder="Cari nama atau NIP..."
          @update:model-value="loadLedger"
        />
        <SelectInput
          v-model="filters.leave_type_id"
          label="Jenis Cuti"
          :options="typeOptions"
          placeholder="Semua jenis cuti"
          @update:model-value="loadLedger"
        />
        <SelectInput
          v-model="filters.leave_period_id"
          label="Periode"
          :options="periodOptions"
          placeholder="Semua periode"
          @update:model-value="loadLedger"
        />
      </div>
    </BaseCard>

    <!-- Ringkasan saldo -->
    <div v-if="filters.employee_id" class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Saldo jenis/periode terpilih</p>
        <p class="text-2xl font-bold text-(--text-main)">{{ formatDays(summary.balance) }} <span class="text-sm font-normal">hari</span></p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Menunggu Persetujuan</p>
        <p class="text-2xl font-bold text-(--warning)">{{ formatDays(summary.pending) }} <span class="text-sm font-normal">hari</span></p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Total Ditambahkan</p>
        <p class="text-2xl font-bold text-(--success)">{{ formatDays(summary.credited) }} <span class="text-sm font-normal">hari</span></p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Total Dikurangi</p>
        <p class="text-2xl font-bold text-(--danger)">{{ formatDays(summary.debited) }} <span class="text-sm font-normal">hari</span></p>
      </BaseCard>
    </div>

    <BaseCard>
      <DataTable
        :headers="headers"
        :items="entries"
        :loading="loading"
        emptyText="Belum ada mutasi. Pilih karyawan untuk melihat riwayatnya."
      >
        <template #item.date="{ value }">
          <span class="font-mono text-xs">{{ formatDate(value) }}</span>
        </template>
        <template #item.type_label="{ item }">
          <Badge :variant="item.amount >= 0 ? 'success' : 'danger'">{{ item.type_label }}</Badge>
        </template>
        <template #item.amount="{ value }">
          <span class="font-bold" :class="value >= 0 ? 'text-(--success)' : 'text-(--danger)'">
            {{ value >= 0 ? '+' : '−' }}{{ formatDays(Math.abs(value)) }}
          </span>
        </template>
        <template #item.amount_after="{ value }">
          <span class="font-mono text-xs text-(--text-main)">{{ value === null ? '—' : formatDays(value) }}</span>
        </template>
        <template #item.description="{ value }">
          <span class="text-xs text-(--text-muted)">{{ value || '—' }}</span>
        </template>
        <template #item.expires_at="{ value }">
          <span v-if="value" class="text-xs text-(--warning)">s/d {{ formatDate(value) }}</span>
          <span v-else class="text-(--text-soft)">—</span>
        </template>
      </DataTable>
      <p v-if="entries.length >= 200" class="text-xs text-(--text-muted) mt-3">
        Menampilkan 200 mutasi terbaru. Riwayat lebih lama tidak ditampilkan di halaman ini.
      </p>
    </BaseCard>

    <!-- Modal koreksi manual -->
    <BaseModal :show="showAdjustment" title="Koreksi Saldo Cuti" size="md" @close="showAdjustment = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Koreksi dicatat sebagai mutasi tersendiri, bukan menimpa saldo — supaya alasannya tetap terbaca di riwayat.
        </p>

        <div class="grid grid-cols-2 gap-4">
          <SelectInput v-model="adjustForm.leave_type_id" label="Jenis Cuti" :options="typeOptions" :required="true" />
          <SelectInput v-model="adjustForm.leave_period_id" label="Periode" :options="periodOptions" :required="true" />
        </div>

        <TextInput
          v-model="adjustForm.amount"
          label="Jumlah Hari"
          type="number"
          helper="Positif menambah saldo, negatif mengurangi. Contoh: 1.5 atau -2"
          :required="true"
        />

        <TextInput
          v-model="adjustForm.description"
          label="Alasan Koreksi"
          placeholder="Contoh: penyesuaian sisa cuti tahun lalu"
          :required="true"
        />

        <p v-if="!filters.employee_id" class="text-xs text-(--danger)">
          Pilih karyawan lebih dulu di halaman ini.
        </p>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showAdjustment = false">Batal</BaseButton>
        <BaseButton variant="warning" @click="submitAdjustment" :loading="adjusting" :disabled="!filters.employee_id">
          Simpan Koreksi
        </BaseButton>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import BaseModal from '../../../Components/BaseModal.vue'
import Badge from '../../../Components/Badge.vue'
import TextInput from '../../../Components/TextInput.vue'
import SelectInput from '../../../Components/SelectInput.vue'
import SearchableSelect from '../../../Components/SearchableSelect.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'
import { useNotification } from '../../../composables/useNotification'

const api = useApi()
const auth = useAuth()
const notify = useNotification()
const route = useRoute()

const entries = ref([])
const loading = ref(false)
/** Hari yang masih menunggu persetujuan — tidak ada di buku besar sebab belum terjadi. */
const pending = ref(0)
const employeeOptions = ref([])
const leaveTypes = ref([])
const periods = ref([])

const filters = reactive({
  employee_id: route.query.employee_id ? Number(route.query.employee_id) : '',
  leave_type_id: route.query.leave_type_id ? Number(route.query.leave_type_id) : '',
  leave_period_id: route.query.leave_period_id ? Number(route.query.leave_period_id) : '',
})

const showAdjustment = ref(false)
const adjusting = ref(false)
const adjustForm = reactive({ leave_type_id: '', leave_period_id: '', amount: '', description: '' })

const canAdjust = computed(() => auth.can('manage leave settings'))

const typeOptions = computed(() => leaveTypes.value.map((t) => ({ value: t.id, label: `${t.code} — ${t.name}` })))
const periodOptions = computed(() => periods.value.map((p) => ({ value: p.id, label: `${p.name} (${p.status})` })))

const headers = [
  { key: 'date', label: 'Tanggal Berlaku' },
  { key: 'type_label', label: 'Jenis Mutasi' },
  { key: 'leave_type_name', label: 'Jenis Cuti' },
  { key: 'leave_period_name', label: 'Periode' },
  { key: 'amount', label: 'Perubahan' },
  { key: 'amount_after', label: 'Saldo Sesudah' },
  { key: 'expires_at', label: 'Kedaluwarsa' },
  { key: 'description', label: 'Keterangan' },
]

/** Ringkasan dihitung dari mutasi yang sedang tampil — bukan angka tersimpan. */
const summary = computed(() => {
  const credited = entries.value.filter((e) => e.amount > 0).reduce((s, e) => s + e.amount, 0)
  const debited = entries.value.filter((e) => e.amount < 0).reduce((s, e) => s + Math.abs(e.amount), 0)
  const last = entries.value.find((e) => e.amount_after !== null)

  return {
    balance: last?.amount_after ?? credited - debited,
    pending: pending.value,
    credited,
    debited,
  }
})

function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

function formatDate(value) {
  if (!value) return '—'
  const d = new Date(value)
  return isNaN(d.getTime()) ? value : d.toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

async function fetchEmployees() {
  try {
    // Status akun, bukan keanggotaan periode. Ambil semua halaman agar karyawan
    // di atas 100 orang tetap bisa dipilih (L-02).
    const collected = []
    let page = 1
    let lastPage = 1
    do {
      const res = await api.get(`/api/v1/employees?account_active=1&per_page=100&all_work_bases=1&page=${page}`)
      collected.push(...(res.data || []))
      lastPage = res.meta?.last_page || 1
      page++
    } while (page <= lastPage)
    employeeOptions.value = collected.map((e) => ({ value: e.id, label: `${e.name} (${e.nip})`, name: e.name, nip: e.nip }))
  } catch {
    notify.error('Gagal memuat daftar karyawan.')
  }
}

async function fetchLeaveTypes() {
  try {
    const res = await api.get('/api/v1/leave/types?include_inactive=1')
    leaveTypes.value = res.data || []
  } catch {
    notify.error('Gagal memuat jenis cuti.')
  }
}

async function fetchPeriods() {
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
  } catch {
    notify.error('Gagal memuat periode.')
  }
}

async function loadLedger() {
  if (!filters.employee_id) {
    entries.value = []
    return
  }

  loading.value = true
  try {
    const params = new URLSearchParams({ employee_id: filters.employee_id })
    if (filters.leave_type_id) params.append('leave_type_id', filters.leave_type_id)
    if (filters.leave_period_id) params.append('leave_period_id', filters.leave_period_id)

    const res = await api.get(`/api/v1/leave/ledger?${params.toString()}`)
    entries.value = res.data || []
    await loadPending()
  } catch (err) {
    notify.error(err.message || 'Gagal memuat riwayat mutasi.')
    entries.value = []
  } finally {
    loading.value = false
  }
}

/** "Menunggu" tidak ada di buku besar (belum terjadi) — diambil dari saldo tersedia. */
async function loadPending() {
  // Always reset first: stale pending from a previous type/period is misleading.
  pending.value = 0
  if (!filters.leave_type_id || !filters.leave_period_id) return
  try {
    const res = await api.get(
      `/api/v1/leave/employee-balance?employee_id=${filters.employee_id}`
      + `&leave_type_id=${filters.leave_type_id}&leave_period_id=${filters.leave_period_id}`
    )
    pending.value = res.data?.pending ?? 0
  } catch {
    pending.value = 0
  }
}

function openAdjustment() {
  adjustForm.leave_type_id = filters.leave_type_id || ''
  adjustForm.leave_period_id = filters.leave_period_id || periods.value.find((p) => p.status === 'active')?.id || ''
  adjustForm.amount = ''
  adjustForm.description = ''
  showAdjustment.value = true
}

async function submitAdjustment() {
  if (!adjustForm.leave_type_id || !adjustForm.leave_period_id || !adjustForm.amount || !adjustForm.description) {
    notify.error('Jenis cuti, periode, jumlah, dan alasan wajib diisi.')
    return
  }

  adjusting.value = true
  try {
    await api.post('/api/v1/leave/ledger/adjustment', {
      employee_id: filters.employee_id,
      leave_type_id: adjustForm.leave_type_id,
      leave_period_id: adjustForm.leave_period_id,
      amount: Number(adjustForm.amount),
      description: adjustForm.description,
    })
    notify.success('Koreksi tercatat di riwayat.')
    showAdjustment.value = false
    filters.leave_type_id = Number(adjustForm.leave_type_id)
    filters.leave_period_id = Number(adjustForm.leave_period_id)
    await loadLedger()
  } catch (err) {
    notify.error(err.message || 'Gagal menyimpan koreksi.')
  } finally {
    adjusting.value = false
  }
}

onMounted(async () => {
  await Promise.all([fetchEmployees(), fetchLeaveTypes(), fetchPeriods()])
  if (filters.employee_id) loadLedger()
})
</script>
