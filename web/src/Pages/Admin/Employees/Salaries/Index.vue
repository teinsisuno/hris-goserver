<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { usePermissionStore } from '../../../../Stores/permission'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import Pagination from '../../../../Components/Table/Pagination.vue'
import SalaryPeriodBar from './Components/SalaryPeriodBar.vue'
import SalaryGridTable from './Components/SalaryGridTable.vue'
import PeriodBoard from './Components/PeriodBoard.vue'
import ExportEntitlementsModal from './Components/ExportEntitlementsModal.vue'
import { IconCog, IconDownload } from '../../../../Components/Icons/index.js'

/**
 * Halaman **Pengelolaan Gaji** — meja kerja penetapan HAK komponen gaji.
 *
 * Satu baris = satu karyawan, satu kolom = satu komponen, isi selnya centang.
 * Centang menyala berarti **ada baris** di `employee_salary_components` untuk
 * karyawan × komponen × periode itu — dan ada baris berarti berhak. Mematikannya
 * menghapus baris.
 *
 * Halaman ini **tidak menyimpan angka**. Nilainya ditulis di halaman
 * **Gaji Karyawan**, dan hak dari halaman inilah yang menentukan nilai mana yang
 * ikut dihitung — nilai untuk komponen yang tidak dicentang tidak terbaca.
 *
 * Halaman kedua, **Komponen Gaji**, adalah katalognya: di situ HR menambah,
 * menutup, dan mengatur parameter komponen tanpa menyentuh kode.
 *
 * Sejak `docs/00-fondasi.md` §13.1 **S18** (19 Okt 2026) halaman ini punya **dua
 * tab konten**, dan itu memang intinya: **Karyawan Periode** menjawab *siapa* yang
 * digaji periode ini, **Hak Komponen** menjawab *berhak atas apa*. Keduanya satu
 * pertanyaan yang sama, jadi keduanya tinggal di satu halaman — sebelumnya daftar
 * periode menumpang halaman Group Karyawan, padahal ia wajib menulis komponen gaji
 * sementara grup HR dilarang menyentuhnya (K10).
 *
 * Tab konten hidup di **state**, bukan di URL: `?tab=` sudah dipakai pita work base.
 * Periodenya tetap di URL (`?period=YYYY-MM`) dan itu milik `PeriodBoard`.
 */
const route = useRoute()
const router = useRouter()
const api = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

const ready = ref(false)
const loading = ref(false)
const periods = ref([])
const periodId = ref(null)
const terisi = ref(false)
const columns = ref([])
const rows = ref([])
const pagination = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })
const currentPage = ref(1)
const search = ref('')
const exportOpen = ref(false)

// Jumlah karyawan berhak per komponen, untuk **seluruh** yang cocok filter.
// Dipakai centang "semua" di header kolom; selalu ikut dari respons grid, jadi
// berganti periode / tab / pencarian tidak butuh state tambahan.
const entitledCounts = ref({})

const bulkConfirm = ref({ show: false, message: '', variant: 'primary' })
const bulkLoading = ref(false)
// Kolom & arah yang sedang menunggu konfirmasi — sengaja bukan state reaktif:
// yang tampil di dialog sudah diringkas ke `bulkConfirm`.
let pendingColumn = null
let pendingEntitled = false
// Penyelesai promise `toggleColumn` — ditepati saat dialog ditutup, supaya tabel
// tetap mengunci centang header selama dialog masih terbuka.
let resolvePending = null

// ── Tab work base ────────────────────────────────────────────────────────
// Tab aktif hidup di URL (`?tab=CODE`) supaya tautan yang dibagikan menampilkan
// hal yang sama. Daftar tab ditahan sampai work base selesai dimuat, kalau tidak
// `PageTabs` menormalkan URL ke tab kosong.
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
const activePeriod = computed(() => periods.value.find((p) => p.id === periodId.value) || null)

const canEdit = computed(() => permission.canUpdate('employee_salaries'))

// ── Tab konten: siapa (periode) vs hak apa (komponen) ────────────────────
// "Karyawan Periode" lebih dulu karena ia pertanyaan yang lebih hulu: hak komponen
// **lahir** dari penandaan di sana (S15), jadi periode yang belum diisi membuat
// grid hak memang kosong. Tab hidup di state — `?tab=` milik pita work base.
const activeContentTab = ref('periode')

const contentTabs = [
  { key: 'periode', label: 'Karyawan Periode', icon: 'bx bx-calendar-check' },
  { key: 'hak', label: 'Hak Komponen', icon: 'bx bx-check-square' },
]

const isPeriodTab = computed(() => activeContentTab.value === 'periode')

// ── Pemuatan data ────────────────────────────────────────────────────────
/** Tanggal hari ini menurut waktu setempat — bukan UTC, supaya batas periode tidak meleset sehari. */
function today() {
  const now = new Date()
  const pad = (value) => String(value).padStart(2, '0')

  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}

/**
 * Periode yang paling mungkin sedang dikerjakan.
 *
 * Dicari dari **tanggal**, bukan dari urutan: `/salary-grid/periods` mengirim
 * daftar urut terbaru dulu, jadi mengambil elemen terakhir justru membuka
 * periode paling tua — dan jumlah karyawan di situ jauh lebih sedikit, karena
 * yang belum mulai bekerja pada tanggal itu memang tidak ikut terhitung.
 *
 * Urutan cadangannya: periode yang memuat hari ini → periode terbaru yang sudah
 * mulai → periode terbaru yang ada (kalau semuanya masih di depan).
 */
function defaultPeriod() {
  const now = today()

  return periods.value.find((period) => period.start_date <= now && period.end_date >= now)
    ?? periods.value.find((period) => period.start_date <= now)
    ?? periods.value[0]
    ?? null
}

async function loadPeriods() {
  try {
    const response = await api.get('/api/v1/employees/salary-grid/periods')
    periods.value = response.data || []

    if (!periodId.value && periods.value.length) {
      periodId.value = defaultPeriod()?.id ?? periods.value[0].id
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

async function loadGrid() {
  if (!periodId.value) return

  // S15: grid adalah daftar berperiode dan `work_base_id` wajib di server.
  // Jangan memanggil sebelum tab buku aktif tersedia (watch akan memuat ulang).
  if (!activeWorkBase.value?.id) {
    rows.value = []
    columns.value = []
    entitledCounts.value = {}
    pagination.value = {}
    return
  }

  loading.value = true

  try {
    const params = new URLSearchParams()
    params.set('pay_period_id', periodId.value)
    params.set('page', currentPage.value)
    params.set('per_page', pagination.value.per_page || 25)
    params.set('work_base_id', activeWorkBase.value.id)
    if (search.value) params.set('search', search.value)

    const response = await api.get(`/api/v1/employees/salary-grid?${params}`)

    rows.value = response.data || []
    columns.value = response.columns || []
    pagination.value = response.meta || {}
    entitledCounts.value = response.entitled_counts || {}
    terisi.value = Boolean(response.terisi)
  } catch (error) {
    notification.error(error.message || 'Gagal memuat data gaji.')
    rows.value = []
    entitledCounts.value = {}
  } finally {
    loading.value = false
  }
}

/**
 * Perubahan dikirim apa adanya, lalu dikembalikan bila server menolak — supaya
 * tampilan tidak pernah berbohong tentang apa yang tersimpan.
 *
 * Halaman ini hanya mengurus **hak**: menyalakan centang berarti karyawan berhak
 * atas komponen itu di periode ini. Angkanya tidak ada di sini.
 */
async function toggleValue(row, column, entitled) {
  const previous = [...(row.entitled || [])]

  row.entitled = entitled
    ? [...previous, column.id]
    : previous.filter((id) => id !== column.id)

  try {
    await api.post('/api/v1/employees/salary-grid/toggle', {
      employee_id: row.id,
      salary_component_id: column.id,
      pay_period_id: periodId.value,
      entitled,
    })

    // Jumlah di header ikut bergerak, kalau tidak centang "semua" berbohong
    // sampai grid dimuat ulang.
    adjustCount(column.id, entitled ? 1 : -1)
  } catch (error) {
    row.entitled = previous
    notification.error(error.message || 'Gagal menyimpan perubahan.')
  }
}

/** Jaga jumlah berhak tetap di antara 0 dan jumlah karyawan yang cocok filter. */
function adjustCount(componentId, delta) {
  const total = pagination.value.total ?? 0

  entitledCounts.value = {
    ...entitledCounts.value,
    [componentId]: Math.max(0, Math.min(total, Number(entitledCounts.value[componentId] ?? 0) + delta)),
  }
}

/**
 * Aksi massal satu kolom lewat centang "semua" di header.
 *
 * Cakupannya **seluruh karyawan yang cocok filter**, bukan 25 baris yang tampil —
 * jadi selalu lewat konfirmasi yang menyebut jumlah dan konteks filternya. Ini
 * juga jalan pintas yang dicatat sebagai keputusan belum diambil di
 * `notes/pengaturan-gaji-karyawan.md` §9 ("centang massal").
 *
 * Mengembalikan promise yang baru selesai saat dialog ditutup — tabel memakainya
 * untuk menahan penanda sibuk, jadi centang header lain terkunci selama dialog
 * terbuka dan tidak ada dialog kedua yang menumpuk.
 */
function toggleColumn(column, entitled) {
  pendingColumn = column
  pendingEntitled = entitled

  const total = pagination.value.total ?? 0
  const konteks = [
    activeWorkBase.value ? `${activeWorkBase.value.code} — ${activeWorkBase.value.name}` : null,
    search.value ? `pencarian “${search.value}”` : null,
  ].filter(Boolean).join(' + ')

  bulkConfirm.value = {
    show: true,
    variant: entitled ? 'primary' : 'danger',
    message: `${entitled ? 'Nyalakan' : 'Matikan'} ${column.name} untuk ${total} karyawan`
      + (konteks ? ` pada ${konteks}` : '')
      + '? Termasuk yang tidak tampil di halaman ini.',
  }

  return new Promise((resolve) => {
    resolvePending = resolve
  })
}

function closeBulk() {
  bulkConfirm.value = { ...bulkConfirm.value, show: false }
  pendingColumn = null
  resolvePending?.()
  resolvePending = null
}

async function runBulk() {
  if (!pendingColumn) return

  const column = pendingColumn
  const entitled = pendingEntitled

  bulkLoading.value = true

  try {
    const result = await api.post('/api/v1/employees/salary-grid/bulk', {
      all_matching: true,
      salary_component_id: column.id,
      pay_period_id: periodId.value,
      work_base_id: activeWorkBase.value?.id ?? null,
      search: search.value || null,
      entitled,
    })

    applyBulk(column, entitled)
    notification.success(result.message || 'Perubahan massal tersimpan.')
    closeBulk()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan perubahan massal.')
    closeBulk()
    // Server menolak — tarik ulang supaya tampilan tidak melanjutkan tebakan.
    loadGrid()
  } finally {
    bulkLoading.value = false
  }
}

/**
 * Hasil aksi massal bisa dipastikan tanpa memuat ulang grid: seluruh karyawan
 * yang cocok filter pasti berakhir di keadaan yang sama, jadi jumlahnya menjadi
 * `total` (nyala) atau 0 (mati), dan setiap baris termuat ikut disesuaikan.
 * Ini yang menghindari kedip "Memuat data gaji…" setiap kali satu kolom dicentang.
 */
function applyBulk(column, entitled) {
  entitledCounts.value = {
    ...entitledCounts.value,
    [column.id]: entitled ? (pagination.value.total ?? 0) : 0,
  }

  for (const row of rows.value) {
    const current = [...(row.entitled || [])]
    const has = current.includes(column.id)

    if (entitled && !has) row.entitled = [...current, column.id]
    else if (!entitled && has) row.entitled = current.filter((id) => id !== column.id)
  }

  if (entitled) terisi.value = true
}

function handlePageChange(page) {
  currentPage.value = page
  loadGrid()
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    loadGrid()
  }, 400)
})

watch([periodId, () => activeWorkBase.value?.id], () => {
  currentPage.value = 1
  loadGrid()
})

onMounted(async () => {
  await Promise.all([workBase.fetch(), loadPeriods()])
  ready.value = true

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab yang sekarang
  // supaya bookmark yang beredar tidak mati (sama seperti halaman Daftar Karyawan).
  const legacy = route.query.work_base
  if (legacy && !route.query.tab) {
    router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
  }

  await loadGrid()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Pengelolaan Gaji</h1>
        <p class="ui-page-sub">
          <template v-if="isPeriodTab">
            Daftar karyawan yang mendapat gaji pada satu periode — ditandai HR, bukan
            dihitung sistem. Kandidatnya seluruh karyawan buku ini, tanpa saringan
            tanggal
            <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
          </template>
          <template v-else-if="activePeriod">
            Penetapan <strong>hak</strong> komponen gaji untuk <strong>{{ activePeriod.name }}</strong>
            <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
          </template>
          <template v-else>Penetapan hak komponen gaji per periode</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton
          v-if="!isPeriodTab && permission.can('manage payroll configs')"
          variant="primary"
          @click="router.push('/admin/employees/salaries/komponen')"
        >
          <template #icon-left><IconCog class="w-4 h-4" /></template>
          Komponen Gaji
        </BaseButton>
      </div>
    </div>

    <!-- Dua tab konten, satu halaman: "siapa" (periode) dan "hak apa" (komponen).
         Keduanya menjawab pertanyaan yang sama, jadi keduanya tinggal di sini (S18). -->
    <PageTabs v-model="activeContentTab" :tabs="contentTabs" />

    <!-- Karyawan Periode: seluruh isinya berdiri sendiri, termasuk kontrol periode
         dan kotak pencariannya — ia bekerja atas daftar yang sama. -->
    <PeriodBoard v-if="isPeriodTab" :work-base-id="activeWorkBase?.id ?? null" />

    <template v-else>
    <SalaryPeriodBar
      v-model="periodId"
      :periods="periods"
      :work-base-id="activeWorkBase?.id ?? null"
      :terisi="terisi"
      :loading="loading"
      @prepared="loadGrid"
    />

    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <input
          v-model="search"
          type="text"
          class="ui-input w-64"
          placeholder="Cari nama, kode, atau NIP…"
        />
        <span class="text-xs text-(--text-muted)">
          {{ pagination.total ?? 0 }} karyawan
        </span>
        <span class="hidden lg:inline text-xs text-(--text-soft)">
          · centang “semua” di header kolom berlaku untuk seluruh hasil filter
        </span>
        <BaseButton variant="ghost" size="sm" class="ml-auto" @click="loadGrid">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>

        <BaseButton
          v-if="permission.canView('employee_salaries')"
          variant="secondary"
          size="sm"
          @click="exportOpen = true"
        >
          <template #icon-left><IconDownload class="w-4 h-4" /></template>
          Export Hak
        </BaseButton>
      </div>

      <SalaryGridTable
        :rows="rows"
        :columns="columns"
        :loading="loading"
        :editable="canEdit"
        :toggle-value="toggleValue"
        :entitled-counts="entitledCounts"
        :total-employees="pagination.total ?? 0"
        :toggle-column="toggleColumn"
      />

      <div v-if="(pagination.total ?? 0) > 0" class="p-3 border-t border-(--border-soft)">
        <Pagination
          :current-page="pagination.current_page ?? 1"
          :total-pages="pagination.last_page ?? 1"
          :total="pagination.total ?? 0"
          :per-page="pagination.per_page ?? 25"
          @page-change="handlePageChange"
        />
      </div>
    </BaseCard>
    </template>

    <ExportEntitlementsModal
      :show="exportOpen"
      :periods="periods"
      :default-period-id="periodId"
      :work-base-id="activeWorkBase?.id ?? null"
      :work-base-label="activeWorkBase ? `${activeWorkBase.code} — ${activeWorkBase.name}` : ''"
      :default-search="search"
      @close="exportOpen = false"
    />

    <ConfirmDialog
      :show="bulkConfirm.show"
      :title="bulkConfirm.variant === 'danger' ? 'Matikan Komponen' : 'Nyalakan Komponen'"
      :message="bulkConfirm.message"
      :variant="bulkConfirm.variant"
      :confirm-text="bulkConfirm.variant === 'danger' ? 'Ya, Matikan' : 'Ya, Nyalakan'"
      :loading="bulkLoading"
      @confirm="runBulk"
      @cancel="closeBulk"
    />
  </div>
</template>
