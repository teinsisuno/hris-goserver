<script setup>
/**
 * Pengaturan Import Log — offcanvas berisi tiga sub-tab per format file
 * (Raw, Pivoted, Majalengka): pemetaan kolom Excel (huruf A/B/C…) dan baris
 * header. Tersimpan di `attendance_configs` key `import` (`column_maps` dan
 * `header_rows`); kunci config lain dikembalikan utuh saat menyimpan.
 *
 * Konvensi yang dipakai importer (lihat Imports/Concerns/HasColumnMapping):
 * - huruf tidak valid/kosong = pakai bawaan masing-masing importer;
 * - `header_rows` 0 = deteksi otomatis, selain itu data dibaca mulai baris
 *   tepat di bawah header;
 * - Majalengka: `time_start` = kolom Waktu pertama, semua kolom dari sana ke
 *   kanan dibaca sebagai jam (satu sel multi-jam maupun pecah kolom).
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '../../../../Components/Offcanvas.vue'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'
import { usePermissionStore } from '../../../../Stores/permission'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'saved'])

const PAGE = 'import'

const SUB_TABS = [
  { key: 'raw', label: 'Raw — Mesin', icon: 'bx bx-chip' },
  { key: 'pivoted', label: 'Pivoted — Rekap', icon: 'bx bx-table' },
  { key: 'finger_daily', label: 'Format Majalengka', icon: 'bx bx-fingerprint' },
]

// Field kolom per format: key = kunci di column_maps, label = nama di template.
const FORMAT_FIELDS = {
  raw: [
    { key: 'nip', label: 'NIP / PIN' },
    { key: 'name', label: 'Nama' },
    { key: 'scan_datetime', label: 'Tanggal Scan' },
    { key: 'date', label: 'Tanggal' },
    { key: 'time', label: 'Jam' },
    { key: 'verify', label: 'Verifikasi' },
    { key: 'io', label: 'I/O' },
    { key: 'sn', label: 'SN' },
    { key: 'machine', label: 'Mesin' },
  ],
  pivoted: [
    { key: 'nip', label: 'PIN / NIP' },
    { key: 'name', label: 'Nama' },
    { key: 'date', label: 'Tanggal' },
    { key: 'scan_start', label: 'Kolom Scan 1' },
  ],
  finger_daily: [
    { key: 'pin', label: 'No. ID' },
    { key: 'name', label: 'Nama' },
    { key: 'department', label: 'Departemen' },
    { key: 'date', label: 'Tanggal' },
    { key: 'time_start', label: 'Kolom Waktu pertama' },
  ],
}

const { get, put } = useApi()
const permission = usePermissionStore()

const canEdit = computed(() => permission.can('manage attendance configs'))

const subTab = ref('raw')
const isLoading = ref(false)
const isSaving = ref(false)
const loadError = ref('')
const saveMsg = ref(null)

const maps = ref({ raw: {}, pivoted: {}, finger_daily: {} })
const headerRows = ref({ raw: 0, pivoted: 0, finger_daily: 0 })
const scanCount = ref(4)
// Key config lain yang tidak dikelola form ini — dikembalikan utuh supaya
// tidak hilang (PUT menimpa seluruh config halaman).
const passthrough = ref({})

const MANAGED_KEYS = ['column_maps', 'header_rows']

function normalizeLetter(value) {
  return String(value || '').toUpperCase().replace(/[^A-Z]/g, '').slice(0, 3)
}

function onLetterInput(format, key, event) {
  const clean = normalizeLetter(event.target.value)
  maps.value[format][key] = clean
  event.target.value = clean
}

function fieldError(format, key) {
  const v = maps.value[format]?.[key]
  if (v === undefined || v === '') return ''
  return /^[A-Z]{1,3}$/.test(v) ? '' : 'Huruf kolom A–XFD'
}

function hasFieldError(format) {
  return FORMAT_FIELDS[format].some((f) => fieldError(format, f.key) !== '')
}

async function fetchConfig() {
  isLoading.value = true
  loadError.value = ''
  saveMsg.value = null
  try {
    const res = await get(`/api/v1/attendance/configs/${PAGE}`)
    const cfg = res.data?.config || res.config || {}

    maps.value = {
      raw: { ...(cfg.column_maps?.raw || {}) },
      pivoted: { ...(cfg.column_maps?.pivoted || {}) },
      finger_daily: { ...(cfg.column_maps?.finger_daily || {}) },
    }
    headerRows.value = {
      raw: Number(cfg.header_rows?.raw) || 0,
      pivoted: Number(cfg.header_rows?.pivoted) || 0,
      finger_daily: Number(cfg.header_rows?.finger_daily) || 0,
    }
    scanCount.value = Number(cfg.column_maps?.pivoted?.scan_count) || 4

    passthrough.value = Object.fromEntries(
      Object.entries(cfg).filter(([k]) => !MANAGED_KEYS.includes(k)),
    )
  } catch (e) {
    loadError.value = e.message || 'Gagal memuat pengaturan.'
  } finally {
    isLoading.value = false
  }
}

async function saveConfig() {
  if (!canEdit.value || isSaving.value) return
  isSaving.value = true
  saveMsg.value = null
  try {
    for (const format of Object.keys(FORMAT_FIELDS)) {
      if (hasFieldError(format)) {
        saveMsg.value = { success: false, message: 'Perbaiki huruf kolom yang ditandai merah.' }
        return
      }
      const hr = Number(headerRows.value[format])
      if (!Number.isInteger(hr) || hr < 0 || hr > 100) {
        saveMsg.value = { success: false, message: 'Baris header harus angka 0–100 (0 = otomatis).' }
        return
      }
    }
    const sc = parseInt(scanCount.value)
    if (!Number.isInteger(sc) || sc < 1 || sc > 20) {
      saveMsg.value = { success: false, message: 'Jumlah kolom scan harus 1–20.' }
      return
    }

    const payload = {
      ...passthrough.value,
      column_maps: {
        raw: { ...maps.value.raw },
        pivoted: { ...maps.value.pivoted, scan_count: sc },
        finger_daily: { ...maps.value.finger_daily },
      },
      header_rows: {
        raw: Number(headerRows.value.raw) || 0,
        pivoted: Number(headerRows.value.pivoted) || 0,
        finger_daily: Number(headerRows.value.finger_daily) || 0,
      },
    }
    const res = await put(`/api/v1/attendance/configs/${PAGE}`, { config: payload })
    saveMsg.value = { success: true, message: res.message || 'Pengaturan tersimpan.' }
    emit('saved', payload)
  } catch (e) {
    saveMsg.value = { success: false, message: e.message || 'Gagal menyimpan pengaturan.' }
  } finally {
    isSaving.value = false
  }
}

// Dibuka ulang = kembali ke tab pertama + muat ulang dari server.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      subTab.value = 'raw'
      fetchConfig()
    }
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Import Log"
    subtitle="Kolom template & baris header per format"
    size="md"
    @close="emit('close')"
  >
    <PageTabs v-model="subTab" :tabs="SUB_TABS" />

    <div v-if="isLoading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat pengaturan…</p>
    </div>

    <div v-else-if="loadError" class="ui-empty">
      <i class="bx bx-error-circle"></i>
      <p>{{ loadError }}</p>
      <BaseButton variant="secondary" size="sm" @click="fetchConfig">Coba lagi</BaseButton>
    </div>

    <template v-else>
      <div v-if="saveMsg" class="p-3 rounded-md text-sm font-medium"
        :class="saveMsg.success
          ? 'bg-(--success)/10 text-(--success)'
          : 'bg-(--danger)/10 text-(--danger)'">
        {{ saveMsg.message }}
      </div>

      <!-- Baris header -->
      <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
        <div class="flex items-center gap-2">
          <div class="ui-field flex-1">
            <label class="ui-label" :for="`hdr-${subTab}`">Baris header (Excel)</label>
            <input :id="`hdr-${subTab}`" v-model.number="headerRows[subTab]" type="number"
              min="0" max="100" class="ui-input w-32" :disabled="!canEdit" />
            <p class="ui-help">0 = deteksi otomatis. Selain itu data dibaca mulai baris tepat di bawah header.</p>
          </div>
        </div>
      </div>

      <!-- Pemetaan kolom -->
      <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
        <p class="text-sm font-medium text-(--text-main)">Kolom template <span class="text-xs font-normal text-(--text-muted)">— huruf kolom Excel (A, B, C…), kosongkan untuk bawaan</span></p>
        <div v-for="field in FORMAT_FIELDS[subTab]" :key="field.key" class="flex items-center gap-2">
          <label class="text-sm text-(--text-main) flex-1" :for="`col-${subTab}-${field.key}`">{{ field.label }}</label>
          <input :id="`col-${subTab}-${field.key}`" :value="maps[subTab]?.[field.key] || ''"
            type="text" maxlength="3" placeholder="—" autocomplete="off" spellcheck="false"
            class="ui-input w-20 text-center uppercase"
            :class="{ 'ui-input-error': fieldError(subTab, field.key) }"
            :disabled="!canEdit"
            @input="onLetterInput(subTab, field.key, $event)" />
        </div>
        <p v-if="hasFieldError(subTab)" class="ui-error">Huruf kolom hanya A–XFD.</p>

        <!-- Khusus pivoted: jumlah kolom scan -->
        <div v-if="subTab === 'pivoted'" class="flex items-center gap-2 pt-1">
          <label class="text-sm text-(--text-main) flex-1" for="col-scan-count">Jumlah kolom scan</label>
          <input id="col-scan-count" v-model.number="scanCount" type="number"
            min="1" max="20" class="ui-input w-20 text-center" :disabled="!canEdit" />
        </div>
        <p v-if="subTab === 'pivoted'" class="ui-help">Scan dibaca berurutan dari kolom Scan 1 sejauh jumlah ini.</p>
        <p v-if="subTab === 'finger_daily'" class="ui-help">Semua kolom dari kolom Waktu pertama ke kanan dibaca sebagai jam — satu sel boleh memuat 3–4 jam sekaligus.</p>
      </div>

      <p v-if="!canEdit" class="text-xs text-(--text-muted) italic">
        Butuh izin <span class="font-medium">manage attendance configs</span> untuk mengubah pengaturan.
      </p>
    </template>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isSaving" :disabled="!canEdit || isLoading" @click="saveConfig">
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
