<script setup>
import { ref, watch } from 'vue'
import { useApi } from '../../../../composables/useApi'
import Pagination from '../../../../Components/Table/Pagination.vue'

/**
 * Tabel selisih varian pola vs roster. Hanya (karyawan, tanggal) yang pasangan
 * IN/OUT-nya berbeda yang ditampilkan.
 */
const props = defineProps({
  workBaseId: { type: Number, default: null },
  payPeriodId: { type: Number, default: null },
})
const emit = defineEmits(['run-roster'])

const { get } = useApi()
const rows = ref([])
const meta = ref({
  current_page: 1,
  last_page: 0,
  per_page: 50,
  total: 0,
  employees_affected: 0,
  cells_differ: 0,
})
const missing = ref([])
const watermarkMismatch = ref(false)
const loading = ref(false)
const error = ref('')
const page = ref(1)
const perPage = ref(50)

async function load() {
  if (!props.workBaseId || !props.payPeriodId) return
  loading.value = true
  error.value = ''
  try {
    const query = new URLSearchParams({
      work_base_id: props.workBaseId,
      pay_period_id: props.payPeriodId,
      page: page.value,
      per_page: perPage.value,
    })
    const response = await get(`/api/v1/attendance/detect/variant-diff?${query.toString()}`)
    rows.value = response?.data ?? []
    meta.value = response?.meta ?? meta.value
    missing.value = response?.missing ?? []
    watermarkMismatch.value = response?.watermark_mismatch === true
  } catch (e) {
    error.value = e.message || 'Gagal memuat selisih varian.'
    rows.value = []
  } finally {
    loading.value = false
  }
}

function onPageChange(value) {
  page.value = value
  load()
}

function clock(value) {
  if (!value) return ''
  return value.slice(11, 16)
}

function sessionLabel(session) {
  const inTime = clock(session.in)
  const outTime = clock(session.out)
  if (inTime && outTime) return `${inTime}–${outTime}`
  if (inTime) return `IN ${inTime}`
  if (outTime) return `OUT ${outTime}`
  return session.status
}

function sideLabel(list) {
  if (!list?.length) return '—'
  return list.map(sessionLabel).join(', ')
}

watch(
  () => [props.workBaseId, props.payPeriodId],
  () => {
    page.value = 1
    load()
  },
  { immediate: true },
)
</script>

<template>
  <div>
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat selisih varian…</p>
    </div>

    <div v-else-if="error" class="ui-empty">
      <i class="bx bx-error-circle"></i>
      <p>{{ error }}</p>
    </div>

    <div v-else-if="missing.length" class="ui-empty">
      <i class="bx bx-git-compare"></i>
      <p>
        {{ missing.includes('roster') ? 'Deteksi 2 (Roster) belum dijalankan.' : 'Deteksi pola belum dijalankan.' }}
        Jalankan kedua varian untuk membandingkan.
      </p>
      <button v-if="missing.includes('roster')" class="ui-btn ui-btn-primary" @click="emit('run-roster')">
        <i class="bx bx-calendar"></i>
        Jalankan Deteksi 2
      </button>
    </div>

    <div v-else-if="!rows.length" class="ui-empty">
      <i class="bx bx-check-circle"></i>
      <p>Tidak ada selisih pada periode ini.</p>
    </div>

    <div v-else class="p-3">
      <div v-if="watermarkMismatch" class="mb-3 ui-badge ui-badge-warning">
        Data mentah berubah antara kedua run; selisih bisa berasal dari koreksi data.
      </div>
      <div class="mb-3 text-xs text-(--text-muted)">
        {{ meta.employees_affected }} karyawan · {{ meta.cells_differ }} selisih
      </div>
      <div class="overflow-x-auto scrollbar-thin">
        <table class="ui-table">
          <thead>
            <tr>
              <th>Karyawan</th>
              <th>Tanggal</th>
              <th>Pola</th>
              <th>Roster</th>
              <th>Keterangan</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="`${row.employee_id}-${row.work_date}`">
              <td>
                <div class="font-medium text-(--text-main)">{{ row.name }}</div>
                <div class="text-xs text-(--text-muted)">{{ row.nip || row.employee_code || '—' }}</div>
              </td>
              <td class="whitespace-nowrap">{{ row.work_date }}</td>
              <td class="tabular-nums">{{ sideLabel(row.pattern) }}</td>
              <td class="tabular-nums">{{ sideLabel(row.roster) }}</td>
              <td class="text-xs text-(--text-muted)">
                {{ !row.pattern.length ? 'hanya roster' : !row.roster.length ? 'hanya pola' : 'beda jam/pasangan' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="meta.last_page > 1" class="pt-3">
        <Pagination
          :current-page="meta.current_page"
          :total-pages="meta.last_page"
          :total="meta.total"
          :per-page="meta.per_page"
          @page-change="onPageChange"
        />
      </div>
    </div>
  </div>
</template>
