<template>
  <div class="space-y-6">
    <!-- Pita work base: buku yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <!-- Header Section -->
    <div class="flex flex-col md:flex-row md:items-center md:justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Slip Gaji</h1>
        <p class="text-sm text-(--text-muted) mt-1">Cetak slip gaji karyawan per periode</p>
      </div>

      <!-- Actions Toolbar -->
      <div class="flex flex-wrap items-center gap-3">
        <!-- Period Select -->
        <select
          v-model="selectedPeriodId"
          class="h-10 px-3 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:ring-2 focus:ring-(--primary) focus:border-transparent outline-none transition-all cursor-pointer"
          @change="onPeriodChange"
        >
          <option value="">Pilih Periode</option>
          <option v-for="p in periods" :key="p.id" :value="p.id">
            {{ p.name }}
          </option>
        </select>

        <!-- Batch Print -->
        <BaseButton
          variant="success"
          :disabled="!selectedPeriodId || records.length === 0 || !canPrint"
          @click="openPrintModal"
        >
          <template #icon-left>
            <svg class="w-4 h-4" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 6 2 18 2 18 9"/><path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2"/><rect x="6" y="14" width="12" height="8"/></svg>
          </template>
          Cetak Semua ({{ isSplit ? '4' : '6' }}/lembar)
        </BaseButton>

        <!-- Setting Button — template slip diatur di panel samping -->
        <button
          @click="showSettings = true"
          class="h-10 px-3 text-sm rounded-lg border border-(--border-soft) hover:bg-(--bg-hover) flex items-center gap-1.5 transition-colors"
          title="Pengaturan Template Slip"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="3"></circle>
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path>
          </svg>
          <span class="hidden sm:inline">Pengaturan</span>
        </button>
      </div>
    </div>

    <!-- Period Info Banner & Segment Switcher -->
    <div v-if="selectedPeriod" class="px-4 py-3 rounded-md bg-(--primary)/5 border border-(--primary)/20 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3 shadow-sm">
      <div class="flex flex-wrap items-center gap-4 text-sm">
        <span class="font-bold text-(--primary)">{{ selectedPeriod.name }}</span>
        <span class="text-(--text-muted) font-medium">{{ selectedPeriod.date_range }}</span>
        <Badge :variant="selectedPeriod.is_split ? 'warning' : 'success'">
          {{ selectedPeriod.is_split ? 'Split Periode' : 'Periode Normal' }}
        </Badge>
        <span class="text-(--text-muted) font-medium">{{ records.length }} Karyawan</span>
      </div>

      <!-- Segment selector (only if split) -->
      <div v-if="selectedPeriod.is_split" class="flex gap-2">
        <button
          v-for="seg in ['A', 'B']"
          :key="seg"
          @click="switchSegment(seg)"
          class="h-8 px-4 rounded-md text-xs font-semibold transition-all cursor-pointer"
          :class="activeSegment === seg
            ? 'bg-(--primary) text-white shadow-sm'
            : 'bg-(--bg-card) text-(--text-muted) hover:text-(--text-main) border border-(--border-soft)'"
        >
          Seg-{{ seg === 'A' ? '1' : '2' }}
        </button>
      </div>
    </div>

    <!-- Summary Cards -->
    <div v-if="records.length > 0" class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 shadow-sm">
        <div class="text-xs text-(--text-muted) mb-1">Total Karyawan</div>
        <div class="text-2xl font-bold text-(--text-main)">{{ stats.total_karyawan ?? 0 }}</div>
      </div>
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 shadow-sm">
        <div class="text-xs text-(--text-muted) mb-1">Total Gaji Kotor</div>
        <div class="text-lg font-bold text-(--primary)">{{ formatCurrency(stats.total_gaji_kotor, true) }}</div>
      </div>
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 shadow-sm">
        <div class="text-xs text-(--text-muted) mb-1">Total Potongan</div>
        <div class="text-lg font-bold text-red-600">{{ formatCurrency(stats.total_potongan, true) }}</div>
      </div>
      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 shadow-sm">
        <div class="text-xs text-(--text-muted) mb-1">Total Bersih</div>
        <div class="text-lg font-bold text-green-600">{{ formatCurrency(stats.total_bersih, true) }}</div>
      </div>
    </div>

    <!-- Table -->
    <BaseCard v-if="selectedPeriod" padding="p-0" class="overflow-hidden border border-(--border-soft) bg-(--bg-card) rounded-md shadow-sm">
      <!-- Search & Controls -->
      <div class="px-4 py-3 border-b border-(--border-soft) flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3 bg-(--bg-main)/30">
        <div>
          <h3 class="text-sm font-semibold text-(--text-main)">Daftar Slip Gaji</h3>
          <p class="text-xs text-(--text-muted) mt-0.5" v-if="records.length > 0">
            Menampilkan {{ filteredRecords.length }} dari {{ records.length }} data
          </p>
          <p class="text-xs text-(--text-muted) mt-0.5" v-else>
            Tidak ada data slip gaji untuk periode ini.
          </p>
        </div>

        <div class="relative w-full sm:w-72" v-if="records.length > 0">
          <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-soft)">
            <IconSearch class="h-4 w-4" />
          </span>
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Cari nama, NIP..."
            class="w-full h-10 pl-9 pr-3 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:ring-2 focus:ring-(--primary) focus:border-transparent outline-none transition-all"
          />
        </div>
      </div>

      <!-- Table Content -->
      <div class="overflow-auto max-h-[520px] relative">
        <table class="w-full text-xs" :class="isMajaTemplate ? 'min-w-[1120px]' : 'min-w-[960px]'">
          <thead>
            <tr class="bg-(--bg-elevated) text-(--text-main) sticky top-0 z-10">
              <th class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold w-10">No</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold w-20">ID No</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-left font-semibold min-w-[160px]">Nama Karyawan</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-left font-semibold min-w-[100px]">Bagian</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[100px]">Gaji Pokok</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold w-12">HK</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[90px]">Upah Lembur</th>
              <th v-if="isMajaTemplate" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[90px]">Insentif</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[90px]">Premi Hadir</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[100px]">Gaji Kotor</th>
              <th v-if="isMajaTemplate" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[90px]">Pot Bank</th>
              <th v-if="isMajaTemplate" class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold min-w-[90px]">Pot Premi</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-semibold text-red-600 min-w-[90px]">Potongan</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-right font-extrabold text-(--primary) bg-(--primary)/5 min-w-[110px]">Take Home</th>
              <th class="border border-(--border-soft) px-2.5 py-3 text-center font-semibold w-16 sticky-col-header">Cetak</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="filteredRecords.length === 0">
              <td :colspan="isMajaTemplate ? 15 : 12" class="px-4 py-12 text-center text-(--text-muted) text-sm bg-(--bg-card)">
                <div v-if="loading" class="flex items-center justify-center gap-2">
                  <svg class="animate-spin h-5 w-5 text-(--primary)" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
                    <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
                    <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
                  </svg>
                  Memproses data...
                </div>
                <div v-else>
                  Belum ada data slip gaji untuk periode ini. Pastikan data gaji sudah di-generate dan dikunci pada menu <strong>Gaji Karyawan</strong>.
                </div>
              </td>
            </tr>
            <tr
              v-for="(record, idx) in filteredRecords"
              :key="record.id"
              class="hover-row transition-colors"
              :class="idx % 2 === 0 ? 'bg-(--bg-card)' : 'bg-(--bg-main)/40'"
            >
              <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-muted)">{{ idx + 1 }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-center font-mono text-xs text-(--text-muted)">{{ record.employee_code }}</td>
              <td class="border border-(--border-soft) px-2.5 py-2">
                <div class="font-semibold text-(--text-main)">{{ record.employee_name }}</div>
                <div class="text-[10px] text-(--text-muted)">{{ record.position }}</div>
              </td>
              <td class="border border-(--border-soft) px-2.5 py-2 text-(--text-main)">{{ record.department }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.gaji_pokok) }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-center text-(--text-main) font-medium">{{ record.hari_kerja }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.upah_lembur) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.insentif) }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(isMajaTemplate ? majaPremiHadir(record) : record.premi_hadir) }}</td>
              <td class="border border-(--border-soft) px-2.5 py-2 text-right font-mono font-bold text-(--primary)">{{ formatCurrency(record.gaji_kotor) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.pot_bank) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-2 text-right font-mono text-(--text-main)">{{ formatCurrency(record.pot_premi) }}</td>
              <td class="border border-(--border-soft) px-2 py-2 text-right font-mono text-red-600">
                {{ formatCurrency(rowPotongan(record)) }}
              </td>
              <td class="border border-(--border-soft) px-2.5 py-2 text-right font-mono font-extrabold text-(--primary) bg-(--primary)/5">
                {{ formatCurrency(record.gaji_bersih) }}
              </td>
              <td class="border border-(--border-soft) px-2 py-2 text-center sticky-col">
                <button
                  @click="canPrint ? printSingle(record) : null"
                  class="w-8 h-8 flex items-center justify-center rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted) hover:text-(--primary) hover:border-(--primary)/40 transition-colors mx-auto cursor-pointer"
                  title="Cetak Slip Gaji"
                >
                  <i class="bx bx-printer text-base"></i>
                </button>
              </td>
            </tr>
          </tbody>
          <tfoot v-if="filteredRecords.length > 0">
            <tr class="bg-(--bg-elevated) font-bold text-(--text-main) border-t-2 border-(--border-soft)">
              <td colspan="4" class="border border-(--border-soft) px-2.5 py-3.5 text-right font-bold">TOTAL</td>
              <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.gaji_pokok, true) }}</td>
              <td class="border border-(--border-soft) px-2 py-3.5 text-center">{{ totals.hari_kerja }}</td>
              <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.upah_lembur, true) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.insentif, true) }}</td>
              <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.premi_hadir, true) }}</td>
              <td class="border border-(--border-soft) px-2.5 py-3.5 text-right font-mono font-bold">{{ formatCurrency(totals.gaji_kotor, true) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.pot_bank, true) }}</td>
              <td v-if="isMajaTemplate" class="border border-(--border-soft) px-2 py-3.5 text-right font-mono">{{ formatCurrency(totals.pot_premi, true) }}</td>
              <td class="border border-(--border-soft) px-2 py-3.5 text-right font-mono text-red-600">{{ formatCurrency(totals.potongan, true) }}</td>
              <td class="border border-(--border-soft) px-2.5 py-3.5 text-right font-mono text-(--primary) bg-(--primary)/5">{{ formatCurrency(totals.gaji_bersih, true) }}</td>
              <td class="border border-(--border-soft) px-2 py-3.5 sticky-col-footer"></td>
            </tr>
          </tfoot>
        </table>
      </div>
    </BaseCard>

    <!-- Empty State -->
    <BaseCard v-else class="py-16 border border-(--border-soft) bg-(--bg-card) rounded-md shadow-sm">
      <div class="text-center space-y-4 max-w-sm mx-auto">
        <div class="w-16 h-16 mx-auto rounded-full bg-(--bg-elevated) flex items-center justify-center text-(--text-muted)">
          <IconFileInvoice class="w-8 h-8" />
        </div>
        <div>
          <h3 class="text-lg font-bold text-(--text-main)">Pilih Periode</h3>
          <p class="text-sm text-(--text-muted) mt-1">Pilih periode dari dropdown di atas untuk melihat dan mencetak slip gaji karyawan</p>
        </div>
      </div>
    </BaseCard>

    <!-- Filter Cetak Semua Modal -->
    <BaseModal :show="showPrintModal" title="Cetak Slip Gaji" size="md" @close="showPrintModal = false">
      <div class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Pilih grup yang akan dicetak. Slip hanya dibuat untuk karyawan pada grup terpilih.
        </p>

        <!-- Select All -->
        <label
          class="flex items-center justify-between gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-elevated)/60 cursor-pointer select-none"
        >
          <div class="flex items-center gap-3">
            <input
              type="checkbox"
              :checked="allGroupsSelected"
              @change="toggleSelectAll"
              class="w-4 h-4 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
            />
            <span class="text-sm font-semibold text-(--text-main)">Pilih Semua Grup</span>
          </div>
          <span class="text-xs text-(--text-muted)">{{ records.length }} slip</span>
        </label>

        <!-- Group list -->
        <div class="space-y-2 max-h-72 overflow-y-auto pr-1">
          <label
            v-for="g in availableGroups"
            :key="g.code"
            class="flex items-center justify-between gap-3 p-2.5 rounded-md border border-(--border-soft) bg-(--bg-card) cursor-pointer select-none hover:border-(--primary)/40 transition-colors"
          >
            <div class="flex items-center gap-3">
              <input
                type="checkbox"
                :value="g.code"
                v-model="selectedGroups"
                class="w-4 h-4 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
              />
              <span class="text-sm font-mono font-semibold text-(--text-main)">{{ g.code }}</span>
            </div>
            <span class="text-xs text-(--text-muted)">{{ g.count }} karyawan</span>
          </label>

          <label
            v-if="noGroupCount > 0"
            class="flex items-center justify-between gap-3 p-2.5 rounded-md border border-(--border-soft) bg-(--bg-card) cursor-pointer select-none hover:border-(--primary)/40 transition-colors"
          >
            <div class="flex items-center gap-3">
              <input
                type="checkbox"
                v-model="includeNoGroup"
                class="w-4 h-4 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
              />
              <span class="text-sm font-medium text-(--text-muted)">Karyawan tanpa grup</span>
            </div>
            <span class="text-xs text-(--text-muted)">{{ noGroupCount }} karyawan</span>
          </label>
        </div>

        <!-- Summary -->
        <div class="flex items-center gap-2 text-sm rounded-md px-3 py-2.5 bg-(--primary)/5 border border-(--primary)/20">
          <span class="text-(--text-muted)">Akan dicetak:</span>
          <span class="font-bold text-(--primary)">{{ printableRecords.length }} slip</span>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="secondary" @click="showPrintModal = false">Batal</BaseButton>
        <BaseButton variant="success" :disabled="printableRecords.length === 0 || !canPrint" @click="confirmBulkPrint">
          <template #icon-left>
            <svg class="w-4 h-4" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 6 2 18 2 18 9"/><path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2"/><rect x="6" y="14" width="12" height="8"/></svg>
          </template>
          Cetak ({{ printableRecords.length }})
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Panel samping: pengaturan template slip gaji -->
    <SlipSettingsOffcanvas
      :show="showSettings"
      :template="payslipTemplate"
      :updated-by="templateUpdatedBy"
      :updated-at="templateUpdatedAt"
      @close="showSettings = false"
      @saved="onSettingsSaved"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import Badge from '@/Components/Badge.vue'
import BaseModal from '@/Components/BaseModal.vue'
import PageTabs from '@/Components/PageTabs.vue'
import { IconSearch, IconFileInvoice } from '@/Components/Icons/index.js'
import { useApi } from '@/composables/useApi'
import { usePermissionStore } from '@/Stores/permission'
import { buildDocumentHeader, renderDocumentHeader, escapeHtml, documentHeaderCss } from '@/composables/documentHeader'
import { useNotificationStore } from '@/Stores/notification'
import { useWorkBaseStore } from '@/Stores/workBase'
import SlipSettingsOffcanvas from './Components/SlipSettingsOffcanvas.vue'

// No inline templates allowed due to vue runtime compiler restriction
const { get } = useApi()
const permission = usePermissionStore()
const canPrint = permission.canView('payroll_payslips')
const notification = useNotificationStore()
const route = useRoute()
const workBase = useWorkBaseStore()
const ready = ref(false)

// ── Konteks work_base ──
// Tab aktif hidup di alamat halaman (`?tab=CODE`), mengikuti pola Sync Kehadiran.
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

const periods = ref([])
const selectedPeriodId = ref('')
const records = ref([])
const stats = ref({})
const loading = ref(false)
const activeSegment = ref(null)
const searchQuery = ref('')
const fixedWorkDay = ref(25)

// ── Profil dokumen: kop & penanda tangan slip ──
// Company = identitas badan hukum, branch = profil cabang deployment ini.
// Dikirim bersama daftar slip supaya kop tidak lagi hardcode di halaman.
const company = ref(null)
const branch = ref(null)

const kopProfile = computed(() => buildDocumentHeader(company.value, branch.value))

// ── Print filter modal state ──
const showPrintModal = ref(false)
const selectedGroups = ref([])
const includeNoGroup = ref(false)

// ── Pengaturan template slip (payroll_configs: payslip_template) ──
const showSettings = ref(false)
const payslipTemplate = ref('krj')
const templateUpdatedBy = ref('')
const templateUpdatedAt = ref('')

async function fetchPayslipTemplateConfig() {
  try {
    const res = await get('/api/v1/payroll/configs/payslip_template')
    const tpl = res.config?.template
    payslipTemplate.value = tpl === 'maja' ? 'maja' : 'krj'
    templateUpdatedBy.value = res.updated_by || ''
    templateUpdatedAt.value = res.updated_at || ''
  } catch (error) {
    // Halaman slip tetap bisa dipakai walau pengaturan gagal dimuat.
    console.error('Error fetching payslip template config', error)
  }
}

async function onSettingsSaved(config) {
  if (config?.template) {
    payslipTemplate.value = config.template === 'maja' ? 'maja' : 'krj'
  }
  await fetchPayslipTemplateConfig()
}

const selectedPeriod = computed(() => {
  return periods.value.find(p => p.id === selectedPeriodId.value)
})

const isSplit = computed(() => selectedPeriod.value?.is_split ?? false)
const isMajaTemplate = computed(() => payslipTemplate.value === 'maja')

function majaPremiHadir(record) {
  return Math.max(0, (Number(record.premi) || 0) - (Number(record.insentif) || 0))
}

function rowPotongan(record) {
  const base = (Number(record.bpjs_tk) || 0) + (Number(record.bpjs_ks) || 0) +
    (Number(record.bpjs_pen) || 0) + (Number(record.pph) || 0) +
    (Number(record.cashbon) || 0) + (Number(record.pot_kehadiran) || 0)
  if (!isMajaTemplate.value) return base
  return base + (Number(record.pot_bank) || 0) + (Number(record.pot_premi) || 0)
}

const filteredRecords = computed(() => {
  if (!searchQuery.value) return records.value
  const q = searchQuery.value.toLowerCase()
  return records.value.filter(r =>
    r.employee_name.toLowerCase().includes(q) ||
    r.employee_code.toLowerCase().includes(q) ||
    r.department.toLowerCase().includes(q)
  )
})

// ── Print filter computed ──
const availableGroups = computed(() => {
  const map = new Map()
  for (const r of records.value) {
    const codes = r.group_codes?.length ? r.group_codes : [null]
    for (const c of codes) {
      if (c === null) {
        map.set('__none__', (map.get('__none__') || 0) + 1)
      } else if (typeof c === 'string' && c !== '') {
        map.set(c, (map.get(c) || 0) + 1)
      }
    }
  }
  return Array.from(map.entries())
    .filter(([code]) => code !== '__none__')
    .map(([code, count]) => ({ code, count }))
    .sort((a, b) => a.code.localeCompare(b.code))
})

const noGroupCount = computed(() => {
  return records.value.filter(r => !(r.group_codes?.length)).length
})

const allGroupsSelected = computed(() => {
  return availableGroups.value.length > 0 && selectedGroups.value.length === availableGroups.value.length
})

const printableRecords = computed(() => {
  // Tidak ada filter aktif → cetak semua (perilaku lama)
  if (selectedGroups.value.length === 0 && !includeNoGroup.value) {
    return records.value
  }
  return records.value.filter(r => {
    const codes = r.group_codes || []
    if (!codes.length) return includeNoGroup.value
    return codes.some(c => selectedGroups.value.includes(c))
  })
})

const totals = computed(() => {
  const fSum = (key) => filteredRecords.value.reduce((acc, r) => acc + (parseFloat(r[key]) || 0), 0)
  return {
    gaji_pokok: fSum('gaji_pokok'),
    hari_kerja: filteredRecords.value.reduce((acc, r) => acc + (parseInt(r.hari_kerja) || 0), 0),
    upah_lembur: fSum('upah_lembur'),
    insentif: fSum('insentif'),
    premi_hadir: filteredRecords.value.reduce((acc, r) =>
      acc + (isMajaTemplate.value ? majaPremiHadir(r) : (parseFloat(r.premi_hadir) || 0)), 0),
    gaji_kotor: fSum('gaji_kotor'),
    pot_bank: fSum('pot_bank'),
    pot_premi: fSum('pot_premi'),
    potongan: filteredRecords.value.reduce((acc, r) => acc + rowPotongan(r), 0),
    gaji_bersih: fSum('gaji_bersih'),
  }
})

function formatCurrency(value, showZero = false) {
  if (!value && value !== 0) return '-'
  if (parseFloat(value) === 0 && !showZero) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 0 }).format(value)
}

async function fetchPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    periods.value = res.data || []
  } catch (error) {
    console.error('Error fetching periods', error)
  }
}

async function fetchPayslips() {
  if (!selectedPeriodId.value || !activeWorkBaseId.value) {
    records.value = []
    stats.value = {}
    return
  }
  loading.value = true
  try {
    let url = `/api/v1/payroll/payslips?period_id=${selectedPeriodId.value}`
    // Buku yang sedang dipegang — server menolak 422 tanpa work_base_id.
    url += `&work_base_id=${activeWorkBaseId.value}`
    if (activeSegment.value) {
      url += `&segment=${activeSegment.value}`
    }
    const res = await get(url)
    records.value = res.data || []
    stats.value = res.stats || {}
    fixedWorkDay.value = res.fixed_work_day || 25
    company.value = res.company || null
    branch.value = res.branch || null
  } catch (error) {
    console.error('Error fetching payslips', error)
    records.value = []
    stats.value = {}
  } finally {
    loading.value = false
  }
}

async function switchSegment(seg) {
  activeSegment.value = seg
  await fetchPayslips()
}

async function onPeriodChange() {
  const period = periods.value.find(p => p.id === selectedPeriodId.value)
  activeSegment.value = period?.is_split ? 'A' : null
  searchQuery.value = ''
  await fetchPayslips()
}

// ── Print Logic ──────────────────────────────────────────────

function printSingle(record) {
  const slips = isSplit.value ? [buildSplitSlipData(record)] : [buildNormalSlipData(record)]
  const html = generateBulkPrintHtml(slips, isSplit.value, payslipTemplate.value)
  openPrintWindow(html)
}

function openPrintModal() {
  if (!records.value.length) {
    notification.error('Tidak ada data untuk dicetak')
    return
  }

  // Default: semua grup terpilih
  selectedGroups.value = availableGroups.value.map(g => g.code)
  includeNoGroup.value = noGroupCount.value > 0
  showPrintModal.value = true
}

function toggleSelectAll() {
  if (allGroupsSelected.value) {
    selectedGroups.value = []
  } else {
    selectedGroups.value = availableGroups.value.map(g => g.code)
  }
}

function confirmBulkPrint() {
  const target = printableRecords.value
  if (!target.length) {
    notification.error('Tidak ada data yang cocok dengan filter')
    return
  }

  let slips
  if (isSplit.value) {
    slips = target.map(r => buildSplitSlipData(r)).filter(Boolean)
  } else {
    slips = target.map(r => buildNormalSlipData(r)).filter(Boolean)
  }

  const html = generateBulkPrintHtml(slips, isSplit.value, payslipTemplate.value)
  showPrintModal.value = false
  openPrintWindow(html)
}

function openPrintWindow(html) {
  const win = window.open('', '_blank', 'width=900,height=700')
  if (!win) {
    notification.error('Popup diblokir browser. Izinkan popup dan coba lagi.')
    return
  }
  win.document.write(html)
  win.document.close()
  win.focus()
  setTimeout(() => win.print(), 300)
}

function buildNormalSlipData(r) {
  const hk = fixedWorkDay.value
  const ratePerHari = hk > 0 ? r.gaji_pokok / hk : 0
  const hkAmount = hk * ratePerHari // = gaji_pokok (full)
  const deductDays = r.deduct_day || 0
  const potKehadiran = r.pot_kehadiran || Math.round(deductDays * ratePerHari)
  const insentif = r.insentif || 0
  const premiOnly = Math.max(0, (r.premi || 0) - insentif)
  const potBank = r.pot_bank || 0
  const potPremi = r.pot_premi || 0

  const subTotalEarnings = hkAmount + r.tj_masa_kerja + r.tunjangan + r.premi_hadir + r.upah_lembur + (r.revisi || 0)
  const subTotalEarningsMaja = hkAmount + r.tj_masa_kerja + r.tunjangan + premiOnly + insentif + r.upah_lembur + (r.revisi || 0)
  const subTotalDeduction = r.bpjs_tk + r.bpjs_ks + r.bpjs_pen + r.pph + r.cashbon + potKehadiran
  const subTotalDeductionMaja = subTotalDeduction + potBank + potPremi

  return {
    isSplit: false,
    employeeName: r.employee_name,
    employeeCode: r.employee_code,
    accountNumber: r.bank_account_number || '-',
    periodName: selectedPeriod.value?.name || '',
    tanggalPenggajian: selectedPeriod.value?.tanggal_penggajian || null,
    remainingLeave: r.remaining_leave || 0,
    ratePerHari: Math.round(ratePerHari),
    hkDays: hk,
    hkAmount: Math.round(hkAmount),
    tjMasaKerja: r.tj_masa_kerja,
    tunjangan: r.tunjangan,
    premi: r.premi || 0,
    premiOnly,
    insentif,
    premiHadir: r.premi_hadir,
    overtimeHours: ((r.lm_count || 0) + (r.lembur_count || 0)) / 60,
    overtimeAmount: r.upah_lembur,
    revisi: r.revisi || 0,
    subTotalEarnings: Math.round(subTotalEarnings),
    subTotalEarningsMaja: Math.round(subTotalEarningsMaja),
    bpjsTK: r.bpjs_tk,
    bpjsKes: r.bpjs_ks,
    bpjsPensiun: r.bpjs_pen,
    pph: r.pph,
    cashbon: r.cashbon,
    deductDays: deductDays,
    potonganKehadiran: potKehadiran,
    potBank,
    potPremi,
    pblt: r.pblt,
    subTotalDeduction: Math.round(subTotalDeduction),
    subTotalDeductionMaja: Math.round(subTotalDeductionMaja),
    totalTerima: r.gaji_bersih,
  }
}

function buildSplitPartData(r, part) {
  const hk = r.hk || fixedWorkDay.value
  const ratePerHari = fixedWorkDay.value > 0 ? r.gaji_pokok / fixedWorkDay.value : 0
  const hkAmount = hk * ratePerHari
  const deductDays = r.deduct_day || 0
  const potKehadiran = r.pot_kehadiran || Math.round(deductDays * ratePerHari)
  const insentif = r.insentif || 0
  const premiOnly = Math.max(0, (r.premi || 0) - insentif)
  const potBank = r.pot_bank || 0
  const potPremi = r.pot_premi || 0

  const subTotalEarnings = hkAmount + r.tj_masa_kerja + r.tunjangan + r.premi_hadir + r.upah_lembur + (r.revisi || 0)
  const subTotalEarningsMaja = hkAmount + r.tj_masa_kerja + r.tunjangan + premiOnly + insentif + r.upah_lembur + (r.revisi || 0)
  const subTotalDeduction = r.bpjs_tk + r.bpjs_ks + r.bpjs_pen + r.pph + r.cashbon + potKehadiran
  const subTotalDeductionMaja = subTotalDeduction + potBank + potPremi

  return {
    part,
    gajiPokok: r.gaji_pokok,
    ratePerHari: Math.round(ratePerHari),
    hkDays: hk,
    hkAmount: Math.round(hkAmount),
    tjMasaKerja: r.tj_masa_kerja,
    tunjangan: r.tunjangan,
    premi: r.premi || 0,
    premiOnly,
    insentif,
    premiHadir: r.premi_hadir,
    overtimeHours: ((r.lm_count || 0) + (r.lembur_count || 0)) / 60,
    overtimeAmount: r.upah_lembur,
    revisi: r.revisi || 0,
    subTotalEarnings: Math.round(subTotalEarnings),
    subTotalEarningsMaja: Math.round(subTotalEarningsMaja),
    bpjsTK: r.bpjs_tk,
    bpjsKes: r.bpjs_ks,
    bpjsPensiun: r.bpjs_pen,
    pph: r.pph,
    cashbon: r.cashbon,
    deductDays: deductDays,
    potonganKehadiran: potKehadiran,
    potBank,
    potPremi,
    pblt: r.pblt,
    subTotalDeduction: Math.round(subTotalDeduction),
    subTotalDeductionMaja: Math.round(subTotalDeductionMaja),
    totalTerima: r.gaji_bersih,
  }
}

function buildSplitSlipData(r) {
  // Current segment is the primary
  const p1Data = activeSegment.value === 'A' ? r : (r.other_segment || null)
  const p2Data = activeSegment.value === 'B' ? r : (r.other_segment || null)

  const part1 = p1Data ? buildSplitPartData(p1Data, 1) : null
  const part2 = p2Data ? buildSplitPartData(p2Data, 2) : null

  return {
    isSplit: true,
    employeeName: r.employee_name,
    employeeCode: r.employee_code,
    accountNumber: r.bank_account_number || '-',
    tanggalPenggajian: selectedPeriod.value?.tanggal_penggajian || null,
    remainingLeave: r.remaining_leave || 0,
    part1,
    part2,
    totalTerima: (part1?.totalTerima || 0) + (part2?.totalTerima || 0),
  }
}

function generateBulkPrintHtml(slips, isSplitMode, template = 'krj') {
  const f = (v) => Number(Math.abs(v) || 0).toLocaleString('id-ID')
  const formatTgl = (d) => d ? new Date(d).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' }) : new Date().toLocaleDateString('id-ID')
  const isMaja = template === 'maja'

  const amt = (val, opt = {}) => {
    let num = f(Math.abs(val))
    if (opt.deduct || val < 0) num = `(${num})`
    else if (opt.pblt) num = `+ ${num}`
    let cls = 'amt'
    if (opt.bt) cls += ' bt'
    let style = opt.pblt ? 'color:green;font-weight:bold' : ''
    let rp = opt.noDot ? 'Rp' : 'Rp.'
    return `<div class="${cls}" style="${style}"><span>${rp}</span><span>${num}</span></div>`
  }

  const periodName = selectedPeriod.value?.name || ''
  const profile = kopProfile.value

  // Nilai dari database harus di-escape: satu "&" saja bisa merusak dokumen cetak.
  const esc = escapeHtml
  const renderKop = () => renderDocumentHeader(profile)

  // Penanda tangan HRD diambil dari profil cabang (branch.hr_name).
  const signerName = esc(profile.signerName)

  const renderEarningsRows = (s) => {
    const insentifRow = isMaja
      ? `<div class="row"><span class="lbl">INSENTIF</span><span></span>${amt(s.insentif)}</div>`
      : ''
    const premiValue = isMaja ? s.premiOnly : s.premiHadir
    const subTotal = isMaja ? s.subTotalEarningsMaja : s.subTotalEarnings
    return `<div class="row b"><span>GAJI POKOK</span><span></span>${amt(s.hkAmount, {noDot: true})}</div>
<div class="row"><span class="lbl">HK</span><span>${s.hkDays} x Rp ${f(s.ratePerHari)}</span>${amt(s.hkAmount)}</div>
<div class="row"><span class="lbl">TJ MASA KERJA</span><span></span>${amt(s.tjMasaKerja)}</div>
<div class="row"><span class="lbl">TUNJANGAN</span><span></span>${amt(s.tunjangan)}</div>
${insentifRow}
<div class="row"><span class="lbl">PREMI HADIR</span><span></span>${amt(premiValue)}</div>
<div class="row"><span class="lbl">LEMBURAN</span><span>${(s.overtimeHours).toFixed(1).replace('.', ',')} JAM</span>${amt(s.overtimeAmount)}</div>
<div class="row"><span class="lbl">REVISI</span><span></span>${amt(s.revisi)}</div>
<div class="row"><span></span><span></span>${amt(subTotal, {bt: true})}</div>`
  }

  const renderDeductionRows = (s, includeBpjs) => {
    const bpjsRows = includeBpjs ? `
<div class="row"><span class="lbl">BPJS TK</span><span></span>${amt(s.bpjsTK, {deduct: true})}</div>
<div class="row"><span class="lbl">BPJS KS</span><span></span>${amt(s.bpjsKes, {deduct: true})}</div>
<div class="row"><span class="lbl">BPJS PENSIUN</span><span></span>${amt(s.bpjsPensiun, {deduct: true})}</div>
<div class="row"><span class="lbl">PPH</span><span></span>${amt(s.pph, {deduct: true})}</div>` : ''
    const majaRows = isMaja ? `
<div class="row"><span class="lbl">POT BANK</span><span></span>${amt(s.potBank, {deduct: true})}</div>
<div class="row"><span class="lbl">POT PREMI</span><span></span>${amt(s.potPremi, {deduct: true})}</div>` : ''
    const subTotal = isMaja ? s.subTotalDeductionMaja : s.subTotalDeduction
    return `${bpjsRows}
<div class="row"><span class="lbl">CASHBON</span><span></span>${amt(s.cashbon, {deduct: true})}</div>${majaRows}
<div class="row"><span class="lbl">POT. KEHADIRAN</span><span>${s.deductDays} HARI</span>${amt(s.potonganKehadiran, {deduct: true})}</div>
<div class="row xs"><span></span><span style="text-align:right">PBLT</span>${amt(s.pblt, {pblt: true})}</div>
<div class="row mb-1"><span></span><span></span>${amt(subTotal, {deduct: true, bt: true})}</div>`
  }

  const renderNormalSlip = (s) => `<div class="slip${isMaja ? ' slip-maja' : ''}">
<div class="sisa-cuti">Sisa Cuti: ${s.remainingLeave} hari</div>
${renderKop()}
<div class="slip-title">SLIP GAJI</div>
<div class="emp-info"><span>${esc(s.employeeName)}</span><span>BULAN: ${esc(periodName)}<br>No ACCOUNT: ${esc(s.accountNumber)}</span></div>
<div class="tbl-hdr"><span>KETERANGAN PENDAPATAN</span><span>JUMLAH</span></div>
${renderEarningsRows(s)}
<div class="sp"></div>
${renderDeductionRows(s, true)}
<div class="row total"><span></span><span>TOTAL TERIMA</span>${amt(s.totalTerima)}</div>
<div class="ftr-date">Tgl. ${formatTgl(s.tanggalPenggajian)}</div>
<div class="ftr-sign"><div class="sc"><div>HRD,</div><div class="sg"></div><div>${signerName}</div></div><div class="sc"><div>Diterima oleh,</div><div class="sg"></div><div>${esc(s.employeeName)}</div></div></div>
</div>`

  const renderSplitPart = (p, label) => {
    if (!p) return ''
    return `
<div class="split-part-title">${label}</div>
${renderEarningsRows(p)}
<div class="sp"></div>
${renderDeductionRows(p, p.part === 2)}
<div class="row part-total"><span></span><span>Sub Total</span>${amt(p.totalTerima)}</div>
    `
  }

  const renderSplitSlip = (s) => `<div class="slip slip-split${isMaja ? ' slip-maja' : ''}">
<div class="sisa-cuti">Sisa Cuti: ${s.remainingLeave} hari</div>
${renderKop()}
<div class="slip-title">SLIP GAJI</div>
<div class="emp-info"><span>${esc(s.employeeName)}</span><span>No ACCOUNT: ${esc(s.accountNumber)}</span></div>
<div class="tbl-hdr"><span>KETERANGAN PENDAPATAN</span><span>JUMLAH</span></div>
<div class="split-container">
    ${renderSplitPart(s.part1, 'PART 1')}
    <div class="sp border-b border-dashed border-gray-400 my-1"></div>
    ${renderSplitPart(s.part2, 'PART 2')}
</div>
<div class="row total split-total mt-1"><span></span><span>TOTAL TERIMA</span>${amt(s.totalTerima)}</div>
<div class="ftr-date">Tgl. ${formatTgl(s.tanggalPenggajian)}</div>
<div class="ftr-sign"><div class="sc"><div>HRD,</div><div class="sg"></div><div>${signerName}</div></div><div class="sc"><div>Diterima oleh,</div><div class="sg"></div><div>${esc(s.employeeName)}</div></div></div>
</div>`

  const pages = []
  const perPage = isSplitMode ? 4 : 6
  for (let i = 0; i < slips.length; i += perPage) pages.push(slips.slice(i, i + perPage))

  const css = `
@page{size:215mm 330mm;margin:5mm}
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:Arial,sans-serif;background:#fff}
.page{width:205mm;min-height:320mm;display:grid;grid-template-columns:repeat(2,95mm);grid-auto-rows:100mm;gap:2mm;align-content:start;justify-content:center;page-break-after:always}
.page.split-page{grid-auto-rows:150mm}
.page:last-child{page-break-after:auto}
.slip{width:95mm;height:100mm;border:1px solid #000;padding:1.2mm 1.5mm;position:relative;font-size:6.4pt;overflow:hidden;display:flex;flex-direction:column}
.slip>*{flex-shrink:0}
.slip-split{height:150mm;font-size:5.8pt}
.slip-split .row{font-size:5.8pt}
.sisa-cuti{position:absolute;top:0;right:0;border-left:1px solid #000;border-bottom:1px solid #000;font-size:5.5pt;padding:1px 3px;line-height:1.1}
${documentHeaderCss}
.slip .co-header{padding-bottom:0.5mm;margin-bottom:0.5mm;gap:1mm}
.slip .co-logo{width:7mm;height:7mm}
.slip .co-name{font-size:7pt}
.slip .co-sub,.slip .co-addr{font-size:5.3pt;line-height:1.1}
.slip-title{text-align:center;font-weight:bold;font-size:7.5pt;border-bottom:1px solid #000;margin-bottom:0.5mm;line-height:1.1}
.emp-info{display:grid;grid-template-columns:1fr 1fr;font-size:6.3pt;font-weight:500;padding:0.5mm 0;border-bottom:1px dashed #ccc;margin-bottom:0.5mm;line-height:1.15}
.tbl-hdr{display:flex;justify-content:space-between;border-top:1px solid #000;border-bottom:1px solid #000;font-weight:bold;font-size:6.2pt;padding:0.5px 0;margin-bottom:0.5mm;line-height:1.1}
.row{display:grid;grid-template-columns:2fr 1.5fr 1.5fr;font-size:6.4pt;line-height:1.16}
.row.b{font-weight:bold}
.row.xs{font-size:5pt}
.row .lbl::after{content:":";margin-left:2px}
.bt{border-top:1px solid #000}
.row.total{border-top:1px solid #000;border-bottom:1px solid #000;font-weight:bold;font-size:7pt}
.row.part-total{font-weight:bold;font-style:italic}
.split-total{font-size:7.5pt!important;background:#f0f0f0;padding:2px 0}
.amt{display:flex;justify-content:space-between;width:100%}
.sp{height:0.8mm}
.mb-1{margin-bottom:0.4mm}
.mt-1{margin-top:0.4mm}
.my-1{margin-top:0.4mm;margin-bottom:0.4mm}
.split-part-title{font-weight:bold;text-decoration:underline;margin:0.5mm 0;text-transform:uppercase}
.ftr-date{text-align:right;font-size:5.5pt;padding:0.4mm 0.5mm 0;line-height:1.1}
.ftr-sign{display:flex;gap:1mm;font-size:5.5pt;padding:0 1mm 0;line-height:1.1}
.sc{text-align:center;width:40%}
.sg{height:5.5mm}
@media print{
    body{margin:0}
    .page{page-break-after:always}
    .page:last-child{page-break-after:auto}
}`

  const renderSlip = isSplitMode ? renderSplitSlip : renderNormalSlip
  const pageClass = isSplitMode ? 'page split-page' : 'page'
  return `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Slip Gaji - ${esc(periodName)}</title><style>${css}</style></head><body data-template="${esc(template)}">${pages.map((g) => `<div class="${pageClass}">${g.map(renderSlip).join('')}</div>`).join('')}</body></html>`
}

// Ganti buku → muat ulang slip; jangan tinggalkan slip buku lain di layar.
watch(activeWorkBaseId, () => {
  if (!ready.value) return
  records.value = []
  stats.value = {}
  searchQuery.value = ''
  fetchPayslips()
})

onMounted(() => {
  // Tunggu work base selesai dimuat supaya fetch pertama langsung terlingkup.
  workBase.fetch().then(() => {
    ready.value = true
    fetchPeriods()
    fetchPayslipTemplateConfig()
  })
})
</script>

<style scoped>
.hover-row:hover {
  background-color: rgba(var(--primary-glow), 0.05) !important;
}

/* Sticky Cetak column — always visible on horizontal scroll */
.sticky-col {
  position: sticky;
  right: 0;
  z-index: 2;
  background: inherit;
}

.sticky-col-header {
  position: sticky;
  right: 0;
  z-index: 12;
}

.sticky-col-footer {
  position: sticky;
  right: 0;
  z-index: 2;
  background: var(--bg-elevated);
}
</style>
