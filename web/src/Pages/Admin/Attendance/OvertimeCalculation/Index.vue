<!-- DEPRECATED — digantikan HitungLemburDanUm. Dipertahankan sampai fase engine;
     jangan tambah fitur di sini. -->
<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <div class="flex items-center gap-2">
          <router-link
            to="/admin/attendance/sync"
            class="ui-row-action"
            title="Kembali ke Sync Kehadiran"
          >
            <i class="bx bx-arrow-back text-lg"></i>
          </router-link>
          <h1 class="ui-page-title">Perhitungan Overtime</h1>
        </div>
        <p class="ui-page-sub">
          <i class="bx bx-calendar-alt mr-1"></i>
          Periode: {{ formatDateRange() }}
          <template v-if="activeWorkBase">
            · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}
          </template>
        </p>
      </div>

      <div class="ui-toolbar ml-auto">
        <BaseButton
          variant="secondary"
          title="Kebijakan Lembur & Uang Makan"
          @click="pageSetting.open()"
        >
          <template #icon-left><i class="bx bx-slider-alt text-lg"></i></template>
          Kebijakan
        </BaseButton>

        <BaseButton
          variant="secondary"
          title="Setting Kalkulasi Tahap 1"
          @click="openSettings"
        >
          <template #icon-left><i class="bx bx-cog text-lg"></i></template>
          Setting Kalkulasi
        </BaseButton>

        <BaseButton
          variant="primary"
          :disabled="!canCalculate"
          :loading="isCalculating"
          @click="handleCalculate()"
        >
          <template #icon-left><i class="bx bx-calculator text-lg"></i></template>
          Hitung Lembur
        </BaseButton>

        <BaseButton
          variant="success"
          :disabled="!canCalculateUangLembur"
          :loading="isCalculatingUang"
          @click="handleCalculateUangLembur()"
        >
          <template #icon-left><i class="bx bx-restaurant text-lg"></i></template>
          Hitung Uang Makan &amp; Lembur
        </BaseButton>

        <BaseButton
          variant="secondary"
          :loading="isExporting"
          @click="handleExport"
        >
          <template #icon-left><i class="bx bx-file text-lg"></i></template>
          Export Excel
        </BaseButton>

        <BaseButton
          variant="secondary"
          :loading="isExportingRoster"
          @click="handleExportRoster"
        >
          <template #icon-left><i class="bx bx-table text-lg"></i></template>
          Export Roster
        </BaseButton>
      </div>
    </div>

    <!-- Status / hasil banner -->
    <div
      v-if="resultBanner"
      class="flex items-start gap-2 rounded-md border p-3 text-sm text-(--text-main)"
      :class="resultBanner.success === false
        ? 'border-(--danger)/40 bg-(--bg-card)'
        : resultBanner.warning
          ? 'border-(--accent)/40 bg-(--accent-soft)'
          : 'border-(--border-soft) bg-(--primary-soft)'"
    >
      <i
        class="bx text-lg shrink-0"
        :class="resultBanner.success === false
          ? 'bx-error-circle text-(--danger)'
          : resultBanner.warning
            ? 'bx-error text-(--accent)'
            : 'bx-check-circle text-(--primary)'"
      ></i>
      <span class="flex-1">{{ resultBanner.message }}</span>
      <button class="ui-btn ui-btn-sm ui-btn-ghost" @click="resultBanner = null">Tutup</button>
    </div>

    <!-- Filter periode & rentang tanggal -->
    <BaseCard padding="p-3">
      <div
        v-if="periodsError"
        class="mb-3 flex items-start gap-2 rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)"
      >
        <i class="bx bx-error-circle text-base shrink-0"></i>
        <span>
          {{ periodsError }} Rentang tanggal di bawah tetap bisa dipakai untuk
          <strong>Hitung Lembur</strong> (tahap 1).
        </span>
      </div>

      <div class="flex flex-wrap items-end gap-3">
        <div class="ui-field w-full sm:w-64">
          <label class="ui-label" for="overtime-period">
            <i class="bx bx-calendar-check mr-1"></i>
            Periode
          </label>
          <select
            id="overtime-period"
            v-model="selectedPeriodId"
            class="ui-select"
            :disabled="periodsLoading || !!periodsError"
            @change="onPeriodChange"
          >
            <option value="">{{ periodsLoading ? 'Memuat periode...' : 'Pilih Periode' }}</option>
            <option v-for="p in periods" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </div>

        <div class="ui-field w-full sm:w-44">
          <label class="ui-label" for="overtime-start">
            <i class="bx bx-calendar mr-1"></i>
            Tanggal Mulai
          </label>
          <input id="overtime-start" v-model="startDate" type="date" class="ui-input" />
        </div>

        <div class="ui-field w-full sm:w-44">
          <label class="ui-label" for="overtime-end">
            <i class="bx bx-calendar mr-1"></i>
            Tanggal Akhir
          </label>
          <input id="overtime-end" v-model="endDate" type="date" class="ui-input" />
        </div>

        <BaseButton variant="primary" @click="applyPeriod">
          <template #icon-left><i class="bx bx-check text-lg"></i></template>
          Terapkan
        </BaseButton>
      </div>

      <p v-if="selectedPeriod" class="ui-help mt-2">
        <i class="bx bx-info-circle mr-1"></i>
        Tahap 2 (uang makan &amp; nominal lembur) memakai periode
        <strong>{{ selectedPeriod.name }}</strong>; tanggal di atas hanya mengatur tahap 1.
      </p>
    </BaseCard>

    <!-- Tabel rekap -->
    <BaseCard>
      <template #title>Rekap Hitung Lembur</template>
      <template #subtitle>
        {{ pagination.total || 0 }} karyawan · anggota Karyawan Periode di buku ini
      </template>
      <template #actions>
        <div class="flex items-center gap-2">
          <div class="relative w-56">
            <i class="bx bx-search absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Cari karyawan..."
              class="ui-input ui-input-icon"
              @keyup.enter="submitFilter"
            />
          </div>
          <BaseButton
            v-if="searchQuery"
            variant="ghost"
            size="sm"
            title="Reset pencarian"
            @click="resetFilter"
          >
            <template #icon-left><i class="bx bx-x text-lg"></i></template>
          </BaseButton>
        </div>
      </template>

      <DataTable
        :headers="headers"
        :items="employees"
        :loading="isLoading"
        :pagination="pagination"
        :empty-text="tableEmptyText"
        @page-change="fetchData"
      >
        <template #item.employee_name="{ item }">
          <div class="font-medium text-(--text-main)">{{ item.employee_name }}</div>
          <div class="text-xs text-(--text-muted)">{{ item.employee_code }} · {{ item.department || '—' }}</div>
        </template>

        <template #item.total_hadir="{ value }">
          <Badge variant="neutral">{{ value }} Hari</Badge>
        </template>

        <template #item.lm="{ value }">{{ formatMinutes(value) }}</template>

        <template #item.total_lm="{ value }">
          <span class="text-(--warning)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.lembur_hb="{ value }">{{ formatMinutes(value) }}</template>

        <template #item.total_lhb="{ value }">
          <span class="text-(--warning)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.total_lembur="{ value }">
          <span class="font-semibold text-(--primary)">{{ formatMinutes(value) }}</span>
        </template>

        <template #item.uang_makan_total="{ value }">
          {{ formatRupiah(value) }}
        </template>

        <template #item.lembur_nominal_total="{ value }">
          <span class="font-medium">{{ formatRupiah(value) }}</span>
        </template>

        <template #item.actions="{ item }">
          <router-link
            :to="`/admin/attendance/overtime-calculation/${item.id}?start_date=${startDate}&end_date=${endDate}&tab=${activeKey}&work_base_id=${activeWorkBase?.id}`"
            class="ui-btn ui-btn-sm ui-btn-secondary"
          >
            <i class="bx bx-list-ul text-base"></i>
            Detail
          </router-link>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Modal Setting Kalkulasi (tahap 1) -->
    <BaseModal :show="showSettings" @close="showSettings = false" title="Pengaturan Kalkulasi Lembur">
      <div v-if="overtimeConfig" class="space-y-4">
        <section class="space-y-2">
          <p class="text-sm font-semibold text-(--text-main)">Aturan Teknisi Khusus (KRY-TKN)</p>
          <div class="space-y-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
            <div class="ui-field">
              <label class="ui-label" for="setting-tech-ids">ID Karyawan Teknisi</label>
              <input
                id="setting-tech-ids"
                v-model="settingForm.technician_ids"
                type="text"
                placeholder="Misal: 31, 115, 174"
                class="ui-input"
              />
            </div>
            <div class="ui-field">
              <label class="ui-label" for="setting-tech-start">Berlaku Sejak</label>
              <input
                id="setting-tech-start"
                v-model="settingForm.technician_start_date"
                type="date"
                class="ui-input"
              />
            </div>
          </div>
        </section>

        <section class="space-y-2">
          <p class="text-sm font-semibold text-(--text-main)">Jam Kerja Default (Menit)</p>
          <div class="space-y-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
            <div class="grid grid-cols-2 gap-4">
              <div class="ui-field">
                <label class="ui-label" for="setting-fixed-wd">FIXED - Weekday</label>
                <input id="setting-fixed-wd" v-model="settingForm.hours_fixed_wd" type="number" class="ui-input" />
              </div>
              <div class="ui-field">
                <label class="ui-label" for="setting-fixed-sat">FIXED - Sabtu</label>
                <input id="setting-fixed-sat" v-model="settingForm.hours_fixed_sat" type="number" class="ui-input" />
              </div>
              <div class="ui-field">
                <label class="ui-label" for="setting-flex-wd">FLEX-SHIFT - Weekday</label>
                <input id="setting-flex-wd" v-model="settingForm.hours_flex_wd" type="number" class="ui-input" />
              </div>
              <div class="ui-field">
                <label class="ui-label" for="setting-flex-sat">FLEX-SHIFT - Sabtu</label>
                <input id="setting-flex-sat" v-model="settingForm.hours_flex_sat" type="number" class="ui-input" />
              </div>
              <div class="ui-field">
                <label class="ui-label" for="setting-flex-pl">FLEX-SHIFT - PL (8 Jam)</label>
                <input id="setting-flex-pl" v-model="settingForm.hours_flex_pl" type="number" class="ui-input" />
              </div>
              <div class="ui-field">
                <label class="ui-label" for="setting-flex-pl2">FLEX-SHIFT - PL2 (9 Jam)</label>
                <input id="setting-flex-pl2" v-model="settingForm.hours_flex_pl2" type="number" class="ui-input" />
              </div>
            </div>
          </div>
        </section>

        <section class="space-y-2">
          <p class="text-sm font-semibold text-(--text-main)">Pembulatan Lembur</p>
          <p class="ui-help">
            Interval pembulatan dan toleransi. Default: interval 30 menit, toleransi 5 menit.
            Contoh: interval=30, toleransi=10 → 0-19→0, 20-49→30, 50-79→60.
          </p>
          <div class="grid grid-cols-2 gap-4">
            <div class="ui-field">
              <label class="ui-label" for="setting-rounding-interval">Interval (menit)</label>
              <input
                id="setting-rounding-interval"
                v-model.number="settingForm.rounding_interval"
                type="number"
                min="1"
                max="60"
                class="ui-input"
              />
            </div>
            <div class="ui-field">
              <label class="ui-label" for="setting-rounding-threshold">Toleransi (menit)</label>
              <input
                id="setting-rounding-threshold"
                v-model.number="settingForm.rounding_threshold"
                type="number"
                min="0"
                max="30"
                class="ui-input"
              />
            </div>
          </div>
        </section>

        <p class="ui-help">
          Pemilihan rumus lembur &amp; karyawan khusus sudah dipindahkan ke panel
          <strong>Kebijakan</strong> (peta durasi pola × keluarga).
        </p>
      </div>
      <div v-else class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Memuat pengaturan…</p>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="showSettings = false">Batal</BaseButton>
        <BaseButton variant="primary" :loading="savingConfig" @click="saveConfig">Simpan Pengaturan</BaseButton>
      </template>
    </BaseModal>

    <!-- Panel kebijakan lembur & uang makan (offcanvas kanan) -->
    <Teleport to="#page-setting-panel">
      <div v-if="!pageSetting.isLoaded" class="text-sm text-(--text-muted)">
        Memuat kebijakan...
      </div>

      <div v-else class="space-y-5">
        <!-- 1. Grup → Helper -->
        <section class="space-y-2">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">1 · Grup → Helper</p>

          <div>
            <label class="block text-[11px] text-(--text-muted) mb-1">Label sumber grup</label>
            <select v-model="pageSetting.settings.group_label" class="ui-select">
              <option v-for="label in groupLabels" :key="label" :value="label">{{ label }}</option>
            </select>
          </div>

          <div>
            <label class="block text-[11px] text-(--text-muted) mb-1">Helper default (grup tanpa pointer)</label>
            <select v-model="pageSetting.settings.default_helper" class="ui-select">
              <option v-for="helper in HELPER_OPTIONS" :key="helper.value" :value="helper.value">
                {{ helper.label }}
              </option>
            </select>
          </div>

          <p v-if="policyGroupsError" class="text-[11px] text-(--text-muted)">{{ policyGroupsError }}</p>
          <p v-else-if="policyGroups.length === 0" class="text-[11px] text-(--text-muted)">
            Belum ada grup aktif berlabel “{{ pageSetting.settings.group_label }}”.
          </p>

          <div
            v-for="group in policyGroups"
            :key="group.id"
            class="rounded-md border border-(--border-soft) p-2 space-y-1"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-xs font-medium text-(--text-main) truncate">{{ group.code }} · {{ group.name }}</span>
              <Badge
                v-if="!pageSetting.settings.group_pointers?.[group.code]"
                variant="warning"
                class="shrink-0"
              >
                belum ditunjuk
              </Badge>
            </div>
            <select v-model="pageSetting.settings.group_pointers[group.code]" class="ui-select">
              <option value="">— belum ditunjuk —</option>
              <option v-for="helper in HELPER_OPTIONS" :key="helper.value" :value="helper.value">
                {{ helper.label }}
              </option>
            </select>
          </div>
        </section>

        <!-- 2. Peta Durasi -->
        <section class="space-y-2">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">2 · Peta Durasi</p>

          <div
            v-for="pattern in RULE_PATTERNS"
            :key="pattern"
            class="rounded-md border border-(--border-soft) p-2"
          >
            <p class="text-[11px] font-semibold text-(--text-main) mb-1">{{ pattern }}</p>
            <div class="grid grid-cols-2 gap-1">
              <div v-for="family in RULE_FAMILIES" :key="family">
                <label class="block text-[10px] text-(--text-muted)">{{ family }}</label>
                <select
                  v-model="pageSetting.settings.duration_rules[pattern][family]"
                  class="ui-select"
                >
                  <option v-for="rule in RULE_OPTIONS" :key="rule" :value="rule">{{ rule }}</option>
                </select>
              </div>
            </div>
          </div>

          <div class="rounded-md border border-(--border-soft) p-2 space-y-2">
            <p class="text-[11px] font-semibold text-(--text-main)">Menit tetap SHIFT &amp; LONGSHIFT</p>
            <div v-for="pattern in FIXED_MINUTE_PATTERNS" :key="pattern" class="space-y-1">
              <p class="text-[10px] font-medium text-(--text-muted)">{{ pattern }}</p>
              <div class="grid grid-cols-3 gap-1">
                <div v-for="day in FIXED_MINUTE_DAYS[pattern]" :key="day">
                  <label class="block text-[10px] text-(--text-muted)">{{ DAY_LABELS[day] }}</label>
                  <input
                    type="number"
                    min="0"
                    v-model.number="pageSetting.settings.duration_rules[pattern][day]"
                    class="ui-input"
                  />
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- 3. Rate Uang Makan & Bucket -->
        <section class="space-y-2">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">3 · Rate Uang Makan &amp; Bucket</p>

          <div class="overflow-x-auto rounded-md border border-(--border-soft)">
            <table class="w-full text-[11px]">
              <thead class="bg-(--bg-elevated)">
                <tr>
                  <th class="px-1 py-1 text-left text-(--text-muted)">Bucket</th>
                  <th v-for="day in POSITION_DAYS" :key="day" class="px-1 py-1 text-right text-(--text-muted)">
                    {{ DAY_LABELS[day] }}
                  </th>
                </tr>
              </thead>
              <tbody class="divide-y divide-(--border-soft)">
                <tr v-for="bucket in POSITION_BUCKETS" :key="bucket">
                  <td class="px-1 py-1 font-medium text-(--text-main)">{{ bucket }}</td>
                  <td v-for="day in POSITION_DAYS" :key="day" class="px-1 py-1">
                    <input
                      type="number"
                      min="0"
                      v-model.number="pageSetting.settings.position_rules[bucket][day]"
                      class="ui-input text-right"
                    />
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <p class="text-[11px] text-(--text-muted)">
            Karyawan yang tidak dipilih di KABAG/KASHIFT memakai bucket <strong>ALL IN</strong>.
          </p>

          <p v-if="policyEmployeesLoading" class="text-[11px] text-(--text-muted)">Memuat daftar karyawan...</p>
          <p v-else-if="policyEmployeesError" class="text-[11px] text-(--text-muted)">{{ policyEmployeesError }}</p>

          <div v-for="bucket in PICKER_BUCKETS" :key="`pick-${bucket}`" class="space-y-1">
            <label class="block text-[11px] font-medium text-(--text-main)">
              {{ bucket }}
              <span class="text-(--text-muted)">· {{ (pageSetting.settings.meal_buckets[bucket] || []).length }} karyawan</span>
            </label>
            <select
              multiple
              size="5"
              v-model="pageSetting.settings.meal_buckets[bucket]"
              class="w-full rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-xs p-1"
            >
              <option v-for="emp in policyEmployees" :key="emp.id" :value="emp.id">
                {{ emp.employee_code }} · {{ emp.name }}
              </option>
            </select>
          </div>
        </section>

        <!-- 4. Rate Teknisi -->
        <section class="space-y-2">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">4 · Rate Teknisi</p>
          <div class="grid grid-cols-3 gap-1">
            <div v-for="day in TECHNICIAN_DAYS" :key="day">
              <label class="block text-[10px] text-(--text-muted)">{{ DAY_LABELS[day] }}</label>
              <input
                type="number"
                min="0"
                v-model.number="pageSetting.settings.technician_rules[day]"
                class="ui-input"
              />
            </div>
          </div>
        </section>

        <!-- 5. Pengecualian -->
        <section class="space-y-2">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">5 · Pengecualian</p>

          <div class="space-y-1">
            <label class="block text-[11px] font-medium text-(--text-main)">
              Pengecualian aturan Jakarta
              <span class="text-(--text-muted)">· {{ (pageSetting.settings.emp_tanpa_sabtu_minggu_holiday || []).length }} karyawan</span>
            </label>
            <select
              multiple
              size="5"
              v-model="pageSetting.settings.emp_tanpa_sabtu_minggu_holiday"
              class="w-full rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-xs p-1"
            >
              <option v-for="emp in policyEmployees" :key="emp.id" :value="emp.id">
                {{ emp.employee_code }} · {{ emp.name }}
              </option>
            </select>
          </div>

          <div class="space-y-1">
            <label class="block text-[11px] font-medium text-(--text-main)">
              Pengecualian aturan All In
              <span class="text-(--text-muted)">· {{ (pageSetting.settings.emp_tanpa_allin_sabtu_minggu_holiday || []).length }} karyawan</span>
            </label>
            <select
              multiple
              size="5"
              v-model="pageSetting.settings.emp_tanpa_allin_sabtu_minggu_holiday"
              class="w-full rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-xs p-1"
            >
              <option v-for="emp in policyEmployees" :key="emp.id" :value="emp.id">
                {{ emp.employee_code }} · {{ emp.name }}
              </option>
            </select>
          </div>
        </section>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { ref, onMounted, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import Badge from '@/Components/Badge.vue'
import DataTable from '@/Components/Table/DataTable.vue'
import PageTabs from '@/Components/PageTabs.vue'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'
import { useCurrency } from '../../../../composables/useCurrency'
import { usePageSetting } from '../../../../composables/usePageSetting'
import { useNotificationStore } from '../../../../Stores/notification'
import { useWorkBaseStore } from '../../../../Stores/workBase'

const { get, post, put } = useApi()
const auth = useAuth()
const route = useRoute()
const router = useRouter()
const notification = useNotificationStore()
const workBase = useWorkBaseStore()
const { format: formatRupiah } = useCurrency()

// ── Tab work base (pola sama dengan halaman Data Karyawan) ──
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

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))

// ── Kebijakan lembur & uang makan (page_settings) ──
// Defaults WAJIB sama persis dengan OvertimePolicySettings::defaults().
const POLICY_DEFAULTS = {
  group_label: 'PERHITUNGAN',
  default_helper: 'none',
  group_pointers: {
    UM: 'meal_position_jakarta',
    UM_ALL: 'meal_position_allin',
    LEMBUR: 'overtime_minutes',
    'LEMBUR KHUSUS': 'overtime_minutes',
    SPESIFIK: 'overtime_minutes_fixed_rate',
    NON_UM_LEMBUR: 'none',
  },
  duration_rules: {
    FIXED: { P: 'rule_1', S: 'rule_2', ML: 'rule_2', '*': 'rule_1' },
    'FLEX-SHIFT': { P: 'rule_1', S: 'rule_2', ML: 'rule_2', '*': 'rule_2' },
    SPLIT: { P: 'rule_1', S: 'rule_2', ML: 'rule_2', '*': 'rule_2' },
    FLEXI: { P: 'rule_1', S: 'rule_2', ML: 'rule_2', '*': 'rule_2' },
    SEASONAL: { P: 'rule_1', S: 'rule_2', ML: 'rule_2', '*': 'rule_2' },
    SHIFT: { saturday: 120, holiday: 480, weekday: 0 },
    LONGSHIFT: { weekday: 180, saturday: 300, sunday_holiday: 480 },
  },
  meal_buckets: {
    KABAG: [],
    KASHIFT: [],
    ALLIN: [],
  },
  position_rules: {
    KABAG: { weekday: 15000, sabtu_dua: 55000, sabtu_full: 110000, minggu_half: 110000, minggu_full: 220000 },
    KASHIFT: { weekday: 15000, sabtu_dua: 52522, sabtu_full: 105000, minggu_half: 105000, minggu_full: 210000 },
    ALLIN: { weekday: 15000, sabtu_dua: 50000, sabtu_full: 100000, minggu_half: 100000, minggu_full: 200000 },
  },
  technician_rules: { weekday: 15000, saturday: 100000, holiday: 200000 },
  emp_tanpa_sabtu_minggu_holiday: [],
  emp_tanpa_allin_sabtu_minggu_holiday: [],
}

const pageSetting = usePageSetting({
  defaults: JSON.parse(JSON.stringify(POLICY_DEFAULTS)),
  // Panel Kebijakan memuat tabel rate 5 kolom + daftar karyawan → butuh lebar.
  width: 'half',
})

const HELPER_OPTIONS = [
  { value: 'meal_position_jakarta', label: 'meal_position_jakarta' },
  { value: 'meal_position_allin', label: 'meal_position_allin' },
  { value: 'meal_technician', label: 'meal_technician' },
  { value: 'overtime_minutes', label: 'overtime_minutes' },
  { value: 'overtime_minutes_fixed_rate', label: 'overtime_minutes_fixed_rate' },
  { value: 'overtime_sunday_only', label: 'overtime_sunday_only' },
  { value: 'none', label: 'none (tidak dihitung)' },
]

// Hanya dua aturan yang dipakai desain untuk peta durasi pola × keluarga.
const RULE_OPTIONS = ['rule_1', 'rule_2']
const RULE_PATTERNS = ['FIXED', 'FLEX-SHIFT', 'SPLIT', 'FLEXI', 'SEASONAL']
const RULE_FAMILIES = ['P', 'S', 'ML', '*']
const FIXED_MINUTE_PATTERNS = ['SHIFT', 'LONGSHIFT']
const FIXED_MINUTE_DAYS = {
  SHIFT: ['saturday', 'holiday', 'weekday'],
  LONGSHIFT: ['weekday', 'saturday', 'sunday_holiday'],
}
const POSITION_BUCKETS = ['KABAG', 'KASHIFT', 'ALLIN']
// ALLIN bukan pilihan: yang tidak ditunjuk ke KABAG/KASHIFT otomatis ALL IN.
const PICKER_BUCKETS = ['KABAG', 'KASHIFT']
const POSITION_DAYS = ['weekday', 'sabtu_dua', 'sabtu_full', 'minggu_half', 'minggu_full']
const TECHNICIAN_DAYS = ['weekday', 'saturday', 'holiday']
const DAY_LABELS = {
  weekday: 'Hari biasa',
  saturday: 'Sabtu',
  holiday: 'Libur',
  sunday_holiday: 'Minggu/Libur',
  sabtu_dua: 'Sabtu 2',
  sabtu_full: 'Sabtu penuh',
  minggu_half: 'Minggu ½',
  minggu_full: 'Minggu penuh',
}

// Kolom tabel rekap. API mengurutkan `employee_code` di server dan belum
// menerima parameter sort, jadi header dibuat tidak dapat diklik — kalau
// diurutkan di peramban hanya halaman yang tampil yang berubah (menyesatkan).
const headers = [
  { key: 'employee_name', label: 'Karyawan', sortable: false },
  { key: 'total_hadir', label: 'Total Hadir', align: 'center', width: '110px', sortable: false },
  { key: 'lm', label: 'LM', align: 'center', width: '80px', sortable: false },
  { key: 'total_lm', label: 'Total L/M', align: 'center', width: '90px', sortable: false },
  { key: 'lembur_hb', label: 'Lembur HB', align: 'center', width: '100px', sortable: false },
  { key: 'total_lhb', label: 'Total LHB', align: 'center', width: '95px', sortable: false },
  { key: 'total_lembur', label: 'Total Lembur', align: 'center', width: '110px', sortable: false },
  { key: 'uang_makan_total', label: 'Uang Makan', align: 'right', width: '130px', sortable: false },
  { key: 'lembur_nominal_total', label: 'Nominal Lembur', align: 'right', width: '140px', sortable: false },
  { key: 'actions', label: 'Aksi', align: 'right', width: '90px', sortable: false },
]

// Data pendukung offcanvas (grup & pemilih karyawan).
const employeeGroups = ref([])
const policyGroupsError = ref('')
const policyEmployees = ref([])
const policyEmployeesLoading = ref(false)
const policyEmployeesError = ref('')

const groupLabels = computed(() => {
  const labels = new Set(
    employeeGroups.value.map((group) => group.group_label).filter(Boolean),
  )

  if (pageSetting.settings.group_label) labels.add(pageSetting.settings.group_label)

  return Array.from(labels).sort()
})

const policyGroups = computed(() => {
  const label = pageSetting.settings.group_label

  return employeeGroups.value.filter(
    (group) => group.group_label === label && group.is_active !== false,
  )
})

// ── State ──
const isCalculating = ref(false)
const isCalculatingUang = ref(false)
const isLoading = ref(true)
const isExporting = ref(false)
const isExportingRoster = ref(false)
const resultBanner = ref(null)

const startDate = ref(route.query.start_date || new Date().toISOString().split('T')[0].slice(0, 8) + '01')
const endDate = ref(route.query.end_date || new Date().toISOString().split('T')[0])
const searchQuery = ref(route.query.search || '')

const periods = ref([])
const periodsLoading = ref(false)
const periodsError = ref('')
const selectedPeriodId = ref('')

const employees = ref([])
const pagination = ref({
  current_page: 1,
  last_page: 1,
  total: 0,
  from: 0,
  to: 0,
  prev: null,
  next: null,
})

// Setting State (modal kalkulasi tahap 1)
const showSettings = ref(false)
const savingConfig = ref(false)
const overtimeConfig = ref(null)
const settingForm = ref({
  technician_ids: '',
  technician_start_date: '',
  hours_fixed_wd: 540,
  hours_fixed_sat: 360,
  hours_flex_wd: 480,
  hours_flex_sat: 360,
  hours_flex_pl: 480,
  hours_flex_pl2: 540,
  rounding_threshold: 10,
  rounding_interval: 30,
})

// ── Computed ──
const selectedPeriod = computed(() =>
  periods.value.find((period) => period.id === selectedPeriodId.value) || null,
)

const canCalculate = computed(
  () => !auth.isReadOnly && !!activeWorkBase.value?.id,
)

const canCalculateUangLembur = computed(
  () => !auth.isReadOnly && !!activeWorkBase.value?.id && !!selectedPeriodId.value,
)

const tableEmptyText = computed(() =>
  activeWorkBase.value
    ? 'Tidak ada karyawan di buku ini untuk periode terpilih.'
    : 'Belum ada work base aktif.',
)

// Penanda tahap 1 periode-wide dari server (`meta.has_stage1_data`).
// null = belum diketahui / tanpa periode; false = periode belum punya hasil tahap 1.
// JANGAN memakai `total_hadir`: baris hadir dibuat sync/lengkapi, bukan Hitung Lembur.
const hasStage1Data = ref(null)

// ── Methods ──
function formatDateRange() {
  if (!startDate.value || !endDate.value) return ''
  const start = new Date(startDate.value)
  const end = new Date(endDate.value)
  const formatOptions = { day: 'numeric', month: 'short', year: 'numeric' }
  return `${start.toLocaleDateString('id-ID', formatOptions)} - ${end.toLocaleDateString('id-ID', formatOptions)}`
}

function formatMinutes(minutes) {
  if (!minutes || minutes === 0) return '0'
  return Number((minutes / 60).toFixed(2)).toString()
}

function todayISO() {
  const now = new Date()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')

  return `${now.getFullYear()}-${month}-${day}`
}

function pickDefaultPeriod(list) {
  const today = todayISO()
  const current = list.find(
    (period) => period.start_date && period.end_date
      && period.start_date <= today && today <= period.end_date,
  )

  return current || list[0] || null
}

function applyPeriodDates(period) {
  if (!period) return
  if (period.start_date) startDate.value = period.start_date
  if (period.end_date) endDate.value = period.end_date
}

async function fetchPeriods() {
  periodsLoading.value = true
  periodsError.value = ''

  try {
    const res = await get('/api/v1/payroll/periods')
    periods.value = Array.isArray(res.data) ? res.data : []

    const picked = pickDefaultPeriod(periods.value)

    if (picked) {
      selectedPeriodId.value = picked.id
      applyPeriodDates(picked)
    }
  } catch (error) {
    // Halaman tetap hidup untuk tahap 1; pesan harus jelas, bukan blank.
    periodsError.value = 'Periode tidak dapat dimuat — butuh izin view payroll.'
    periods.value = []
    selectedPeriodId.value = ''
  } finally {
    periodsLoading.value = false
  }
}

function onPeriodChange() {
  applyPeriodDates(selectedPeriod.value)
  // Jangan pakai flag periode sebelumnya selama permintaan baru berjalan.
  hasStage1Data.value = null
  fetchData(1)
}

async function fetchData(page = 1) {
  if (!activeWorkBase.value?.id) {
    employees.value = []
    pagination.value = { current_page: 1, last_page: 1, total: 0, from: 0, to: 0, prev: null, next: null }
    isLoading.value = false
    return
  }

  isLoading.value = true
  try {
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
      search: searchQuery.value,
      page,
    })

    // Tanpa period_id server mengirim total uang makan/lembur 0.
    if (selectedPeriodId.value) params.set('period_id', selectedPeriodId.value)

    const res = await get(`/api/v1/attendance/prepare/overtime-summary?${params}`)
    employees.value = res.data || []
    if (res.meta) {
      pagination.value = res.meta
      // false = periode terpilih belum punya hasil tahap 1 (page-independent).
      hasStage1Data.value = res.meta.has_stage1_data ?? null
    }
  } catch (e) {
    console.error('Gagal fetch data lembur:', e)
  } finally {
    isLoading.value = false
  }
}

function applyPeriod() {
  router.push({
    query: {
      ...route.query,
      start_date: startDate.value,
      end_date: endDate.value,
      search: searchQuery.value,
    },
  })
  fetchData(1)
}

function submitFilter() {
  applyPeriod()
}

function resetFilter() {
  searchQuery.value = ''
  applyPeriod()
}

async function handleCalculate() {
  if (!activeWorkBase.value?.id) {
    resultBanner.value = { success: false, message: 'Pilih buku kerja (tab work base) terlebih dahulu.' }
    return
  }

  if (!startDate.value || !endDate.value) {
    resultBanner.value = { success: false, message: 'Silakan pilih rentang tanggal terlebih dahulu.' }
    return
  }

  if (!confirm('Kalkulasi ulang multiplier overtime untuk semua data pending di periode ini?')) return

  isCalculating.value = true
  resultBanner.value = null

  try {
    const res = await post('/api/v1/attendance/prepare/hitung-lembur', {
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
    })

    const updated = res.data?.updated
    resultBanner.value = {
      success: res.success !== false,
      message: res.message
        || `Hitung lembur selesai${updated !== undefined ? ` — ${updated} record dihitung` : ''}.`,
    }

    if (res.success !== false) {
      fetchData(pagination.value.current_page)
    }
  } catch (error) {
    const msg = error.response?.data?.message || error.message || 'Unknown error'
    resultBanner.value = {
      success: false,
      message: 'Gagal mengalkulasi: ' + msg,
    }
  } finally {
    isCalculating.value = false
  }
}

async function handleCalculateUangLembur() {
  if (!activeWorkBase.value?.id) {
    resultBanner.value = { success: false, message: 'Pilih buku kerja (tab work base) terlebih dahulu.' }
    return
  }

  if (!selectedPeriodId.value) {
    resultBanner.value = { success: false, message: 'Pilih periode terlebih dahulu (butuh izin view payroll).' }
    return
  }

  // Tahap 2 menulis ulang periode ini. Bila tahap 1 belum jalan, hasilnya nol.
  // Sumbernya flag server periode-wide, bukan kolom halaman yang sedang tampil.
  const stage1Missing = !!selectedPeriodId.value && hasStage1Data.value === false

  if (stage1Missing) {
    resultBanner.value = {
      warning: true,
      message: 'Periode ini belum punya hasil Hitung Lembur (tahap 1). Tahap 2 akan menulis ulang uang makan & nominal lembur menjadi nol untuk buku ini.',
    }
  }

  const confirmMessage = stage1Missing
    ? 'Hasil Hitung Lembur (tahap 1) periode ini masih nol. Tahap 2 akan menulis ulang uang makan & nominal lembur menjadi nol. Tetap lanjutkan?'
    : 'Hitung uang makan & nominal lembur periode terpilih untuk buku ini? Baris periode itu akan ditulis ulang.'

  if (!confirm(confirmMessage)) return

  isCalculatingUang.value = true

  try {
    const res = await post('/api/v1/attendance/prepare/hitung-uang-lembur', {
      work_base_id: activeWorkBase.value.id,
      period_id: selectedPeriodId.value,
    })

    const success = res.success !== false
    const summary = success
      ? ` (${res.employees ?? 0} karyawan, ${res.total_rows ?? 0} baris)`
      : ''

    resultBanner.value = {
      success,
      warning: success && stage1Missing,
      message: (res.message || (success ? 'Hitung uang makan & lembur selesai.' : 'Hitung uang makan & lembur gagal.')) + summary,
    }

    if (success) {
      fetchData(pagination.value.current_page)
    }
  } catch (error) {
    const msg = error.response?.data?.message || error.message || 'Unknown error'
    resultBanner.value = {
      success: false,
      message: 'Gagal menghitung uang makan & lembur: ' + msg,
    }
  } finally {
    isCalculatingUang.value = false
  }
}

async function handleExport() {
  isExporting.value = true
  try {
    if (!activeWorkBase.value?.id) return

    const token = localStorage.getItem('token')
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (searchQuery.value) params.set('search', searchQuery.value)

    const response = await fetch(`/api/v1/attendance/prepare/overtime-summary/export?${params}`, {
      headers: { 'Authorization': `Bearer ${token}` },
    })

    if (!response.ok) throw new Error('Gagal export data')

    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Rekap_Hitung_Lembur_${startDate.value}_${endDate.value}.xlsx`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch (e) {
    alert('Gagal export Excel: ' + e.message)
  } finally {
    isExporting.value = false
  }
}

async function handleExportRoster() {
  isExportingRoster.value = true
  try {
    if (!activeWorkBase.value?.id) return

    const token = localStorage.getItem('token')
    const params = new URLSearchParams({
      work_base_id: activeWorkBase.value.id,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (searchQuery.value) params.set('search', searchQuery.value)

    const response = await fetch(`/api/v1/attendance/prepare/overtime-roster/export?${params}`, {
      headers: { 'Authorization': `Bearer ${token}` },
    })

    if (!response.ok) throw new Error('Gagal export roster')

    const blob = await response.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.setAttribute('download', `Roster_Absensi_Lembur_${startDate.value}_${endDate.value}.xlsx`)
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(url)
  } catch (e) {
    alert('Gagal export Roster: ' + e.message)
  } finally {
    isExportingRoster.value = false
  }
}

// ── Data pendukung offcanvas ──
async function fetchPolicyGroups() {
  if (!auth.can('view employees')) {
    policyGroupsError.value = 'Daftar grup butuh izin view employees.'
    return
  }

  try {
    const res = await get('/api/v1/settings/employee-data/groups')
    employeeGroups.value = Array.isArray(res.data) ? res.data : []
  } catch (error) {
    policyGroupsError.value = 'Daftar grup tidak dapat dimuat.'
  }
}

async function fetchPolicyEmployees() {
  if (!auth.can('view employees')) {
    policyEmployeesError.value = 'Daftar karyawan butuh izin view employees.'
    return
  }

  policyEmployeesLoading.value = true
  policyEmployeesError.value = ''

  try {
    const collected = []
    let page = 1
    let lastPage = 1

    // `all_work_bases=1` = pemilih karyawan lintas buku (dikecualikan dari S15).
    // Server membatasi 100 baris per halaman; ambil beberapa halaman, berhenti di 10.
    do {
      const res = await get(`/api/v1/employees?all_work_bases=1&per_page=100&page=${page}`)
      const rows = Array.isArray(res.data) ? res.data : []
      collected.push(...rows)
      lastPage = Number(res.meta?.last_page) || 1
      page++
    } while (page <= lastPage && page <= 10)

    policyEmployees.value = collected.map((employee) => ({
      id: employee.id,
      employee_code: employee.employee_code,
      name: employee.name,
    }))
  } catch (error) {
    policyEmployeesError.value = 'Daftar karyawan tidak dapat dimuat.'
  } finally {
    policyEmployeesLoading.value = false
  }
}

// ── Settings Config (modal kalkulasi tahap 1) ──
async function fetchConfig() {
  try {
    const res = await get('/api/v1/payroll/configs/attendance_overtime_setting')
    const conf = res.config || {}
    overtimeConfig.value = conf

    settingForm.value.technician_ids = (conf.technician_rule?.employee_ids || []).join(', ')
    settingForm.value.technician_start_date = conf.technician_rule?.start_date || '2026-06-01'

    settingForm.value.hours_fixed_wd = conf.work_hours?.FIXED?.weekday ?? 540
    settingForm.value.hours_fixed_sat = conf.work_hours?.FIXED?.saturday ?? 360
    settingForm.value.hours_flex_wd = conf.work_hours?.['FLEX-SHIFT']?.weekday ?? 480
    settingForm.value.hours_flex_sat = conf.work_hours?.['FLEX-SHIFT']?.saturday ?? 360
    settingForm.value.hours_flex_pl = conf.work_hours?.PL?.weekday ?? 480
    settingForm.value.hours_flex_pl2 = conf.work_hours?.PL2?.weekday ?? 540

    settingForm.value.rounding_threshold = conf.rounding_threshold ?? 10
    settingForm.value.rounding_interval = conf.rounding_interval ?? 30
  } catch (error) {
    console.error('Error fetching config', error)
  }
}

function openSettings() {
  showSettings.value = true
  fetchConfig()
}

async function saveConfig() {
  savingConfig.value = true
  try {
    const parseIds = (str) => str.split(',').map(s => s.trim()).filter(s => s).map(s => isNaN(s) ? s : Number(s))

    // PUT mengganti seluruh config, jadi nikahkan config lama lebih dulu supaya
    // `zero_late_shift_codes` dan `technician_rule.max_holiday_minutes` (yang
    // tidak lagi punya kontrol di layar) tidak ikut terhapus.
    const existing = overtimeConfig.value || {}

    const payload = {
      ...existing,
      rounding_threshold: Number(settingForm.value.rounding_threshold),
      rounding_interval: Number(settingForm.value.rounding_interval),
      technician_rule: {
        ...(existing.technician_rule || {}),
        employee_ids: parseIds(settingForm.value.technician_ids),
        start_date: settingForm.value.technician_start_date,
      },
      work_hours: {
        'FIXED': {
          weekday: Number(settingForm.value.hours_fixed_wd),
          saturday: Number(settingForm.value.hours_fixed_sat),
        },
        'FLEX-SHIFT': {
          weekday: Number(settingForm.value.hours_flex_wd),
          saturday: Number(settingForm.value.hours_flex_sat),
        },
        'SHIFT': {
          weekday: 480,
          saturday: 360,
        },
        'PL': {
          weekday: Number(settingForm.value.hours_flex_pl),
          saturday: 360,
        },
        'PL2': {
          weekday: Number(settingForm.value.hours_flex_pl2),
          saturday: 360,
        },
      },
    }

    await put('/api/v1/payroll/configs/attendance_overtime_setting', { config: payload })
    notification.success('Pengaturan berhasil disimpan.')
    showSettings.value = false

    // Trigger recalculation notice
    setTimeout(() => {
      resultBanner.value = {
        success: true,
        message: 'Pengaturan berhasil diperbarui. Silakan lakukan Hitung Lembur ulang untuk menerapkan efek perubahannya.',
      }
    }, 500)
  } catch (error) {
    console.error('Error saving config', error)
    notification.error('Gagal menyimpan pengaturan.')
  } finally {
    savingConfig.value = false
  }
}

// Store `pageSetting` melakukan spread dangkal, jadi objek bersarang (duration_rules,
// position_rules, ...) semula dipakai bersama dengan `defaults`. Setelah load/simpan
// kita kloning agar suntingan panel tidak ikut mengubah default (Reset tetap benar).
watch(
  () => [pageSetting.isLoaded, pageSetting.isSaving],
  ([loaded, saving]) => {
    if (loaded && !saving) {
      pageSetting.settings = JSON.parse(JSON.stringify(pageSetting.settings))
    }
  },
  { immediate: true },
)

// ── Init ──
onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  await Promise.all([fetchPolicyGroups(), fetchPolicyEmployees()])
  await fetchPeriods()
  fetchData(1)
})

// Tab pertama (atau perpindahan buku) memicu muat daftar dari halaman pertama.
watch(() => activeWorkBase.value?.id, () => fetchData(1), { immediate: true })
</script>
