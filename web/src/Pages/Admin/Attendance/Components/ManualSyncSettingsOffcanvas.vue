<script setup>
/**
 * Pengaturan Manual Sync — offcanvas berisi dua sub-tab:
 * Deteksi (patokan jendela deteksi per employee_type × keluarga shift,
 * dipakai Fetch Data; tersimpan per halaman lewat `attendance_configs`
 * key `manual-sync`) dan Group (tab tampilan tabel buatan HR: pilih label
 * group sebagai sumber kode, buat tab, lalu tempel kode ke tiap tab).
 *
 * Struktur: tiap employee_type (induk) punya lima anak keluarga
 * (`P`, `S`, `ML`, `M`, `L` — kepala keluarga dari shift.external_code),
 * masing-masing dengan jam mulai & selesai. `Selesai ≤ Mulai` berarti lewat
 * tengah malam. Kombinasi yang tidak diatur memakai window bawaan; M/L yang
 * kosong memakai 06:00–19:00, bukan bawaan umum.
 *
 * Sub-tab sengaja tidak ditulis ke URL: `?tab=` sudah dipakai pita tab work
 * base di halaman ini (pola yang sama dengan offcanvas Grouping).
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '../../../../Components/Offcanvas.vue'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'saved'])

const SUB_TABS = [
  { key: 'deteksi', label: 'Deteksi', icon: 'bx bx-crosshair' },
  { key: 'group', label: 'Group', icon: 'bx bx-layer' },
]

// Anak tiap employee_type: kepala keluarga shift.external_code. M/L ikut
// ditampilkan karena hari off pun punya range scan sendiri (06:00–19:00).
const FAMILIES = [
  { key: 'P', label: 'P · Pagi' },
  { key: 'S', label: 'S · Siang/Sore' },
  { key: 'ML', label: 'ML · Malam' },
  { key: 'M', label: 'M · Minggu' },
  { key: 'L', label: 'L · Libur/Off' },
]

// Bawaan keluarga hari off — bukan `detection_default` (docs/manual-sync.md §8).
const OFF_DAY_KEYS = ['M', 'L']
const OFF_DAY_DEFAULT = { start: '06:00', end: '19:00' }

const PAGE = 'manual-sync'

const { get, put } = useApi()
const auth = useAuth()

const canEdit = computed(() => auth.canUpdate('attendance_configs'))

const subTab = ref('deteksi')
const isLoading = ref(false)
const isSaving = ref(false)
const loadError = ref('')
const saveMsg = ref(null)

const employeeTypes = ref([])
const defaultWin = ref({ start: '05:00', end: '23:00' })
const matrix = ref({})
const perPage = ref(20)
// Pengaturan analisis waktu kerja.
const worktime = ref({ halfDay: false, tolerance: 0, lateTolerance: 0, roundingTolerance: 6 })
const worktimeMatrix = ref({})
// Tab tampilan tabel: label sumber master group + daftar tab {id, name, codes[]}.
const groupLabels = ref([])
const groupMasters = ref([])
const groupLoading = ref(false)
const groupError = ref('')
const displayGroupLabel = ref('MANAJEMEN GAJI')
const displayTabs = ref([])
const activeDisplayTab = ref(null)
const newTabName = ref('')
// Key config lain yang tidak dikelola form ini — dikembalikan utuh saat
// menyimpan supaya tidak hilang (PUT menimpa seluruh config halaman).
const passthrough = ref({})

const MANAGED_KEYS = ['detection_default', 'detection_windows', 'max_employees_in_list', 'display_group_label', 'display_tabs', 'worktime_half_day', 'worktime_tolerance_minutes', 'late_tolerance_minutes', 'rounding_tolerance_minutes', 'worktime_templates']

// Aturan hitung yang boleh dipilih di matriks template waktu kerja.
const WORKTIME_RULES = [
  { value: '', label: 'Bawaan (rule_2)' },
  { value: 'rule_1', label: 'rule_1' },
  { value: 'rule_2', label: 'rule_2' },
  { value: 'rule_longshift', label: 'rule_longshift' },
  { value: 'rule_longshift_nolate', label: 'rule_longshift_nolate' },
  { value: 'rule_shift', label: 'rule_shift' },
  { value: 'rule_shift_nolate', label: 'rule_shift_nolate' },
]

function toHM(value) {
  return String(value || '').slice(0, 5)
}

function toHMS(value) {
  const v = String(value || '').trim()
  if (!/^\d{1,2}:\d{2}$/.test(v)) return null
  const [h, m] = v.split(':').map(Number)
  if (h > 23 || m > 59) return null
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}:00`
}

function blankWindow(family) {
  return OFF_DAY_KEYS.includes(family)
    ? { ...OFF_DAY_DEFAULT }
    : { start: '', end: '' }
}

function ensureTypeRow(type) {
  if (!matrix.value[type]) matrix.value[type] = {}
  for (const fam of FAMILIES) {
    if (!matrix.value[type][fam.key]) matrix.value[type][fam.key] = blankWindow(fam.key)
  }
  ensureWorktimeRow(type)
}

function ensureWorktimeRow(type) {
  if (!worktimeMatrix.value[type]) worktimeMatrix.value[type] = {}
  for (const fam of FAMILIES) {
    if (worktimeMatrix.value[type][fam.key] == null) worktimeMatrix.value[type][fam.key] = ''
  }
}

async function fetchConfig() {
  isLoading.value = true
  loadError.value = ''
  saveMsg.value = null
  try {
    const [cfgRes, wpRes, grpRes] = await Promise.all([
      get(`/api/v1/attendance/configs/${PAGE}`),
      get('/api/schedule/work-patterns').catch(() => null),
      get('/api/v1/attendance/manual-sync/groups').catch(() => null),
    ])
    const cfg = cfgRes.data?.config || cfgRes.config || {}

    defaultWin.value = {
      start: toHM(cfg.detection_default?.start) || '05:00',
      end: toHM(cfg.detection_default?.end) || '23:00',
    }

    matrix.value = {}
    for (const [type, fams] of Object.entries(cfg.detection_windows || {})) {
      matrix.value[type] = {}
      for (const fam of FAMILIES) {
        const rule = fams?.[fam.key]
        const fallback = blankWindow(fam.key)
        matrix.value[type][fam.key] = {
          start: toHM(rule?.start) || fallback.start,
          end: toHM(rule?.end) || fallback.end,
        }
      }
    }

    worktime.value = {
      halfDay: !!cfg.worktime_half_day,
      tolerance: Number(cfg.worktime_tolerance_minutes) || 0,
      lateTolerance: Number(cfg.late_tolerance_minutes) || 0,
      roundingTolerance: cfg.rounding_tolerance_minutes == null
        ? 6
        : Number(cfg.rounding_tolerance_minutes) || 0,
    }
    worktimeMatrix.value = {}
    for (const [type, fams] of Object.entries(cfg.worktime_templates || {})) {
      worktimeMatrix.value[type] = {}
      for (const fam of FAMILIES) {
        worktimeMatrix.value[type][fam.key] = String(fams?.[fam.key] || '')
      }
    }

    const fromPatterns = Array.isArray(wpRes?.data)
      ? [...new Set(wpRes.data.map((w) => w.employee_type).filter(Boolean))].sort()
      : []
    const fromConfig = [
      ...Object.keys(cfg.detection_windows || {}),
      ...Object.keys(cfg.worktime_templates || {}),
    ]
    employeeTypes.value = [...new Set([...fromPatterns, ...fromConfig])].sort()
    for (const type of employeeTypes.value) ensureTypeRow(type)

    perPage.value = Number(cfg.max_employees_in_list) || 20

    // Tab tampilan: label sumber + tab buatan HR (klik-tempel kode).
    displayGroupLabel.value = cfg.display_group_label || 'MANAJEMEN GAJI'
    displayTabs.value = Array.isArray(cfg.display_tabs)
      ? cfg.display_tabs.map((t) => ({ id: String(t.id), name: String(t.name || ''), codes: [...(t.codes || [])] }))
      : []
    if (!displayTabs.value.some((t) => t.id === activeDisplayTab.value)) {
      activeDisplayTab.value = displayTabs.value[0]?.id ?? null
    }

    // Master group untuk dropdown sumber kode tab tampilan.
    groupLoading.value = true
    groupError.value = ''
    try {
      groupLabels.value = grpRes?.labels || []
      groupMasters.value = grpRes?.masters || []
      if (!groupLabels.value.includes(displayGroupLabel.value) && groupLabels.value.length > 0) {
        displayGroupLabel.value = groupLabels.value.includes('MANAJEMEN GAJI')
          ? 'MANAJEMEN GAJI'
          : groupLabels.value[0]
      }
    } catch {
      groupError.value = 'Gagal memuat group karyawan.'
    } finally {
      groupLoading.value = false
    }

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
    const defStart = toHMS(defaultWin.value.start)
    const defEnd = toHMS(defaultWin.value.end)
    if (!defStart || !defEnd) {
      saveMsg.value = { success: false, message: 'Window bawaan wajib diisi (format jam).' }
      return
    }

    const windows = {}
    for (const [type, fams] of Object.entries(matrix.value)) {
      for (const fam of FAMILIES) {
        const start = toHMS(fams[fam.key]?.start)
        const end = toHMS(fams[fam.key]?.end)
        // Baris setengah isi diabaikan → kombinasi itu memakai bawaan.
        if (!start && !end) continue
        if (!start || !end) {
          saveMsg.value = { success: false, message: `${type} · ${fam.key}: mulai & selesai wajib diisi keduanya.` }
          return
        }
        windows[type] ??= {}
        windows[type][fam.key] = { start, end }
      }
    }

    const worktimeTemplates = {}
    for (const [type, fams] of Object.entries(worktimeMatrix.value)) {
      for (const fam of FAMILIES) {
        const rule = String(fams?.[fam.key] || '').trim()
        if (!rule) continue
        worktimeTemplates[type] ??= {}
        worktimeTemplates[type][fam.key] = rule
      }
    }

    const payload = {
      ...passthrough.value,
      max_employees_in_list: Math.min(100, Math.max(1, parseInt(perPage.value) || 20)),
      detection_default: { start: defStart, end: defEnd },
      detection_windows: windows,
      display_group_label: displayGroupLabel.value,
      display_tabs: displayTabs.value.map((t) => ({
        id: String(t.id),
        name: String(t.name || '').slice(0, 100),
        codes: [...new Set(t.codes || [])],
      })),
      worktime_half_day: !!worktime.value.halfDay,
      worktime_tolerance_minutes: Math.max(0, parseInt(worktime.value.tolerance) || 0),
      late_tolerance_minutes: Math.max(0, parseInt(worktime.value.lateTolerance) || 0),
      rounding_tolerance_minutes: Math.max(0, parseInt(worktime.value.roundingTolerance) || 0),
      worktime_templates: worktimeTemplates,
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

// ── Tab tampilan: kode sumber + CRUD tab + tempel/lepas kode (klik) ──

const labelCodes = computed(() =>
  groupMasters.value
    .filter((m) => m.group_label === displayGroupLabel.value)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

const activeDisplayTabObj = computed(() =>
  displayTabs.value.find((t) => t.id === activeDisplayTab.value) || null,
)

function addDisplayTab() {
  const name = newTabName.value.trim()
  if (!name) return
  const id = `view-${Date.now().toString(36)}`
  displayTabs.value.push({ id, name, codes: [] })
  activeDisplayTab.value = id
  newTabName.value = ''
}

function removeDisplayTab(id) {
  displayTabs.value = displayTabs.value.filter((t) => t.id !== id)
  if (activeDisplayTab.value === id) {
    activeDisplayTab.value = displayTabs.value[0]?.id ?? null
  }
}

function attachCode(code) {
  const tab = activeDisplayTabObj.value
  if (!tab || tab.codes.includes(code)) return
  tab.codes.push(code)
}

function detachCode(code) {
  const tab = activeDisplayTabObj.value
  if (!tab) return
  tab.codes = tab.codes.filter((c) => c !== code)
}

// Dibuka ulang = kembali ke sub-tab pertama + muat ulang dari server,
// supaya tidak menyisakan state sesi sebelumnya.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      subTab.value = 'deteksi'
      fetchConfig()
    }
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Manual Sync"
    subtitle="Deteksi otomatis & tab group"
    size="md"
    @close="emit('close')"
  >
    <PageTabs v-model="subTab" :tabs="SUB_TABS" />

    <!-- ── Sub-tab Deteksi ─────────────────────────────── -->
    <div v-if="subTab === 'deteksi'" class="space-y-4">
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

        <p class="text-xs text-(--text-muted)">
          Range scan harian per kombinasi pola & keluarga shift. Fetch Data mencari jam
          masuk <span class="font-medium">dan</span> jam keluar shift di dalam range ini —
          pastikan range mencakup keduanya. <span class="font-medium">Selesai ≤ Mulai</span>
          berarti lewat tengah malam. M/L kosong memakai 06:00–19:00; keluarga lain
          memakai bawaan.
        </p>

        <!-- Window bawaan -->
        <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
          <p class="text-sm font-medium text-(--text-main)">Bawaan <span class="text-xs font-normal text-(--text-muted)">— kombinasi tanpa aturan & keluarga lain</span></p>
          <div class="flex items-center gap-2">
            <div class="ui-field flex-1">
              <label class="ui-label" for="ms-def-start">Mulai</label>
              <input id="ms-def-start" v-model="defaultWin.start" type="time" class="ui-input" :disabled="!canEdit" />
            </div>
            <div class="ui-field flex-1">
              <label class="ui-label" for="ms-def-end">Selesai</label>
              <input id="ms-def-end" v-model="defaultWin.end" type="time" class="ui-input" :disabled="!canEdit" />
            </div>
          </div>
        </div>

        <!-- Matriks per employee_type -->
        <div v-if="employeeTypes.length === 0" class="ui-empty">
          <i class="bx bx-collection"></i>
          <p>Belum ada pola kerja</p>
        </div>

        <div v-for="type in employeeTypes" :key="type"
          class="rounded-md border border-(--border-soft) p-3 space-y-2">
          <p class="text-sm font-medium text-(--text-main)">{{ type }}</p>
          <div v-for="fam in FAMILIES" :key="fam.key" class="flex items-center gap-2">
            <span class="text-xs text-(--text-muted) w-28 shrink-0">{{ fam.label }}</span>
            <input v-model="matrix[type][fam.key].start" type="time" class="ui-input flex-1"
              :aria-label="`${type} ${fam.key} mulai`" :disabled="!canEdit" />
            <span class="text-xs text-(--text-soft)">s/d</span>
            <input v-model="matrix[type][fam.key].end" type="time" class="ui-input flex-1"
              :aria-label="`${type} ${fam.key} selesai`" :disabled="!canEdit" />
          </div>
        </div>

        <!-- Tampilan -->
        <div class="ui-field">
          <label class="ui-label" for="ms-max-list">Karyawan per halaman</label>
          <input id="ms-max-list" v-model.number="perPage" type="number"
            min="1" max="100" class="ui-input w-32" :disabled="!canEdit" />
          <p class="ui-help">Diterapkan ke paginasi tabel setelah disimpan.</p>
        </div>

        <!-- Analisis waktu kerja -->
        <div class="rounded-md border border-(--border-soft) p-3 space-y-3">
          <div>
            <p class="text-sm font-medium text-(--text-main)">Analisis Waktu Kerja</p>
            <p class="text-xs text-(--text-muted)">
              Dipakai tombol <span class="font-medium">Hitung Waktu Kerja</span>. Sel
              template kosong memakai <span class="font-medium">rule_2</span>. Matriks
              ini global untuk halaman Manual Sync, bukan per work base.
            </p>
          </div>

          <label class="flex items-center gap-2 text-sm text-(--text-main)">
            <input v-model="worktime.halfDay" type="checkbox" class="ui-checkbox" :disabled="!canEdit" />
            Aktifkan perhitungan setengah hari
          </label>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div class="ui-field">
              <label class="ui-label" for="ms-wt-tolerance">Toleransi hari kerja (menit)</label>
              <input id="ms-wt-tolerance" v-model.number="worktime.tolerance" type="number"
                min="0" class="ui-input" :disabled="!canEdit" />
              <p class="ui-help">Dipakai saat menentukan hari kerja; review tetap memakai jam sebenarnya.</p>
            </div>
            <div class="ui-field">
              <label class="ui-label" for="ms-wt-late">Toleransi keterlambatan (menit)</label>
              <input id="ms-wt-late" v-model.number="worktime.lateTolerance" type="number"
                min="0" class="ui-input" :disabled="!canEdit" />
            </div>
            <div class="ui-field">
              <label class="ui-label" for="ms-wt-rounding">Toleransi pembulatan overtime (menit)</label>
              <input id="ms-wt-rounding" v-model.number="worktime.roundingTolerance" type="number"
                min="0" max="29" class="ui-input" :disabled="!canEdit" />
              <p class="ui-help">Overtime dibulatkan ke kelipatan 30 menit. Isi 0 untuk tanpa pembulatan.</p>
            </div>
          </div>

          <div class="space-y-2">
            <div class="flex items-center gap-2 text-[11px] font-medium text-(--text-muted)">
              <span class="w-24 shrink-0">Tipe / Keluarga</span>
              <span v-for="fam in FAMILIES" :key="'wt-head-' + fam.key" class="flex-1 text-center">{{ fam.key }}</span>
            </div>
            <div v-for="type in employeeTypes" :key="'wt-' + type" class="flex items-center gap-2">
              <span class="w-24 shrink-0 text-xs font-medium text-(--text-main)">{{ type }}</span>
              <select v-for="fam in FAMILIES" :key="'wt-' + type + '-' + fam.key"
                v-model="worktimeMatrix[type][fam.key]" class="ui-select flex-1 text-xs py-1"
                :aria-label="`${type} ${fam.key} template`" :disabled="!canEdit">
                <option v-for="rule in WORKTIME_RULES" :key="rule.value" :value="rule.value">{{ rule.label }}</option>
              </select>
            </div>
          </div>
        </div>

        <p v-if="!canEdit" class="text-xs text-(--text-muted) italic">
          Butuh izin <span class="font-medium">manage attendance configs</span> untuk mengubah pengaturan.
        </p>
      </template>
    </div>

    <!-- ── Sub-tab Group (tab tampilan tabel) ───────────────── -->
    <div v-else class="space-y-4">
      <div v-if="isLoading || groupLoading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat group…</p>
      </div>

      <div v-else-if="loadError || groupError" class="ui-empty">
        <i class="bx bx-error-circle"></i>
        <p>{{ loadError || groupError }}</p>
        <BaseButton variant="secondary" size="sm" @click="fetchConfig">Coba lagi</BaseButton>
      </div>

      <template v-else>
        <div v-if="saveMsg" class="p-3 rounded-md text-sm font-medium"
          :class="saveMsg.success
            ? 'bg-(--success)/10 text-(--success)'
            : 'bg-(--danger)/10 text-(--danger)'">
          {{ saveMsg.message }}
        </div>

        <p class="text-xs text-(--text-muted)">
          Tab di bawah ini tampil di atas tabel <span class="font-medium">setelah Fetch Data</span>.
          Pilih label group sebagai sumber kode, buat tab, lalu klik kode untuk
          menempelkannya ke tab yang aktif.
        </p>

        <!-- Sumber kode -->
        <div class="ui-field">
          <label class="ui-label" for="ms-group-label">Group karyawan (sumber kode)</label>
          <select id="ms-group-label" v-model="displayGroupLabel" class="ui-select" :disabled="!canEdit">
            <option v-for="label in groupLabels" :key="label" :value="label">{{ label }}</option>
          </select>
        </div>

        <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
          <p class="text-sm font-medium text-(--text-main)">
            Kode {{ displayGroupLabel }}
            <span class="text-xs font-normal text-(--text-muted)">— klik untuk ditempel ke tab aktif</span>
          </p>
          <div v-if="labelCodes.length === 0" class="text-xs text-(--text-muted) italic">
            Tidak ada kode pada label ini.
          </div>
          <div class="flex flex-wrap gap-1.5">
            <button v-for="m in labelCodes" :key="m.id" type="button"
              class="px-2 py-1 text-xs rounded-md border border-(--border-soft) hover:border-(--primary) hover:bg-(--primary)/5 transition disabled:opacity-40"
              :disabled="!canEdit || !activeDisplayTabObj || activeDisplayTabObj.codes.includes(m.code)"
              :title="m.name" @click="attachCode(m.code)">
              + {{ m.code }}
            </button>
          </div>
        </div>

        <!-- Daftar tab tampilan -->
        <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
          <p class="text-sm font-medium text-(--text-main)">Tab tampilan</p>
          <div class="flex items-center gap-2">
            <input v-model="newTabName" type="text" placeholder="cth: Karyawan Jakarta" maxlength="100"
              class="ui-input flex-1" :disabled="!canEdit" @keyup.enter="addDisplayTab" />
            <BaseButton variant="secondary" size="sm" :disabled="!canEdit || !newTabName.trim()" @click="addDisplayTab">
              Tambah
            </BaseButton>
          </div>
          <div v-if="displayTabs.length === 0" class="text-xs text-(--text-muted) italic">
            Belum ada tab — tabel tampil tanpa penyaring group.
          </div>
          <div class="flex flex-wrap gap-1.5">
            <div v-for="t in displayTabs" :key="t.id"
              class="flex items-center gap-1 pl-2 pr-1 py-1 text-xs rounded-md border transition cursor-pointer"
              :class="t.id === activeDisplayTab
                ? 'border-(--primary) bg-(--primary)/10 text-(--primary) font-medium'
                : 'border-(--border-soft) text-(--text-muted)'"
              @click="activeDisplayTab = t.id">
              <input v-model="t.name" type="text" maxlength="100" :disabled="!canEdit"
                class="bg-transparent outline-none w-28 text-xs" @click.stop />
              <span class="text-(--text-soft)">({{ t.codes.length }})</span>
              <button type="button" :disabled="!canEdit" title="Hapus tab"
                class="hover:text-(--danger) disabled:opacity-40" @click.stop="removeDisplayTab(t.id)">
                <i class="bx bx-x"></i>
              </button>
            </div>
          </div>
        </div>

        <!-- Isi tab aktif -->
        <div v-if="activeDisplayTabObj" class="rounded-md border border-(--border-soft) p-3 space-y-2">
          <p class="text-sm font-medium text-(--text-main)">
            Isi tab “{{ activeDisplayTabObj.name }}”
          </p>
          <div v-if="activeDisplayTabObj.codes.length === 0" class="text-xs text-(--text-muted) italic">
            Belum ada kode — klik kode di atas untuk menempel.
          </div>
          <div class="flex flex-wrap gap-1.5">
            <span v-for="code in activeDisplayTabObj.codes" :key="code"
              class="inline-flex items-center gap-1 px-2 py-1 text-xs rounded-md bg-(--primary)/10 text-(--primary) font-medium">
              {{ code }}
              <button type="button" :disabled="!canEdit" title="Lepas kode"
                class="hover:text-(--danger) disabled:opacity-40" @click="detachCode(code)">
                <i class="bx bx-x"></i>
              </button>
            </span>
          </div>
        </div>

        <p v-if="!canEdit" class="text-xs text-(--text-muted) italic">
          Butuh izin <span class="font-medium">manage attendance configs</span> untuk mengubah pengaturan.
        </p>
      </template>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isSaving" :disabled="!canEdit || isLoading" @click="saveConfig">
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
