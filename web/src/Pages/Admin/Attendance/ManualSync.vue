<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Header -->
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Manual Sync</h1>
        <p class="ui-page-sub">
          Deteksi manual check_in & check_out — koreksi jam scan, lalu simpan
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" @click="isSettingsOpen = true" title="Pengaturan deteksi & group">
          <template #icon-left>
            <i class="bx bx-cog text-lg"></i>
          </template>
          Pengaturan
        </BaseButton>
      </div>
    </div>

    <p v-if="!canSync" class="text-xs font-medium text-(--warning)">
      Butuh izin <b>sync attendances</b> untuk Fetch Data, Save, dan Push Prepare.
    </p>

    <!-- Status Banner -->
    <div v-if="resultBanner" ref="bannerRef" class="p-3 rounded-md text-sm font-medium"
      :class="resultBanner.success
        ? 'bg-(--success)/10 border border-(--success)/30 text-(--success)'
        : 'bg-(--danger)/10 border border-(--danger)/30 text-(--danger)'">
      {{ resultBanner.message }}
      <button class="ml-2 underline text-xs" @click="resultBanner = null">Tutup</button>
    </div>

    <!-- Filter Bar -->
    <BaseCard>
      <!-- Period + Date Range -->
      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <div class="ui-field">
          <label class="ui-label">Periode</label>
          <select v-model="selectedPeriod" :disabled="isLoadingDisplay" class="ui-select">
            <option value="">-- Pilih Periode --</option>
            <option v-for="p in payPeriods" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
        </div>

        <div class="ui-field">
          <label class="ui-label">Dari Tanggal</label>
          <input v-model="startDate" type="date" :min="periodStart" :max="periodEnd" class="ui-input" />
        </div>

        <div class="ui-field">
          <label class="ui-label">Sampai Tanggal</label>
          <input v-model="endDate" type="date" :min="periodStart" :max="periodEnd" class="ui-input" />
        </div>
      </div>

      <!-- Buttons + Search -->
      <div class="mt-4 pt-4 border-t border-(--border-soft) flex flex-wrap items-center gap-3">
        <BaseButton variant="primary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openFetchModal">
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="23 4 23 10 17 10" /><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" />
            </svg>
          </template>
          Fetch Data
        </BaseButton>
        <BaseButton variant="secondary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openLengkapiModal">
          <template #icon-left>
            <i class="bx bx-check-double text-base"></i>
          </template>
          Lengkapi
        </BaseButton>
        <BaseButton variant="secondary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openWorktimeModal">
          <template #icon-left>
            <i class="bx bx-time-five text-base"></i>
          </template>
          Hitung Waktu Kerja
        </BaseButton>
        <div class="relative flex-1 max-w-xs" ref="dropdownRef">
          <div class="relative">
            <svg class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft) pointer-events-none" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="11" cy="11" r="8" /><path d="M21 21l-4.35-4.35" />
            </svg>
            <input
              v-model="employeeSearch"
              type="text"
              placeholder="Cari karyawan..."
              class="ui-input ui-input-icon"
              @focus="showEmployeeDropdown = true"
              @click="showEmployeeDropdown = true"
            />
            <button v-if="selectedEmployee" @click.stop="clearEmployee"
              class="absolute right-2 top-1/2 -translate-y-1/2 text-(--text-soft) hover:text-(--text-main)">
              <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
            <svg v-else @click.stop="toggleDropdown"
              class="w-3.5 h-3.5 absolute right-2.5 top-1/2 -translate-y-1/2 text-(--text-soft) cursor-pointer"
              viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <polyline points="6 9 12 15 18 9" />
            </svg>
          </div>
          <!-- Dropdown -->
          <div v-if="showEmployeeDropdown"
            class="absolute z-20 mt-1 w-full bg-(--bg-card) border border-(--border-soft) rounded-lg shadow-lg max-h-56 overflow-y-auto">
            <div v-if="uniqueEmployees.length === 0"
              class="px-3 py-2 text-sm text-(--text-muted) italic">
              Belum ada data — klik Fetch Data dulu
            </div>
            <div v-else-if="filteredEmployees.length === 0"
              class="px-3 py-2 text-sm text-(--text-muted)">
              Tidak ditemukan
            </div>
            <button
              v-for="emp in filteredEmployees.slice(0, 30)"
              :key="emp.id"
              @click="selectEmployee(emp)"
              class="w-full text-left px-3 py-2 text-sm hover:bg-(--bg-elevated) transition flex items-center justify-between"
              :class="{ 'bg-(--primary)/10 text-(--primary) font-medium': selectedEmployee?.id === emp.id }"
            >
              <span>{{ emp.name }} <span class="text-(--text-muted) text-xs ml-1">({{ emp.nip }})</span></span>
              <svg v-if="selectedEmployee?.id === emp.id" class="w-4 h-4 text-(--primary) shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <polyline points="20 6 9 17 4 12" />
              </svg>
            </button>
          </div>
        </div>
        <BaseButton variant="secondary" :loading="isLoadingDisplay" :disabled="!selectedPeriod" @click="displayData">
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="3" width="18" height="18" rx="2" ry="2" /><line x1="3" y1="9" x2="21" y2="9" /><line x1="9" y1="21" x2="9" y2="9" />
            </svg>
          </template>
          Tampilkan Data
        </BaseButton>
        <BaseButton variant="secondary" :disabled="!selectedPeriod || !activeWorkBaseId || !canSync" @click="openPushModal">
          <template #icon-left>
            <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
              <path d="M22 2L11 13" /><polygon points="22 2 15 22 11 13 2 9 22 2" />
            </svg>
          </template>
          Push Prepare
        </BaseButton>
      </div>
    </BaseCard>

    <!-- Tab tampilan (buatan HR): muncul sesudah Fetch Data. Tetap tampil walau
         tab aktif tidak punya baris, supaya HR bisa berpindah tab. -->
    <PageTabs v-if="hasLoaded && viewTabItems.length > 0"
      v-model="viewTab" :tabs="viewTabItems" />

    <!-- Table -->
    <BaseCard v-if="syncData.length > 0">
      <template #title>Data Scan</template>
      <template #subtitle>
        {{ filteredData.length }} record · {{ uniqueEmployeesCount }} karyawan ·
        Hal {{ currentPage }}/{{ lastPage || 1 }} · Total {{ totalRecords }} karyawan
        <span v-if="dirtyCount > 0" class="text-(--warning) font-medium">
          · {{ dirtyCount }} belum disimpan
        </span>
      </template>
      <template #actions>
        <div class="flex items-center gap-2">
          <select v-model.number="perPage" @change="onPerPageChange" class="ui-select w-24" title="Karyawan per halaman">
            <option :value="10">10</option>
            <option :value="20">20</option>
            <option :value="50">50</option>
            <option :value="100">100</option>
          </select>
          <BaseButton variant="primary" size="sm" :loading="isSavingAll" :disabled="!canSync" @click="saveAll">
            <template #icon-left>
              <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
                <polyline points="17 21 17 13 7 13 7 21" /><polyline points="7 3 7 8 15 8" />
              </svg>
            </template>
            Save Halaman Ini
          </BaseButton>
        </div>
      </template>

      <div class="overflow-auto rounded-md border border-(--border-soft)" style="max-height: var(--table-max-h)">
        <table class="ui-table">
          <thead>
            <tr class="text-left sticky top-0 z-10 shadow-sm">
              <th style="min-width: 220px">Info Karyawan</th>
              <th style="min-width: 130px">Tanggal</th>
              <th style="min-width: 300px">Jam Scan</th>
              <th>Auto Detect</th>
              <th>Hari Kerja</th>
              <th>Waktu Kerja</th>
              <th>Overtime</th>
              <th>Status</th>
              <th>Review</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in filteredData" :key="row.id"
              :class="rowStatusBg(row)">
              <!-- Info karyawan: nama, lalu NIP - tipe pola kerja -->
              <td>
                <div class="font-medium text-(--text-main)">{{ row.employee.name }}</div>
                <div class="text-xs font-mono text-(--text-muted)">
                  {{ row.employee.nip }} - {{ row.wp?.employee_type || '-' }}
                </div>
              </td>

              <!-- Tanggal, lalu shift & EXCP -->
              <td class="text-xs whitespace-nowrap">
                <div class="text-(--text-muted)">{{ formatDate(row.date) }}</div>
                <div class="mt-0.5 flex items-center gap-1.5">
                  <span class="font-medium text-(--text-main)">
                    [ {{ row.roster?.external_code || '-' }} ]
                  </span>
                  <template v-if="row.excp">
                    <span class="text-(--text-soft)">-</span>
                    <span class="ui-badge" :class="excpBadgeClass(row.excp)">{{ row.excp }}</span>
                  </template>
                </div>
              </td>

              <!-- Jam Scan: Radio IN + Radio OUT (horizontal) -->
              <td>
                <div class="space-y-2">
                  <!-- Check In -->
                  <div class="flex items-center gap-1.5 flex-wrap">
                    <span class="text-xs font-medium text-(--text-main) w-6 shrink-0">IN:</span>
                    <label v-for="log in row.logs" :key="'in_r_' + row.id + '_' + log.raw_log_id"
                      class="flex items-center gap-0.5 cursor-pointer text-xs text-(--text-muted) hover:text-(--text-main) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedIn === String(log.raw_log_id) }">
                      <input type="radio" :value="String(log.raw_log_id)" v-model="getSel(row.id).selectedIn"
                        :name="'in_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      {{ log.scan_time }}
                    </label>
                    <label class="flex items-center gap-0.5 cursor-pointer text-xs text-(--text-muted) hover:text-(--text-main) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedIn === 'null' }">
                      <input type="radio" value="null" v-model="getSel(row.id).selectedIn"
                        :name="'in_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      —
                    </label>
                    <label class="flex items-center gap-1 cursor-pointer text-xs text-(--text-muted) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedIn === 'manual' }">
                      <input type="radio" value="manual" v-model="getSel(row.id).selectedIn"
                        :name="'in_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      <input v-if="getSel(row.id).selectedIn === 'manual'" v-model="getSel(row.id).manualInTime" type="time"
                        class="w-20 px-1 py-0.5 text-xs border border-(--border-soft) rounded bg-(--bg-elevated) text-(--text-main) focus:outline-none focus:ring-1 focus:ring-(--primary)" />
                      <span v-else class="text-(--text-soft) italic">lainnya...</span>
                    </label>
                  </div>

                  <!-- Check Out -->
                  <div class="flex items-center gap-1.5 flex-wrap">
                    <span class="text-xs font-medium text-(--text-main) w-6 shrink-0">OUT:</span>
                    <label v-for="log in row.logs" :key="'out_r_' + row.id + '_' + log.raw_log_id"
                      class="flex items-center gap-0.5 cursor-pointer text-xs text-(--text-muted) hover:text-(--text-main) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedOut === String(log.raw_log_id) }">
                      <input type="radio" :value="String(log.raw_log_id)" v-model="getSel(row.id).selectedOut"
                        :name="'out_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      {{ log.scan_time }}
                    </label>
                    <label class="flex items-center gap-0.5 cursor-pointer text-xs text-(--text-muted) hover:text-(--text-main) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedOut === 'null' }">
                      <input type="radio" value="null" v-model="getSel(row.id).selectedOut"
                        :name="'out_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      —
                    </label>
                    <label class="flex items-center gap-1 cursor-pointer text-xs text-(--text-muted) shrink-0"
                      :class="{ 'text-(--primary)! font-medium': getSel(row.id).selectedOut === 'manual' }">
                      <input type="radio" value="manual" v-model="getSel(row.id).selectedOut"
                        :name="'out_' + row.id" class="w-3 h-3 accent-(--primary)" />
                      <input v-if="getSel(row.id).selectedOut === 'manual'" v-model="getSel(row.id).manualOutTime" type="time"
                        class="w-20 px-1 py-0.5 text-xs border border-(--border-soft) rounded bg-(--bg-elevated) text-(--text-main) focus:outline-none focus:ring-1 focus:ring-(--primary)" />
                      <span v-else class="text-(--text-soft) italic">lainnya...</span>
                    </label>
                  </div>

                  <!-- Audit: semua scan mentah pada tanggal ini, sebelum jendela deteksi. -->
                  <div v-if="row.raw_logs?.length" class="text-[11px] text-(--text-soft)">
                    <div class="select-none">Raw scan ({{ row.raw_logs.length }})</div>
                    <div class="flex flex-wrap gap-1 mt-1">
                      <span v-for="log in row.raw_logs" :key="'raw_' + row.id + '_' + log.raw_log_id"
                        class="px-1 rounded bg-(--bg-elevated) text-teal-900 dark:text-teal-300">{{ log.scan_time }}</span>
                    </div>
                  </div>
                </div>
              </td>

              <!-- Auto Detect -->
              <td>
                <div class="text-xs space-y-0.5">
                  <div class="flex items-center gap-1">
                    <span class="w-1.5 h-1.5 rounded-full bg-(--success) shrink-0"></span>
                    <span class="text-(--text-soft)">
                      IN: {{ row.check_in ? formatTime(row.check_in) : '-' }}
                    </span>
                  </div>
                  <div class="flex items-center gap-1">
                    <span class="w-1.5 h-1.5 rounded-full bg-(--info) shrink-0"></span>
                    <span class="text-(--text-soft)">
                      OUT: {{ row.check_out ? formatTime(row.check_out) : '-' }}
                    </span>
                  </div>
                </div>
              </td>

              <!-- Hari kerja & hasil analisis -->
              <td>
                <select :value="getSel(row.id).hariKerja"
                  class="ui-select w-20 text-xs py-1"
                  :class="hariKerjaClass(getSel(row.id).hariKerja)"
                  @change="getSel(row.id).hariKerja = $event.target.value">
                  <option value="">—</option>
                  <option value="-1">-1</option>
                  <option value="0">0</option>
                  <option value="0.5">0.5</option>
                  <option value="1">1</option>
                </select>
              </td>
              <td class="text-xs whitespace-nowrap">
                {{ row.waktu_kerja == null ? '—' : row.waktu_kerja + ' mnt' }}
              </td>
              <td class="text-xs whitespace-nowrap">
                {{ row.overtime == null ? '—' : row.overtime + ' mnt' }}
              </td>
              <td>
                <span class="ui-badge" :class="statusBadgeClass(row.status)">
                  {{ statusLabel(row.status) }}
                </span>
              </td>
              <td>
                <span class="ui-badge" :class="reviewBadgeClass(row.review_status)">
                  {{ reviewLabel(row.review_status) }}
                </span>
              </td>

              <!-- Action -->
              <td>
                <div class="flex flex-col gap-1">
                  <BaseButton variant="secondary" size="xs" :loading="getSel(row.id)._saving" :disabled="!canSync" @click="saveRow(row, idx)">
                    <template #icon-left>
                      <svg class="w-3 h-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                        <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
                        <polyline points="17 21 17 13 7 13 7 21" /><polyline points="7 3 7 8 15 8" />
                      </svg>
                    </template>
                    Save
                  </BaseButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <p v-if="filteredData.length === 0 && syncData.length > 0"
        class="text-sm text-(--text-muted) text-center py-8">
        Tidak ada data yang cocok dengan filter.
      </p>

      <!-- Pagination -->
      <Pagination v-if="lastPage > 1"
        :current-page="currentPage"
        :total-pages="lastPage"
        :total="totalRecords"
        :per-page="perPage"
        @page-change="goToPage"
      />
    </BaseCard>

    <!-- Empty -->
    <BaseCard v-if="!isLoadingDisplay && syncData.length === 0 && hasLoaded">
      <div class="ui-empty">
        <i class="bx bx-calendar-x"></i>
        <p>Tidak ada data roster untuk rentang ini.</p>
      </div>
    </BaseCard>

    <!-- Offcanvas pengaturan deteksi & group -->
    <ManualSyncSettingsOffcanvas
      :show="isSettingsOpen"
      @close="isSettingsOpen = false"
      @saved="onSettingsSaved"
    />

    <!-- Modal pilih karyawan untuk Fetch Data -->
    <FetchEmployeesModal
      :show="isFetchModalOpen"
      :period-id="selectedPeriod"
      :start-date="startDate"
      :end-date="endDate"
      :work-base-id="activeWorkBaseId"
      :group-codes="lengkapiGroupCodes"
      @close="isFetchModalOpen = false"
      @processed="onFetchProcessed"
    />

    <!-- Modal pilih karyawan untuk Lengkapi -->
    <LengkapiModal
      :show="isLengkapiOpen"
      :period-id="selectedPeriod"
      :start-date="startDate"
      :end-date="endDate"
      :work-base-id="activeWorkBaseId"
      :group-codes="lengkapiGroupCodes"
      @close="isLengkapiOpen = false"
      @processed="onLengkapiProcessed"
    />

    <!-- Modal pilih karyawan untuk Hitung Waktu Kerja -->
    <WorktimeModal
      :show="isWorktimeOpen"
      :period-id="selectedPeriod"
      :start-date="startDate"
      :end-date="endDate"
      :work-base-id="activeWorkBaseId"
      :group-codes="lengkapiGroupCodes"
      @close="isWorktimeOpen = false"
      @processed="onWorktimeProcessed"
    />

    <!-- Modal pilih karyawan/group untuk Push Prepare -->
    <PushPrepareModal
      :show="isPushModalOpen"
      :period-id="selectedPeriod"
      :start-date="startDate"
      :end-date="endDate"
      :work-base-id="activeWorkBaseId"
      @close="isPushModalOpen = false"
      @processed="onPushProcessed"
    />

    <!-- Konfirmasi buang perubahan (pengganti window.confirm) -->
    <ConfirmDialog
      :show="!!confirmState"
      :title="confirmState?.title || 'Konfirmasi'"
      :message="confirmState?.message || ''"
      :confirm-text="confirmState?.confirmText || 'Ya, Lanjutkan'"
      :cancel-text="confirmState?.cancelText || 'Batal'"
      variant="danger"
      @confirm="resolveConfirm(true)"
      @cancel="resolveConfirm(false)"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRoute, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import BaseButton from '../../../Components/BaseButton.vue'
import BaseCard from '../../../Components/BaseCard.vue'
import ConfirmDialog from '../../../Components/ConfirmDialog.vue'
import PageTabs from '../../../Components/PageTabs.vue'
import Pagination from '../../../Components/Table/Pagination.vue'
import ManualSyncSettingsOffcanvas from './Components/ManualSyncSettingsOffcanvas.vue'
import FetchEmployeesModal from './Components/FetchEmployeesModal.vue'
import LengkapiModal from './Components/LengkapiModal.vue'
import WorktimeModal from './Components/WorktimeModal.vue'
import PushPrepareModal from './Components/PushPrepareModal.vue'
import { useWorkBaseStore } from '../../../Stores/workBase'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'

const { get, post } = useApi()
const auth = useAuth()
const route = useRoute()
const workBase = useWorkBaseStore()
const canSync = computed(() => auth.canCreate('attendances'))
const ready = ref(false)

// ── Konteks work_base ──
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti pola Roster &
// Data Karyawan. `ready` menahan daftar tab sampai work base selesai dimuat,
// supaya PageTabs tidak menormalkan URL ke daftar yang belum lengkap.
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

// ── State ──
const isLoadingDisplay = ref(false)
const isSavingAll = ref(false)
const isPushModalOpen = ref(false)
const hasLoaded = ref(false)
const resultBanner = ref(null)
const bannerRef = ref(null)

const selectedPeriod = ref('')
const startDate = ref('')
const endDate = ref('')
const employeeSearch = ref('')
const selectedEmployee = ref(null)
const showEmployeeDropdown = ref(false)
const payPeriods = ref([])
const syncData = ref([])
const isSettingsOpen = ref(false)
const isFetchModalOpen = ref(false)
const isLengkapiOpen = ref(false)
const isWorktimeOpen = ref(false)

// ── Pagination State ──
const currentPage = ref(1)
const perPage = ref(10)
const totalRecords = ref(0)
const lastPage = ref(1)

// Selection state DIPISAH agar klik radio tidak trigger re-sort/re-filter
const selections = ref({})

// ── Helpers: get/set selection ──

function getSel(rowId) {
  if (!selections.value[rowId]) {
    selections.value[rowId] = {
      selectedIn: 'null',
      selectedOut: 'null',
      manualInTime: '',
      manualOutTime: '',
      hariKerja: '',
      _saving: false,
      _initial: null,
    }
  }
  return selections.value[rowId]
}

// Potret pilihan tersimpan — pembanding status "belum disimpan".
function snapSel(sel) {
  return {
    selectedIn: sel.selectedIn,
    selectedOut: sel.selectedOut,
    manualInTime: sel.manualInTime,
    manualOutTime: sel.manualOutTime,
    hariKerja: sel.hariKerja,
  }
}

function isRowDirty(row) {
  const sel = getSel(row.id)
  const init = sel._initial
  if (!init) return false
  return sel.selectedIn !== init.selectedIn
    || sel.selectedOut !== init.selectedOut
    || sel.manualInTime !== init.manualInTime
    || sel.manualOutTime !== init.manualOutTime
    || sel.hariKerja !== init.hariKerja
}

// Ada perubahan jam scan yang belum disimpan di halaman ini.
const isDirty = computed(() => syncData.value.some(isRowDirty))
const dirtyCount = computed(() => syncData.value.filter(isRowDirty).length)

// ── Konfirmasi kustom (pengganti window.confirm) ──
const confirmState = ref(null) // { title, message, confirmText, cancelText, resolve }

function askConfirm({ title = 'Konfirmasi', message = '', confirmText = 'Ya, Lanjutkan', cancelText = 'Batal' } = {}) {
  // Jangan menumpuk dialog: anggap konfirmasi lama dibatalkan.
  if (confirmState.value) confirmState.value.resolve(false)
  return new Promise((resolve) => {
    confirmState.value = { title, message, confirmText, cancelText, resolve }
  })
}

function resolveConfirm(value) {
  confirmState.value?.resolve(value)
  confirmState.value = null
}

function unsavedMessage(action) {
  return `Ada ${dirtyCount.value} baris jam scan yang belum disimpan. ${action} akan membuangnya.`
}

// Tampilkan pesan di atas halaman dan pastikan terlihat walau pengguna
// sedang scroll di tabel.
async function showBanner(banner) {
  resultBanner.value = banner
  await nextTick()
  bannerRef.value?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}

// Cegat pindah halaman (route) bila ada yang belum disimpan.
onBeforeRouteLeave(() => {
  if (!isDirty.value) return true
  return askConfirm({
    title: 'Buang perubahan?',
    message: unsavedMessage('Pindah halaman'),
    confirmText: 'Ya, Pindah',
    cancelText: 'Tetap di Sini',
  })
})

// Cegat ganti tab buku kerja (`?tab=`) bila ada yang belum disimpan.
onBeforeRouteUpdate(async (to, from) => {
  if (!isDirty.value) return true
  if (String(to.query.tab ?? '') === String(from.query.tab ?? '')) return true
  return askConfirm({
    title: 'Buang perubahan?',
    message: unsavedMessage('Ganti buku kerja'),
    confirmText: 'Ya, Ganti',
    cancelText: 'Tetap di Sini',
  })
})

// Cegat tutup tab / reload browser bila ada yang belum disimpan.
function onBeforeUnload(e) {
  if (!isDirty.value) return
  e.preventDefault()
}

function initRowSelection(row) {
  const sel = getSel(row.id)
  // Check In
  if (row.is_manual_in) {
    sel.selectedIn = 'manual'
    sel.manualInTime = row.is_manual_in
  } else if (row.check_in_log_id) {
    sel.selectedIn = String(row.check_in_log_id)
  } else {
    sel.selectedIn = 'null'
  }
  // Check Out
  if (row.is_manual_out) {
    sel.selectedOut = 'manual'
    sel.manualOutTime = row.is_manual_out
  } else if (row.check_out_log_id) {
    sel.selectedOut = String(row.check_out_log_id)
  } else {
    sel.selectedOut = 'null'
  }
  sel._saving = false
  sel.hariKerja = row.hari_kerja == null ? '' : String(row.hari_kerja)
  sel._initial = snapSel(sel)
}

// ── Period helpers ──

const periodMeta = computed(() => {
  const p = payPeriods.value.find(p => p.id == selectedPeriod.value)
  return p || null
})

const periodStart = computed(() => periodMeta.value?.start || '')
const periodEnd = computed(() => periodMeta.value?.end || '')

// Auto-set date range when period changes
watch(selectedPeriod, (val) => {
  if (val && periodMeta.value) {
    if (!startDate.value || startDate.value < periodMeta.value.start || startDate.value > periodMeta.value.end) {
      startDate.value = periodMeta.value.start
    }
    if (!endDate.value || endDate.value < periodMeta.value.start || endDate.value > periodMeta.value.end) {
      endDate.value = periodMeta.value.end
    }
  }
})

// ── Filtered & Sorted Data ──

const filteredData = computed(() => {
  let data = syncData.value
  if (selectedEmployee.value) {
    data = data.filter(row => row.employee?.id === selectedEmployee.value.id)
  }
  return data
})

// Hitung karyawan unik di halaman ini
const uniqueEmployeesCount = computed(() => {
  const ids = new Set(filteredData.value.map(r => r.employee?.id).filter(Boolean))
  return ids.size
})

// ── Pagination helpers ──

async function confirmDiscardUnsaved(action = 'Pindah halaman') {
  if (!isDirty.value) return true
  return askConfirm({
    title: 'Buang perubahan?',
    message: unsavedMessage(action),
    confirmText: 'Ya, Buang',
    cancelText: 'Tetap di Sini',
  })
}

async function goToPage(page) {
  if (page < 1 || page > lastPage.value || page === currentPage.value) return
  if (!(await confirmDiscardUnsaved())) return
  loadDataInternal(page)
}

async function onPerPageChange() {
  if (!(await confirmDiscardUnsaved())) return
  currentPage.value = 1
  loadDataInternal(1)
}

// ── Employee Dropdown ──

const uniqueEmployees = computed(() => {
  const seen = new Map()
  for (const row of syncData.value) {
    const emp = row.employee
    if (emp?.id && !seen.has(emp.id)) {
      seen.set(emp.id, { id: emp.id, nip: emp.nip, name: emp.name })
    }
  }
  return [...seen.values()]
})

const filteredEmployees = computed(() => {
  if (!employeeSearch.value) return uniqueEmployees.value
  const q = employeeSearch.value.toLowerCase()
  return uniqueEmployees.value.filter(e =>
    e.name.toLowerCase().includes(q) || (e.nip || '').toLowerCase().includes(q)
  )
})

function toggleDropdown() {
  showEmployeeDropdown.value = !showEmployeeDropdown.value
}

function selectEmployee(emp) {
  selectedEmployee.value = emp
  employeeSearch.value = emp.name
  showEmployeeDropdown.value = false
}

function clearEmployee() {
  selectedEmployee.value = null
  employeeSearch.value = ''
  showEmployeeDropdown.value = false
}

// Click-outside handler
const dropdownRef = ref(null)

function onWindowClick(e) {
  if (dropdownRef.value && !dropdownRef.value.contains(e.target)) {
    showEmployeeDropdown.value = false
  }
}

onMounted(() => {
  window.addEventListener('click', onWindowClick)
  window.addEventListener('beforeunload', onBeforeUnload)
})
onUnmounted(() => {
  window.removeEventListener('click', onWindowClick)
  window.removeEventListener('beforeunload', onBeforeUnload)
})

// ── API ──

async function fetchPayPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    const list = Array.isArray(res) ? res : (res.data || [])
    payPeriods.value = list.map(p => ({
      id: p.id,
      name: p.name,
      start: p.start_date,
      end: p.end_date,
      label: `${p.name} (${p.start_date} — ${p.end_date})`,
    }))
    if (payPeriods.value.length > 0 && !selectedPeriod.value) {
      selectedPeriod.value = payPeriods.value[0].id
    }
  } catch (e) {
    console.error('Gagal fetch pay periods:', e)
  }
}

async function loadDataInternal(page = 1) {
  if (!selectedPeriod.value) return false
  if (!startDate.value || !endDate.value) {
    await showBanner({ success: false, message: 'Pilih rentang tanggal terlebih dahulu.' })
    return false
  }

  isLoadingDisplay.value = true
  resultBanner.value = null

  try {
    const params = new URLSearchParams({
      period_id: selectedPeriod.value,
      start_date: startDate.value,
      end_date: endDate.value,
      page: String(page),
      per_page: String(perPage.value),
    })

    // Buku kerja yang sedang dipegang — server menyaring lewat inWorkBasePeriod.
    if (activeWorkBaseId.value) {
      params.set('work_base_id', String(activeWorkBaseId.value))
    }

    // Tab tampilan (buatan HR) — server menyaring keanggotaan group per rentang.
    const viewCodes = activeViewTab.value?.codes || []
    viewCodes.forEach((c) => params.append('group_codes[]', c))

    // Tambahkan search filter jika ada employee terpilih
    if (selectedEmployee.value) {
      params.set('employee_id', String(selectedEmployee.value.id))
    }

    const res = await get(`/api/v1/attendance/manual-sync/data?${params}`)
    const raw = res.data || []

    // Update pagination info
    if (res.pagination) {
      currentPage.value = res.pagination.current_page
      lastPage.value = res.pagination.last_page
      totalRecords.value = res.pagination.total
    }

    syncData.value = raw.map(item => {
      initRowSelection(item)
      return item
    })

    hasLoaded.value = true
    return true
  } catch (e) {
    console.error('Gagal load data:', e)
    await showBanner({ success: false, message: 'Gagal memuat data: ' + (e.message || 'Unknown error') })
    hasLoaded.value = true
    return false
  } finally {
    isLoadingDisplay.value = false
  }
}

async function openFetchModal() {
  if (!selectedPeriod.value) return
  if (!startDate.value || !endDate.value) {
    await showBanner({ success: false, message: 'Pilih rentang tanggal terlebih dahulu.' })
    return
  }
  if (!activeWorkBaseId.value) {
    await showBanner({ success: false, message: 'Pilih work base terlebih dahulu.' })
    return
  }
  if (!(await confirmDiscardUnsaved('Fetch Data'))) return
  isFetchModalOpen.value = true
}

async function onFetchProcessed(payload) {
  isFetchModalOpen.value = false
  currentPage.value = 1
  // Muat ulang dulu: `loadDataInternal` mengosongkan banner, jadi pesan hasil
  // fetch baru dipasang setelah tabel selesai dimuat.
  const loaded = await loadDataInternal(1)
  if (loaded) {
    await showBanner({ success: true, message: payload.message })
  }
}

async function openLengkapiModal() {
  if (!selectedPeriod.value) return
  if (!startDate.value || !endDate.value) {
    await showBanner({ success: false, message: 'Pilih rentang tanggal terlebih dahulu.' })
    return
  }
  if (!activeWorkBaseId.value) {
    await showBanner({ success: false, message: 'Pilih work base terlebih dahulu.' })
    return
  }
  if (!(await confirmDiscardUnsaved('Lengkapi'))) return
  isLengkapiOpen.value = true
}

async function onLengkapiProcessed(payload) {
  isLengkapiOpen.value = false
  // Muat ulang dulu (bila tabel sudah pernah dimuat): `loadDataInternal`
  // mengosongkan banner, jadi pesan hasil baru dipasang setelah data dimuat.
  if (hasLoaded.value) {
    const loaded = await loadDataInternal(currentPage.value)
    if (!loaded) return
  }
  await showBanner({ success: true, message: payload.message })
}

async function openWorktimeModal() {
  if (!selectedPeriod.value) return
  if (!startDate.value || !endDate.value) {
    await showBanner({ success: false, message: 'Pilih rentang tanggal terlebih dahulu.' })
    return
  }
  if (!activeWorkBaseId.value) {
    await showBanner({ success: false, message: 'Pilih work base terlebih dahulu.' })
    return
  }
  if (!(await confirmDiscardUnsaved('Hitung Waktu Kerja'))) return
  isWorktimeOpen.value = true
}

async function onWorktimeProcessed(payload) {
  isWorktimeOpen.value = false
  if (hasLoaded.value) {
    const loaded = await loadDataInternal(currentPage.value)
    if (!loaded) return
  }
  await showBanner({ success: true, message: payload.message })
}

async function displayData() {
  if (!(await confirmDiscardUnsaved('Menampilkan data ulang'))) return
  await loadDataInternal(currentPage.value)
}

function buildCheckId(selected, manualTime) {
  if (selected === 'manual') return manualTime ? `manual:${manualTime}` : null
  if (!selected || selected === 'null') return null
  return parseInt(selected)
}

// hari_kerja dikirim selalu: nilai kosong menjadi NULL, angka tetap angka.
function buildHariKerja(sel) {
  return sel.hariKerja === '' ? null : Number(sel.hariKerja)
}

function selectionTimesChanged(sel) {
  const init = sel._initial
  if (!init) return true
  return sel.selectedIn !== init.selectedIn
    || sel.selectedOut !== init.selectedOut
    || sel.manualInTime !== init.manualInTime
    || sel.manualOutTime !== init.manualOutTime
}

// Terapkan hasil save dari server (jam, analisis, dan hari_kerja hasil hitung
// ulang) ke baris lokal dan sinkronkan dropdown hari_kerja.
function applySavedRow(row, item) {
  if (!item) return false
  row.check_in = item.check_in
  row.check_out = item.check_out
  row.status = item.status
  row.review_status = item.review_status
  row.hari_kerja = item.hari_kerja
  row.waktu_kerja = item.waktu_kerja
  row.overtime = item.overtime
  const sel = getSel(row.id)
  sel.hariKerja = item.hari_kerja == null ? '' : String(item.hari_kerja)
  sel._initial = snapSel(sel)
  return true
}

async function saveRow(row, idx) {
  const sel = getSel(row.id)
  sel._saving = true
  resultBanner.value = null

  try {
    const timesChanged = selectionTimesChanged(sel)
    const res = await post('/api/v1/attendance/manual-sync/save', {
      mode: 'single',
      items: [{
        id: row.id,
        check_in_log_id: buildCheckId(sel.selectedIn, sel.manualInTime),
        check_out_log_id: buildCheckId(sel.selectedOut, sel.manualOutTime),
        hari_kerja: buildHariKerja(sel),
      }],
    })

    if (res.success !== false) {
      const item = Array.isArray(res.items) ? res.items.find(it => it.id === row.id) : null
      if (!applySavedRow(row, item)) {
        // Fallback bila respons lama tanpa items.
        if (timesChanged) {
          row.status = null
          row.waktu_kerja = null
          row.overtime = null
        }
        row.hari_kerja = buildHariKerja(sel)
        sel._initial = snapSel(sel)
      }
    }

    await showBanner({ success: res.success !== false, message: res.message || 'Tersimpan.' })
  } catch (e) {
    await showBanner({ success: false, message: 'Gagal: ' + (e.message || 'Unknown error') })
  } finally {
    sel._saving = false
  }
}

async function saveAll() {
  if (filteredData.value.length === 0) return
  if (!confirm(`Simpan ${filteredData.value.length} record di halaman ini?`)) return

  isSavingAll.value = true
  resultBanner.value = null

  try {
    const dirtyInfo = filteredData.value.map(row => {
      const sel = getSel(row.id)
      return { row, sel, timesChanged: selectionTimesChanged(sel) }
    })
    const items = dirtyInfo.map(({ row, sel }) => ({
      id: row.id,
      check_in_log_id: buildCheckId(sel.selectedIn, sel.manualInTime),
      check_out_log_id: buildCheckId(sel.selectedOut, sel.manualOutTime),
      hari_kerja: buildHariKerja(sel),
    }))

    const res = await post('/api/v1/attendance/manual-sync/save', { mode: 'all', items })

    if (res.success !== false) {
      const byId = new Map((Array.isArray(res.items) ? res.items : []).map(it => [it.id, it]))
      dirtyInfo.forEach(({ row, sel, timesChanged }) => {
        if (!applySavedRow(row, byId.get(row.id))) {
          if (timesChanged) {
            row.status = null
            row.waktu_kerja = null
            row.overtime = null
          }
          row.hari_kerja = buildHariKerja(sel)
          sel._initial = snapSel(sel)
        }
      })
    }

    await showBanner({ success: res.success !== false, message: res.message || 'Save All berhasil.' })
  } catch (e) {
    await showBanner({ success: false, message: 'Gagal: ' + (e.message || 'Unknown error') })
  } finally {
    isSavingAll.value = false
  }
}

function openPushModal() {
  if (!selectedPeriod.value) return
  isPushModalOpen.value = true
}

async function onPushProcessed(result) {
  isPushModalOpen.value = false
  await showBanner({ success: true, message: result.message || 'Push Prepare selesai.' })
}

// ── Helpers ──

function formatDate(dateStr) {
  if (!dateStr) return '-'
  const d = new Date(dateStr)
  return d.toLocaleDateString('id-ID', { weekday: 'short', day: 'numeric', month: 'short' })
}

function formatTime(dateTimeStr) {
  if (!dateTimeStr) return '-'
  return dateTimeStr.substring(11, 16)
}

function excpBadgeClass(excp) {
  if (!excp) return 'ui-badge-neutral'
  // Kode cuti/izin (CT, S, I, ...) → info; jam lembur beruntun → success; mangkir → danger.
  if (/^[A-Z]+$/.test(excp)) return 'ui-badge-info'
  if (excp.endsWith('H')) return 'ui-badge-success'
  if (excp.endsWith('A')) return 'ui-badge-danger'
  return 'ui-badge-neutral'
}

function rowStatusBg(row) {
  if (row.is_sunday || row.is_holiday) return 'bg-(--danger)/80'
  if (row.review_status === 'lengkap') return 'bg-(--success)/10'
  if (row.review_status === 'perhatian' || row.review_status === 'over_hour' || row.review_status === 'under_hour') {
    return 'bg-(--warning)/10'
  }
  return ''
}

function hariKerjaClass(value) {
  if (String(value) === '-1') return 'text-(--danger) font-medium'
  if (String(value) === '0.5') return 'text-(--warning) font-medium'
  return ''
}

function statusBadgeClass(status) {
  switch (status) {
    case 'hadir': return 'ui-badge-success'
    case 'lembur': return 'ui-badge-info'
    case 'off': return 'ui-badge-neutral'
    case 'absent': return 'ui-badge-danger'
    case 'izin':
    case 'sakit':
    case 'cuti': return 'ui-badge-info'
    default: return 'ui-badge-neutral'
  }
}

function statusLabel(status) {
  switch (status) {
    case 'hadir': return 'Hadir'
    case 'lembur': return 'Lembur'
    case 'off': return 'Off'
    case 'absent': return 'Absen'
    case 'izin': return 'Izin'
    case 'sakit': return 'Sakit'
    case 'cuti': return 'Cuti'
    default: return status || '—'
  }
}

function reviewBadgeClass(review) {
  switch (review) {
    case 'lengkap': return 'ui-badge-success'
    case 'perhatian': return 'ui-badge-warning'
    case 'over_hour':
    case 'under_hour': return 'ui-badge-info'
    default: return 'ui-badge-neutral'
  }
}

function reviewLabel(review) {
  switch (review) {
    case 'lengkap': return 'Lengkap'
    case 'perhatian': return 'Perhatian'
    case 'over_hour': return 'Over hour'
    case 'under_hour': return 'Under hour'
    default: return review || '—'
  }
}

// ── Tab tampilan (buatan HR di Pengaturan → Group) ──
// Muncul di atas tabel hanya sesudah Fetch Data. Bukan ?tab= (sudah dipakai
// pita work_base), melainkan state lokal per halaman.
const displayTabs = ref([])
const viewTab = ref(null)

const viewTabItems = computed(() =>
  displayTabs.value.map((t) => ({ key: t.id, label: t.name, icon: 'bx bx-group' })),
)

const activeViewTab = computed(() =>
  displayTabs.value.find((t) => t.id === viewTab.value) || null,
)

// Tab tampilan hanya men-scope modal bila pitanya memang tampil.
const lengkapiGroupCodes = computed(() =>
  hasLoaded.value && viewTabItems.value.length > 0
    ? (activeViewTab.value?.codes || [])
    : [],
)

function syncViewTab() {
  if (!displayTabs.value.some((t) => t.id === viewTab.value)) {
    viewTab.value = displayTabs.value[0]?.id ?? null
  }
}

async function fetchDisplayConfig() {
  try {
    const res = await get('/api/v1/attendance/configs/manual-sync')
    const cfg = res.data?.config || res.config || {}
    displayTabs.value = Array.isArray(cfg.display_tabs) ? cfg.display_tabs : []
    syncViewTab()
  } catch {
    displayTabs.value = []
  }
}

// ── Init ──
fetchPayPeriods()
fetchDisplayConfig()
workBase.fetch().then(() => { ready.value = true })

// Pengaturan disimpan dari offcanvas → terapkan ukuran halaman + tab tampilan.
function onSettingsSaved(cfg) {
  const n = Number(cfg?.max_employees_in_list)
  if ([10, 20, 50, 100].includes(n)) perPage.value = n
  if (Array.isArray(cfg?.display_tabs)) {
    displayTabs.value = cfg.display_tabs
    syncViewTab()
  }
}

// Ganti tab tampilan → muat ulang dari halaman pertama. Bila ada koreksi
// yang belum disimpan dan pengguna membatalkan, kembalikan tab semula.
let viewTabReverting = false
watch(viewTab, async (val, prev) => {
  if (viewTabReverting) return
  if (!hasLoaded.value || !selectedPeriod.value) return
  if (!(await confirmDiscardUnsaved('Ganti tab tampilan'))) {
    viewTabReverting = true
    viewTab.value = prev
    await nextTick()
    viewTabReverting = false
    return
  }
  currentPage.value = 1
  loadDataInternal(1)
})

// Ganti buku → muat ulang tampilan bila data sudah pernah dimuat.
watch(activeWorkBaseId, () => {
  if (!ready.value || !hasLoaded.value) return
  currentPage.value = 1
  loadDataInternal(1)
})
</script>
