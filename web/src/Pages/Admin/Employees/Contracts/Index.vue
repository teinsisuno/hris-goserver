<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { usePageSetting } from '../../../../composables/usePageSetting'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import ManageModal from './Components/ManageModal.vue'

/**
 * Halaman **Kontrak Kerja** — daftar lintas karyawan untuk satu work base.
 *
 * Satu baris = satu karyawan berstatus kepegawaian **Kontrak** beserta kontrak
 * terbarunya; tombol Kelola membuka riwayat kontrak orang tersebut. Karyawan yang
 * belum dibuatkan kontrak tetap tampil dengan penanda — merekalah yang perlu ditindak.
 *
 * Tab work base memakai `<PageTabs>` (bentuk A uistyle §4.10): tab menentukan isi
 * halaman, jadi letaknya di atas judul dan judulnya ikut berubah. Susunannya
 * mengikuti halaman Daftar Karyawan — tab **selalu** tampil meski instance baru
 * punya satu work base, dan tab aktif hidup di URL sebagai `?tab=CODE`
 * (tautan lama `?work_base=CODE` dialihkan, dokumen 04 §Tab per work base).
 */
const route = useRoute()
const router = useRouter()
const { get } = useApi()
const notification = useNotificationStore()
const permission = usePermissionStore()
const workBase = useWorkBaseStore()

const loading = ref(false)
const exporting = ref(false)
const rows = ref([])
const meta = ref(null)
const stats = ref({ total: 0, no_contract: 0, expiring_soon: 0, expired: 0 })
const typeOptions = ref([])
const statusOptions = ref([])

const filters = reactive({
  search: '',
  contract_type: 'pkwt',
  contract_status: '',
  page: 1,
})

const manageEmployee = ref(null)
const manageOpen = ref(false)
const expiredOpen = ref(false)
const expiredList = ref([])

/**
 * Template print Perjanjian Kerja yang bisa dicentang di pengaturan halaman.
 * Kuncinya harus sama dengan katalog di server (`contractPrintTemplates`),
 * karena endpoint cetak hanya mengenal kunci — label di sini cuma untuk HR.
 * Lebih dari satu template boleh dicentang: semuanya dicetak berurutan.
 */
const CONTRACT_PRINT_TEMPLATES = [
  {
    key: 'ungaran',
    label: 'Ungaran',
    description: 'Kop dan pasal versi Ungaran (gaji Rp. 2.940.088,-).',
  },
  {
    key: 'majalengka',
    label: 'Majalengka',
    description: 'Kop dan pasal versi Majalengka (gaji dua desimal, tambahan Pasal 7).',
  },
]

const pageSetting = usePageSetting({
  // Kunci eksplisit: nilai yang sama dipakai server saat mencetak
  // (`contractPrintPageKey` di modul employeedata). Kalau disimpulkan dari
  // nama route, mengganti nama route akan membuat panel dan server membaca
  // baris pengaturan yang berbeda.
  pageKey: 'admin.employees.contracts',
  defaults: { print_templates: ['ungaran'] },
})

// Array centang disalin setiap kali berubah: store hanya menyalin objek
// default secara dangkal, jadi menulis langsung ke `settings.print_templates`
// akan ikut mengubah nilai default dan membuat Reset tidak mengembalikan apa pun.
const checkedPrintTemplates = computed({
  get: () => pageSetting.settings.print_templates || [],
  set: (value) => pageSetting.set('print_templates', [...value]),
})

// Daftar tab diserahkan apa adanya dari store — tanpa syarat "lebih dari satu",
// supaya work base tunggal tetap punya konteks yang terbaca (sama seperti
// halaman Daftar Karyawan).
const workBaseTabs = computed(() =>
  workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
)

// Sumber kebenaran tab aktif adalah URL; `PageTabs` menormalkan URL ke tab
// pertama begitu daftar tab terisi.
const activeWorkBaseCode = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeWorkBaseCode.value))
const workBaseLabel = computed(() => {
  const item = activeWorkBase.value
  return item ? `${item.code} — ${item.name}` : ''
})

const statCards = computed(() => [
  { key: 'total', label: 'Total Karyawan Kontrak', value: stats.value.total, icon: 'bx bx-group', variant: 'primary' },
  { key: 'no_contract', label: 'Belum Ada Kontrak', value: stats.value.no_contract, icon: 'bx bx-file-blank', variant: 'neutral' },
  { key: 'expiring_soon', label: 'Akan Berakhir (15 hari)', value: stats.value.expiring_soon, icon: 'bx bx-time-five', variant: 'warning' },
  { key: 'expired', label: 'Sudah Berakhir', value: stats.value.expired, icon: 'bx bx-error-circle', variant: 'danger' },
])

const headers = [
  { key: 'name', label: 'Karyawan' },
  { key: 'nip', label: 'NIP', width: '110px' },
  { key: 'department', label: 'Bagian', width: '160px' },
  { key: 'contract_type_label', label: 'Tipe Kontrak', width: '130px' },
  { key: 'contract_number', label: 'No. Kontrak' },
  { key: 'period', label: 'Periode' },
  { key: 'contract_status', label: 'Status Kontrak', width: '150px' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '90px' },
]

function params(extra = {}) {
  const query = new URLSearchParams()
  if (activeWorkBase.value?.id) query.set('work_base_id', activeWorkBase.value.id)
  if (filters.search) query.set('search', filters.search)
  if (filters.contract_type) query.set('contract_type', filters.contract_type)
  if (filters.contract_status) query.set('contract_status', filters.contract_status)
  Object.entries(extra).forEach(([key, value]) => query.set(key, value))
  return query
}

async function fetchRows() {
  loading.value = true
  try {
    const query = params({ page: filters.page })
    const res = await get(`/api/v1/employees/contracts?${query.toString()}`)
    rows.value = res.data || []
    meta.value = res.meta || null
  } catch (e) {
    notification.addNotification(e.response?.data?.message || 'Gagal memuat daftar kontrak.', 'error')
  } finally {
    loading.value = false
  }
}

async function fetchStats() {
  try {
    const res = await get(`/api/v1/employees/contracts/stats?${params().toString()}`)
    stats.value = res.data || stats.value
  } catch {
    // Kartu statistik bukan hal kritis — kegagalannya tidak perlu mengganggu daftar.
  }
}

/** Modal peringatan berisi kontrak yang sudah lewat tanggal berakhir. */
async function fetchExpired() {
  try {
    const res = await get(`/api/v1/employees/contracts/expired?${params({ contract_type: '', overdue_days: 7 }).toString()}`)
    expiredList.value = res.data || []
    expiredOpen.value = expiredList.value.length > 0
  } catch {
    expiredList.value = []
  }
}

function reload() {
  filters.page = 1
  fetchRows()
  fetchStats()
  fetchExpired()
}

function openManage(row) {
  manageEmployee.value = row
  manageOpen.value = true
}

async function exportData() {
  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/employees/contracts/export?${params().toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })

    if (!res.ok) throw new Error('Gagal export')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url

    const disposition = res.headers.get('Content-Disposition') || ''
    const nama = disposition.match(/filename="?([^"]+)"?/)?.[1]
    link.download = nama || `kontrak-kerja-${new Date().toISOString().slice(0, 10)}.xlsx`

    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch {
    notification.addNotification('Gagal mengunduh berkas kontrak.', 'error')
  } finally {
    exporting.value = false
  }
}

/** Sisa hari kontrak terbaru; null berarti kontraknya tanpa batas waktu. */
function daysLeft(row) {
  return row.latest_contract?.days_left ?? null
}

function daysBadgeVariant(days) {
  if (days < 0) return 'danger'
  if (days <= 15) return 'warning'
  return 'success'
}

watch(() => filters.contract_type, () => reload())
watch(() => filters.contract_status, () => reload())

let searchTimer = null
watch(
  () => filters.search,
  () => {
    clearTimeout(searchTimer)
    searchTimer = setTimeout(reload, 350)
  }
)

// Pindah tab = memuat ulang data work base yang baru.
watch(activeWorkBaseCode, () => reload())

onMounted(async () => {
  await workBase.fetch()

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab yang sekarang
  // supaya bookmark yang beredar tidak mati (sama seperti halaman Daftar Karyawan).
  const legacy = route.query.work_base
  if (legacy && !route.query.tab) {
    router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
  }

  const [types, statuses] = await Promise.all([
    get('/api/v1/konstanta/options?grup=contract_type').catch(() => ({ data: [] })),
    get('/api/v1/konstanta/options?grup=contract_status').catch(() => ({ data: [] })),
  ])

  // PKWTT bukan urusan halaman ini — karyawan tetap tidak punya kontrak berjangka.
  typeOptions.value = (types.data || []).filter((option) => option.value !== 'pkwtt')
  statusOptions.value = statuses.data || []

  reload()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab menentukan isi halaman, jadi letaknya di atas judul (uistyle §4.10 bentuk A). -->
    <PageTabs :tabs="workBaseTabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Kontrak Kerja</h1>
        <p class="ui-page-sub">
          Kontrak karyawan berstatus Kontrak{{ workBaseLabel ? ` di ${workBaseLabel}` : '' }}
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton
          v-if="pageSetting.canRead"
          variant="secondary"
          title="Pengaturan halaman: template print kontrak"
          @click="pageSetting.open()"
        >
          <template #icon-left><i class="bx bx-cog"></i></template>
          Pengaturan
        </BaseButton>
        <BaseButton
          v-if="permission.canCreate('employee_contracts')"
          variant="secondary"
          @click="router.push('/admin/employees/contracts/import')"
        >
          <template #icon-left><i class="bx bx-upload"></i></template>
          Import Kontrak
        </BaseButton>
        <BaseButton
          v-if="permission.canView('employee_contracts')"
          variant="secondary"
          :loading="exporting"
          @click="exportData"
        >
          <template #icon-left><i class="bx bx-download"></i></template>
          Export
        </BaseButton>
      </div>
    </div>

    <!-- Kartu statistik ringkas -->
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

    <!-- Daftar kontrak: pita toolbar + tabel di dalam satu kartu (uistyle §4.5.1) -->
    <BaseCard padding="p-0">
      <div class="p-3 border-b border-(--border-soft) flex flex-wrap items-center gap-3">
        <div class="relative flex-1 min-w-[220px]">
          <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
          <input
            v-model="filters.search"
            type="search"
            class="ui-input ui-input-icon"
            placeholder="Cari nama, NIP, atau nomor kontrak…"
          />
        </div>

        <select v-model="filters.contract_type" class="ui-select w-auto min-w-[150px]">
          <option value="">Semua Tipe</option>
          <option v-for="option in typeOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>

        <select v-model="filters.contract_status" class="ui-select w-auto min-w-[160px]">
          <option value="">Semua Status</option>
          <option v-for="option in statusOptions" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>

      </div>

      <DataTable
        :headers="headers"
        :items="rows"
        :loading="loading"
        :pagination="meta"
        empty-text="Belum ada karyawan kontrak di work base ini"
        @page-change="(page) => { filters.page = page; fetchRows() }"
      >
        <template #item.name="{ item }">
          <div class="flex items-center gap-2">
            <div class="w-8 h-8 rounded-full bg-(--bg-elevated) flex items-center justify-center shrink-0 overflow-hidden">
              <img v-if="item.photo_url" :src="item.photo_url" class="w-full h-full object-cover" :alt="item.name" />
              <i v-else class="bx bx-user text-(--text-muted)"></i>
            </div>
            <span class="font-medium text-(--text-main)">{{ item.name }}</span>
          </div>
        </template>

        <template #item.department="{ item }">
          {{ item.department?.name || '—' }}
        </template>

        <template #item.contract_type_label="{ item }">
          <Badge :variant="item.contract_type_warna || 'neutral'">
            {{ item.contract_type_label || '—' }}
          </Badge>
        </template>

        <template #item.contract_number="{ item }">
          <!-- Karyawan tanpa kontrak tetap tampil supaya HR tahu siapa yang perlu ditindak. -->
          <span v-if="item.latest_contract" class="text-(--text-main)">
            {{ item.latest_contract.contract_number }}
          </span>
          <span v-else class="text-(--text-soft) italic text-sm">Belum ada kontrak</span>
        </template>

        <template #item.period="{ item }">
          <div v-if="item.latest_contract" class="flex items-center gap-2">
            <span class="text-sm text-(--text-main)">
              {{ item.latest_contract.start_date || '—' }} –
              {{ item.latest_contract.end_date || 'tanpa batas' }}
            </span>
            <Badge v-if="daysLeft(item) !== null" :variant="daysBadgeVariant(daysLeft(item))">
              {{ daysLeft(item) < 0 ? `Lewat ${Math.abs(daysLeft(item))} hari` : `${daysLeft(item)} hari` }}
            </Badge>
          </div>
          <span v-else class="text-(--text-soft) italic text-sm">—</span>
        </template>

        <template #item.contract_status="{ item }">
          <Badge v-if="item.latest_contract" :variant="item.latest_contract.status_warna || 'neutral'">
            {{ item.latest_contract.status_label || '—' }}
          </Badge>
          <Badge v-else variant="danger">Belum Dibuat</Badge>
        </template>

        <template #item.actions="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button class="ui-row-action ui-row-action-primary" title="Kelola kontrak" @click="openManage(item)">
              <i class="bx bx-folder-open"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <ManageModal
      :show="manageOpen"
      :employee="manageEmployee"
      @close="manageOpen = false"
      @changed="reload"
    />

    <!-- Kontrak yang sudah lewat tanggal berakhir diperingatkan begitu halaman dibuka. -->
    <BaseModal :show="expiredOpen" size="lg" title="Kontrak Sudah Berakhir" @close="expiredOpen = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          {{ expiredList.length }} kontrak sudah melewati tanggal berakhir lebih dari 7 hari
          dan riwayat kerjanya masih terbuka — perlu ditindak.
        </p>

        <div class="overflow-x-auto rounded-md border border-(--border-soft)">
          <table class="ui-table">
            <thead>
              <tr>
                <th>Karyawan</th>
                <th>No. Kontrak</th>
                <th>Berakhir</th>
                <th>Lewat</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="contract in expiredList" :key="contract.id">
                <td class="font-medium text-(--text-main)">{{ contract.employee?.name || '—' }}</td>
                <td>{{ contract.contract_number }}</td>
                <td>{{ contract.end_date }}</td>
                <td>
                  <Badge variant="danger">{{ Math.abs(contract.days_left) }} hari</Badge>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="flex justify-end">
          <BaseButton variant="secondary" @click="expiredOpen = false">Tutup</BaseButton>
        </div>
      </div>
    </BaseModal>

    <!-- Panel pengaturan halaman ini (masuk ke offcanvas kanan): template
         Perjanjian Kerja mana yang dipakai saat mencetak. Nilainya dibaca
         server pada page_key admin.employees.contracts. -->
    <Teleport to="#page-setting-panel">
      <div class="space-y-4">
        <div>
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted) mb-1">
            Template Print Kontrak
          </p>
          <p class="text-xs text-(--text-muted) mb-2">
            Centang template yang dipergunakan saat mencetak Perjanjian Kerja. Bila lebih dari
            satu dicentang, semuanya dicetak berurutan — satu template satu halaman.
          </p>

          <div class="space-y-2">
            <label
              v-for="template in CONTRACT_PRINT_TEMPLATES"
              :key="template.key"
              class="flex items-start gap-2 px-3 py-2 rounded-md bg-(--bg-elevated) border border-(--border-soft)"
              :class="pageSetting.canManage ? 'cursor-pointer' : 'cursor-not-allowed'"
            >
              <input
                v-model="checkedPrintTemplates"
                type="checkbox"
                :value="template.key"
                :disabled="!pageSetting.canManage"
                class="mt-0.5 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
              />
              <span class="min-w-0">
                <span class="block text-sm text-(--text-main)">{{ template.label }}</span>
                <span class="block text-xs text-(--text-muted)">{{ template.description }}</span>
              </span>
            </label>
          </div>

          <p v-if="!pageSetting.settings.print_templates?.length" class="ui-help mt-2">
            Tidak ada yang dicentang — cetak memakai template Ungaran.
          </p>
        </div>
      </div>
    </Teleport>
  </div>
</template>
