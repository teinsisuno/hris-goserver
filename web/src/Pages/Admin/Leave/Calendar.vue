<template>
  <div class="space-y-6">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="flex flex-wrap items-center justify-between gap-4 mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Kalender Cuti</h1>
        <p class="text-sm text-(--text-muted) mt-1">
          Siapa cuti kapan — supaya satu bagian tidak kosong pada hari yang sama.
        </p>
      </div>

      <div class="flex items-center gap-2">
        <div class="flex rounded-md border border-(--border-soft) overflow-hidden">
          <button
            @click="setView('month')"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="viewMode === 'month' ? 'bg-(--primary) text-white' : 'bg-(--bg-card) text-(--text-muted) hover:text-(--text-main)'"
          >Bulanan</button>
          <button
            @click="setView('week')"
            class="px-3 py-1.5 text-xs font-medium transition-colors"
            :class="viewMode === 'week' ? 'bg-(--primary) text-white' : 'bg-(--bg-card) text-(--text-muted) hover:text-(--text-main)'"
          >Mingguan</button>
        </div>

        <BaseButton variant="ghost" size="sm" @click="shiftPeriod(-1)">
          <template #icon-left><i class="bx bx-chevron-left text-lg"></i></template>
        </BaseButton>
        <span class="text-sm font-semibold text-(--text-main) w-48 text-center">{{ periodLabel }}</span>
        <BaseButton variant="ghost" size="sm" @click="shiftPeriod(1)">
          <template #icon-left><i class="bx bx-chevron-right text-lg"></i></template>
        </BaseButton>

        <select
          v-model="mode"
          class="ml-2 px-3 py-1.5 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-9"
          @change="load"
        >
          <option value="team">Kalender Tim</option>
          <option value="company">Kalender Perusahaan</option>
        </select>
      </div>
    </div>

    <!-- Ringkasan bulan -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-4">
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Hari Kerja</p>
        <p class="text-2xl font-bold text-(--text-main)">{{ stats.workingDays }}</p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Hari Libur</p>
        <p class="text-2xl font-bold text-(--warning)">{{ stats.holidays }}</p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Karyawan Cuti</p>
        <p class="text-2xl font-bold text-(--primary)">{{ stats.employeesOnLeave }}</p>
      </BaseCard>
      <BaseCard>
        <p class="text-xs text-(--text-muted)">Tanggal Padat</p>
        <p class="text-2xl font-bold text-(--danger)">{{ stats.denseDays }}</p>
      </BaseCard>
    </div>

    <p class="text-xs text-(--text-muted) -mt-2">
      Tanggal ditandai padat bila jumlah orang cuti mencapai ambang
      <strong>{{ calendar.density_threshold ?? 3 }}</strong> — bisa diubah di Pengaturan › Cuti.
    </p>

    <div class="flex flex-wrap items-center gap-4 text-xs text-(--text-muted)">
      <span class="inline-flex items-center gap-1"><span class="w-2 h-2 rounded-full bg-(--primary)"></span>Disetujui</span>
      <span class="inline-flex items-center gap-1"><span class="w-2 h-2 rounded-full border-2 border-(--warning)"></span>Pending</span>
      <span class="inline-flex items-center gap-1"><i class="bx bx-calendar text-(--primary)"></i>Cuti</span>
      <span class="inline-flex items-center gap-1"><i class="bx bx-time-five text-(--warning)"></i>Izin</span>
    </div>

    <BaseCard>
      <div v-if="loading" class="py-16 text-center text-(--text-muted)">
        <i class="bx bx-loader-alt bx-spin text-2xl"></i>
        <p class="text-sm mt-2">Memuat kalender...</p>
      </div>

      <div v-else>
        <!-- Kepala hari -->
        <div class="grid grid-cols-7 gap-1 mb-1">
          <div
            v-for="d in dayNames"
            :key="d"
            class="text-center text-xs font-semibold text-(--text-muted) py-1.5"
          >{{ d }}</div>
        </div>

        <!-- Kisi -->
        <div class="grid grid-cols-7 gap-1">
          <template v-if="viewMode === 'month'">
            <div
              v-for="blank in leadingBlanks"
              :key="'b' + blank"
              class="min-h-[92px] rounded-md bg-(--bg-elevated)/30"
            ></div>
          </template>

          <div
            v-for="day in calendar.days"
            :key="day.date"
            class="rounded-md border p-1.5 flex flex-col gap-1 transition-all"
            :class="[cellClass(day), viewMode === 'week' ? 'min-h-[220px]' : 'min-h-[92px]']"
          >
            <div class="flex items-center justify-between">
              <span class="text-xs font-bold" :class="day.is_holiday || day.is_weekend ? 'text-(--danger)' : 'text-(--text-main)'">
                {{ dayNumber(day.date) }}
              </span>
              <span v-if="day.total > 0" class="text-[10px] font-semibold px-1.5 rounded-full bg-(--primary) text-white">
                {{ day.total }}
              </span>
            </div>

            <p v-if="day.holiday_name" class="text-[10px] text-(--danger) leading-tight truncate" :title="day.holiday_name">
              {{ day.holiday_name }}
            </p>

            <div class="flex-1 space-y-0.5 overflow-hidden">
              <div
                v-for="person in day.people.slice(0, 3)"
                :key="person.leave_request_id + '-' + person.employee_id"
                class="text-[10px] leading-tight truncate text-(--text-main)"
                :title="`${person.employee_name} — ${person.leave_type_name}`"
              >
                <span
                  class="inline-block w-1.5 h-1.5 rounded-full mr-1"
                  :class="person.status === 'pending' ? 'border-2 bg-transparent' : ''"
                  :style="person.status === 'pending'
                    ? { borderColor: person.color || 'var(--warning)' }
                    : { backgroundColor: person.color || 'var(--primary)' }"
                ></span>
                <i
                  class="bx mr-0.5"
                  :class="person.category === 'permit' ? 'bx-time-five text-(--warning)' : 'bx-calendar text-(--primary)'"
                ></i>
                <span :class="person.status === 'pending' ? 'italic text-(--text-muted)' : ''">{{ person.employee_name }}</span>
              </div>
              <p v-if="day.people.length > 3" class="text-[10px] text-(--text-muted) italic">
                +{{ day.people.length - 3 }} lagi
              </p>
            </div>
          </div>
        </div>
      </div>
    </BaseCard>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import PageTabs from '../../../Components/PageTabs.vue'
import { useApi } from '../../../composables/useApi'
import { useNotification } from '../../../composables/useNotification'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const notify = useNotification()
const route = useRoute()
const workBase = useWorkBaseStore()

const ready = ref(false)
const cursor = ref(new Date())
const viewMode = ref('month') // 'month' | 'week'
const mode = ref('team')
const loading = ref(false)
const calendar = ref({ days: [], density_threshold: 3 })

const dayNames = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min']

// --- Tab work base (pola sama seperti halaman Cuti lain) ---
const tabs = computed(() => {
  if (!ready.value || !workBase.hasTabs) return []
  return workBase.activeItems.map((item) => ({ key: item.code, label: `${item.code} · ${item.name}`, icon: 'bx bx-map-pin' }))
})
const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw
  if (value && tabs.value.some((t) => t.key === value)) return value
  return tabs.value[0]?.key ?? null
})
const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null)

const monthLabel = computed(() =>
  cursor.value.toLocaleDateString('id-ID', { month: 'long', year: 'numeric' })
)

const weekBoundsValue = computed(() => weekBoundsFor(cursor.value))
const periodLabel = computed(() => {
  if (viewMode.value === 'month') return monthLabel.value
  const { start, end } = weekBoundsValue.value
  const fmt = (s) => new Date(s).toLocaleDateString('id-ID', { day: 'numeric', month: 'short' })
  return `${fmt(start)} — ${fmt(end)}`
})

const stats = computed(() => {
  const days = calendar.value.days || []
  const employees = new Set()

  days.forEach((d) => d.people.forEach((p) => employees.add(p.employee_id)))

  return {
    workingDays: days.filter((d) => !d.is_weekend && !d.is_holiday).length,
    holidays: days.filter((d) => d.is_holiday).length,
    employeesOnLeave: employees.size,
    denseDays: days.filter((d) => d.is_dense).length,
  }
})

/** Kisi dimulai hari Senin; sisipkan sel kosong sebelum tanggal 1. */
const leadingBlanks = computed(() => {
  const days = calendar.value.days || []
  if (days.length === 0) return 0
  const firstDow = days[0].day_of_week // 0 = Minggu
  return (firstDow + 6) % 7
})

function dayNumber(date) {
  return Number(date.slice(-2))
}

function cellClass(day) {
  if (day.is_holiday) return 'bg-(--danger)/5 border-(--danger)/30'
  if (day.is_weekend) return 'bg-(--bg-elevated) border-(--border-soft)'
  if (day.is_dense) return 'bg-(--warning)/10 border-(--warning)/40'
  return 'bg-(--bg-card) border-(--border-soft)'
}

function isoDate(d) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function weekBoundsFor(base) {
  const d = new Date(base)
  const dow = d.getDay() // 0 = Minggu
  const mondayOffset = (dow + 6) % 7
  const monday = new Date(d)
  monday.setDate(d.getDate() - mondayOffset)
  const sunday = new Date(monday)
  sunday.setDate(monday.getDate() + 6)
  return { start: isoDate(monday), end: isoDate(sunday) }
}

function shiftPeriod(delta) {
  const next = new Date(cursor.value)
  if (viewMode.value === 'month') {
    // Normalize to day 1 first; otherwise 31 Jan + 1 month becomes 3 March.
    next.setDate(1)
    next.setMonth(next.getMonth() + delta)
  } else {
    next.setDate(next.getDate() + delta * 7)
  }
  cursor.value = next
  load()
}

function setView(value) {
  if (viewMode.value === value) return
  viewMode.value = value
  load()
}

function rangeBounds() {
  if (viewMode.value === 'week') return weekBoundsFor(cursor.value)
  const year = cursor.value.getFullYear()
  const month = cursor.value.getMonth()
  const first = new Date(year, month, 1)
  const last = new Date(year, month + 1, 0)
  return { start: isoDate(first), end: isoDate(last) }
}

async function load() {
  loading.value = true
  try {
    const { start, end } = rangeBounds()
    const params = new URLSearchParams({ start, end, mode: mode.value })
    if (mode.value === 'team' && activeWorkBaseId.value) params.append('work_base_id', activeWorkBaseId.value)

    const res = await api.get(`/api/v1/leave/calendar?${params.toString()}`)
    calendar.value = res.data || { days: [] }
  } catch (err) {
    notify.error(err.message || 'Gagal memuat kalender cuti.')
    calendar.value = { days: [] }
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  load()
})

watch(activeWorkBaseId, (val, old) => {
  if (!ready.value || old === null) return
  load()
})
</script>
