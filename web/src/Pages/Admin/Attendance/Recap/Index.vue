<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Resume Kehadiran</h1>
        <p class="ui-page-sub">
          H. Kerja dihitung langsung (on-the-fly) dari data Auto Sync: sebelum periode berakhir =
          jumlah <code>hari_kerja</code> (nilai −1 mengurangi); setelah periode berakhir = dasar
          hari kerja ({{ baseDays }} hari, atau hari kerja segmen split) − Σ HK 0,5 + Σ HK −1.
          Deduct = absen + izin tidak dibayar.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
        <p class="text-xs text-(--text-soft)">
          Karyawan yang masuk/keluar ≤ 7 hari di tepi periode dihitung dari hari kerja nyata.
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="secondary" title="Pengaturan tab group" @click="isSettingsOpen = true">
          <template #icon-left><i class="bx bx-cog text-lg"></i></template>
          Pengaturan
        </BaseButton>
        <BaseButton
          variant="primary"
          :disabled="!canLoad || !auth.canUpdate('attendances')"
          :loading="isSaving"
          @click="auth.canUpdate('attendances') ? handleSave() : null"
        >
          <template #icon-left><i class="bx bx-save text-lg"></i></template>
          Save Resume
        </BaseButton>
        <BaseButton
          variant="secondary"
          :disabled="!canLoad || !auth.canView('attendance_export')"
          :loading="isExporting"
          @click="auth.canView('attendance_export') ? handleExport() : null"
        >
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Export Excel
        </BaseButton>
      </div>
    </div>

    <!-- Filter -->
    <div class="ui-card">
      <div class="flex flex-wrap items-end gap-4">
        <div class="ui-field">
          <label class="ui-label" for="recap-period">Periode Payroll</label>
          <select id="recap-period" v-model="selectedPeriod" class="ui-select w-64" :disabled="payPeriods.length === 0">
            <option v-if="payPeriods.length === 0" value="">Belum ada periode</option>
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">
              {{ p.name }} ({{ p.start_date }} — {{ p.end_date }})
            </option>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label" for="recap-department">Departemen</label>
          <select id="recap-department" v-model="filterDepartment" class="ui-select w-48">
            <option value="">Semua Departemen</option>
            <option v-for="d in departments" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label" for="recap-search">Cari Karyawan</label>
          <input
            id="recap-search"
            v-model="filterSearch"
            type="text"
            placeholder="Nama atau NIK..."
            class="ui-input w-56"
            @keyup.enter="fetchList()"
          />
        </div>

        <div class="flex items-end gap-2">
          <BaseButton variant="ghost" size="sm" @click="fetchList()">Filter</BaseButton>
          <BaseButton
            v-if="filterSearch || filterDepartment"
            variant="secondary"
            size="sm"
            @click="resetFilter"
          >
            Reset
          </BaseButton>
        </div>
      </div>

      <div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-(--border-soft) pt-3">
        <div class="flex items-center gap-2">
          <label class="text-xs text-(--text-muted)" for="recap-per-page">Tampilkan</label>
          <select id="recap-per-page" v-model.number="perPage" class="ui-select w-20" @change="fetchList()">
            <option :value="25">25</option>
            <option :value="50">50</option>
            <option :value="100">100</option>
            <option :value="200">200</option>
            <option :value="500">500</option>
          </select>
        </div>
        <span class="text-xs text-(--text-muted)">
          Angka dihitung ulang setiap kali halaman dimuat. <strong>Save Resume</strong> hanya
          menyimpan snapshot ke <code>att_records</code>, bukan sumber angka payroll.
        </span>
      </div>
    </div>

    <!-- Tab group karyawan dari Pengaturan -->
    <PageTabs
      v-if="displayTabs.length > 0"
      v-model="activeViewTab"
      :tabs="viewTabItems"
      aria-label="Tab group karyawan"
    />

    <!-- Tabel -->
    <div class="ui-card ui-card-flush">
      <div class="overflow-x-auto">
        <table class="ui-table">
          <thead>
            <tr>
              <th>Karyawan</th>
              <th class="ui-table-num" title="Sebelum periode berakhir = jumlah hari_kerja Auto Sync; setelah berakhir = dasar hari kerja − Σ HK 0,5 + Σ HK −1">H. Kerja</th>
              <th class="ui-table-num" title="Absen + izin tidak dibayar">Deduct</th>
              <th class="ui-table-num">Cuti</th>
              <th class="ui-table-num">Izin</th>
              <th class="ui-table-num">Sakit</th>
              <th class="ui-table-num">Absen</th>
              <th class="ui-table-num">Terlambat</th>
              <th class="ui-table-num">LM</th>
              <th class="ui-table-num">LM Count</th>
              <th class="ui-table-num">Lembur</th>
              <th class="ui-table-num">OT Count</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in records" :key="r.id">
              <td class="whitespace-nowrap">
                <div class="font-medium text-(--text-main)">{{ r.employee?.name }}</div>
                <div class="text-xs text-(--text-muted)">
                  {{ r.employee?.employee_code }} · {{ r.employee?.department?.name || '—' }}
                </div>
              </td>
              <td class="ui-table-num font-medium">
                <template v-if="r.period_started">
                  <span :title="hkTitle(r)">{{ fmtHK(r.hari_kerja) }}</span>
                </template>
                <span v-else class="text-(--text-soft)">—</span>
              </td>
              <td class="ui-table-num text-(--danger)">
                <template v-if="r.period_started">
                  <span :title="`Absen ${r.deduct_absen} + izin tidak dibayar ${r.deduct_izin}`">
                    {{ fmtInt(r.deduct_day) }}
                  </span>
                </template>
                <span v-else class="text-(--text-soft)">—</span>
              </td>
              <td class="ui-table-num">{{ fmtInt(r.cuti) }}</td>
              <td class="ui-table-num">{{ fmtInt(r.izin) }}</td>
              <td class="ui-table-num">{{ fmtInt(r.sakit) }}</td>
              <td class="ui-table-num font-medium text-(--danger)">{{ r.absen }}</td>
              <td class="ui-table-num">{{ r.late_minutes > 0 ? r.late_minutes + ' mnt' : '-' }}</td>
              <td class="ui-table-num">{{ formatMinutes(r.lm) }}</td>
              <td class="ui-table-num">{{ formatMinutes(r.lm_count) }}</td>
              <td class="ui-table-num">{{ formatMinutes(r.lembur) }}</td>
              <td class="ui-table-num">{{ formatMinutes(r.lembur_count) }}</td>
            </tr>

            <tr v-if="isLoading">
              <td colspan="12" class="py-10 text-center text-(--text-muted)">Memuat data...</td>
            </tr>
            <tr v-else-if="records.length === 0">
              <td colspan="12" class="py-10 text-center text-(--text-muted)">
                <div v-if="!ready">Memuat work base...</div>
                <div v-else-if="workBaseTabs.length === 0">Belum ada work base aktif.</div>
                <div v-else-if="!selectedPeriod">Silakan pilih periode untuk melihat data.</div>
                <div v-else>Belum ada karyawan di Karyawan Periode untuk buku ini / tab group ini.</div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <RecapSettingsOffcanvas
      :show="isSettingsOpen"
      @close="isSettingsOpen = false"
      @saved="onSettingsSaved"
    />

    <!-- Pagination -->
    <div v-if="pagination.last_page > 1" class="flex items-center justify-between gap-3">
      <span class="text-xs text-(--text-muted)">Total: {{ pagination.total }} karyawan</span>
      <div class="flex items-center gap-2">
        <BaseButton
          variant="secondary"
          size="sm"
          :disabled="pagination.current_page <= 1"
          @click="fetchList(pagination.current_page - 1)"
        >
          &larr;
        </BaseButton>
        <span class="text-xs text-(--text-muted)">
          Hlm {{ pagination.current_page }}/{{ pagination.last_page }}
        </span>
        <BaseButton
          variant="secondary"
          size="sm"
          :disabled="pagination.current_page >= pagination.last_page"
          @click="fetchList(pagination.current_page + 1)"
        >
          &rarr;
        </BaseButton>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import PageTabs from '@/Components/PageTabs.vue'
import RecapSettingsOffcanvas from '../Components/RecapSettingsOffcanvas.vue'
import { useApi } from '@/composables/useApi'
import { useAuth } from '@/composables/useAuth'
import { useNotification } from '@/composables/useNotification'
import { useWorkBaseStore } from '@/Stores/workBase'

/**
 * **Resume Kehadiran** (`/admin/attendance/recap`).
 *
 * Angka HK & Deduct datang dari `AttendanceRecapService` (satu sumber):
 *   HK = dasar (fixed_working_day, bawaan 25) − (absen + izin tidak dibayar)
 * Karyawan yang masuk/keluar ≤ 7 hari di tepi periode memakai hari kerja nyata.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter**. `work_base_id`
 * selalu dikirim; tanpa buku halaman tidak memanggil API.
 */
const route = useRoute()
const auth = useAuth()
const notification = useNotification()
const workBase = useWorkBaseStore()
const { get, post } = useApi()

const ready = ref(false)
const isLoading = ref(false)
const isSaving = ref(false)
const isExporting = ref(false)

const payPeriods = ref([])
const departments = ref([])
const records = ref([])
const pagination = ref({ current_page: 1, last_page: 1, total: 0 })

const selectedPeriod = ref('')
const filterDepartment = ref('')
const filterSearch = ref('')
const perPage = ref(50)
const baseDays = ref(25)

// ── Tab group dari config `recap` ───────────────────────────────────────
const displayTabs = ref([])
const activeViewTab = ref(null)
const isSettingsOpen = ref(false)

const viewTabItems = computed(() =>
  displayTabs.value.map((t) => ({
    key: String(t.id),
    label: t.name || 'Tanpa nama',
    icon: 'bx bx-group',
  })),
)
const activeViewTabObj = computed(() =>
  displayTabs.value.find((t) => String(t.id) === String(activeViewTab.value)) || null,
)
const activeTabCodes = computed(() => {
  const codes = activeViewTabObj.value?.codes
  return Array.isArray(codes) ? codes : []
})
const activeViewTabKey = computed(() =>
  activeViewTab.value == null ? '' : String(activeViewTab.value),
)

function applyDisplayConfig(cfg) {
  displayTabs.value = Array.isArray(cfg?.display_tabs)
    ? cfg.display_tabs.map((t) => ({
        id: String(t.id),
        name: String(t.name || ''),
        codes: Array.isArray(t.codes) ? t.codes.map(String) : [],
      }))
    : []
  if (!displayTabs.value.some((t) => String(t.id) === String(activeViewTab.value))) {
    activeViewTab.value = displayTabs.value[0] ? String(displayTabs.value[0].id) : null
  }
}

async function loadDisplayConfig() {
  try {
    const res = await get('/api/v1/attendance/configs/recap')
    applyDisplayConfig(res.data?.config || res.config || {})
  } catch {
    displayTabs.value = []
  }
}

function onSettingsSaved(cfg) {
  applyDisplayConfig(cfg)
  fetchList(1)
}

function appendGroupParams(params) {
  activeTabCodes.value.forEach((code) => params.append('group_codes[]', code))
}

// ── Pita work base ───────────────────────────────────────────────────────
const workBaseTabs = computed(() => {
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

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))

const canLoad = computed(() => Boolean(activeWorkBase.value?.id && selectedPeriod.value))

// ── Muat awal ────────────────────────────────────────────────────────────
onMounted(async () => {
  await Promise.all([workBase.fetch(), loadPeriods(), loadDepartments(), loadDisplayConfig()])
  // Pita tab baru tampil setelah `ready`; perubahan tab pertama itulah yang
  // memicu `fetchList()` lewat `watch(activeKey)` — tidak perlu dobel di sini.
  ready.value = true
})

async function loadPeriods() {
  try {
    const response = await get('/api/v1/payroll/periods')
    payPeriods.value = response.data || []

    if (!selectedPeriod.value) {
      selectedPeriod.value = defaultPeriod()?.id ?? ''
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

function defaultPeriod() {
  const today = new Date().toISOString().slice(0, 10)

  return payPeriods.value.find((period) => period.start_date <= today && period.end_date >= today)
    ?? payPeriods.value.find((period) => period.start_date <= today)
    ?? payPeriods.value[0]
    ?? null
}

async function loadDepartments() {
  try {
    const response = await get('/api/organization/departments?per_page=100')
    departments.value = response.data || []
  } catch {
    departments.value = []
  }
}

// ── Data ─────────────────────────────────────────────────────────────────
async function fetchList(page = 1) {
  if (!canLoad.value) {
    records.value = []
    pagination.value = { current_page: 1, last_page: 1, total: 0 }
    return
  }

  isLoading.value = true

  try {
    const params = new URLSearchParams({
      period_id: selectedPeriod.value,
      work_base_id: String(activeWorkBase.value.id),
      per_page: String(perPage.value),
      page: String(page),
    })

    if (filterSearch.value) params.set('search', filterSearch.value)
    if (filterDepartment.value) params.set('department_id', filterDepartment.value)
    appendGroupParams(params)

    const response = await get(`/api/v1/attendance/recap?${params}`)

    records.value = response.data || []
    baseDays.value = response.fixed_days ?? 25
    pagination.value = {
      current_page: response.current_page || 1,
      last_page: response.last_page || 1,
      total: response.total || 0,
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat resume kehadiran.')
    records.value = []
  } finally {
    isLoading.value = false
  }
}

function resetFilter() {
  filterSearch.value = ''
  filterDepartment.value = ''
  fetchList()
}

// Ganti buku atau periode → muat ulang.
watch(activeKey, () => {
  if (ready.value) fetchList()
})

watch(selectedPeriod, () => {
  if (ready.value) fetchList()
})

watch(activeViewTabKey, () => {
  if (ready.value) fetchList(1)
})

// ── Save Resume (snapshot hasil on-the-fly ke att_records) ────────────────
async function handleSave() {
  if (!canLoad.value) return
  if (!confirm('Simpan resume kehadiran (hasil hitungan live) untuk buku & periode ini ke att_records? Data lama diperbarui.')) return

  isSaving.value = true

  try {
    const response = await post('/api/v1/attendance/recap/save', {
      period_id: selectedPeriod.value,
      work_base_id: activeWorkBase.value.id,
    })

    notification.success(response.message || 'Resume kehadiran tersimpan.')
    await fetchList(pagination.value.current_page)
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan resume kehadiran.')
  } finally {
    isSaving.value = false
  }
}

// ── Export ───────────────────────────────────────────────────────────────
async function handleExport() {
  if (!canLoad.value) return

  isExporting.value = true

  try {
    const params = new URLSearchParams({
      period_id: selectedPeriod.value,
      work_base_id: String(activeWorkBase.value.id),
    })

    if (filterSearch.value) params.set('search', filterSearch.value)
    if (filterDepartment.value) params.set('department_id', filterDepartment.value)
    appendGroupParams(params)

    const response = await fetch(`/api/v1/attendance/recap/export?${params}`, {
      headers: {
        Authorization: `Bearer ${localStorage.getItem('token')}`,
        Accept: 'application/json',
      },
    })

    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      throw new Error(payload.message || 'Gagal export Excel.')
    }

    const disposition = response.headers.get('Content-Disposition') || ''
    const match = disposition.match(/filename="?([^";]+)"?/i)
    const filename = match?.[1] || 'Resume_Kehadiran.xlsx'

    const url = URL.createObjectURL(await response.blob())
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal export Excel.')
  } finally {
    isExporting.value = false
  }
}

// ── Tampilan ─────────────────────────────────────────────────────────────
function fmtInt(value) {
  if (value === null || value === undefined || value === '') return '-'

  const number = Number(value)

  return number % 1 === 0 ? number : number.toFixed(1)
}

function fmtHK(value) {
  if (value === null || value === undefined || value === '') return '-'

  const number = Number(value)
  if (!Number.isFinite(number)) return '-'

  return Number(number.toFixed(2))
}

function hkTitle(r) {
  if (r.hk_mode === 'base') {
    return `Dasar ${r.hk_base} hari kerja − Σ HK 0,5 + Σ HK −1 (periode sudah berakhir)`
  }

  return 'Jumlah hari_kerja dari data Auto Sync (periode masih berjalan)'
}

function formatMinutes(minutes) {
  if (!minutes || minutes === 0) return '-'

  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60

  return rest > 0 ? `${hours}.${Math.round(rest / 6)}j` : `${hours}j`
}
</script>
