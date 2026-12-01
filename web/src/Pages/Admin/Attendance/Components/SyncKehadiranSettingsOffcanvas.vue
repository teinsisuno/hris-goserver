<script setup>
/**
 * Pengaturan Sync Kehadiran — offcanvas dua tab:
 *
 * - **Tab Group**: tab tampilan tabel buatan HR (pilih label group sebagai
 *   sumber kode, buat tab, lalu tempel kode ke tiap tab). Pola yang sama
 *   dengan sub-tab Group di ManualSyncSettingsOffcanvas.
 * - **Audit Kehadiran**: toleransi menit, batas lembur, label sumber grup,
 *   dan grup yang dikecualikan dari pemeriksaan Over Hour saat audit.
 *
 * Tersimpan per halaman lewat `attendance_configs` key `sync-kehadiran`.
 * Config satu tingkat (instance) — berlaku sama untuk semua work_base.
 * Kunci config lain yang tidak dikelola form ini dikembalikan utuh saat
 * menyimpan supaya tidak hilang (PUT menimpa seluruh config halaman).
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '../../../../Components/Offcanvas.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'
import { usePermissionStore } from '../../../../Stores/permission'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'saved'])

const PAGE = 'sync-kehadiran'

const { get, put } = useApi()
const permission = usePermissionStore()

const canEdit = computed(() => permission.can('manage attendance configs'))

const isLoading = ref(false)
const isSaving = ref(false)
const loadError = ref('')
const saveMsg = ref(null)

// 'display' = tab tampilan tabel, 'audit' = setelan Audit Kehadiran.
const activeTab = ref('display')

// Tab tampilan tabel: label sumber master group + daftar tab {id, name, codes[]}.
const groupLabels = ref([])
const groupMasters = ref([])
const displayGroupLabel = ref('MANAJEMEN GAJI')
const displayTabs = ref([])
const activeDisplayTab = ref(null)
const newTabName = ref('')
// Audit Kehadiran: toleransi & batas lembur (menit), label sumber grup, dan
// kode grup yang dikecualikan dari pemeriksaan Over Hour.
const auditTolerance = ref(0)
const auditMaxWorkHours = ref(0)
const auditGroupLabel = ref('PERHITUNGAN')
const auditExcludedCodes = ref([])
// Lengkapi JKT: pointing group karyawan Jakarta untuk aksi bulk di halaman Sync.
const jktGroupLabel = ref('PERHITUNGAN')
const jktGroupCodes = ref([])
// Key config lain yang tidak dikelola form ini — dikembalikan utuh saat
// menyimpan supaya tidak hilang (PUT menimpa seluruh config halaman).
const passthrough = ref({})

const MANAGED_KEYS = [
  'display_group_label',
  'display_tabs',
  'audit_tolerance_minutes',
  'audit_max_work_hours',
  'audit_group_label',
  'audit_excluded_group_codes',
  'lengkapi_jkt_group_label',
  'lengkapi_jkt_group_codes',
]

// Nilai menit dari config lama/ kosong dinormalkan ke bilangan bulat >= 0.
function toMinutes(value, fallback = 0) {
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? Math.floor(n) : fallback
}

// Jam boleh desimal (mis. 7.5); nilai tidak valid/negatif menjadi 0.
function toHours(value, fallback = 0) {
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? Math.round(n * 100) / 100 : fallback
}

async function fetchConfig() {
  isLoading.value = true
  loadError.value = ''
  saveMsg.value = null
  try {
    const [cfgRes, grpRes] = await Promise.all([
      get(`/api/v1/attendance/configs/${PAGE}`),
      get('/api/v1/attendance/manual-sync/groups').catch(() => null),
    ])
    const cfg = cfgRes.data?.config || cfgRes.config || {}

    // Tab tampilan: label sumber + tab buatan HR (klik-tempel kode).
    displayGroupLabel.value = cfg.display_group_label || 'MANAJEMEN GAJI'
    displayTabs.value = Array.isArray(cfg.display_tabs)
      ? cfg.display_tabs.map((t) => ({ id: String(t.id), name: String(t.name || ''), codes: [...(t.codes || [])] }))
      : []
    if (!displayTabs.value.some((t) => t.id === activeDisplayTab.value)) {
      activeDisplayTab.value = displayTabs.value[0]?.id ?? null
    }

    // Audit Kehadiran: config lama tanpa kunci ini memakai bawaan.
    auditTolerance.value = toMinutes(cfg.audit_tolerance_minutes, 0)
    auditMaxWorkHours.value = toHours(cfg.audit_max_work_hours, 0)
    auditGroupLabel.value = typeof cfg.audit_group_label === 'string' && cfg.audit_group_label.trim()
      ? cfg.audit_group_label.trim()
      : 'PERHITUNGAN'
    auditExcludedCodes.value = Array.isArray(cfg.audit_excluded_group_codes)
      ? [...new Set(cfg.audit_excluded_group_codes.map((c) => String(c ?? '')).filter(Boolean))]
      : []

    // Lengkapi JKT: pointing group karyawan Jakarta.
    jktGroupLabel.value = typeof cfg.lengkapi_jkt_group_label === 'string' && cfg.lengkapi_jkt_group_label.trim()
      ? cfg.lengkapi_jkt_group_label.trim()
      : 'PERHITUNGAN'
    jktGroupCodes.value = Array.isArray(cfg.lengkapi_jkt_group_codes)
      ? [...new Set(cfg.lengkapi_jkt_group_codes.map((c) => String(c ?? '')).filter(Boolean))]
      : []

    // Master group untuk dropdown sumber kode tab tampilan.
    try {
      groupLabels.value = grpRes?.labels || []
      groupMasters.value = grpRes?.masters || []
      if (!groupLabels.value.includes(displayGroupLabel.value) && groupLabels.value.length > 0) {
        displayGroupLabel.value = groupLabels.value.includes('MANAJEMEN GAJI')
          ? 'MANAJEMEN GAJI'
          : groupLabels.value[0]
      }
    } catch {
      loadError.value = 'Gagal memuat group karyawan.'
      return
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
    const payload = {
      ...passthrough.value,
      display_group_label: displayGroupLabel.value,
      display_tabs: displayTabs.value.map((t) => ({
        id: String(t.id),
        name: String(t.name || '').slice(0, 100),
        codes: [...new Set(t.codes || [])],
      })),
      audit_tolerance_minutes: toMinutes(auditTolerance.value, 0),
      audit_max_work_hours: toHours(auditMaxWorkHours.value, 0),
      audit_group_label: auditGroupLabel.value || 'PERHITUNGAN',
      audit_excluded_group_codes: [...new Set(auditExcludedCodes.value.map(String).filter(Boolean))],
      lengkapi_jkt_group_label: jktGroupLabel.value || 'PERHITUNGAN',
      lengkapi_jkt_group_codes: [...new Set(jktGroupCodes.value.map(String).filter(Boolean))],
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

// ── Tab Audit Kehadiran: label sumber grup + grup yang dikecualikan ──

// Label tersimpan tetap bisa dipilih walau tidak lagi ada di master group,
// supaya config lama tidak diam-diam berubah saat disimpan.
const auditLabelOptions = computed(() => {
  const labels = [...groupLabels.value]
  if (auditGroupLabel.value && !labels.includes(auditGroupLabel.value)) {
    labels.unshift(auditGroupLabel.value)
  }
  return labels
})

const auditGroupOptions = computed(() =>
  groupMasters.value
    .filter((m) => m.group_label === auditGroupLabel.value)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

// Hanya menghitung kode pada label yang sedang tampil — config bisa menyimpan
// kode dari label lain yang tidak terlihat di daftar checkbox.
const auditSelectedCount = computed(
  () => auditGroupOptions.value.filter((m) => auditExcludedCodes.value.includes(m.code)).length,
)

// ── Lengkapi JKT: pointing group Jakarta ──

const jktLabelOptions = computed(() => {
  const labels = [...groupLabels.value]
  if (jktGroupLabel.value && !labels.includes(jktGroupLabel.value)) {
    labels.unshift(jktGroupLabel.value)
  }
  return labels
})

const jktGroupOptions = computed(() =>
  groupMasters.value
    .filter((m) => m.group_label === jktGroupLabel.value)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

const jktSelectedCount = computed(
  () => jktGroupOptions.value.filter((m) => jktGroupCodes.value.includes(m.code)).length,
)

// Dibuka ulang = muat ulang dari server, supaya tidak menyisakan state sesi sebelumnya.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) fetchConfig()
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Sync Kehadiran"
    subtitle="Tab group &amp; audit kehadiran"
    size="md"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <div v-if="isLoading" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat group…</p>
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

        <!-- Tab: Tab Group (tampilan tabel) | Audit Kehadiran | Lengkapi JKT -->
        <div class="grid grid-cols-3 gap-1 p-1 rounded-md bg-(--bg-elevated)" role="tablist">
          <button type="button" role="tab" :aria-selected="activeTab === 'display'"
            class="ui-btn ui-btn-sm"
            :class="activeTab === 'display' ? 'ui-btn-primary' : 'ui-btn-ghost'"
            @click="activeTab = 'display'">
            Tab Group
          </button>
          <button type="button" role="tab" :aria-selected="activeTab === 'audit'"
            class="ui-btn ui-btn-sm"
            :class="activeTab === 'audit' ? 'ui-btn-primary' : 'ui-btn-ghost'"
            @click="activeTab = 'audit'">
            Audit Kehadiran
          </button>
          <button type="button" role="tab" :aria-selected="activeTab === 'jkt'"
            class="ui-btn ui-btn-sm"
            :class="activeTab === 'jkt' ? 'ui-btn-primary' : 'ui-btn-ghost'"
            @click="activeTab = 'jkt'">
            Lengkapi JKT
          </button>
        </div>

        <template v-if="activeTab === 'display'">
          <p class="text-xs text-(--text-muted)">
            Tab di bawah ini tampil di atas tabel. Pilih label group sebagai sumber
            kode, buat tab, lalu klik kode untuk menempelkannya ke tab yang aktif.
          </p>

          <!-- Sumber kode -->
          <div class="ui-field">
            <label class="ui-label" for="sk-group-label">Group karyawan (sumber kode)</label>
            <select id="sk-group-label" v-model="displayGroupLabel" class="ui-select" :disabled="!canEdit">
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
        </template>

        <!-- Tab Audit Kehadiran -->
        <template v-else-if="activeTab === 'audit'">
          <p class="text-xs text-(--text-muted)">
            Setelan ini berlaku untuk <span class="font-medium text-(--text-main)">semua work base</span>
            dan memengaruhi dua pemeriksaan saat audit kehadiran dijalankan:
            <span class="font-medium text-(--text-main)">Under Hour</span> (durasi kurang dari jam kerja)
            dan <span class="font-medium text-(--text-main)">Over Hour</span> (durasi melebihi batas
            total waktu kerja).
            Status kehadiran lain tidak diubah.
          </p>

          <div class="rounded-md border border-(--border-soft) p-3 space-y-3">
            <div class="ui-field">
              <label class="ui-label" for="sk-audit-tolerance">Toleransi waktu kerja (menit)</label>
              <input id="sk-audit-tolerance" v-model.number="auditTolerance" type="number"
                min="0" step="1" inputmode="numeric" class="ui-input" :disabled="!canEdit" />
              <p class="ui-help">
                Kelonggaran <span class="font-medium text-(--text-main)">di bawah</span> jam kerja sebelum
                dinilai Under Hour. Durasi kurang dari jam kerja dikurangi toleransi ini ditandai Under Hour.
                Isi 0 berarti tidak ada kelonggaran.
              </p>
            </div>

            <div class="ui-field">
              <label class="ui-label" for="sk-audit-max-work-hours">Batas total waktu kerja (jam)</label>
              <input id="sk-audit-max-work-hours" v-model.number="auditMaxWorkHours" type="number"
                min="0" step="0.5" inputmode="decimal" class="ui-input" :disabled="!canEdit" />
              <p class="ui-help">
                Over Hour jika selisih check-in dan check-out melebihi batas ini.
                Isi 0 berarti pemeriksaan Over Hour dimatikan. Pengecualian grup di bawah tetap berlaku.
              </p>
            </div>
          </div>

          <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
            <div class="ui-field">
              <label class="ui-label" for="sk-audit-group-label">Label group (sumber kode)</label>
              <select id="sk-audit-group-label" v-model="auditGroupLabel" class="ui-select" :disabled="!canEdit">
                <option v-for="label in auditLabelOptions" :key="label" :value="label">{{ label }}</option>
              </select>
              <p class="ui-help">Pilih label group yang kodenya dipakai untuk mengecualikan karyawan.</p>
            </div>

            <div class="space-y-1">
              <p class="text-sm font-medium text-(--text-main)">
                Kecualikan dari Over Hour
                <span class="text-xs font-normal text-(--text-muted)">
                  ({{ auditSelectedCount }} grup dipilih)
                </span>
              </p>
              <div v-if="auditGroupOptions.length === 0" class="text-xs text-(--text-muted) italic">
                Tidak ada grup pada label ini.
              </div>
              <label v-for="m in auditGroupOptions" :key="m.id"
                class="flex items-center gap-2 text-sm text-(--text-main) cursor-pointer">
                <input v-model="auditExcludedCodes" type="checkbox" :value="m.code"
                  class="ui-checkbox" :disabled="!canEdit" />
                <span>
                  {{ m.code }}
                  <span class="text-(--text-muted)">· {{ m.name }}</span>
                </span>
              </label>
            </div>
          </div>
        </template>

        <!-- Tab Lengkapi JKT -->
        <template v-else>
          <p class="text-xs text-(--text-muted)">
            Tombol <span class="font-medium text-(--text-main)">Lengkapi JKT</span> di halaman Sync
            mengisi jam check-in/check-out karyawan dari jadwal shift. Hanya hari kerja &amp; Sabtu,
            tanpa cuti/izin/sakit dan bukan holiday. Karyawan di luar kode yang dicentang tidak disentuh.
          </p>

          <div class="ui-field">
            <label class="ui-label" for="sk-jkt-group-label">Label group (sumber kode)</label>
            <select id="sk-jkt-group-label" v-model="jktGroupLabel" class="ui-select" :disabled="!canEdit">
              <option v-for="label in jktLabelOptions" :key="label" :value="label">{{ label }}</option>
            </select>
          </div>

          <div class="space-y-1">
            <p class="text-sm font-medium text-(--text-main)">
              Group Jakarta
              <span class="text-xs font-normal text-(--text-muted)">
                ({{ jktSelectedCount }} group dipilih)
              </span>
            </p>
            <div v-if="jktGroupOptions.length === 0" class="text-xs text-(--text-muted) italic">
              Tidak ada grup pada label ini.
            </div>
            <label v-for="m in jktGroupOptions" :key="m.id"
              class="flex items-center gap-2 text-sm text-(--text-main) cursor-pointer">
              <input v-model="jktGroupCodes" type="checkbox" :value="m.code"
                class="ui-checkbox" :disabled="!canEdit" />
              <span>
                {{ m.code }}
                <span class="text-(--text-muted)">· {{ m.name }}</span>
              </span>
            </label>
          </div>
        </template>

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
