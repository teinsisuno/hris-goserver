<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../composables/useApi'
import { usePageSetting } from '../../../composables/usePageSetting'
import { useNotificationStore } from '../../../Stores/notification'
import { usePermissionStore } from '../../../Stores/permission'
import BaseButton from '../../../Components/BaseButton.vue'
import BaseCard from '../../../Components/BaseCard.vue'
import Badge from '../../../Components/Badge.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import { IconChevronLeft, IconDownload, IconUpload } from '../../../Components/Icons/index.js'

/**
 * Import Karyawan — unggah, pratinjau, lalu simpan.
 *
 * Dua langkah dan bukan satu: berkas HR berisi data yang tidak rapi (NIK ganda,
 * tanggal kosong, jabatan bertuliskan bebas), jadi HR perlu melihat dulu baris
 * mana yang akan masuk sebelum menyentuh database. Pratinjau **tidak menulis
 * apa pun** — penyimpanan membaca ulang berkas yang sama di server, memakai token
 * dari langkah pertama.
 *
 * **Kolom dibaca lewat huruf, bukan teks header.** Pemetaannya (mis. NIK KTP ada di
 * kolom D) diatur di panel pengaturan halaman ini dan dibaca server saat pratinjau;
 * berkas yang susunan kolomnya berbeda tidak lagi menuntut perubahan kode. Karena
 * server membacanya dari pengaturan yang **tersimpan**, perubahan yang belum
 * disimpan belum berpengaruh — itu sebabnya tombol Pratinjau dimatikan selama
 * pengaturannya masih kotor, dan tombol Simpan dimatikan selama peta berubah
 * setelah pratinjau terakhir.
 *
 * Semua karyawan hasil impor masuk tanpa penempatan, jadi setelah selesai
 * halaman diarahkan ke papan penempatan.
 */
const router = useRouter()
const notification = useNotificationStore()
const permission = usePermissionStore()
const { get, post } = useApi()

const LIST_ROUTE = '/admin/employees/daftar-karyawan'

/** Kunci harus sama dengan `EmployeeImportColumns::PAGE_KEY` di server. */
const pageSetting = usePageSetting({
  pageKey: 'admin.employees.import',
  defaults: { header_row: 1, column_map: {} },
})

const fileInput = ref(null)
const selectedFile = ref(null)
const isDragging = ref(false)
const previewing = ref(false)
const saving = ref(false)
const result = ref(null)
const statusFilter = ref('')

/** Katalog kolom dari server — satu sumber dengan aturan pemetaan di backend. */
const catalog = ref(null)

/** Mode template: `legacy` memakai Pengaturan Kolom, `karyawan-2026` peta tetap. */
const mode = ref('legacy')
const MODE_OPTIONS = [
  { value: 'legacy', label: 'Template Lama' },
  { value: 'karyawan-2026', label: 'Karyawan 2026' },
]
const fixedMapping = computed(() => catalog.value?.fixed_mapping === true)
const templateUrl = computed(() =>
  mode.value === 'karyawan-2026'
    ? '/templates/template_import_karyawan_2026.xlsx'
    : '/templates/template_import_karyawan.xlsx',
)

const STATUS_META = {
  ok: { label: 'Siap', variant: 'success' },
  peringatan: { label: 'Peringatan', variant: 'warning' },
  gagal: { label: 'Gagal', variant: 'danger' },
  dilewati: { label: 'Dilewati', variant: 'neutral' },
}

const WARNING_META = {
  missing_column: (w) => `Kolom ${w.letter} tidak ada di berkas — ${w.label} akan kosong.`,
  header_mismatch: (w) => `Kolom ${w.letter} dipetakan ke ${w.label}, tapi header berkasnya "${w.header}".`,
  duplicate_column: (w) => `Kolom ${w.letter} dipakai lebih dari satu field (${w.label}).`,
}

const headers = [
  { key: 'row', label: 'Baris', width: '70px' },
  { key: 'name', label: 'Nama' },
  { key: 'nip', label: 'NIP', width: '90px' },
  { key: 'nik', label: 'NIK', width: '150px' },
  { key: 'department_name', label: 'Bagian' },
  { key: 'position_name', label: 'Jabatan' },
  { key: 'join_date', label: 'Tgl Masuk', width: '110px' },
  { key: 'end_date', label: 'Tgl Akhir', width: '110px' },
  { key: 'status', label: 'Status', width: '120px' },
  { key: 'messages', label: 'Keterangan' },
]

const filteredRows = computed(() => {
  const rows = result.value?.rows ?? []
  if (!statusFilter.value) return rows
  return rows.filter((row) => row.status === statusFilter.value)
})

const summary = computed(() => result.value?.summary ?? null)

const hasWritableRows = computed(() => {
  const s = summary.value
  return s ? s.ok + s.peringatan > 0 : false
})

// ========== PENGATURAN KOLOM ==========

const letters = computed(() => catalog.value?.letters ?? [])

/** Teks header template per huruf, mis. `{ A: 'NIP', … }`. */
const templateHeaders = computed(() => {
  const map = {}
  for (const column of catalog.value?.template_columns ?? []) map[column.letter] = column.header
  return map
})

function meta(status) {
  return STATUS_META[status] ?? { label: status, variant: 'neutral' }
}

/** Peta yang berlaku sekarang: huruf tersimpan, atau huruf bawaan field itu. */
const currentMapping = computed(() => {
  const map = {}
  for (const group of catalog.value?.groups ?? []) {
    for (const field of group.fields) {
      map[field.key] = pageSetting.settings.column_map?.[field.key] ?? field.column
    }
  }
  return map
})

function mapSignature(map) {
  return Object.keys(map ?? {}).sort().map((key) => `${key}=${map[key]}`).join(',')
}

/**
 * Apakah pratinjau terakhir dijalankan dengan peta yang **berbeda** dari yang
 * berlaku sekarang.
 *
 * Dibandingkan dengan `result.mapping` (peta yang benar-benar dipakai server),
 * bukan dengan penanda "sudah diubah" — jadi mengubah pengaturan lalu
 * mengembalikannya ke nilai semula tidak dianggap basi, sedangkan menyimpan
 * perubahan baru selalu dianggap basi sampai Pratinjau dijalankan lagi.
 *
 * Yang disimpan selalu sesuai yang dipratinjau (server memakai snapshot saat
 * pratinjau), jadi ini murni soal kejelasan bagi HR — bukan pengaman data.
 */
const previewStale = computed(() => {
  // Mode 2026 memakai peta tetap, jadi tidak ada pengaturan yang bisa basi.
  if (fixedMapping.value) return false
  // Tanpa katalog, peta pembandingnya kosong dan semuanya akan tampak basi —
  // itu akan mematikan tombol Simpan hanya karena satu permintaan gagal.
  if (!catalog.value || !result.value?.mapping) return false
  return mapSignature(result.value.mapping) !== mapSignature(currentMapping.value)
})

/** Kolom yang hurufnya berbeda dari template — ditampilkan sebagai ringkasan. */
const adjustedColumns = computed(() =>
  Object.entries(currentMapping.value)
    .filter(([field, letter]) => letter !== fieldDefault(field))
    .map(([field, letter]) => `${fieldLabel(field)} → ${letter}`),
)

function fieldDefault(field) {
  for (const group of catalog.value?.groups ?? []) {
    const found = group.fields.find((item) => item.key === field)
    if (found) return found.column
  }
  return null
}

function fieldLabel(field) {
  for (const group of catalog.value?.groups ?? []) {
    const found = group.fields.find((item) => item.key === field)
    if (found) return found.label
  }
  return field
}

function effectiveLetter(field) {
  return pageSetting.settings.column_map?.[field] ?? fieldDefault(field)
}

/** Teks header berkas pada huruf itu (dari pratinjau terakhir), kalau ada. */
function fileHeader(letter) {
  return result.value?.file?.headers?.[letter] ?? null
}

const warningsByField = computed(() => {
  const map = {}
  for (const warning of result.value?.mapping_warnings ?? []) map[warning.field] = warning
  return map
})

function warningText(field) {
  const warning = warningsByField.value[field]
  const build = warning ? WARNING_META[warning.reason] : null
  return build ? build(warning) : ''
}

/**
 * Menulis satu perubahan kolom.
 *
 * Selalu lewat objek **baru**: `Stores/pageSetting.js` memakai spread dangkal,
 * sehingga menulis langsung ke `settings.column_map` akan mengubah objek yang
 * sama dengan `saved` dan `isDirty` tidak pernah menyala. Nilai yang sama dengan
 * huruf bawaan dipangkas supaya yang tersimpan hanya penyimpangan yang nyata.
 */
function setColumn(field, letter) {
  const next = { ...(pageSetting.settings.column_map ?? {}) }

  if (letter === fieldDefault(field)) {
    delete next[field]
  } else {
    next[field] = letter
  }

  pageSetting.set('column_map', next)
}

function setHeaderRow(value) {
  pageSetting.set('header_row', Number(value))
}

/**
 * Isi kolom dari hasil deteksi header berkas.
 *
 * Hanya field yang **masih memakai huruf bawaan** yang diisi — pekerjaan manual HR
 * tidak boleh hilang karena satu klik.
 */
function autoFillColumns() {
  const suggested = result.value?.suggested_mapping ?? {}
  const next = { ...(pageSetting.settings.column_map ?? {}) }
  let filled = 0

  for (const group of catalog.value?.groups ?? []) {
    for (const field of group.fields) {
      const current = next[field.key] ?? field.column
      const suggestion = suggested[field.key]

      if (!suggestion || current !== field.column || suggestion === field.column) continue

      next[field.key] = suggestion
      filled++
    }
  }

  pageSetting.set('column_map', next)

  if (filled === 0) {
    notification.info('Tidak ada kolom yang perlu diisi — tidak ada tambahan yang dikenali.')
    return
  }

  notification.success(`${filled} kolom diisi dari header berkas. Jangan lupa Simpan.`)
}

// ========== BERKAS ==========

function pickFile() {
  fileInput.value?.click()
}

function onFileChange(event) {
  const file = event.target.files?.[0]
  if (file) selectFile(file)
}

function onDrop(event) {
  isDragging.value = false
  const file = event.dataTransfer?.files?.[0]
  if (file) selectFile(file)
}

function selectFile(file) {
  selectedFile.value = file
  result.value = null
  statusFilter.value = ''
}

function clearFile() {
  selectedFile.value = null
  result.value = null
  if (fileInput.value) fileInput.value.value = ''
}

function formatSize(bytes) {
  if (!bytes) return '-'
  return bytes < 1024 * 1024
    ? `${Math.round(bytes / 1024)} KB`
    : `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

// Template adalah berkas statis di `public/`, jadi tidak perlu Bearer token —
// `window.open` memang tidak membawanya.
function downloadTemplate() {
  window.open(templateUrl.value, '_blank')
}

// ========== AKSI ==========

async function preview() {
  if (!selectedFile.value) return

  previewing.value = true
  try {
    const data = new FormData()
    data.append('file', selectedFile.value)
    data.append('mode', mode.value)

    // `useApi` sudah menghapus Content-Type untuk FormData — jangan di-set manual,
    // boundary multipart-nya bisa rusak.
    const res = await post('/api/v1/employees/import/preview', data)

    result.value = res.data
    notification.success(`${res.data.summary.total} baris dianalisa.`)
  } catch (e) {
    notification.error(e.message || 'Berkas gagal dianalisa.')
  } finally {
    previewing.value = false
  }
}

async function save() {
  if (!result.value?.token) return

  saving.value = true
  try {
    const res = await post('/api/v1/employees/import', { token: result.value.token })

    notification.success(res.message)

    if (res.data?.failed?.length) {
      notification.warning(`${res.data.failed.length} baris gagal disimpan — lihat daftar di halaman detail.`)
    }

    router.push(`${LIST_ROUTE}?tab=placement`)
  } catch (e) {
    notification.error(e.message || 'Gagal menyimpan hasil impor.')
  } finally {
    saving.value = false
  }
}

async function loadCatalog() {
  try {
    const res = await get(`/api/v1/employees/import/columns?mode=${mode.value}`)
    catalog.value = res.data
  } catch (e) {
    notification.error('Gagal memuat daftar kolom impor.')
  }
}

watch(mode, () => {
  result.value = null
  statusFilter.value = ''
  loadCatalog()
})

onMounted(() => {
  if (!permission.canCreate('employees')) {
    router.replace(LIST_ROUTE)
    return
  }

  loadCatalog()
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Import Karyawan</h1>
        <p class="ui-page-sub">
          Unggah berkas, periksa hasilnya per baris, lalu simpan. Karyawan masuk tanpa
          penempatan — ditempatkan lewat papan penempatan.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" @click="downloadTemplate">
          <template #icon-left>
            <IconDownload class="w-4 h-4" />
          </template>
          Unduh Template
        </BaseButton>
        <!-- Pemicu panel pengaturan halaman ini. Gerigi di topbar disembunyikan
             lewat `meta.pageSettingButtonInPage` supaya tidak ada dua tombol. -->
        <BaseButton v-if="mode === 'legacy'" variant="secondary" @click="pageSetting.open()">
          <template #icon-left>
            <i class="bx bx-cog text-base"></i>
          </template>
          Pengaturan Kolom
        </BaseButton>
        <BaseButton variant="ghost" @click="router.push(LIST_ROUTE)">
          <template #icon-left>
            <IconChevronLeft class="w-5 h-5" />
          </template>
          Kembali
        </BaseButton>
      </div>
    </div>

    <!-- ── 1. Pilih berkas ─────────────────────────────────────────────── -->
    <BaseCard>
      <template #title>1. Pilih Berkas</template>

      <div class="mb-4">
        <label class="ui-label" for="import-mode">Mode Template</label>
        <select id="import-mode" v-model="mode" class="ui-select w-64">
          <option v-for="opt in MODE_OPTIONS" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>
        <p class="ui-help">
          Template Lama memakai peta kolom di Pengaturan Kolom. Karyawan 2026 membaca
          kolom tetap A–AE (Departemen di J, Jabatan di K, Tipe Kontrak di AE) dan membuat departemen/jabatan
          otomatis.
        </p>
      </div>

      <div
        class="border border-dashed rounded-md p-6 text-center cursor-pointer transition-colors"
        :class="isDragging
          ? 'border-(--primary) bg-(--primary)/5'
          : 'border-(--border-strong) hover:border-(--primary)/60'"
        @click="pickFile"
        @dragover.prevent="isDragging = true"
        @dragleave.prevent="isDragging = false"
        @drop.prevent="onDrop"
      >
        <input
          ref="fileInput"
          type="file"
          accept=".xlsx,.xls,.csv"
          class="hidden"
          @change="onFileChange"
        >

        <i class="bx bx-cloud-upload text-4xl text-(--text-soft)"></i>

        <p v-if="!selectedFile" class="text-sm text-(--text-main) mt-2">
          Tarik berkas ke sini atau klik untuk memilih
        </p>
        <template v-else>
          <p class="text-sm font-medium text-(--text-main) mt-2">{{ selectedFile.name }}</p>
          <p class="text-xs text-(--text-muted)">{{ formatSize(selectedFile.size) }}</p>
        </template>

        <p class="text-xs text-(--text-muted) mt-2">Format .xlsx, .xls, atau .csv. Maksimal 10 MB.</p>
      </div>

      <div class="flex justify-end ui-toolbar mt-4">
        <BaseButton v-if="selectedFile" variant="ghost" @click="clearFile">
          Hapus Pilihan
        </BaseButton>
        <BaseButton
          :disabled="!selectedFile || (mode === 'legacy' && pageSetting.canManage && pageSetting.isDirty)"
          :loading="previewing"
          @click="preview"
        >
          <template #icon-left>
            <IconUpload class="w-4 h-4" />
          </template>
          Pratinjau
        </BaseButton>
      </div>

      <!-- Tombol mati tanpa penjelasan adalah tiket dukungan. -->
      <p
        v-if="mode === 'legacy' && pageSetting.canManage && pageSetting.isDirty"
        class="ui-help text-right mt-2"
      >
        Pengaturan kolom belum disimpan — simpan dulu di panel <strong>Pengaturan Kolom</strong>,
        lalu jalankan Pratinjau.
      </p>
    </BaseCard>

    <!-- ── Peringatan pemetaan ─────────────────────────────────────────── -->
    <div
      v-if="result?.mapping_warnings?.length"
      class="p-4 rounded-md bg-(--accent-soft) border border-(--accent)/30"
    >
      <div class="flex items-start gap-3">
        <i class="bx bx-error-circle text-xl text-(--accent) shrink-0"></i>
        <div class="min-w-0">
          <p class="text-sm font-medium text-(--text-main)">
            Susunan kolom berkas berbeda dari pemetaan ({{ result.mapping_warnings.length }} kolom)
          </p>
          <ul class="mt-1 space-y-0.5">
            <li v-for="warning in result.mapping_warnings" :key="warning.field + warning.reason" class="text-xs text-(--text-muted)">
              {{ warningText(warning.field) }}
            </li>
          </ul>
          <p class="text-xs text-(--text-muted) mt-2">
            Berkasnya tetap dianalisa. Perbaiki pemetaan di panel pengaturan halaman, lalu jalankan Pratinjau lagi.
          </p>
        </div>
      </div>
    </div>

    <!-- ── 2. Ringkasan ────────────────────────────────────────────────── -->
    <BaseCard v-if="summary">
      <template #title>2. Ringkasan</template>

      <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
        <div>
          <p class="ui-label">Total Baris</p>
          <p class="text-2xl font-bold text-(--text-main)">{{ summary.total }}</p>
        </div>
        <div>
          <p class="ui-label">Siap Disimpan</p>
          <p class="text-2xl font-bold text-(--success)">{{ summary.ok + summary.peringatan }}</p>
          <p v-if="summary.peringatan" class="text-xs text-(--text-muted)">
            {{ summary.peringatan }} di antaranya dengan catatan
          </p>
        </div>
        <div>
          <p class="ui-label">Gagal</p>
          <p class="text-2xl font-bold" :class="summary.gagal ? 'text-(--danger)' : 'text-(--text-muted)'">
            {{ summary.gagal }}
          </p>
        </div>
        <div>
          <p class="ui-label">Sudah Terdaftar</p>
          <p class="text-2xl font-bold" :class="summary.dilewati ? 'text-(--warning)' : 'text-(--text-muted)'">
            {{ summary.dilewati }}
          </p>
        </div>
      </div>

      <div class="pt-4 border-t border-(--border-soft) mt-4 space-y-2">
        <p v-if="result?.organization" class="text-sm text-(--text-muted)">
          Berkas ini memakai <span class="text-(--text-main) font-medium">{{ result.organization.departments }} bagian</span>
          dan <span class="text-(--text-main) font-medium">{{ result.organization.positions }} jabatan</span>.
          Bagian &amp; jabatan yang belum ada dibuat otomatis saat menyimpan.
        </p>

        <!-- Peta yang dipakai pratinjau ini, supaya tetap terbaca setelah offcanvas ditutup. -->
        <p v-if="!fixedMapping" class="text-sm text-(--text-muted)">
          <template v-if="adjustedColumns.length">
            Kolom disesuaikan dari template:
            <span class="text-(--text-main) font-medium">{{ adjustedColumns.join(', ') }}</span>.
          </template>
          <template v-else>
            Memakai susunan kolom template.
          </template>
          Baris header ke-<span class="text-(--text-main) font-medium">{{ result?.file?.header_row }}</span>.
        </p>
        <p v-else class="text-sm text-(--text-muted)">
          Mode Karyawan 2026: kolom dibaca tetap (A–AE); departemen &amp; jabatan dibuat
          otomatis bila belum ada. Baris header ke-<span class="text-(--text-main) font-medium">{{ result?.file?.header_row }}</span>.
        </p>
      </div>

      <div
        v-if="previewStale && !fixedMapping"
        class="p-3 rounded-md bg-(--accent-soft) text-(--accent) text-xs mt-4"
      >
        Pemetaan kolom berubah setelah pratinjau ini. Simpan pengaturan, lalu jalankan
        <strong>Pratinjau</strong> lagi supaya yang tersimpan sesuai dengan pengaturan terbaru.
      </div>

      <div class="flex justify-end ui-toolbar mt-4">
        <BaseButton
          :disabled="!hasWritableRows || previewStale"
          :loading="saving"
          @click="save"
        >
          Simpan {{ summary.ok + summary.peringatan }} Karyawan
        </BaseButton>
      </div>
    </BaseCard>

    <!-- ── 3. Pratinjau ────────────────────────────────────────────────── -->
    <BaseCard v-if="result" padding="p-0">
      <div class="ui-card-header">
        <h3 class="text-base font-semibold text-(--text-main)">3. Pratinjau</h3>
        <div class="ui-toolbar">
          <select v-model="statusFilter" class="ui-select w-44">
            <option value="">Semua Status</option>
            <option v-for="(item, key) in STATUS_META" :key="key" :value="key">
              {{ item.label }}
            </option>
          </select>
        </div>
      </div>

      <DataTable
        :headers="headers"
        :items="filteredRows"
        :show-search="true"
        empty-text="Tidak ada baris pada status ini."
      >
        <template #item.nip="{ value }">{{ value || '-' }}</template>
        <template #item.department_name="{ value }">{{ value || '-' }}</template>
        <template #item.position_name="{ value }">{{ value || '-' }}</template>
        <template #item.join_date="{ value }">{{ value || '-' }}</template>
        <template #item.end_date="{ value }">{{ value || '-' }}</template>

        <template #item.status="{ value }">
          <Badge :variant="meta(value).variant">{{ meta(value).label }}</Badge>
        </template>

        <template #item.messages="{ value }">
          <span v-if="!value?.length" class="text-(--text-muted)">-</span>
          <ul v-else class="space-y-0.5">
            <li v-for="(message, index) in value" :key="index" class="text-xs text-(--text-muted)">
              {{ message }}
            </li>
          </ul>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Panel pengaturan halaman ini (masuk ke offcanvas kanan) -->
    <Teleport to="#page-setting-panel">
      <div v-if="!catalog" class="text-sm text-(--text-muted)">Memuat daftar kolom...</div>

      <template v-else>
        <div>
          <label class="ui-label" for="import-header-row">Baris Header</label>
          <select
            id="import-header-row"
            class="ui-select"
            :value="Number(pageSetting.settings.header_row) || 1"
            @change="setHeaderRow($event.target.value)"
          >
            <option v-for="n in 10" :key="n" :value="n">Baris {{ n }}</option>
          </select>
          <p class="ui-help">
            Baris yang berisi nama kolom. Kalau berkasnya diawali judul, geser ke baris 2 atau 3.
          </p>
        </div>

        <div>
          <div class="flex items-center justify-between gap-2 mb-2">
            <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">Pemetaan Kolom</p>
            <BaseButton
              v-if="pageSetting.canManage && result?.suggested_mapping"
              variant="ghost"
              size="sm"
              @click="autoFillColumns"
            >
              Isi Otomatis
            </BaseButton>
          </div>

          <div v-for="group in catalog.groups" :key="group.key" class="mb-3">
            <p class="text-xs text-(--text-soft) mb-1">{{ group.label }}</p>

            <div class="space-y-1">
              <div
                v-for="field in group.fields"
                :key="field.key"
                class="flex items-center gap-2 h-9 px-2 rounded-md bg-(--bg-elevated) border border-(--border-soft)"
              >
                <div class="flex-1 min-w-0">
                  <p class="text-sm text-(--text-main) truncate">
                    {{ field.label }}
                    <span v-if="field.required" class="text-(--danger)" title="Wajib">*</span>
                  </p>
                  <p class="text-xs text-(--text-soft) truncate">
                    <template v-if="fileHeader(effectiveLetter(field.key))">
                      berkas: {{ fileHeader(effectiveLetter(field.key)) }}
                    </template>
                    <template v-else-if="templateHeaders[effectiveLetter(field.key)]">
                      template: {{ templateHeaders[effectiveLetter(field.key)] }}
                    </template>
                    <template v-else>—</template>
                  </p>
                </div>

                <i
                  v-if="warningsByField[field.key]"
                  class="bx bx-error-circle text-(--warning) shrink-0"
                  :title="warningText(field.key)"
                ></i>

                <select
                  class="ui-select w-20 shrink-0"
                  :value="effectiveLetter(field.key)"
                  @change="setColumn(field.key, $event.target.value)"
                >
                  <option v-for="letter in letters" :key="letter" :value="letter">{{ letter }}</option>
                </select>
              </div>
            </div>
          </div>

          <p class="ui-help">
            Huruf = kolom di berkas Excel. "berkas:" adalah header yang terbaca dari pratinjau terakhir.
          </p>
        </div>

        <div class="p-3 rounded-md bg-(--bg-elevated) border border-(--border-soft)">
          <p class="text-xs font-semibold text-(--text-main) mb-1">Kolom template yang belum dipakai</p>
          <p class="text-xs text-(--text-muted)">
            {{ catalog.unused_columns.map((c) => `${c.letter} (${c.header})`).join(', ') }} —
            belum dibaca importer, jadi tidak perlu dipetakan.
          </p>
          <p class="text-xs text-(--text-muted) mt-2">
            Template yang diunduh tombol <em>Unduh Template</em> tidak ikut berubah kalau pemetaan ini diubah.
          </p>
        </div>
      </template>
    </Teleport>
  </div>
</template>
