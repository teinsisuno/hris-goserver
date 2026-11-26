<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { useWorkBaseStore } from '@/Stores/workBase'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import PageTabs from '@/Components/PageTabs.vue'
import DataTable from '@/Components/Table/DataTable.vue'
import Dropdown from '@/Components/Dropdown.vue'

/**
 * **Hasil Audit Kehadiran** — daftar baris kehadiran yang belum lengkap setelah
 * Audit Kehadiran dijalankan, beserta jalur perbaikannya.
 *
 * Sumber data utama halaman ini adalah `GET /attendance/audit/{id}/results`:
 * daftar baris (tanpa yang terkunci, tanpa yang sudah `lengkap`) **dan** `stats`
 * untuk kartu ringkasan. Endpoint `status` hanya dipakai untuk menampilkan
 * lingkup audit (buku & rentang tanggal) dan pesan progres — angka kartu tidak
 * pernah diambil dari sana supaya `total` dan hitungan review konsisten.
 *
 * Baris diperbaiki langsung di tabel (pola Manual Sync): kontrol selalu terlihat,
 * satu Save per baris, dan Simpan Perubahan hanya mengirim baris yang berubah.
 * Baris dapat berubah menjadi `lengkap`; server yang menghitung ulang review
 * (aturan audit) kecuali HR memilih override eksplisit. Karena itu setelah
 * Simpan halaman **memuat ulang** daftar — baris yang sudah lengkap hilang.
 *
 * Sesi audit disimpan di Cache. Bila kedaluwarsa, `results` membalas 422 karena
 * parameter fallback (work_base + rentang) tidak dikirim halaman ini; itulah
 * tanda untuk menampilkan state "Sesi audit kedaluwarsa".
 */
const route = useRoute()
const router = useRouter()
const { get, post } = useApi()
const notification = useNotification()
const workBase = useWorkBaseStore()

const PER_PAGE = 50

// ── Pita work base ───────────────────────────────────────────────────────
// Pola yang sama dengan Sync Kehadiran: tab aktif hidup di alamat (`?tab=CODE`).
// Tab di sini adalah navigasi buku kerja; lingkup hasil audit tetap mengikuti
// sesi audit (`?audit=ID`), bukan tab yang sedang dibuka.
const ready = ref(false)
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

// ── Sesi audit dari URL ──────────────────────────────────────────────────
const auditId = computed(() => {
  const raw = route.query.audit
  const value = Array.isArray(raw) ? raw[0] : raw

  return value ? String(value) : null
})

// ── State ────────────────────────────────────────────────────────────────
const statusInfo = ref(null)
const rows = ref([])
const stats = ref(null)
const pagination = ref({ current_page: 1, last_page: 1, per_page: PER_PAGE, total: 0 })
const page = ref(1)
const loading = ref(false)
const expired = ref(false)
const reviewFilter = ref('')
const search = ref('')
// Filter tanggal di dalam rentang audit. Nilai awalnya diisi dari lingkup
// audit (`status.scope`) setelah `status` dimuat.
const startDate = ref('')
const endDate = ref('')
// Saat nilai tanggal diisi otomatis dari lingkup, watcher tidak boleh memicu
// permintaan tambahan.
let hydratingDates = false

// Nomor urut permintaan hasil: respons lama yang datang terlambat dibuang,
// sehingga tidak menimpa halaman/filter yang lebih baru.
let resultsRequestSeq = 0

const leaveTypeOptions = ref([])

// ── Form inline per baris ────────────────────────────────────────────────
// Pola Manual Sync: kontrol selalu terlihat di tabel, tanpa modal. Satu map
// `rowForms` menyimpan draft per id baris; `initial` adalah snapshot server
// untuk menghitung baris yang benar-benar berubah.
const rowForms = ref({})
const bulkSaving = ref(false)
const saveBanner = ref(null)

// ── Aksi lengkapi massal ─────────────────────────────────────────────────
// Empat aturan dinilai di server; halaman hanya menampilkan jumlah dan
// mengirim aksi. Dropdown memuat pratinjau saat dibuka.
const BULK_ACTIONS = [
  {
    action: 'tidak_lengkap',
    label: 'Tidak Lengkap',
    description: 'Isi jam yang kosong dari jadwal (check-in/check-out), lalu review dihitung ulang.',
  },
  {
    action: 'perhatian',
    label: 'Perhatian',
    description: 'Absen di hari kerja (bukan Minggu, libur, izin, atau cuti) dijadikan lengkap.',
  },
  {
    action: 'over_hour',
    label: 'Over Hour',
    description: 'Review Over Hour dengan durasi di bawah 15 jam dijadikan lengkap.',
  },
  {
    action: 'under_hour',
    label: 'Under Hour',
    description: 'Review Under Hour dengan durasi di atas 6 jam dijadikan lengkap.',
  },
]

const bulkState = ref({})

function bulkFor(action) {
  return bulkState.value[action] || {}
}

function setBulkState(action, patch) {
  bulkState.value = {
    ...bulkState.value,
    [action]: { ...(bulkState.value[action] || {}), ...patch },
  }
}

const lastPage = computed(() => Math.max(1, pagination.value.last_page ?? 1))
const totalRows = computed(() => pagination.value.total ?? 0)

// ── Label & badge (token `ui-badge`, tanpa warna Tailwind) ───────────────
const BASE_STATUSES = [
  { value: 'hadir', label: 'Hadir' },
  { value: 'lembur', label: 'Lembur' },
  { value: 'absent', label: 'Absen' },
  { value: 'libur', label: 'Libur' },
  { value: 'off', label: 'Off' },
]

const REVIEW_LABELS = {
  cek: 'Cek',
  perhatian: 'Perhatian',
  lengkap: 'Lengkap',
  tidak_lengkap: 'Tidak Lengkap',
  under_hour: 'Under Hour',
  over_hour: 'Over Hour',
}

const REVIEW_VARIANTS = {
  cek: 'ui-badge-warning',
  perhatian: 'ui-badge-danger',
  lengkap: 'ui-badge-success',
  tidak_lengkap: 'ui-badge-warning',
  under_hour: 'ui-badge-warning',
  over_hour: 'ui-badge-danger',
  csf: 'ui-badge-primary',
}

const reviewBadgeClass = (status) => REVIEW_VARIANTS[status] || 'ui-badge-neutral'
const reviewLabel = (row) => row.review_status_label || REVIEW_LABELS[row.review_status] || row.review_status || '—'

// `lengkap` tidak ditawarkan sebagai filter: endpoint results tidak pernah
// mengembalikan baris lengkap, jadi filternya akan selalu kosong. `csf` bisa
// muncul di daftar (tidak termasuk hitungan kartu) sehingga tetap disediakan.
const reviewFilterOptions = [
  ...Object.entries(REVIEW_LABELS)
    .filter(([value]) => value !== 'lengkap')
    .map(([value, label]) => ({ value, label })),
  { value: 'csf', label: 'CSF' },
]

// Override review per baris — dikosongkan berarti "Otomatis" (server hitung ulang).
const reviewOverrideOptions = Object.entries(REVIEW_LABELS).map(([value, label]) => ({ value, label }))

// Status baris yang tidak dikenal (mis. jenis cuti nonaktif) tetap bisa dipertahankan.
function extraStatusFor(row) {
  const current = rowForms.value[row.id]?.status
  if (!current) return null

  const known = [
    ...BASE_STATUSES.map((choice) => choice.value),
    ...leaveTypeOptions.value.map((type) => type.code),
  ]
  if (known.includes(current)) return null

  return { value: current, label: row.status_label || current }
}

// ── Draft inline: snapshot, sinkronisasi, dan deteksi perubahan ──────────
function snapshotRow(row) {
  return {
    checkIn: timeFrom(row.check_in),
    checkOut: timeFrom(row.check_out),
    status: row.status || 'hadir',
    notes: row.notes || '',
  }
}

function buildRowForm(row) {
  const initial = snapshotRow(row)

  return {
    checkIn: initial.checkIn,
    checkOut: initial.checkOut,
    status: initial.status,
    // Kosong = Otomatis; server menghitung ulang review saat disimpan.
    reviewStatus: '',
    notes: initial.notes,
    initial,
    saving: false,
    error: '',
  }
}

function syncRowForms(items) {
  const next = {}
  for (const row of items) {
    next[row.id] = buildRowForm(row)
  }
  rowForms.value = next
}

function isRowDirty(row) {
  const draft = rowForms.value[row.id]
  if (!draft) return false

  return draft.reviewStatus !== ''
    || draft.checkIn !== draft.initial.checkIn
    || draft.checkOut !== draft.initial.checkOut
    || draft.status !== draft.initial.status
    || (draft.notes ?? '') !== (draft.initial.notes ?? '')
}

const dirtyRows = computed(() => rows.value.filter((row) => isRowDirty(row)))

// ── Kartu ringkasan — seluruhnya dari `results.stats` ───────────────────
const statCards = computed(() => {
  const value = stats.value

  return [
    { key: 'total', label: 'Total', value: value?.total, tone: 'text-(--text-main)' },
    { key: 'lengkap', label: 'Lengkap', value: value?.lengkap, tone: 'text-(--success)' },
    { key: 'perhatian', label: 'Perhatian', value: value?.perhatian, tone: 'text-(--danger)' },
    { key: 'tidak_lengkap', label: 'Tidak Lengkap', value: value?.tidak_lengkap, tone: 'text-(--warning)' },
    { key: 'under_hour', label: 'Under Hour', value: value?.under_hour, tone: 'text-(--warning)' },
    { key: 'over_hour', label: 'Over Hour', value: value?.over_hour, tone: 'text-(--danger)' },
    { key: 'cek', label: 'Cek', value: value?.cek, tone: 'text-(--info)' },
    { key: 'locked', label: 'Terkunci', value: value?.locked, tone: 'text-(--text-muted)' },
  ]
})

// Daftar ter-paginasi di server; pengurutan bawaan DataTable hanya menyortir
// satu halaman, jadi seluruh kolom dimatikan pengurutannya.
const headers = [
  { key: 'name', label: 'Nama / NIP', sortable: false },
  { key: 'date', label: 'Tanggal', sortable: false, width: '150px' },
  { key: 'check_in', label: 'Check In', sortable: false, width: '108px' },
  { key: 'check_out', label: 'Check Out', sortable: false, width: '108px' },
  { key: 'status', label: 'Status', sortable: false, width: '132px' },
  { key: 'review', label: 'Review', sortable: false, width: '150px' },
  { key: 'catatan', label: 'Catatan', sortable: false, width: '180px' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '104px' },
]

// ── Lingkup audit (dari `status`, hanya untuk keterangan) ────────────────
const auditScope = computed(() => statusInfo.value?.scope ?? null)

const auditRange = computed(() => {
  const scope = auditScope.value
  if (!scope?.start_date || !scope?.end_date) return ''

  return `${formatShortDate(scope.start_date)} – ${formatShortDate(scope.end_date)}`
})

const auditWorkBase = computed(() => {
  const scope = auditScope.value
  if (!scope?.work_base_id) return null

  return workBase.items.find((item) => Number(item.id) === Number(scope.work_base_id)) ?? null
})

const auditRunning = computed(() =>
  ['queued', 'running', 'processing'].includes(statusInfo.value?.status),
)

/**
 * Ringkasan penyelesaian audit dari payload `status` (dari job). Halaman ini
 * satu-satunya tempat pesan `N baris gagal` / `N karyawan di luar lingkup` /
 * `N terkunci dilewati` bisa dibaca HR — Sync Kehadiran langsung pindah halaman.
 * Tidak ditampilkan selama audit masih berjalan atau payload tidak ada.
 */
const auditSummary = computed(() => {
  const info = statusInfo.value
  if (!info || info.status !== 'completed') return null

  const raw = info.stats || {}
  const toCount = (value) => {
    const count = Number(value)
    return Number.isFinite(count) && count > 0 ? count : 0
  }

  const processed = toCount(raw.processed ?? info.processed)
  const failed = toCount(raw.failed)
  const locked = toCount(raw.locked)
  const outOfScope = toCount(raw.out_of_scope)
  const message = String(info.message || '').trim()

  if (!message && !processed && !failed && !locked && !outOfScope) return null

  return {
    message,
    processed,
    failed,
    locked,
    outOfScope,
    alert: failed > 0 || outOfScope > 0 || info.success === false,
  }
})

// ── Format ───────────────────────────────────────────────────────────────
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
const DAYS = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']

/** Tanggal ISO (`Y-m-d`, boleh berawalan datetime) → `{ y, m, d }` komponen lokal. */
function dateParts(value) {
  if (!value) return null
  const iso = String(value).split('T')[0]
  const [y, m, d] = iso.split('-').map(Number)
  if (!Number.isFinite(y) || !Number.isFinite(m) || !Number.isFinite(d)) return null

  return { y, m, d }
}

function formatDate(value) {
  const parts = dateParts(value)
  if (!parts) return '—'
  const date = new Date(parts.y, parts.m - 1, parts.d)

  return `${DAYS[date.getDay()]}, ${parts.d} ${MONTHS[parts.m - 1]} ${parts.y}`
}

function formatShortDate(value) {
  const parts = dateParts(value)
  if (!parts) return ''

  return `${parts.d} ${MONTHS[parts.m - 1]} ${parts.y}`
}

/** Jam dari API bisa `HH:MM:SS` atau ISO datetime — tabel butuh `HH:MM`. */
function timeFrom(value) {
  if (!value) return ''
  const str = String(value)
  const part = str.includes('T') ? str.split('T')[1] : str

  return part.substring(0, 5)
}

// ── Pemuatan data ────────────────────────────────────────────────────────
async function loadLeaveTypes() {
  try {
    const response = await get('/api/v1/leave/types?active_only=1')
    const list = Array.isArray(response.data) ? response.data : (response.data?.data || [])
    leaveTypeOptions.value = list.map((type) => ({
      code: String(type.code || '').toLowerCase(),
      name: type.name || type.code,
    })).filter((type) => type.code)
  } catch {
    leaveTypeOptions.value = []
  }
}

async function loadStatus() {
  if (!auditId.value) return

  try {
    statusInfo.value = await get(`/api/v1/attendance/audit/${auditId.value}`)
    syncTabToAuditScope()
    await hydrateAuditDates()
  } catch {
    // Scope hanya keterangan; kegagalan di sini tidak menghalangi daftar hasil.
    statusInfo.value = null
  }
}

/**
 * Isi filter tanggal dari lingkup audit pada pemuatan pertama. Setelah HR
 * mengubahnya sendiri, nilai itu dibiarkan (tidak ditimpa Muat Ulang).
 */
async function hydrateAuditDates() {
  const scope = statusInfo.value?.scope
  if (!scope?.start_date || !scope?.end_date) return
  if (startDate.value || endDate.value) return

  hydratingDates = true
  startDate.value = scope.start_date
  endDate.value = scope.end_date
  // Biarkan watcher jalan lebih dulu, lalu lepas penanda.
  await nextTick()
  hydratingDates = false
}

/**
 * Pita work base harus menunjuk buku yang **diaudit**, bukan tab pertama di
 * daftar. `PageTabs` menormalkan URL ke tab pertama; setelah `status` memuat
 * lingkup, URL dikoreksi ke `scope.work_base_id` supaya pita dan data tidak
 * menunjuk buku yang berbeda.
 */
function syncTabToAuditScope() {
  const workBaseId = statusInfo.value?.scope?.work_base_id
  if (!workBaseId) return

  const code = workBase.items.find((item) => Number(item.id) === Number(workBaseId))?.code
  if (!code) return

  const current = Array.isArray(route.query.tab) ? route.query.tab[0] : route.query.tab
  if (current === code) return

  router.replace({ query: { ...route.query, tab: code } })
}

/**
 * Muat satu halaman hasil. Mengembalikan `true` bila daftar berhasil dimuat dan
 * `false` bila gagal / sesi kedaluwarsa — dipakai pemanggil (Simpan) untuk
 * memutuskan apakah pesan sukses boleh ditampilkan.
 */
async function loadResults() {
  if (!auditId.value) return false

  const seq = ++resultsRequestSeq
  loading.value = true

  try {
    const params = new URLSearchParams({
      page: String(page.value),
      per_page: String(PER_PAGE),
    })
    if (reviewFilter.value) params.set('review_status', reviewFilter.value)
    if (search.value.trim()) params.set('search', search.value.trim())
    if (startDate.value) params.set('start_date', startDate.value)
    if (endDate.value) params.set('end_date', endDate.value)

    const response = await get(`/api/v1/attendance/audit/${auditId.value}/results?${params}`)

    // Respons yang lebih lambat tidak boleh menimpa permintaan yang lebih baru.
    if (seq !== resultsRequestSeq) return false

    const paginator = response.data || {}

    rows.value = Array.isArray(paginator.data) ? paginator.data : []
    // Draft inline selalu dimulai dari nilai server; baris yang hilang (mis.
    // sudah menjadi lengkap) ikut dibuang.
    syncRowForms(rows.value)
    pagination.value = {
      current_page: paginator.current_page ?? page.value,
      last_page: paginator.last_page ?? 1,
      per_page: paginator.per_page ?? PER_PAGE,
      total: paginator.total ?? 0,
    }
    stats.value = response.stats || null
    expired.value = false

    // Halaman bisa melewati batas setelah baris terakhirnya menjadi lengkap.
    if (rows.value.length === 0 && totalRows.value > 0 && page.value > lastPage.value) {
      page.value = lastPage.value
      return await loadResults()
    }

    return true
  } catch (error) {
    if (seq !== resultsRequestSeq) return false

    if (error.response?.status === 422) {
      // Cache audit hilang & parameter fallback tidak tersedia → sesi kedaluwarsa.
      expired.value = true
      rows.value = []
      rowForms.value = {}
      stats.value = null
      pagination.value = { current_page: 1, last_page: 1, per_page: PER_PAGE, total: 0 }
      return false
    }

    notification.error(error.message || 'Gagal memuat hasil audit.')
    return false
  } finally {
    if (seq === resultsRequestSeq) loading.value = false
  }
}

async function bootstrap() {
  if (!auditId.value) return

  await Promise.all([loadStatus(), loadResults()])
}

async function refresh() {
  if (!auditId.value) return

  await Promise.all([loadStatus(), loadResults()])
}

function goToPage(next) {
  if (next < 1 || next > lastPage.value || loading.value) return

  page.value = next
  loadResults()
}

// ── Simpan inline ────────────────────────────────────────────────────────
function buildRecord(row, draft) {
  const record = {
    id: row.id,
    // String kosong (bukan null) supaya server benar-benar mengosongkan jam:
    // service memakai `isset()`, dan `isset(null)` bernilai false.
    check_in: draft.checkIn,
    check_out: draft.checkOut,
    status: draft.status,
    notes: draft.notes ?? '',
  }

  // Override hanya dikirim bila dipilih; kosong = biarkan server menghitung.
  if (draft.reviewStatus) record.review_status = draft.reviewStatus

  return record
}

function saveErrorFrom(response) {
  const result = response.data || {}

  if (Array.isArray(result.errors) && result.errors.length) {
    return result.errors.join(' ')
  }

  if ((result.updated ?? 0) + (result.created ?? 0) === 0) {
    return 'Record tidak diperbarui. Muat ulang halaman lalu coba lagi.'
  }

  return ''
}

async function reloadAfterSave(message) {
  const [listLoaded] = await Promise.all([loadResults(), loadStatus()])

  if (listLoaded) {
    notification.success(message)
  } else {
    notification.warning('Record tersimpan, tetapi daftar gagal dimuat ulang.')
  }
}

async function saveRow(row) {
  const draft = rowForms.value[row.id]
  if (!draft || draft.saving || bulkSaving.value || !isRowDirty(row)) return

  draft.saving = true
  draft.error = ''
  saveBanner.value = null

  try {
    const response = await post('/api/v1/attendance/prepare/lengkapi', {
      records: [buildRecord(row, draft)],
    })
    const error = saveErrorFrom(response)

    if (error) {
      draft.error = error
      return
    }

    draft.saving = false
    await reloadAfterSave(response.message || 'Record kehadiran diperbarui.')
  } catch (error) {
    draft.error = error.message || 'Gagal menyimpan perbaikan.'
  } finally {
    draft.saving = false
  }
}

async function saveDirty() {
  const targets = dirtyRows.value
  if (targets.length === 0 || bulkSaving.value) return
  if (!confirm(`Simpan ${targets.length} record yang berubah?`)) return

  bulkSaving.value = true
  saveBanner.value = null

  try {
    const records = targets.map((row) => buildRecord(row, rowForms.value[row.id]))
    const response = await post('/api/v1/attendance/prepare/lengkapi', { records })
    const error = saveErrorFrom(response)

    if (error) {
      saveBanner.value = { success: false, message: error }
      return
    }

    await reloadAfterSave(response.message || 'Perubahan tersimpan.')
  } catch (error) {
    saveBanner.value = { success: false, message: error.message || 'Gagal menyimpan perubahan.' }
  } finally {
    bulkSaving.value = false
  }
}

// ── Aksi lengkapi massal ─────────────────────────────────────────────────
function bulkFilterParams(action) {
  const params = new URLSearchParams({ action })
  if (startDate.value) params.set('start_date', startDate.value)
  if (endDate.value) params.set('end_date', endDate.value)
  return params
}

async function loadBulkPreview(action) {
  if (!auditId.value || expired.value) return
  if (bulkFor(action).loading) return

  setBulkState(action, { loading: true, applying: false, error: '' })

  try {
    const params = bulkFilterParams(action)
    const response = await get(`/api/v1/attendance/audit/${auditId.value}/bulk/preview?${params}`)
    setBulkState(action, { loading: false, matched: Number(response.matched) || 0 })
  } catch (error) {
    setBulkState(action, { loading: false, matched: null, error: error.message || 'Gagal menghitung baris.' })
  }
}

async function applyBulk(item, close) {
  const state = bulkFor(item.action)
  if (!state.matched || state.applying) return
  if (!confirm(`Terapkan Lengkapi ${item.label} ke ${state.matched} baris?`)) return

  setBulkState(item.action, { applying: true, error: '' })

  try {
    const body = { action: item.action }
    if (startDate.value) body.start_date = startDate.value
    if (endDate.value) body.end_date = endDate.value

    const response = await post(`/api/v1/attendance/audit/${auditId.value}/bulk`, body)
    const [listLoaded] = await Promise.all([loadResults(), loadStatus()])

    bulkState.value = { ...bulkState.value, [item.action]: { loading: false, applying: false, matched: null, error: '' } }
    if (close) close()

    if (listLoaded) notification.success(response.message || `Lengkapi ${item.label} selesai.`)
    else notification.warning('Perubahan tersimpan, tetapi daftar gagal dimuat ulang.')
  } catch (error) {
    setBulkState(item.action, { applying: false, error: error.message || 'Gagal menerapkan.' })
  }
}

function goToSync() {
  const query = {}
  if (activeKey.value) query.tab = activeKey.value

  router.push({ name: 'attendance.sync', query })
}

// ── Watchers & init ──────────────────────────────────────────────────────
let searchTimer = null

watch(search, () => {
  if (!auditId.value || expired.value) return

  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    page.value = 1
    loadResults()
  }, 400)
})

watch(reviewFilter, () => {
  if (!auditId.value || expired.value) return

  page.value = 1
  loadResults()
})

watch([startDate, endDate], () => {
  if (hydratingDates || !auditId.value || expired.value) return

  page.value = 1
  bulkState.value = {}
  loadResults()
})

watch(auditId, (value) => {
  clearTimeout(searchTimer)
  // Permintaan lama untuk sesi sebelumnya tidak boleh menimpa state sesi baru.
  resultsRequestSeq++
  page.value = 1
  statusInfo.value = null
  expired.value = false
  rows.value = []
  rowForms.value = {}
  bulkState.value = {}
  stats.value = null
  startDate.value = ''
  endDate.value = ''
  pagination.value = { current_page: 1, last_page: 1, per_page: PER_PAGE, total: 0 }

  if (value) bootstrap()
})

onMounted(async () => {
  await Promise.all([workBase.fetch(), loadLeaveTypes()])
  ready.value = true
  await bootstrap()
})
</script>

<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Hasil Audit Kehadiran</h1>
        <p class="ui-page-sub">
          Baris kehadiran yang belum lengkap setelah audit, siap diperbaiki.
          <template v-if="auditRange"> · Rentang {{ auditRange }}</template>
          <template v-if="auditWorkBase"> · {{ auditWorkBase.code }} — {{ auditWorkBase.name }}</template>
        </p>
      </div>

      <div v-if="auditId" class="ui-toolbar">
        <BaseButton variant="secondary" :loading="loading" @click="refresh">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat Ulang
        </BaseButton>
      </div>
    </div>

    <!-- Tidak ada sesi audit di alamat halaman -->
    <BaseCard v-if="!auditId">
      <div class="ui-empty">
        <i class="bx bx-shield-quarter"></i>
        <p>Buka halaman ini dari Sync Kehadiran setelah menjalankan Audit Kehadiran</p>
        <BaseButton variant="primary" size="sm" @click="goToSync">
          Ke Sync Kehadiran
        </BaseButton>
      </div>
    </BaseCard>

    <!-- Cache audit hilang & lingkup tidak bisa dibentuk ulang -->
    <BaseCard v-else-if="expired">
      <div class="ui-empty">
        <i class="bx bx-time-five"></i>
        <p>Sesi audit kedaluwarsa — jalankan Audit Kehadiran lagi</p>
        <BaseButton variant="primary" size="sm" @click="goToSync">
          Kembali ke Sync Kehadiran
        </BaseButton>
      </div>
    </BaseCard>

    <template v-else>
      <!-- Aksi massal: hitung di server, tampilkan pratinjau saat dropdown dibuka. -->
      <div v-if="auditId" class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-medium text-(--text-muted)">Lengkapi:</span>

        <Dropdown
          v-for="item in BULK_ACTIONS"
          :key="item.action"
          width="w-80"
          @open="loadBulkPreview(item.action)"
        >
          <template #trigger>
            <BaseButton variant="secondary" size="xs" :disabled="auditRunning">
              <template #icon-left><i class="bx bx-check-double text-sm"></i></template>
              Lengkapi {{ item.label }}
            </BaseButton>
          </template>

          <template #content="{ close }">
            <div class="px-3 py-2 space-y-2">
              <p class="text-sm font-semibold text-(--text-main)">Lengkapi {{ item.label }}</p>
              <p class="text-xs text-(--text-muted)">{{ item.description }}</p>

              <p v-if="bulkFor(item.action).loading" class="text-xs text-(--text-muted)">Menghitung…</p>
              <p v-else-if="bulkFor(item.action).error" class="text-xs text-(--danger)">
                {{ bulkFor(item.action).error }}
              </p>
              <template v-else>
                <p class="text-xs text-(--text-muted)">
                  <span class="font-semibold text-(--text-main)">{{ bulkFor(item.action).matched ?? 0 }}</span>
                  baris cocok
                </p>
                <BaseButton
                  variant="primary"
                  size="xs"
                  class="w-full"
                  :loading="bulkFor(item.action).applying"
                  :disabled="!(bulkFor(item.action).matched > 0) || bulkFor(item.action).applying"
                  @click="applyBulk(item, close)"
                >
                  Terapkan ke {{ bulkFor(item.action).matched ?? 0 }} baris
                </BaseButton>
              </template>
            </div>
          </template>
        </Dropdown>
      </div>

      <!-- Ringkasan — angkanya dari `results.stats`. Locked dihitung terpisah. -->
      <div class="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-8 gap-3">
        <BaseCard v-for="card in statCards" :key="card.key" padding="p-3" class="text-center">
          <p class="text-2xl font-bold leading-tight" :class="card.tone">{{ card.value ?? '—' }}</p>
          <p class="text-xs text-(--text-muted)">{{ card.label }}</p>
        </BaseCard>
      </div>

      <!-- Ringkasan penyelesaian audit: pesan + angka yang tidak terlihat di kartu. -->
      <div
        v-if="auditSummary"
        class="p-3 rounded-md text-sm border"
        :class="auditSummary.alert
          ? 'bg-(--warning)/10 border-(--warning)/30 text-(--warning)'
          : 'bg-(--info)/10 border-(--info)/30 text-(--info)'"
      >
        <div class="flex items-start gap-2">
          <i
            class="text-lg leading-none mt-0.5"
            :class="auditSummary.alert ? 'bx bx-error-circle' : 'bx bx-check-circle'"
          ></i>
          <div class="min-w-0">
            <p v-if="auditSummary.message" class="font-medium">
              {{ auditSummary.message }}
            </p>
            <div
              v-if="auditSummary.processed || auditSummary.failed || auditSummary.locked || auditSummary.outOfScope"
              class="flex flex-wrap gap-x-4 gap-y-1 text-xs mt-1"
            >
              <span v-if="auditSummary.processed" class="text-(--text-muted)">
                Dinilai: <span class="font-semibold">{{ auditSummary.processed }}</span>
              </span>
              <span v-if="auditSummary.locked" class="text-(--text-muted)">
                Terkunci dilewati: <span class="font-semibold">{{ auditSummary.locked }}</span>
              </span>
              <span v-if="auditSummary.failed" class="text-(--danger) font-semibold">
                Gagal diproses: {{ auditSummary.failed }}
              </span>
              <span v-if="auditSummary.outOfScope" class="text-(--danger) font-semibold">
                Di luar lingkup: {{ auditSummary.outOfScope }}
              </span>
            </div>
          </div>
        </div>
      </div>

      <div
        v-if="auditRunning && !loading"
        class="p-3 rounded-md text-sm bg-(--info)/10 border border-(--info)/30 text-(--info)"
      >
        <i class="bx bx-time-five align-middle mr-1"></i>
        Audit masih diproses — daftar di bawah dapat bertambah. Klik Muat Ulang untuk memperbarui.
      </div>

      <div
        v-if="saveBanner"
        class="p-3 rounded-md text-sm font-medium border"
        :class="saveBanner.success
          ? 'bg-(--success)/10 border-(--success)/30 text-(--success)'
          : 'bg-(--danger)/10 border-(--danger)/30 text-(--danger)'"
      >
        {{ saveBanner.message }}
      </div>

      <!-- Kartu berpita toolbar: filter di pita, DataTable mengisi sisanya. -->
      <BaseCard padding="p-0">
        <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
          <select v-model="reviewFilter" class="ui-select w-44" aria-label="Filter review">
            <option value="">Semua Review</option>
            <option v-for="option in reviewFilterOptions" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>

          <!-- Filter tanggal di dalam rentang audit (lingkup tetap dari sesi audit). -->
          <label
            class="flex items-center gap-1.5 text-xs text-(--text-muted)"
            title="Filter di dalam rentang audit"
          >
            <span>Dari</span>
            <input
              v-model="startDate"
              type="date"
              class="ui-input w-40"
              :min="auditScope?.start_date || undefined"
              :max="endDate || auditScope?.end_date || undefined"
              aria-label="Tanggal awal di dalam rentang audit"
            />
          </label>

          <label
            class="flex items-center gap-1.5 text-xs text-(--text-muted)"
            title="Filter di dalam rentang audit"
          >
            <span>Sampai</span>
            <input
              v-model="endDate"
              type="date"
              class="ui-input w-40"
              :min="startDate || auditScope?.start_date || undefined"
              :max="auditScope?.end_date || undefined"
              aria-label="Tanggal akhir di dalam rentang audit"
            />
          </label>

          <div class="relative w-64">
            <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
            <input
              v-model="search"
              type="search"
              class="ui-input ui-input-icon"
              placeholder="Cari nama atau NIP…"
            />
          </div>

          <span class="text-xs text-(--text-muted)">
            {{ totalRows }} record · halaman {{ page }} / {{ lastPage }}
          </span>

          <span class="hidden xl:inline text-xs text-(--text-soft)">
            Review dihitung ulang otomatis saat disimpan
          </span>

          <BaseButton
            variant="primary"
            size="sm"
            class="ml-auto"
            :loading="bulkSaving"
            :disabled="dirtyRows.length === 0 || bulkSaving"
            @click="saveDirty"
          >
            <template #icon-left><i class="bx bx-save text-lg"></i></template>
            Simpan Perubahan ({{ dirtyRows.length }})
          </BaseButton>
        </div>

        <DataTable
          :headers="headers"
          :items="rows"
          :loading="loading"
          empty-text="Tidak ada record yang perlu diperbaiki."
          :pagination="pagination"
          @page-change="goToPage"
        >
          <template #item.name="{ item }">
            <div class="font-medium text-(--text-main)">{{ item.employee?.name || '—' }}</div>
            <div class="text-xs text-(--text-muted)">{{ item.employee?.nip || 'NIP belum ada' }}</div>
          </template>

          <template #item.date="{ item }">
            <span class="whitespace-nowrap">{{ formatDate(item.date) }}</span>
          </template>

          <template #item.check_in="{ item }">
            <input
              v-if="rowForms[item.id]"
              v-model="rowForms[item.id].checkIn"
              type="time"
              class="w-24 px-1 py-0.5 text-xs border border-(--border-soft) rounded bg-(--bg-elevated) text-(--text-main) focus:outline-none focus:ring-1 focus:ring-(--primary)"
              :disabled="rowForms[item.id].saving || bulkSaving"
            />
          </template>

          <template #item.check_out="{ item }">
            <input
              v-if="rowForms[item.id]"
              v-model="rowForms[item.id].checkOut"
              type="time"
              class="w-24 px-1 py-0.5 text-xs border border-(--border-soft) rounded bg-(--bg-elevated) text-(--text-main) focus:outline-none focus:ring-1 focus:ring-(--primary)"
              :disabled="rowForms[item.id].saving || bulkSaving"
            />
          </template>

          <template #item.status="{ item }">
            <select
              v-if="rowForms[item.id]"
              v-model="rowForms[item.id].status"
              class="ui-select text-xs w-32"
              :disabled="rowForms[item.id].saving || bulkSaving"
            >
              <option v-if="extraStatusFor(item)" :value="extraStatusFor(item).value">
                {{ extraStatusFor(item).label }}
              </option>
              <option v-for="choice in BASE_STATUSES" :key="choice.value" :value="choice.value">
                {{ choice.label }}
              </option>
              <optgroup v-if="leaveTypeOptions.length" label="Cuti / Izin / Sakit">
                <option v-for="type in leaveTypeOptions" :key="type.code" :value="type.code">
                  {{ type.name }}
                </option>
              </optgroup>
            </select>
          </template>

          <template #item.review="{ item }">
            <div v-if="rowForms[item.id]" class="space-y-1">
              <select
                v-model="rowForms[item.id].reviewStatus"
                class="ui-select text-xs w-40"
                :disabled="rowForms[item.id].saving || bulkSaving"
                :title="`Review sekarang: ${reviewLabel(item)}`"
              >
                <option value="">Otomatis (hitung ulang)</option>
                <option v-for="option in reviewOverrideOptions" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
              <span class="ui-badge" :class="reviewBadgeClass(item.review_status)">
                {{ reviewLabel(item) }}
              </span>
            </div>
          </template>

          <template #item.catatan="{ item }">
            <input
              v-if="rowForms[item.id]"
              v-model="rowForms[item.id].notes"
              type="text"
              class="ui-input text-xs"
              placeholder="—"
              :disabled="rowForms[item.id].saving || bulkSaving"
            />
          </template>

          <template #item.actions="{ item }">
            <div v-if="rowForms[item.id]" class="flex flex-col items-end gap-1">
              <BaseButton
                variant="secondary"
                size="xs"
                :loading="rowForms[item.id].saving"
                :disabled="rowForms[item.id].saving || bulkSaving || !isRowDirty(item)"
                @click="saveRow(item)"
              >
                <template #icon-left><i class="bx bx-save text-sm"></i></template>
                Simpan
              </BaseButton>
              <span
                v-if="rowForms[item.id].error"
                class="text-[10px] text-(--danger) text-right max-w-[120px]"
              >
                {{ rowForms[item.id].error }}
              </span>
            </div>
          </template>
        </DataTable>
      </BaseCard>
    </template>

  </div>
</template>
