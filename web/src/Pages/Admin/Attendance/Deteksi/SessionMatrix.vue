<script setup>
import { computed } from 'vue'

const props = defineProps({
  dates: { type: Array, default: () => [] },
  rows: { type: Array, default: () => [] },
})
const emit = defineEmits(['open-session'])

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
const WEEKDAYS = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']

const tableMinWidth = computed(() => `${224 + props.dates.length * 92}px`)

function sessionsFor(row, date) {
  return row.sessions_by_date?.[date] ?? []
}

function parseDate(date) {
  const [year, month, day] = date.split('-').map(Number)
  return new Date(year, month - 1, day)
}

function dayLabel(date) {
  const value = parseDate(date)
  return `${String(value.getDate()).padStart(2, '0')} ${MONTHS[value.getMonth()]}`
}

function weekdayLabel(date) {
  return WEEKDAYS[parseDate(date).getDay()]
}

function isWeekend(date) {
  const day = parseDate(date).getDay()
  return day === 0 || day === 6
}

function label(session) {
  if (session.in_time && session.out_time) return `${session.in_time}–${session.out_time}`
  if (session.in_time) return `IN ${session.in_time}`
  if (session.out_time) return `OUT ${session.out_time}`
  return session.status
}

function tone(session) {
  if (session.needs_audit) return 'border-red-500/50 bg-red-500/10 text-red-700 dark:text-red-300'
  if (session.confidence >= 0.85) return 'border-emerald-500/50 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
  return 'border-amber-500/50 bg-amber-500/10 text-amber-700 dark:text-amber-300'
}

function tooltip(session) {
  const parts = [session.status, session.type, `confidence ${Math.round(session.confidence * 100)}%`]
  if (session.audit_codes?.length) parts.push(session.audit_codes.join(', '))
  return parts.join(' · ')
}
</script>

<template>
  <div class="overflow-x-auto scrollbar-thin">
    <table class="ui-table border-collapse" :style="{ minWidth: tableMinWidth }">
      <thead class="bg-(--bg-elevated) sticky top-0 z-20">
        <tr>
          <th class="sticky left-0 z-30 bg-(--bg-elevated) w-56">Karyawan</th>
          <th
            v-for="date in dates"
            :key="date"
            class="text-center whitespace-nowrap"
            :class="isWeekend(date) ? 'bg-(--bg-elevated)' : ''"
          >
            <div>{{ dayLabel(date) }}</div>
            <div class="text-[10px] font-normal text-(--text-muted)">{{ weekdayLabel(date) }}</div>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.employee_id" class="hover:bg-(--bg-elevated)/50 transition-colors">
          <td class="sticky left-0 z-10 bg-(--bg-card)">
            <div class="font-medium text-(--text-main)">{{ row.name }}</div>
            <div class="text-xs text-(--text-muted)">{{ row.nip || row.employee_code || '—' }}</div>
          </td>
          <td
            v-for="date in dates"
            :key="`${row.employee_id}-${date}`"
            class="align-top"
            :class="isWeekend(date) ? 'bg-(--bg-elevated)/40' : ''"
          >
            <div v-if="sessionsFor(row, date).length === 0" class="text-center text-(--text-soft)">—</div>
            <div v-else class="flex flex-col gap-1">
              <button
                v-for="session in sessionsFor(row, date)"
                :key="session.id"
                class="inline-flex items-center justify-center px-1.5 py-0.5 rounded border text-[11px] font-medium tabular-nums"
                :class="tone(session)"
                :title="tooltip(session)"
                @click="emit('open-session', session.id)"
              >
                {{ label(session) }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
