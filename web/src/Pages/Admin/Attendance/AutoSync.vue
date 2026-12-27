<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Header -->
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Auto Sync Kehadiran</h1>
        <p class="ui-page-sub">
          Sinkronisasi data fingerprint langsung ke attendance prepare — review &amp; koreksi per hari
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton
          variant="primary"
          :disabled="!canCreate || !selectedPeriod || !activeWorkBaseId || !currentPeriod"
          title="Auto Sync: deteksi scan ke att_prepares"
          @click="openFetchModal"
        >
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M23 4v6h-6" />
              <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" />
            </svg>
          </template>
          Auto Sync
        </BaseButton>

        <div class="relative" @click.stop>
          <BaseButton
            variant="secondary"
            :disabled="!canUpdate || !selectedPeriod || !activeWorkBaseId || !currentPeriod"
            title="Lengkapi per tab group"
            @click="toggleLengkapiMenu"
          >
            <template #icon-left>
              <i class="bx bx-check-double text-base"></i>
            </template>
            Lengkapi
            <template #icon-right>
              <i class="bx bx-chevron-down text-base"></i>
            </template>
          </BaseButton>
          <div
            v-if="showLengkapiMenu"
            class="absolute right-0 mt-1 w-60 bg-(--bg-card) border border-(--border-soft) rounded-lg shadow-lg z-30 py-1"
          >
            <div v-if="displayTabs.length === 0" class="px-3 py-2 text-xs text-(--text-muted)">
              Belum ada tab group di Pengaturan.
            </div>
            <button
              v-for="t in displayTabs"
              :key="t.id"
              type="button"
              class="w-full text-left px-3 py-2 text-sm hover:bg-(--bg-elevated) flex items-center justify-between gap-2 text-(--text-main)"
              @click="openLengkapiForTab(t)"
            >
              <span class="truncate">{{ t.name || 'Tanpa nama' }}</span>
              <span class="text-[10px] text-(--text-muted) shrink-0">{{ (t.codes || []).length }} kode</span>
            </button>
          </div>
        </div>

        <BaseButton
          variant="secondary"
          :disabled="!canUpdate || !selectedPeriod || !activeWorkBaseId || !currentPeriod"
          title="Hitung waktu kerja dan waktu lembur"
          @click="openWorktimeModal"
        >
          <template #icon-left>
            <i class="bx bx-time-five text-base"></i>
          </template>
          Hitung Waktu Kerja
        </BaseButton>

        <BaseButton
          variant="secondary"
          :disabled="!canUpdate || !selectedPeriod || !activeWorkBaseId || !currentPeriod"
          title="Kunci baris kehadiran"
          @click="openLockConfirm"
        >
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="11" width="18" height="11" rx="2" ry="2" />
              <path d="M7 11V7a5 5 0 0 1 10 0v4" />
            </svg>
          </template>
          Kunci
        </BaseButton>

        <BaseButton variant="secondary" @click="isSettingsOpen = true" title="Pengaturan halaman">
          <template #icon-left>
            <i class="bx bx-cog text-lg"></i>
          </template>
          Pengaturan
        </BaseButton>
      </div>
    </div>

    <p v-if="!canUpdate || !canCreate" class="text-xs font-medium text-(--warning)">
      Butuh izin <b>tambah/ubah attendances</b> untuk menjalankan aksi dan edit absensi.
    </p>

    <!-- Status banner -->
    <div
      v-if="resultBanner"
      class="p-3 rounded-md text-sm font-medium"
      :class="resultBanner.success
        ? 'bg-(--success)/10 border border-(--success)/30 text-(--success)'
        : 'bg-(--danger)/10 border border-(--danger)/30 text-(--danger)'"
    >
      {{ resultBanner.message }}
      <button type="button" class="ml-2 underline text-xs" @click="resultBanner = null">Tutup</button>
    </div>

    <!-- Tab group karyawan dari Pengaturan -->
    <PageTabs
      v-if="viewTabItems.length > 0"
      v-model="activeViewTab"
      :tabs="viewTabItems"
      aria-label="Tab group karyawan"
    />

    <!-- Kartu statistik -->
    <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
      <BaseCard v-for="stat in statCards" :key="stat.key" padding="p-3" class="text-center">
        <p class="text-2xl font-bold" :class="stat.color">{{ stat.value }}</p>
        <p class="text-xs text-(--text-muted)">{{ stat.label }}</p>
      </BaseCard>
    </div>

    <!-- Panel periode, navigasi minggu, filter -->
    <BaseCard>
      <div class="flex flex-col lg:flex-row lg:items-end lg:justify-between gap-4">
        <div class="ui-field lg:max-w-sm flex-1">
          <label class="ui-label" for="as-period">Periode</label>
          <select id="as-period" v-model="selectedPeriod" class="ui-select" :disabled="isLoading || payPeriods.length === 0">
            <option v-if="payPeriods.length === 0" value="">-- Pilih Periode --</option>
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            class="ui-btn ui-btn-secondary ui-btn-sm w-8 px-0 shrink-0"
            title="Minggu sebelumnya"
            :disabled="!weekStart"
            @click="shiftWeek(-1)"
          >
            <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M15 18l-6-6 6-6" />
            </svg>
          </button>
          <div class="px-2 text-sm font-medium text-(--text-main) whitespace-nowrap text-center min-w-[190px]">
            {{ weekLabel || '—' }}
          </div>
          <button
            type="button"
            class="ui-btn ui-btn-secondary ui-btn-sm w-8 px-0 shrink-0"
            title="Minggu berikutnya"
            :disabled="!weekStart"
            @click="shiftWeek(1)"
          >
            <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M9 18l6-6-6-6" />
            </svg>
          </button>
          <span class="text-xs text-(--text-muted) ml-1 hidden sm:inline">Senin – Minggu</span>
        </div>
      </div>

      <div class="mt-3 pt-3 border-t border-(--border-soft) flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative">
            <svg class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft) pointer-events-none" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="11" cy="11" r="8" /><path d="M21 21l-4.35-4.35" />
            </svg>
            <input v-model="searchQuery" type="text" placeholder="Cari karyawan..." class="ui-input ui-input-icon w-56" />
          </div>
          <select v-model="filterBagian" class="ui-select w-44">
            <option value="">Semua Bagian</option>
            <option v-for="b in bagianOptions" :key="b" :value="b">{{ b }}</option>
          </select>
          <select v-model="filterStatus" class="ui-select w-40">
            <option value="">Semua Status</option>
            <option value="hadir">Hadir</option>
            <option value="lembur">Lembur</option>
            <option value="absen">Absen</option>
            <option value="cuti">Cuti</option>
            <option value="izin">Izin</option>
            <option value="sakit">Sakit</option>
            <option value="perhatian">Perhatian</option>
          </select>
        </div>
        <div class="flex items-center gap-2 text-sm text-(--text-muted)">
          <div v-if="isLoading" class="flex items-center gap-1">
            <svg class="w-4 h-4 animate-spin" viewBox="0 0 24 24" fill="none">
              <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="2" stroke-dasharray="31.4 31.4" />
            </svg>
            Memuat data...
          </div>
          <span v-else>
            <i class="bx bx-info-circle text-base align-middle mr-1"></i>
            Klik cell untuk edit absensi
          </span>
        </div>
      </div>
    </BaseCard>

    <!-- Tabel roster mingguan -->
    <BaseCard padding="p-0" class="overflow-hidden">
      <div
        class="overflow-y-auto"
        :class="editing ? 'overflow-x-auto' : 'overflow-x-hidden'"
        style="max-height: var(--table-max-h)"
      >
        <table class="ui-table" :class="editing ? '' : 'table-fixed'">
          <thead class="sticky top-0 z-20 shadow-sm">
            <tr>
              <th class="sticky left-0 z-30" :class="editing ? 'min-w-[210px]' : 'w-[170px]'">Nama</th>
              <th
                v-for="d in weekDates"
                :key="d.date"
                class="text-center"
                :class="[editing ? 'min-w-[160px]' : '', d.isSunday ? 'bg-(--danger)/20' : '']"
              >
                <div>{{ formatShort(d.date) }}</div>
                <div class="text-[10px]">{{ d.dayName }}</div>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="emp in filteredEmployees" :key="emp.id">
              <td class="sticky left-0 bg-(--bg-card) py-0 font-medium text-(--text-main) z-10">
                <div class="py-2">
                  <div class="text-sm font-semibold">{{ emp.name }}</div>
                  <div class="text-xs text-(--text-muted)">{{ emp.nip || '-' }}</div>
                  <div class="text-xs text-(--text-soft)">{{ emp.bagian || '-' }}</div>
                </div>
              </td>

              <td
                v-for="d in weekDates"
                :key="d.date"
                class="px-2 py-0 align-top border-l border-(--border-soft)/30 transition"
                :class="[
                  d.isSunday ? 'bg-(--danger)/20' : '',
                  !d.inPeriod ? 'opacity-40' : '',
                  canUpdate && d.inPeriod && !getRow(emp.id, d.date)?.is_locked && !editing ? 'cursor-pointer hover:bg-(--bg-elevated)' : '',
                ]"
                @click="!isEditingCell(emp.id, d) && openCell(emp, d)"
              >
                <!-- Mode edit inline -->
                <div v-if="isEditingCell(emp.id, d)" class="py-2 space-y-1.5 text-left cursor-default" @click.stop>
                  <div v-if="editing.error" class="text-[10px] text-(--danger) leading-tight">
                    {{ editing.error }}
                  </div>
                  <div class="flex items-start gap-1.5">
                    <div class="flex-1 min-w-0">
                      <label class="block text-[10px] text-(--text-soft)">Masuk</label>
                      <input
                        v-model="editing.form.check_in"
                        type="time"
                        class="ui-input text-xs py-1 px-1.5 w-full min-w-0"
                        @change="onTimeChanged"
                      />
                    </div>
                    <div class="flex-1 min-w-0">
                      <label class="block text-[10px] text-(--text-soft)">Keluar</label>
                      <input
                        v-model="editing.form.check_out"
                        type="time"
                        class="ui-input text-xs py-1 px-1.5 w-full min-w-0"
                        @change="onTimeChanged"
                      />
                    </div>
                  </div>
                  <div class="flex items-start gap-1.5">
                    <div class="flex-1">
                      <label class="block text-[10px] text-(--text-soft)">Hari kerja</label>
                      <select
                        v-model.number="editing.form.hari_kerja"
                        class="ui-select text-xs py-1 px-1.5 w-full"
                        @change="onHariKerjaChanged"
                      >
                        <option :value="-1">-1</option>
                        <option :value="0">0</option>
                        <option :value="1">1</option>
                        <option :value="0.75">0.75</option>
                        <option :value="0.5">0.5</option>
                      </select>
                    </div>
                    <div class="flex-1">
                      <label class="block text-[10px] text-(--text-soft)">
                        {{ editing.isLmDay ? 'LM (menit)' : 'Lembur (menit)' }}
                      </label>
                      <input
                        v-model="editing.form.minutes"
                        type="number"
                        min="0"
                        step="1"
                        class="ui-input text-xs py-1 px-1.5 w-full"
                        @input="onMinutesInput"
                      />
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-1">
                    <span class="ui-badge h-4 px-1.5 text-[10px] font-semibold ui-badge-neutral">
                      HK {{ editing.form.hari_kerja }}
                    </span>
                    <span
                      v-if="editing.preview"
                      class="ui-badge h-4 px-1.5 text-[10px] font-semibold ui-badge-warning"
                    >
                      {{ editing.isLmDay ? 'LM' : 'OT' }}
                      {{ editing.isLmDay ? editing.preview.lm_count : editing.preview.overtime_count }}
                    </span>
                    <span v-if="editing.previewLoading" class="text-[10px] text-(--text-muted)">menghitung…</span>
                  </div>
                  <div class="flex flex-wrap items-center gap-1">
                    <span
                      v-if="editing.preview?.status"
                      class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                      :class="statusBadgeClass(editing.preview.status)"
                    >
                      {{ statusLabel(editing.preview.status) }}
                    </span>
                    <span
                      v-if="editing.preview?.review_status"
                      class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                      :class="reviewBadgeClass(editing.preview.review_status)"
                    >
                      {{ reviewLabel(editing.preview.review_status) }}
                    </span>
                  </div>
                  <div class="flex items-center justify-end gap-1 pt-1">
                    <button
                      type="button"
                      class="ui-btn ui-btn-secondary ui-btn-sm px-2 h-7"
                      title="Batal"
                      :disabled="editing.saving"
                      @click.stop="closeEdit"
                    >
                      ✕
                    </button>
                    <button
                      type="button"
                      class="ui-btn ui-btn-primary ui-btn-sm px-2 h-7"
                      title="Simpan"
                      :disabled="editing.saving"
                      @click.stop="saveEdit"
                    >
                      {{ editing.saving ? '…' : '✓' }}
                    </button>
                  </div>
                </div>

                <!-- Mode tampil -->
                <div v-else class="py-2 space-y-1 text-center">
                  <template v-if="getRow(emp.id, d.date)">
                    <div class="text-xs font-mono text-(--text-main)">
                      {{ timeHM(getRow(emp.id, d.date).check_in) || '--:--' }}
                      <span class="text-(--text-soft)">–</span>
                      {{ timeHM(getRow(emp.id, d.date).check_out) || '--:--' }}
                    </div>
                    <div class="flex flex-wrap items-center justify-center gap-1">
                      <span class="text-[10px] text-(--text-soft)">
                        HK {{ getRow(emp.id, d.date).hari_kerja != null ? getRow(emp.id, d.date).hari_kerja : '-' }}
                      </span>
                      <span
                        v-if="otBadge(getRow(emp.id, d.date))"
                        class="ui-badge h-4 px-1.5 text-[10px] font-semibold ui-badge-warning"
                      >
                        {{ otBadge(getRow(emp.id, d.date)) }}
                      </span>
                    </div>
                    <div class="flex flex-wrap items-center justify-center gap-1">
                      <span
                        class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                        :class="statusBadgeClass(getRow(emp.id, d.date).status)"
                      >
                        {{ statusLabel(getRow(emp.id, d.date).status) }}
                      </span>
                      <span
                        v-if="getRow(emp.id, d.date).review_status"
                        class="ui-badge h-4 px-1.5 text-[10px] font-semibold"
                        :class="reviewBadgeClass(getRow(emp.id, d.date).review_status)"
                      >
                        {{ reviewLabel(getRow(emp.id, d.date).review_status) }}
                      </span>
                    </div>
                    <div v-if="getRow(emp.id, d.date).is_locked" class="text-[10px] text-(--text-muted)">
                      <i class="bx bxs-lock-alt"></i> Terkunci
                    </div>
                  </template>
                  <template v-else>
                    <span class="text-xs text-(--text-soft)">—</span>
                  </template>
                </div>
              </td>
            </tr>

            <tr v-if="filteredEmployees.length === 0">
              <td :colspan="weekDates.length + 1">
                <div class="ui-empty">
                  <div v-if="isLoading" class="ui-spinner"></div>
                  <i v-else class="bx bx-inbox"></i>
                  <p>{{ isLoading ? 'Memuat data…' : emptyMessage }}</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <div class="flex justify-between items-center text-sm text-(--text-muted)">
      <span>{{ isLoading ? 'Memuat...' : `Menampilkan ${filteredEmployees.length} karyawan` }}</span>
      <span v-if="filteredEmployees.length !== employees.length">dari {{ employees.length }} karyawan</span>
    </div>

    <!-- Drawer pengaturan -->
    <AutoSyncSettingsOffcanvas
      :show="isSettingsOpen"
      @close="isSettingsOpen = false"
      @saved="onSettingsSaved"
    />

    <!-- Modal pilih karyawan Auto Sync -->
    <FetchEmployeesModal
      :show="isFetchModalOpen"
      :period-id="selectedPeriod"
      :start-date="currentPeriod?.start || ''"
      :end-date="currentPeriod?.end || ''"
      :work-base-id="activeWorkBaseId"
      title="Auto Sync — Pilih Karyawan"
      submit-label="Auto Sync"
      employees-endpoint="/api/v1/attendance/auto-sync/employees"
      action-endpoint="/api/v1/attendance/auto-sync/fetch"
      @close="isFetchModalOpen = false"
      @processed="onFetchProcessed"
    />

    <!-- Modal pilih karyawan Hitung Waktu Kerja -->
    <WorktimeModal
      :show="isWorktimeOpen"
      :period-id="selectedPeriod"
      :start-date="currentPeriod?.start || ''"
      :end-date="currentPeriod?.end || ''"
      :work-base-id="activeWorkBaseId"
      title="Hitung Waktu Kerja — Pilih Karyawan"
      submit-label="Hitung Waktu Kerja"
      employees-endpoint="/api/v1/attendance/auto-sync/employees"
      action-endpoint="/api/v1/attendance/auto-sync/worktime"
      @close="isWorktimeOpen = false"
      @processed="onWorktimeProcessed"
    />

    <!-- Modal konfirmasi Lengkapi per tab -->
    <BaseModal
      :show="!!lengkapiTarget"
      :title="`Lengkapi — ${lengkapiTarget?.name || ''}`"
      size="md"
      :closeable="!isLengkapiRunning"
      @close="closeLengkapiModal"
    >
      <div class="space-y-4">
        <div v-if="lengkapiError" class="p-3 rounded-md text-sm font-medium bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
          {{ lengkapiError }}
        </div>
        <p class="ui-help">
          Melengkapi baris <span class="font-medium">belum lengkap</span> milik karyawan pada tab
          <span class="font-medium">{{ lengkapiTarget?.name }}</span>
          untuk periode {{ currentPeriod?.name || '' }}.
          Baris yang sudah lengkap atau terkunci tidak disentuh.
        </p>
        <label class="flex items-center gap-2 text-sm text-(--text-main)">
          <input v-model="lengkapiFillAbsen" type="checkbox" class="ui-checkbox" :disabled="isLengkapiRunning" />
          Lengkapi Absen (isi sisi jam yang kosong dari jadwal shift)
        </label>
      </div>
      <template #footer>
        <BaseButton variant="ghost" :disabled="isLengkapiRunning" @click="closeLengkapiModal">Batal</BaseButton>
        <BaseButton variant="primary" :loading="isLengkapiRunning" @click="runLengkapi">
          Proses Lengkapi
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Konfirmasi Kunci -->
    <ConfirmDialog
      :show="isLockConfirmOpen"
      title="Kunci Kehadiran"
      :message="lockConfirmMessage"
      confirm-text="Kunci"
      cancel-text="Batal"
      variant="primary"
      :loading="isLocking"
      @confirm="runLock"
      @cancel="closeLockConfirm"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import ConfirmDialog from '@/Components/ConfirmDialog.vue'
import PageTabs from '@/Components/PageTabs.vue'
import AutoSyncSettingsOffcanvas from './Components/AutoSyncSettingsOffcanvas.vue'
import FetchEmployeesModal from './Components/FetchEmployeesModal.vue'
import WorktimeModal from './Components/WorktimeModal.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'

const { get, post } = useApi()
const auth = useAuth()
const route = useRoute()
const workBase = useWorkBaseStore()

const canCreate = computed(() => auth.canCreate('attendances'))
const canUpdate = computed(() => auth.canUpdate('attendances'))

// ── Konteks work_base ──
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
const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)

// ── Helpers tanggal (lokal, tanpa toISOString agar tidak mundur sehari) ──
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
const DAY_NAMES = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']

function localIsoDate(date = new Date()) {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}
function parseIso(iso) {
  const [y, m, d] = String(iso || '').split('-').map(Number)
  return new Date(y || 1970, (m || 1) - 1, d || 1)
}
function isoFromDate(date) {
  return localIsoDate(date)
}
function addDaysIso(iso, n) {
  const d = parseIso(iso)
  d.setDate(d.getDate() + n)
  return isoFromDate(d)
}
function mondayOfIso(iso) {
  const d = parseIso(iso)
  const day = d.getDay()
  d.setDate(d.getDate() + (day === 0 ? -6 : 1 - day))
  return isoFromDate(d)
}
function formatShort(iso) {
  const d = parseIso(iso)
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}`
}

// ── State ──
const resultBanner = ref(null)
const payPeriods = ref([])
const selectedPeriod = ref('')
const weekStart = ref('')
const isLoading = ref(false)
const searchQuery = ref('')
const filterBagian = ref('')
const filterStatus = ref('')
const employees = ref([])
const rowsMap = ref({})
const leaveTypes = ref([])
const stats = ref({})
const displayTabs = ref([])
const activeViewTab = ref(null)

const isSettingsOpen = ref(false)
const isFetchModalOpen = ref(false)
const isWorktimeOpen = ref(false)
const showLengkapiMenu = ref(false)
const lengkapiTarget = ref(null)
const lengkapiFillAbsen = ref(false)
const lengkapiError = ref('')
const isLengkapiRunning = ref(false)
const isLockConfirmOpen = ref(false)
const isLocking = ref(false)

const currentPeriod = computed(() =>
  payPeriods.value.find((p) => String(p.id) === String(selectedPeriod.value)) || null,
)

const viewTabItems = computed(() =>
  displayTabs.value.map((t) => ({ key: String(t.id), label: t.name || 'Tanpa nama', icon: 'bx bx-group' })),
)
const activeViewTabObj = computed(() =>
  displayTabs.value.find((t) => String(t.id) === String(activeViewTab.value)) || null,
)
const activeTabCodes = computed(() => {
  const codes = activeViewTabObj.value?.codes
  return Array.isArray(codes) ? codes : []
})
const activeViewTabKey = computed(() => (activeViewTab.value == null ? '' : String(activeViewTab.value)))

const weekDates = computed(() => {
  if (!weekStart.value) return []
  const p = currentPeriod.value
  return Array.from({ length: 7 }, (_, i) => {
    const iso = addDaysIso(weekStart.value, i)
    const d = parseIso(iso)
    return {
      date: iso,
      day: d.getDate(),
      dayName: DAY_NAMES[d.getDay()],
      isSunday: d.getDay() === 0,
      inPeriod: !!p && iso >= p.start && iso <= p.end,
    }
  })
})

const weekLabel = computed(() => {
  if (weekDates.value.length === 0) return ''
  return `${formatShort(weekDates.value[0].date)} – ${formatShort(weekDates.value[6].date)}`
})

const effectiveRange = computed(() => {
  const p = currentPeriod.value
  if (!p || weekDates.value.length === 0) return null
  const start = weekDates.value[0].date > p.start ? weekDates.value[0].date : p.start
  const end = weekDates.value[6].date < p.end ? weekDates.value[6].date : p.end
  return start <= end ? { start, end } : null
})

const statCards = computed(() => [
  { key: 'hadir', label: 'Hadir', value: stats.value.hadir ?? 0, color: 'text-(--success)' },
  { key: 'absen', label: 'Absen', value: stats.value.absen ?? 0, color: 'text-(--danger)' },
  { key: 'cuti', label: 'Cuti', value: stats.value.cuti ?? 0, color: 'text-(--primary)' },
  { key: 'izin', label: 'Izin', value: stats.value.izin ?? 0, color: 'text-(--warning)' },
  { key: 'sakit', label: 'Sakit', value: stats.value.sakit ?? 0, color: 'text-purple-600' },
  { key: 'perhatian_terkunci', label: 'Perhatian Terkunci', value: stats.value.perhatian_terkunci ?? 0, color: 'text-(--danger)' },
])

function rowKey(empId, date) {
  return `${empId}|${date}`
}
function getRow(empId, date) {
  return rowsMap.value[rowKey(empId, date)] || null
}

// ── Label & badge status ──
const FIXED_STATUS_LABELS = { hadir: 'Hadir', lembur: 'Lembur', absent: 'Absen', off: 'Off', libur: 'Libur' }
function leaveTypeName(code) {
  const c = String(code || '').toLowerCase()
  const lt = leaveTypes.value.find((t) => String(t.code || '').toLowerCase() === c)
  return lt?.name || ''
}
function statusLabel(status) {
  const k = String(status || '').toLowerCase()
  if (!k) return '-'
  if (FIXED_STATUS_LABELS[k]) return FIXED_STATUS_LABELS[k]
  return leaveTypeName(k) || k.toUpperCase()
}
function statusBadgeClass(status) {
  const k = String(status || '').toLowerCase()
  if (k === 'hadir') return 'ui-badge-success'
  if (k === 'lembur') return 'ui-badge-warning'
  if (k === 'absent') return 'ui-badge-danger'
  if (k === 'off' || k === 'libur') return 'ui-badge-neutral'
  if (leaveTypeName(k)) return 'ui-badge-primary'
  return 'ui-badge-neutral'
}
function reviewLabel(review) {
  const map = {
    cek: 'Cek', perhatian: 'Perhatian', lengkap: 'Lengkap',
    tidak_lengkap: 'Tidak Lengkap', under_hour: 'Under Hour', over_hour: 'Over Hour',
  }
  return map[review] || review || ''
}
function reviewBadgeClass(review) {
  const map = {
    cek: 'ui-badge-warning', perhatian: 'ui-badge-danger', lengkap: 'ui-badge-success',
    tidak_lengkap: 'ui-badge-warning', under_hour: 'ui-badge-warning', over_hour: 'ui-badge-danger',
  }
  return map[review] || 'ui-badge-neutral'
}
function statusCategory(status) {
  const k = String(status || '').toLowerCase()
  if (k === 'hadir') return 'hadir'
  if (k === 'lembur') return 'lembur'
  if (k === 'absent') return 'absen'
  if (['izin', 'itm', 'imt', 'ipa', 'izn'].includes(k)) return 'izin'
  if (['sakit', 'skt'].includes(k)) return 'sakit'
  if (k === 'cuti' || leaveTypeName(k)) return 'cuti'
  return ''
}
function timeHM(value) {
  if (!value) return ''
  const s = String(value)
  const m = s.match(/[T ](\d{2}:\d{2})/)
  if (m) return m[1]
  const start = s.match(/^(\d{2}:\d{2})/)
  return start ? start[1] : ''
}
function otBadge(row) {
  if (!row) return ''
  const parts = []
  if (Number(row.overtime) > 0) parts.push(`OT ${row.overtime}${Number(row.overtime_count) > 0 ? ` · ${row.overtime_count}` : ''}`)
  if (Number(row.lm) > 0) parts.push(`LM ${row.lm}${Number(row.lm_count) > 0 ? ` · ${row.lm_count}` : ''}`)
  return parts.join(' / ')
}

// ── Filter ──
const bagianOptions = computed(() =>
  [...new Set(employees.value.map((e) => e.bagian).filter(Boolean))].sort(),
)
function employeeMatchesFilters(emp) {
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    const hay = `${emp.name || ''} ${emp.nip || ''} ${emp.bagian || ''}`.toLowerCase()
    if (!hay.includes(q)) return false
  }
  if (filterBagian.value && emp.bagian !== filterBagian.value) return false
  if (filterStatus.value) {
    let matched = false
    for (const d of weekDates.value) {
      if (!d.inPeriod) continue
      const row = getRow(emp.id, d.date)
      if (!row) continue
      if (filterStatus.value === 'perhatian') {
        if (row.review_status === 'perhatian') { matched = true; break }
      } else if (statusCategory(row.status) === filterStatus.value) {
        matched = true
        break
      }
    }
    if (!matched) return false
  }
  return true
}
const filteredEmployees = computed(() => employees.value.filter(employeeMatchesFilters))
const emptyMessage = computed(() => {
  if (!selectedPeriod.value || !activeWorkBaseId.value) return 'Pilih periode dan work base terlebih dahulu.'
  if (!effectiveRange.value) return 'Minggu ini berada di luar periode terpilih.'
  if (employees.value.length > 0) return 'Tidak ada karyawan yang cocok dengan filter.'
  return 'Belum ada data — jalankan Auto Sync untuk mengisi att_prepares.'
})

// ── Pemuatan data ──
async function fetchDisplayConfig() {
  try {
    const res = await get('/api/v1/attendance/configs/auto-sync')
    const cfg = res.data?.config || res.config || {}
    applyDisplayConfig(cfg)
  } catch {
    displayTabs.value = []
  }
}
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
function onSettingsSaved(cfg) {
  applyDisplayConfig(cfg)
  loadScoped({ silent: true })
}

async function fetchPayPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    const list = Array.isArray(res.data) ? res.data : []
    payPeriods.value = list
      .filter((p) => (p.start_date || p.start) && (p.end_date || p.end))
      .map((p) => ({
        id: p.id,
        name: p.name,
        start: p.start_date || p.start,
        end: p.end_date || p.end,
        label: `${p.name} (${p.start_date || p.start} - ${p.end_date || p.end})`,
      }))
    if (payPeriods.value.length > 0 && !payPeriods.value.some((p) => String(p.id) === String(selectedPeriod.value))) {
      const today = localIsoDate()
      selectedPeriod.value = payPeriods.value.find((p) => p.start <= today && today <= p.end)?.id
        ?? payPeriods.value[0].id
    }
  } catch (e) {
    payPeriods.value = []
    resultBanner.value = { success: false, message: 'Gagal memuat periode: ' + (e.message || '') }
  }
}

let loadSeq = 0
async function loadScoped({ silent = false } = {}) {
  if (!ready.value || !selectedPeriod.value || !activeWorkBaseId.value) {
    if (!silent) {
      employees.value = []
      rowsMap.value = {}
      stats.value = {}
    }
    return
  }
  const p = currentPeriod.value
  if (!p) return
  const seq = ++loadSeq
  if (!silent) isLoading.value = true
  try {
    const codes = activeTabCodes.value
    const statsParams = new URLSearchParams({
      period_id: String(selectedPeriod.value),
      work_base_id: String(activeWorkBaseId.value),
      start_date: p.start,
      end_date: p.end,
    })
    codes.forEach((c) => statsParams.append('group_codes[]', c))

    const range = effectiveRange.value
    let dataPromise = Promise.resolve(null)
    if (range) {
      const dataParams = new URLSearchParams({
        period_id: String(selectedPeriod.value),
        work_base_id: String(activeWorkBaseId.value),
        start_date: range.start,
        end_date: range.end,
      })
      codes.forEach((c) => dataParams.append('group_codes[]', c))
      dataPromise = get(`/api/v1/attendance/auto-sync/data?${dataParams.toString()}`)
    }

    const [dataRes, statsRes] = await Promise.all([
      dataPromise,
      get(`/api/v1/attendance/auto-sync/stats?${statsParams.toString()}`),
    ])
    if (seq !== loadSeq) return

    if (dataRes) {
      employees.value = Array.isArray(dataRes.employees) ? dataRes.employees : []
      const map = {}
      for (const row of (dataRes.rows || [])) {
        map[rowKey(row.employee_id, row.date)] = row
      }
      rowsMap.value = map
      leaveTypes.value = Array.isArray(dataRes.leave_types) ? dataRes.leave_types : []
    } else {
      employees.value = []
      rowsMap.value = {}
    }
    stats.value = statsRes || {}
  } catch (e) {
    if (seq === loadSeq) {
      resultBanner.value = { success: false, message: 'Gagal memuat data Auto Sync: ' + (e.message || '') }
    }
  } finally {
    if (seq === loadSeq) isLoading.value = false
  }
}

// ── Navigasi & watcher ──
function shiftWeek(delta) {
  if (!weekStart.value) return
  closeEdit()
  weekStart.value = addDaysIso(weekStart.value, delta * 7)
}

watch(selectedPeriod, () => {
  closeEdit()
  const p = currentPeriod.value
  if (!p) {
    weekStart.value = ''
    return
  }
  const today = localIsoDate()
  const anchor = today >= p.start && today <= p.end ? today : p.start
  weekStart.value = mondayOfIso(anchor)
})

watch([ready, activeWorkBaseId, selectedPeriod, weekStart, activeViewTabKey], () => {
  if (!ready.value) return
  closeEdit()
  loadScoped()
})

// ── Aksi header ──
function openFetchModal() {
  if (!canCreate.value || !selectedPeriod.value || !activeWorkBaseId.value || !currentPeriod.value) return
  closeEdit()
  isFetchModalOpen.value = true
}
async function onFetchProcessed(payload) {
  isFetchModalOpen.value = false
  resultBanner.value = { success: true, message: payload?.message || 'Auto Sync selesai.' }
  await loadScoped({ silent: true })
}

function toggleLengkapiMenu() {
  if (!canUpdate.value) return
  showLengkapiMenu.value = !showLengkapiMenu.value
}
function openLengkapiForTab(tab) {
  showLengkapiMenu.value = false
  if (!canUpdate.value || !currentPeriod.value) return
  closeEdit()
  lengkapiTarget.value = tab
  lengkapiFillAbsen.value = false
  lengkapiError.value = ''
}
function closeLengkapiModal() {
  if (isLengkapiRunning.value) return
  lengkapiTarget.value = null
  lengkapiError.value = ''
}
async function runLengkapi() {
  const tab = lengkapiTarget.value
  const p = currentPeriod.value
  if (!tab || !p || !activeWorkBaseId.value || isLengkapiRunning.value) return
  isLengkapiRunning.value = true
  lengkapiError.value = ''
  try {
    const res = await post('/api/v1/attendance/auto-sync/lengkapi', {
      period_id: selectedPeriod.value,
      work_base_id: activeWorkBaseId.value,
      start_date: p.start,
      end_date: p.end,
      group_codes: Array.isArray(tab.codes) ? tab.codes : [],
      fill_absen: lengkapiFillAbsen.value,
    })
    lengkapiTarget.value = null
    resultBanner.value = { success: res.success !== false, message: res.message || 'Lengkapi selesai.' }
    await loadScoped({ silent: true })
  } catch (e) {
    lengkapiError.value = e.message || 'Gagal memproses lengkapi.'
  } finally {
    isLengkapiRunning.value = false
  }
}

function openWorktimeModal() {
  if (!canUpdate.value || !selectedPeriod.value || !activeWorkBaseId.value || !currentPeriod.value) return
  closeEdit()
  isWorktimeOpen.value = true
}
async function onWorktimeProcessed(payload) {
  isWorktimeOpen.value = false
  resultBanner.value = { success: true, message: payload?.message || 'Hitung waktu kerja selesai.' }
  await loadScoped({ silent: true })
}

const lockConfirmMessage = computed(() => {
  const period = currentPeriod.value
  const wb = workBase.findByCode(activeKey.value)
  const tab = activeViewTabObj.value
  const target = tab ? `tab “${tab.name}”` : 'semua karyawan'
  return `Kunci semua baris kehadiran yang belum terkunci untuk ${target} pada periode ${period?.name || '-'} dan buku ${wb ? `${wb.code} · ${wb.name}` : '-'}? Baris terkunci tidak bisa diubah sampai dibuka kembali.`
})
function openLockConfirm() {
  if (!canUpdate.value || !selectedPeriod.value || !activeWorkBaseId.value || !currentPeriod.value) return
  closeEdit()
  isLockConfirmOpen.value = true
}
function closeLockConfirm() {
  if (!isLocking.value) isLockConfirmOpen.value = false
}
async function runLock() {
  if (isLocking.value) return
  isLocking.value = true
  try {
    const res = await post('/api/v1/attendance/auto-sync/lock', {
      period_id: selectedPeriod.value,
      work_base_id: activeWorkBaseId.value,
      group_codes: activeTabCodes.value,
    })
    isLockConfirmOpen.value = false
    resultBanner.value = { success: true, message: res.message || 'Kunci selesai.' }
    await loadScoped({ silent: true })
  } catch (e) {
    isLockConfirmOpen.value = false
    resultBanner.value = { success: false, message: 'Kunci gagal: ' + (e.message || 'Unknown error') }
  } finally {
    isLocking.value = false
  }
}

// ── Inline edit & preview ──
const editing = ref(null)
let previewTimer = null
let previewSeq = 0

function allowedHariKerjaValue(v) {
  return [-1, 0, 0.5, 0.75, 1].some((x) => Math.abs(x - Number(v)) < 1e-6)
}
function isEditingCell(empId, d) {
  return !!editing.value && editing.value.employeeId === empId && editing.value.date === d.date
}
function closeEdit() {
  clearTimeout(previewTimer)
  previewSeq++
  editing.value = null
}
function openCell(emp, d) {
  if (!canUpdate.value || !d.inPeriod || editing.value) return
  const row = getRow(emp.id, d.date)
  if (row && row.is_locked) return
  const isLmDay = d.isSunday || (row && (row.status === 'lembur' || Number(row.lm) > 0))
  const hariKerja = row && allowedHariKerjaValue(row.hari_kerja) ? Number(row.hari_kerja) : 1
  editing.value = {
    employeeId: emp.id,
    employeeName: emp.name,
    date: d.date,
    dayName: d.dayName,
    row: row || null,
    form: {
      check_in: timeHM(row?.check_in),
      check_out: timeHM(row?.check_out),
      hari_kerja: hariKerja,
      minutes: row ? String(isLmDay ? (row.lm || 0) : (row.overtime || 0)) : '',
    },
    overrideTouched: false,
    isLmDay: !!isLmDay,
    preview: row
      ? {
          status: row.status || '',
          review_status: row.review_status || '',
          overtime: Number(row.overtime || 0),
          overtime_count: Number(row.overtime_count || 0),
          lm: Number(row.lm || 0),
          lm_count: Number(row.lm_count || 0),
          late_minutes: Number(row.late_minutes || 0),
        }
      : { status: '', review_status: '', overtime: 0, overtime_count: 0, lm: 0, lm_count: 0, late_minutes: 0 },
    previewLoading: false,
    saving: false,
    error: '',
  }
}
function schedulePreview(immediate = false) {
  const cur = editing.value
  if (!cur) return
  clearTimeout(previewTimer)
  const run = async () => {
    const active = editing.value
    if (!active) return
    const seq = ++previewSeq
    active.previewLoading = true
    active.error = ''
    try {
      const payload = {
        employee_id: active.employeeId,
        date: active.date,
        check_in: active.form.check_in || '',
        check_out: active.form.check_out || '',
        hari_kerja: Number(active.form.hari_kerja),
      }
      if (active.overrideTouched) {
        const minutes = active.form.minutes === ''
          ? 0
          : Math.max(0, Math.round(Number(active.form.minutes) || 0))
        if (active.isLmDay) payload.lm = minutes
        else payload.overtime = minutes
      }
      const res = await post('/api/v1/attendance/auto-sync/preview', payload)
      if (seq !== previewSeq || editing.value !== active) return
      active.preview = res
      active.isLmDay = !!res.is_lm_day
      if (!active.overrideTouched) {
        active.form.minutes = String(active.isLmDay ? (res.lm ?? 0) : (res.overtime ?? 0))
      }
    } catch (e) {
      if (seq === previewSeq && editing.value === active) {
        active.error = e.message || 'Gagal menghitung preview.'
      }
    } finally {
      if (seq === previewSeq && editing.value === active) active.previewLoading = false
    }
  }
  if (immediate) run()
  else previewTimer = setTimeout(run, 280)
}
function onTimeChanged() {
  const cur = editing.value
  if (!cur) return
  cur.overrideTouched = false
  cur.form.minutes = ''
  schedulePreview()
}
function onMinutesInput() {
  const cur = editing.value
  if (!cur) return
  cur.overrideTouched = true
  schedulePreview()
}
function onHariKerjaChanged() {
  schedulePreview()
}
async function saveEdit() {
  const cur = editing.value
  if (!cur || cur.saving) return
  cur.saving = true
  cur.error = ''
  try {
    const payload = {
      check_in: cur.form.check_in || '',
      check_out: cur.form.check_out || '',
      hari_kerja: Number(cur.form.hari_kerja),
    }
    if (cur.row?.id) {
      payload.id = cur.row.id
    } else {
      payload.employee_id = cur.employeeId
      payload.date = cur.date
    }
    if (cur.overrideTouched) {
      const minutes = cur.form.minutes === ''
        ? 0
        : Math.max(0, Math.round(Number(cur.form.minutes) || 0))
      if (cur.isLmDay) payload.lm = minutes
      else payload.overtime = minutes
    }
    const res = await post('/api/v1/attendance/auto-sync/save', payload)
    if (res?.data) {
      rowsMap.value = { ...rowsMap.value, [rowKey(cur.employeeId, cur.date)]: res.data }
    }
    clearTimeout(previewTimer)
    previewSeq++
    editing.value = null
    resultBanner.value = { success: true, message: res?.message || 'Absensi disimpan.' }
    await loadScoped({ silent: true })
  } catch (e) {
    if (editing.value === cur) cur.error = e.message || 'Gagal menyimpan absensi.'
  } finally {
    if (editing.value === cur) cur.saving = false
  }
}

function closeMenus() {
  showLengkapiMenu.value = false
}

onMounted(async () => {
  document.addEventListener('click', closeMenus)
  await Promise.all([workBase.fetch(), fetchDisplayConfig(), fetchPayPeriods()])
  ready.value = true
  // Jika periode sudah terpilih sebelum ready, pastikan minggu terisi.
  if (!weekStart.value && currentPeriod.value) {
    const p = currentPeriod.value
    const today = localIsoDate()
    const anchor = today >= p.start && today <= p.end ? today : p.start
    weekStart.value = mondayOfIso(anchor)
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('click', closeMenus)
  clearTimeout(previewTimer)
  previewSeq++
})
</script>
