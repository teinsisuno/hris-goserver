<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../composables/useApi'

const props = defineProps({
  runId: { type: String, default: '' },
})
const { get } = useApi()

const rows = ref([])
const summary = ref({})
const loading = ref(false)

const summaryChips = computed(() =>
  Object.entries(summary.value).map(([kind, count]) => ({ kind, count }))
)

const TONES = {
  MATCH: 'border-emerald-500/50 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  TIME_DIFF: 'border-amber-500/50 bg-amber-500/10 text-amber-700 dark:text-amber-300',
  EXTRA_SESSION: 'border-violet-500/50 bg-violet-500/10 text-violet-700 dark:text-violet-300',
  MISSING_IN_HR: 'border-red-500/50 bg-red-500/10 text-red-700 dark:text-red-300',
  MISSING_IN_DETECTION: 'border-red-500/50 bg-red-500/10 text-red-700 dark:text-red-300',
  HR_HAS_NO_TIME: 'border-amber-500/50 bg-amber-500/10 text-amber-700 dark:text-amber-300',
}

function tone(kind) {
  return TONES[kind] ?? 'border-(--border-soft) bg-(--bg-elevated) text-(--text-main)'
}

function detectedPair(row) {
  if (!row.detected) return '—'
  const d = row.detected
  if (d.in_time && d.out_time) return `${d.in_time}–${d.out_time}`
  if (d.in_time) return `IN ${d.in_time}`
  if (d.out_time) return `OUT ${d.out_time}`
  return d.status
}

function hrPair(row) {
  if (!row.hr_in && !row.hr_out) return '—'
  return `${row.hr_in || '—'}–${row.hr_out || '—'}`
}

async function load() {
  if (!props.runId) {
    rows.value = []
    summary.value = {}
    return
  }
  loading.value = true
  try {
    const response = await get(`/api/v1/attendance/detect/compare?run_id=${props.runId}`)
    rows.value = response?.data ?? []
    summary.value = response?.summary ?? {}
  } catch {
    rows.value = []
    summary.value = {}
  } finally {
    loading.value = false
  }
}

watch(() => props.runId, load, { immediate: true })
</script>

<template>
  <div v-if="loading" class="ui-empty">
    <div class="ui-spinner"></div>
    <p>Memuat pembanding HR…</p>
  </div>
  <div v-else-if="!runId" class="ui-empty">
    <i class="bx bx-git-compare"></i>
    <p>Jalankan deteksi dulu untuk membandingkan dengan input HR.</p>
  </div>
  <div v-else-if="rows.length === 0" class="ui-empty">
    <i class="bx bx-check-circle"></i>
    <p>Tidak ada selisih yang perlu ditampilkan.</p>
  </div>
  <div v-else class="p-3 space-y-3">
    <div class="flex flex-wrap gap-2">
      <span v-for="chip in summaryChips" :key="chip.kind" class="ui-badge" :class="tone(chip.kind)">
        {{ chip.kind }} · {{ chip.count }}
      </span>
    </div>
    <div class="overflow-x-auto scrollbar-thin">
      <table class="ui-table border-collapse">
        <thead class="bg-(--bg-elevated)">
          <tr>
            <th>Karyawan</th>
            <th>Tanggal</th>
            <th>Deteksi</th>
            <th>HR</th>
            <th>Selisih</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`${row.employee_id}-${row.date}-${index}`">
            <td>
              <div class="font-medium text-(--text-main)">{{ row.name }}</div>
              <div class="text-xs text-(--text-muted)">{{ row.nip || row.employee_code || '—' }}</div>
            </td>
            <td class="whitespace-nowrap tabular-nums">{{ row.date }}</td>
            <td class="whitespace-nowrap tabular-nums">{{ detectedPair(row) }}</td>
            <td class="whitespace-nowrap tabular-nums">
              {{ hrPair(row) }}
              <span v-if="row.hr_lookback" class="text-[10px] text-(--text-muted)"> (D−1)</span>
            </td>
            <td>
              <span class="inline-flex px-1.5 py-0.5 rounded border text-[11px] font-medium" :class="tone(row.kind)">
                {{ row.kind }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
