<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import GroupModal from './Components/GroupModal.vue'
import KompensasiSettingsOffcanvas from './Components/KompensasiSettingsOffcanvas.vue'

/**
 * Halaman **Kompensasi Kontrak PKWT** — satu buku kerja per halaman.
 *
 * Dua konteks dipilih lebih dulu: **work base** (pita tab, S17) dan **periode
 * gaji** (`pay_periods`). Daftar berisi kontrak PKWT yang `end_date`-nya jatuh di
 * rentang periode itu, untuk karyawan yang penempatannya di buku tersebut pada
 * **awal periode** — bukan penempatan hari ini. Urutannya akhir kontrak terbaru
 * dulu (keputusan pemilik produk 29 Okt 2026).
 *
 * Kelompok kompensasi = batch pembayaran: menyimpan kelompok menandai anggotanya
 * dibayar pada tanggal bayar dan membekukan nominalnya. Kelompok tampil di pita
 * atas tabel dan bisa diubah/dihapus; membuang anggota menghapus catatan
 * kompensasinya (lihat `EmployeeCompensationApiController`).
 */
const route = useRoute()
const router = useRouter()
const { get, post, put, api: rawApi } = useApi()
const notification = useNotificationStore()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

// ========== STATE ==========
const loading = ref(false)
const initialized = ref(false)

const periods = ref([])
const selectedPeriodId = ref('')

const period = ref(null)
const workBaseInfo = ref(null)
const contracts = ref([])
const groups = ref([])
const stats = ref({ employees: 0, contracts: 0, grouped: 0, ungrouped: 0 })

const selectedIds = ref([])

const groupModal = ref({ show: false, mode: 'create', group: null })
const groupSaving = ref(false)
const showSettings = ref(false)

const picker = ref({ show: false, mode: 'export', selected: [] })
const pickerLoading = ref(false)

const showPrintModal = ref(false)
const printLoading = ref(false)
const printData = ref({ company: null, bulan: '', hrd: '', slips: [] })

// ========== WORK BASE & PERIODE ==========
// Tab selalu tampil meski hanya satu work base (keputusan 17 Okt 2026).
const workBaseTabs = computed(() =>
  workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
)

const activeWorkBaseCode = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeWorkBaseCode.value))

const workBaseLabel = computed(() => {
  const base = workBaseInfo.value ?? activeWorkBase.value
  return base ? `${base.code} — ${base.name}` : ''
})

const periodLabel = computed(() => {
  if (! period.value) return ''

  const start = formatDateShort(period.value.start_date)
  const end = formatDateShort(period.value.end_date)

  return `${period.value.name} (${start} – ${end})`
})

// ========== KARTU STATISTIK ==========
const statCards = computed(() => [
  { key: 'employees', label: 'Karyawan PKWT', value: stats.value.employees, icon: 'bx bx-group' },
  { key: 'contracts', label: 'Kontrak Periode', value: stats.value.contracts, icon: 'bx bx-file' },
  { key: 'grouped', label: 'Sudah Kelompok', value: stats.value.grouped, icon: 'bx bx-check-circle' },
  { key: 'ungrouped', label: 'Belum Kelompok', value: stats.value.ungrouped, icon: 'bx bx-time-five' },
])

// ========== TABEL ==========
const headers = [
  { key: 'select', label: '', sortable: false, width: '44px' },
  { key: 'employee_name', label: 'Karyawan', sortable: false },
  { key: 'contract_number', label: 'Kontrak', sortable: false },
  { key: 'end_date', label: 'Akhir Kontrak', width: '150px' },
  { key: 'nominal', label: 'Nominal', align: 'right', width: '160px' },
  { key: 'status', label: 'Status', sortable: false, width: '230px' },
]

const selectableContracts = computed(() => contracts.value.filter((item) => ! item.is_compensation_paid))

const allSelected = computed(() =>
  selectableContracts.value.length > 0
  && selectableContracts.value.every((item) => selectedIds.value.includes(item.id))
)

const someSelected = computed(() =>
  selectedIds.value.length > 0 && ! allSelected.value
)

const selectedCount = computed(() => selectedIds.value.length)

const selectedContracts = computed(() =>
  contracts.value.filter((item) => selectedIds.value.includes(item.id))
)

function toggleSelect(id) {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((item) => item !== id)
    : [...selectedIds.value, id]
}

function toggleSelectAll() {
  selectedIds.value = allSelected.value
    ? []
    : selectableContracts.value.map((item) => item.id)
}

function toggleRow(item) {
  if (! item.is_compensation_paid) toggleSelect(item.id)
}

// ========== API ==========
function params() {
  const query = new URLSearchParams()

  if (activeWorkBase.value?.id) query.set('work_base_id', activeWorkBase.value.id)
  if (selectedPeriodId.value) query.set('pay_period_id', selectedPeriodId.value)

  return query
}

function body() {
  return {
    work_base_id: activeWorkBase.value?.id,
    pay_period_id: selectedPeriodId.value || null,
  }
}

async function fetchPeriods() {
  try {
    const res = await get('/api/v1/employees/compensation/periods')
    periods.value = res.data || []

    if (periods.value.length === 0) {
      selectedPeriodId.value = ''
      return
    }

    const current = periods.value.find((item) => item.is_current) ?? periods.value[0]
    selectedPeriodId.value = current.id
  } catch (e) {
    periods.value = []
    selectedPeriodId.value = ''
    notification.addNotification(e.message || 'Gagal memuat periode gaji.', 'error')
  }
}

async function fetchData() {
  if (! activeWorkBase.value?.id) {
    contracts.value = []
    groups.value = []
    stats.value = { employees: 0, contracts: 0, grouped: 0, ungrouped: 0 }
    return
  }

  loading.value = true
  try {
    const res = await get(`/api/v1/employees/compensation?${params().toString()}`)
    const data = res.data || {}

    contracts.value = data.contracts || []
    groups.value = data.groups || []
    stats.value = data.stats || { employees: 0, contracts: 0, grouped: 0, ungrouped: 0 }
    period.value = data.period || null
    workBaseInfo.value = data.work_base || null

    // Pilihan lama tidak boleh bertahan pada baris yang sudah berkelompok.
    const selectable = new Set(selectableContracts.value.map((item) => item.id))
    selectedIds.value = selectedIds.value.filter((id) => selectable.has(id))
  } catch (e) {
    contracts.value = []
    groups.value = []
    period.value = null
    notification.addNotification(e.message || 'Gagal memuat data kompensasi.', 'error')
  } finally {
    loading.value = false
  }
}

function reload() {
  selectedIds.value = []
  fetchData()
}

// ========== KELOMPOK ==========
function openCreateGroup() {
  groupModal.value = {
    show: true,
    mode: 'create',
    group: {
      name: '',
      payment_date: today(),
      contract_ids: selectedContracts.value.map((item) => item.id),
    },
  }
}

function openEditGroup(group) {
  groupModal.value = {
    show: true,
    mode: 'edit',
    group: {
      name: group.name,
      payment_date: group.payment_date,
      contract_ids: [...group.contract_ids],
    },
  }
}

function closeGroupModal() {
  groupModal.value = { show: false, mode: 'create', group: null }
}

async function saveGroup(payload) {
  groupSaving.value = true
  try {
    const res = groupModal.value.mode === 'edit'
      ? await put('/api/v1/employees/compensation/groups', {
          ...body(),
          original_name: groupModal.value.group.name,
          ...payload,
        })
      : await post('/api/v1/employees/compensation/groups', {
          ...body(),
          ...payload,
        })

    notification.addNotification(res.message || 'Kelompok kompensasi disimpan.', 'success')
    closeGroupModal()
    selectedIds.value = []
    await fetchData()
  } catch (e) {
    notification.addNotification(e.message || 'Gagal menyimpan kelompok kompensasi.', 'error')
  } finally {
    groupSaving.value = false
  }
}

async function deleteGroup(group) {
  if (! window.confirm(`Hapus kelompok "${group.name}"? Semua catatan kompensasi anggotanya ikut dihapus.`)) {
    return
  }

  try {
    const res = await rawApi('/api/v1/employees/compensation/groups', {
      method: 'DELETE',
      body: JSON.stringify({ ...body(), name: group.name }),
    })

    notification.addNotification(res.message || 'Kelompok dihapus.', 'success')
    await fetchData()
  } catch (e) {
    notification.addNotification(e.message || 'Gagal menghapus kelompok.', 'error')
  }
}

// ========== CETAK & EXPORT ==========
function openPicker(mode) {
  if (groups.value.length === 0) {
    notification.addNotification('Belum ada kelompok kompensasi di periode ini.', 'error')
    return
  }

  picker.value = { show: true, mode, selected: [] }
}

function closePicker() {
  picker.value = { show: false, mode: 'export', selected: [] }
}

function togglePickerGroup(name) {
  const selected = picker.value.selected

  picker.value.selected = selected.includes(name)
    ? selected.filter((item) => item !== name)
    : [...selected, name]
}

async function confirmPicker() {
  if (picker.value.selected.length === 0) {
    notification.addNotification('Pilih minimal satu kelompok.', 'error')
    return
  }

  const query = params()
  picker.value.selected.forEach((name) => query.append('groups[]', name))

  if (picker.value.mode === 'export') {
    closePicker()
    await downloadFile(
      `/api/v1/employees/compensation/export?${query.toString()}`,
      `kompensasi-${period.value?.code ?? 'periode'}.xlsx`
    )
    return
  }

  printLoading.value = true
  try {
    const res = await get(`/api/v1/employees/compensation/print?${query.toString()}`)
    printData.value = res.data || { company: null, bulan: '', hrd: '', slips: [] }
    closePicker()
    showPrintModal.value = true
  } catch (e) {
    notification.addNotification(e.message || 'Gagal memuat slip kompensasi.', 'error')
  } finally {
    printLoading.value = false
  }
}

async function downloadFile(url, defaultFilename) {
  pickerLoading.value = true
  try {
    const token = localStorage.getItem('token')
    const response = await fetch(url, { headers: { Authorization: `Bearer ${token}` } })

    if (! response.ok) throw new Error('Gagal mengunduh file')

    const contentType = response.headers.get('content-type')

    if (contentType && contentType.includes('application/json')) {
      const data = await response.json()
      notification.addNotification(data.message || 'Gagal mengekspor data.', 'error')
      return
    }

    const blob = await response.blob()
    const downloadUrl = window.URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = downloadUrl

    let filename = defaultFilename
    const disposition = response.headers.get('content-disposition')

    if (disposition && disposition.indexOf('attachment') !== -1) {
      const matches = /filename[^;=\n]*=((['"]).*?\2|[^;\n]*)/.exec(disposition)
      if (matches?.[1]) filename = matches[1].replace(/['"]/g, '')
    }

    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    window.URL.revokeObjectURL(downloadUrl)
  } catch {
    notification.addNotification('Gagal mengunduh file.', 'error')
  } finally {
    pickerLoading.value = false
  }
}

function executePrint() {
  window.print()
}

// ========== HELPER ==========
function today() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const formatCurrency = (value) => 'Rp ' + Number(value || 0).toLocaleString('id-ID')

const formatDate = (date) => {
  if (! date) return '-'
  return new Date(date).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' })
}

const formatDateShort = (date) => {
  if (! date) return '-'
  return new Date(date).toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

const getInitials = (name) => {
  if (! name) return '?'
  return name.split(' ').map((part) => part[0]).slice(0, 2).join('').toUpperCase()
}

const formatNumber = (value, decimals = 0) => {
  if (! value && value !== 0) return '0'
  return Number(value).toLocaleString('id-ID', { minimumFractionDigits: decimals, maximumFractionDigits: decimals })
}

const chunkArray = (items, size) => {
  const chunks = []
  for (let i = 0; i < items.length; i += size) chunks.push(items.slice(i, i + size))
  return chunks
}

// ========== INIT ==========
watch(activeWorkBaseCode, () => {
  if (initialized.value) reload()
})

watch(selectedPeriodId, () => {
  if (initialized.value) reload()
})

onMounted(async () => {
  await workBase.fetch()
  await fetchPeriods()

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab (pola Daftar Karyawan).
  const legacy = route.query.work_base
  if (legacy && ! route.query.tab) {
    await router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
  }

  initialized.value = true
  reload()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base = halaman, jadi di atas judul (uistyle §4.10 bentuk A2). -->
    <PageTabs :tabs="workBaseTabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Kompensasi Kontrak</h1>
        <p class="ui-page-sub">
          Kompensasi PKWT{{ workBaseLabel ? ` di ${workBaseLabel}` : '' }}
          <span v-if="periodLabel"> · {{ periodLabel }}</span>
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton
          v-if="permission.canUpdate('employee_compensations')"
          variant="secondary"
          title="Pengaturan gaji pokok baru per tahun untuk kontrak yang berakhir mulai 1 Januari"
          @click="showSettings = true"
        >
          <template #icon-left><i class="bx bx-cog"></i></template>
          Pengaturan
        </BaseButton>
        <BaseButton variant="secondary" :disabled="pickerLoading" @click="openPicker('print')">
          <template #icon-left><i class="bx bx-printer"></i></template>
          Cetak Massal
        </BaseButton>
        <BaseButton variant="secondary" :disabled="pickerLoading" @click="openPicker('export')">
          <template #icon-left><i class="bx bx-download"></i></template>
          Export Excel
        </BaseButton>
      </div>
    </div>

    <!-- Filter periode payroll -->
    <BaseCard padding="p-3">
      <div class="flex flex-wrap items-center gap-3">
        <div class="flex items-center gap-2">
          <label class="text-sm text-(--text-muted)">Periode Gaji</label>
          <select
            v-model="selectedPeriodId"
            class="ui-select w-auto min-w-[260px]"
            :disabled="periods.length === 0"
          >
            <option v-if="periods.length === 0" value="">Belum ada periode gaji</option>
            <option v-for="item in periods" :key="item.id" :value="item.id">
              {{ item.name }} ({{ formatDateShort(item.start_date) }} – {{ formatDateShort(item.end_date) }})
            </option>
          </select>
        </div>

        <div class="flex-1"></div>

        <Badge v-if="period" variant="neutral" class="px-3 py-1">
          <i class="bx bx-calendar mr-1"></i>
          {{ formatDate(period.start_date) }} – {{ formatDate(period.end_date) }}
        </Badge>
      </div>
    </BaseCard>

    <!-- Kartu statistik -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <BaseCard v-for="card in statCards" :key="card.key">
        <div class="flex items-center gap-3">
          <div class="w-10 h-10 rounded-md flex items-center justify-center shrink-0 bg-(--bg-elevated)">
            <i :class="[card.icon, 'text-xl text-(--text-muted)']"></i>
          </div>
          <div class="min-w-0">
            <p class="text-xs text-(--text-muted) truncate">{{ card.label }}</p>
            <p class="text-xl font-semibold text-(--text-main)">{{ card.value }}</p>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Pita kelompok kompensasi periode terpilih -->
    <BaseCard v-if="groups.length > 0" padding="p-3">
      <div class="flex flex-wrap items-center gap-2">
        <span class="ui-badge ui-badge-primary">
          <i class="bx bx-group mr-1"></i> Kelompok Kompensasi
        </span>

        <div
          v-for="group in groups"
          :key="group.name"
          class="flex items-center gap-2 px-3 py-1.5 rounded-md border border-(--primary)/20 bg-(--bg-elevated)"
        >
          <div>
            <p class="text-sm font-semibold text-(--text-main) leading-tight">{{ group.name }}</p>
            <p class="text-xs text-(--text-muted) leading-tight">
              {{ group.member_count }} karyawan · {{ formatCurrency(group.total_amount) }} · dibayar {{ formatDateShort(group.payment_date) }}
            </p>
          </div>
          <button
            type="button"
            class="ui-row-action"
            title="Ubah kelompok"
            :disabled="!permission.canUpdate('employee_compensations')"
            @click="openEditGroup(group)"
          >
            <i class="bx bx-edit-alt text-lg"></i>
          </button>
          <button
            type="button"
            class="ui-row-action ui-row-action-danger"
            title="Hapus kelompok"
            :disabled="!permission.canDelete('employee_compensations')"
            @click="deleteGroup(group)"
          >
            <i class="bx bx-trash text-lg"></i>
          </button>
        </div>
      </div>
    </BaseCard>

    <!-- Bilah aksi massal -->
    <div
      v-if="selectedCount > 0"
      class="flex flex-wrap items-center gap-3 px-4 py-2 rounded-md bg-(--primary)/5 border border-(--primary)/20"
    >
      <i class="bx bx-check-square text-(--primary) text-lg"></i>
      <span class="text-sm font-medium text-(--text-main)">{{ selectedCount }} kontrak dipilih</span>
      <div class="flex-1"></div>
      <BaseButton variant="ghost" size="sm" @click="selectedIds = []">
        <template #icon-left><i class="bx bx-x"></i></template>
        Batal
      </BaseButton>
      <BaseButton
        variant="primary"
        size="sm"
        :disabled="!permission.canCreate('employee_compensations')"
        @click="openCreateGroup"
      >
        <template #icon-left><i class="bx bx-group"></i></template>
        Buat Kelompok Kompensasi
      </BaseButton>
    </div>

    <!-- Tabel -->
    <BaseCard padding="p-0">
      <div class="p-3 border-b border-(--border-soft) flex flex-wrap items-center justify-between gap-2">
        <div>
          <p class="text-sm font-semibold text-(--text-main)">Daftar Kontrak PKWT</p>
          <p class="text-xs text-(--text-muted)">
            Kontrak PKWT yang berakhir di periode terpilih, urut akhir kontrak terbaru
          </p>
        </div>
        <span class="text-sm text-(--text-muted)">{{ contracts.length }} kontrak</span>
      </div>

      <DataTable
        :headers="headers"
        :items="contracts"
        :loading="loading"
        empty-text="Tidak ada kontrak PKWT yang berakhir di periode ini"
        @row-click="toggleRow"
      >
        <template #header.select>
          <input
            type="checkbox"
            :checked="allSelected"
            :indeterminate="someSelected"
            :disabled="selectableContracts.length === 0"
            class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary)"
            @change="toggleSelectAll"
          />
        </template>

        <template #item.select="{ item }">
          <input
            type="checkbox"
            :checked="selectedIds.includes(item.id)"
            :disabled="item.is_compensation_paid"
            class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary) disabled:opacity-40"
            @click.stop
            @change="toggleSelect(item.id)"
          />
        </template>

        <template #item.employee_name="{ item }">
          <div class="flex items-center gap-2">
            <div class="w-8 h-8 rounded-full bg-(--primary)/10 flex items-center justify-center shrink-0 text-xs font-bold text-(--primary)">
              {{ getInitials(item.employee?.name) }}
            </div>
            <div class="min-w-0">
              <p class="font-medium text-(--text-main) truncate">{{ item.employee?.name }}</p>
              <p class="text-xs text-(--text-muted) truncate">
                {{ item.employee?.employee_code }} · {{ item.employee?.department || '-' }}
              </p>
            </div>
          </div>
        </template>

        <template #item.contract_number="{ item }">
          <p class="font-medium text-(--text-main)">{{ item.contract_number }}</p>
          <p class="text-xs text-(--text-muted)">
            {{ item.contract_type_label }} · {{ item.duration_months }} bln
          </p>
        </template>

        <template #item.end_date="{ item }">
          <span class="text-sm text-(--text-main)">{{ formatDate(item.end_date) }}</span>
        </template>

        <template #item.nominal="{ item }">
          <span class="font-semibold text-(--text-main)">{{ formatCurrency(item.nominal) }}</span>
        </template>

        <template #item.status="{ item }">
          <div v-if="item.is_compensation_paid" class="flex flex-col gap-1">
            <Badge variant="success">
              <i class="bx bx-check mr-1"></i> {{ formatDate(item.compensation_paid_at) }}
            </Badge>
            <span class="text-xs text-(--text-muted) truncate">{{ item.comp_group }}</span>
          </div>
          <Badge v-else variant="warning">Belum kelompok</Badge>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Modal kelompok (buat / ubah) -->
    <GroupModal
      :show="groupModal.show"
      :mode="groupModal.mode"
      :group="groupModal.group"
      :contracts="contracts"
      :saving="groupSaving"
      @close="closeGroupModal"
      @save="saveGroup"
    />

    <KompensasiSettingsOffcanvas
      :show="showSettings"
      @close="showSettings = false"
      @saved="reload"
    />

    <!-- Modal pilih kelompok untuk cetak / export -->
    <BaseModal
      :show="picker.show"
      :title="picker.mode === 'export' ? 'Export Excel Kompensasi' : 'Cetak Massal Kompensasi'"
      size="lg"
      @close="closePicker"
    >
      <div class="space-y-3">
        <p class="text-sm text-(--text-muted)">
          Pilih kelompok yang ingin {{ picker.mode === 'export' ? 'diekspor' : 'dicetak' }}
          <span v-if="periodLabel" class="font-medium text-(--text-main)">({{ periodLabel }})</span>
        </p>

        <div class="max-h-80 overflow-y-auto space-y-2">
          <label
            v-for="group in groups"
            :key="'picker-' + group.name"
            class="flex items-center gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) cursor-pointer hover:bg-(--bg-hover) transition-colors"
          >
            <input
              type="checkbox"
              :checked="picker.selected.includes(group.name)"
              class="rounded border border-(--border-soft) text-(--primary) focus:ring-(--primary)"
              @change="togglePickerGroup(group.name)"
            />
            <div class="flex-1 min-w-0">
              <p class="text-sm font-semibold text-(--text-main) truncate">{{ group.name }}</p>
              <p class="text-xs text-(--text-muted)">
                {{ group.member_count }} karyawan · {{ formatCurrency(group.total_amount) }} · dibayar {{ formatDateShort(group.payment_date) }}
              </p>
            </div>
          </label>
        </div>
      </div>

      <template #footer>
        <span class="mr-auto text-sm text-(--text-muted)">{{ picker.selected.length }} kelompok dipilih</span>
        <BaseButton variant="ghost" :disabled="printLoading" @click="closePicker">Batal</BaseButton>
        <BaseButton
          variant="primary"
          :loading="picker.mode === 'print' && printLoading"
          @click="confirmPicker"
        >
          <template #icon-left>
            <i :class="picker.mode === 'export' ? 'bx bx-download' : 'bx bx-printer'"></i>
          </template>
          {{ picker.mode === 'export' ? 'Export' : 'Cetak' }}
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Preview slip kompensasi -->
    <Teleport to="body">
      <div v-if="showPrintModal" class="print-modal fixed inset-0 bg-white z-[9999] overflow-y-auto text-black">
        <div class="print-toolbar-bar">
          <h2 style="font-size:16px; font-weight:bold;">
            Preview Cetak Slip Kompensasi ({{ printData.slips?.length || 0 }} slip)
          </h2>
          <div style="display:flex; gap:8px;">
            <button class="btn-print" @click="executePrint">🖨 Cetak Sekarang</button>
            <button class="btn-close" @click="showPrintModal = false">✕ Tutup</button>
          </div>
        </div>

        <div class="print-area w-full max-w-4xl mx-auto">
          <div
            v-for="(chunk, pageIdx) in chunkArray(printData.slips || [], 6)"
            :key="pageIdx"
            class="slip-page"
          >
            <div v-for="(slip, slipIdx) in chunk" :key="slip.contract_id" class="slip">
              <div class="slip-header">
                <div class="kop-left" v-if="printData.company?.logo_url">
                  <img :src="printData.company.logo_url" alt="Logo" class="kop-logo" />
                </div>
                <div class="kop-main" :class="{ 'w-full text-center items-center': ! printData.company?.logo_url }">
                  <div class="company-name">{{ (printData.company?.name || '').toUpperCase() }}</div>
                  <div class="company-addr">{{ printData.company?.address || '' }}</div>
                  <div
                    class="company-contact"
                    v-if="printData.company?.phone || printData.company?.email || printData.company?.website"
                  >
                    <span v-if="printData.company?.phone">Telp: {{ printData.company.phone }}</span>
                    <span v-if="printData.company?.phone && (printData.company?.email || printData.company?.website)"> | </span>
                    <span v-if="printData.company?.email">Email: {{ printData.company.email }}</span>
                    <span v-if="printData.company?.email && printData.company?.website"> | </span>
                    <span v-if="printData.company?.website">Web: {{ printData.company.website }}</span>
                  </div>
                </div>
              </div>

              <div class="title-bar">
                <div class="title-text">K O M P E N S A S I</div>
                <div class="slip-num">{{ pageIdx * 6 + slipIdx + 1 }}</div>
              </div>

              <div class="info-row">
                <div class="info-left">
                  <div style="font-weight:bold; font-size:7px;">{{ (slip.employee_name || '').toUpperCase() }}</div>
                </div>
                <div class="info-right">
                  <div class="info-grid">
                    <span>BULAN</span>
                    <span class="colon">:</span>
                    <span>{{ (printData.bulan || '').toUpperCase() }}</span>
                    <span>No ACCOUNT</span>
                    <span class="colon">:</span>
                    <span>{{ slip.bank_account_number || '-' }}</span>
                  </div>
                </div>
              </div>

              <div class="section-header">
                <span>K E T E R A N G A N</span>
                <span>Jumlah</span>
              </div>

              <div class="body-row">
                <span class="label">GAJI POKOK</span>
                <span class="rp">Rp</span>
                <span class="amount-box green">{{ formatNumber(slip.gajiPokok) }}</span>
              </div>

              <div class="body-row">
                <span class="label">TJ. MASA KERJA</span>
                <span class="rp">Rp</span>
                <span class="amount-box yellow">{{ formatNumber(slip.tjMasaKerja) }}</span>
              </div>

              <div class="body-row">
                <span class="date-label">TGL AWAL</span>
                <span class="date-colon">:</span>
                <span class="date-value">{{ formatDateShort(slip.start_date) }}</span>
              </div>

              <div class="body-row">
                <span class="date-label">TGL AKHIR</span>
                <span class="date-colon">:</span>
                <span class="date-value">{{ formatDateShort(slip.end_date) }}</span>
              </div>

              <div class="bulan-row">
                <span class="blabel">BULAN</span>
                <span class="bcolon">:</span>
                <span class="dur">{{ slip.durationMonths }}</span>
                <span class="bx-sign">x</span>
                <span class="rp">Rp</span>
                <span class="rate">{{ formatNumber(slip.monthlyRate) }}</span>
                <span class="subtotal">Rp {{ formatNumber(slip.totalRaw) }}</span>
              </div>

              <div class="total-section">
                <div v-if="slip.pembulatan > 0" class="pblt-row">
                  <span class="pblt-label">Pblt</span>
                  <span style="font-size:6px">Rp</span>
                  <span class="pblt-amount">{{ formatNumber(slip.pembulatan) }}</span>
                  <span class="plus">+</span>
                </div>
                <div class="total-row">
                  <span class="total-label">TOTAL</span>
                  <span style="font-size:6px">Rp</span>
                  <span class="total-amount">{{ formatNumber(slip.totalRounded) }}</span>
                </div>
              </div>

              <div class="total-terima">
                <span>T O T A L &nbsp; T E R I M A</span>
                <span>Rp {{ formatNumber(slip.totalRounded) }}</span>
              </div>

              <div class="signature-row">
                <div class="sig-col">
                  <div>HRD,</div>
                  <div class="sig-name">{{ (printData.hrd || '').toUpperCase() }}</div>
                </div>
                <div class="sig-col sig-mid">
                  <div>Diterima oleh,</div>
                  <div class="sig-name">{{ (slip.employee_name || '').toUpperCase() }}</div>
                </div>
                <div class="sig-col">
                  <div>TGL</div>
                  <div class="sig-name">&nbsp;</div>
                </div>
              </div>
            </div>

            <div v-for="i in (6 - chunk.length)" :key="'empty-' + i" class="slip slip-empty"></div>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style>
/* ============================== */
/* PRINT TOOLBAR (screen only)    */
/* ============================== */
.print-toolbar-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 10px 20px;
  background: #f3f4f6;
  border-bottom: 2px solid #ccc;
  position: sticky;
  top: 0;
  z-index: 100;
}

.btn-print {
  background: #1d4ed8;
  color: white;
  border: none;
  padding: 10px 28px;
  border-radius: 6px;
  font-size: 14px;
  cursor: pointer;
  font-weight: bold;
}

.btn-print:hover {
  background: #1e40af;
}

.btn-close {
  background: #6b7280;
  color: white;
  border: none;
  padding: 10px 20px;
  border-radius: 6px;
  font-size: 14px;
  cursor: pointer;
}

.btn-close:hover {
  background: #4b5563;
}

/* ============================== */
/* SLIP PAGE — F4 (210×330mm)     */
/* 2 columns × 3 rows = 6 slips  */
/* ============================== */
.print-area {
  padding: 10px;
}

.slip-page {
  display: grid;
  grid-template-columns: 1fr 1fr;
  grid-template-rows: 1fr 1fr 1fr;
  gap: 24px;
  width: 100%;
  min-height: 318mm;
  page-break-after: always;
  margin-bottom: 20px;
  padding: 16px;
}

.slip-page:last-child {
  page-break-after: auto;
}

/* ============================== */
/* INDIVIDUAL SLIP                */
/* ============================== */
.slip {
  border: 0.5px solid #000;
  padding: 1px;
  display: flex;
  flex-direction: column;
  font-family: Arial, sans-serif;
  font-size: 6.5px;
  color: #000;
  background: #fff;
}

.slip-empty {
  border: 0.5px solid #ccc;
}

.slip-header {
  display: flex;
  align-items: center;
  padding: 2px 3px;
  border-bottom: 0.5px solid #000;
}

.kop-left {
  margin-right: 6px;
}

.kop-logo {
  max-width: 22px;
  max-height: 22px;
  object-fit: contain;
}

.kop-main {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.kop-main.text-center {
  align-items: center;
  text-align: center;
}

.company-name {
  font-size: 7px;
  font-weight: bold;
  color: #cc0000;
}

.company-addr {
  font-size: 5px;
}

.company-contact {
  font-size: 4.5px;
  color: #444;
}

.title-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-bottom: 0.5px solid #000;
  padding: 1px 3px;
}

.title-text {
  font-size: 8px;
  font-weight: bold;
  letter-spacing: 2px;
}

.slip-num {
  border: 0.5px solid #000;
  padding: 0 4px;
  font-weight: bold;
  font-size: 7px;
}

.info-row {
  display: flex;
  border-bottom: 0.5px solid #000;
}

.info-left {
  flex: 1;
  padding: 1px 3px;
  border-right: 0.5px solid #000;
}

.info-right {
  flex: 1;
  padding: 1px 3px;
}

.info-grid {
  display: grid;
  grid-template-columns: auto auto 1fr;
  gap: 0 2px;
  line-height: 1.4;
}

.info-grid .colon {
  text-align: center;
}

.section-header {
  display: flex;
  justify-content: space-between;
  border-top: 0.5px solid #000;
  border-bottom: 0.5px solid #000;
  padding: 0.5px 3px;
  font-weight: bold;
  font-size: 6.5px;
}

.body-row {
  display: flex;
  align-items: baseline;
  padding: 0.5px 3px;
  min-height: 11px;
}

.body-row .label {
  width: 68px;
}

.body-row .rp {
  width: 12px;
  font-size: 6px;
}

.body-row .amount-box {
  min-width: 55px;
  text-align: right;
  padding: 0 2px;
}

.body-row .amount-box.green {
  background: #b8ffb8;
}

.body-row .amount-box.yellow {
  background: #ffff66;
}

.body-row .date-label {
  width: 48px;
}

.body-row .date-colon {
  width: 6px;
}

.body-row .date-value {
  flex: 1;
}

.bulan-row {
  display: flex;
  padding: 0.5px 3px;
  align-items: baseline;
  min-height: 11px;
}

.bulan-row .blabel {
  width: 36px;
}

.bulan-row .bcolon {
  width: 6px;
}

.bulan-row .dur {
  width: 12px;
  text-align: right;
}

.bulan-row .bx-sign {
  width: 8px;
  text-align: center;
}

.bulan-row .rp {
  width: 12px;
  font-size: 6px;
}

.bulan-row .rate {
  flex: 1;
}

.bulan-row .subtotal {
  margin-left: auto;
  text-align: right;
  min-width: 50px;
}

.total-section {
  border-top: 0.5px solid #000;
  margin-top: auto;
}

.pblt-row {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  padding: 0.5px 3px;
  gap: 4px;
}

.pblt-row .pblt-label {
  font-size: 6px;
}

.pblt-row .pblt-amount {
  border-bottom: 0.5px solid #000;
  min-width: 50px;
  text-align: right;
  padding-right: 1px;
}

.pblt-row .plus {
  font-size: 7px;
}

.total-row {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  padding: 0.5px 3px;
  gap: 4px;
  font-weight: bold;
}

.total-row .total-amount {
  min-width: 50px;
  text-align: right;
}

.total-terima {
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-top: 0.5px solid #000;
  border-bottom: 0.5px solid #000;
  padding: 0.5px 3px;
  font-weight: bold;
}

.signature-row {
  display: flex;
  padding: 2px 3px 1px;
  gap: 0;
  min-height: 28px;
}

.sig-col {
  flex: 1;
  text-align: center;
  padding: 0 2px;
}

.sig-col.sig-mid {
  border-left: 0.5px solid #000;
  border-right: 0.5px solid #000;
}

.sig-name {
  margin-top: 12px;
  font-weight: bold;
  font-size: 6px;
  border-top: 0.5px solid #000;
  padding-top: 1px;
}

/* ============================== */
/* PRINT MEDIA QUERY              */
/* ============================== */
@media print {
  #app {
    display: none !important;
  }

  .print-modal {
    position: static !important;
    width: 100% !important;
    height: auto !important;
    overflow: visible !important;
    padding: 0 !important;
    background: white !important;
    z-index: 1 !important;
  }

  .print-toolbar-bar {
    display: none !important;
  }

  .print-area {
    padding: 0;
  }

  .slip-page {
    margin-bottom: 0;
  }

  @page {
    size: 210mm 330mm;
    margin: 6mm;
  }
}
</style>
