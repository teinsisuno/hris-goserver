<template>
  <BaseModal :show="show" :title="title" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="errorMessage" class="p-3 rounded-md text-sm font-medium
        bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
        {{ errorMessage }}
      </div>

      <p class="ui-help">
        Proses ini menghitung ulang <b>hari kerja</b>, <b>waktu kerja</b>,
        <b>overtime</b>, <b>status</b>, dan <b>review status</b> untuk baris yang
        dipilih. Semua nilai lama ditimpa, termasuk hari kerja yang sempat
        diedit manual.
      </p>

      <!-- Search + pilih semua -->
      <div class="flex items-center gap-2">
        <div class="relative flex-1">
          <svg class="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-(--text-soft) pointer-events-none"
            viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <circle cx="11" cy="11" r="8" /><path d="M21 21l-4.35-4.35" />
          </svg>
          <input v-model="search" type="text" class="ui-input ui-input-icon"
            placeholder="Cari nama atau NIP..." />
        </div>
        <BaseButton variant="secondary" size="sm"
          :disabled="isLoading || rows.length === 0" @click="toggleAllVisible">
          {{ allVisibleSelected ? 'Lepas semua' : 'Pilih semua' }}
        </BaseButton>
      </div>

      <!-- Daftar karyawan -->
      <div class="rounded-md border border-(--border-soft) max-h-80 overflow-y-auto">
        <div v-if="isLoading" class="ui-empty">
          <div class="ui-spinner"></div>
          <p>Memuat karyawan…</p>
        </div>
        <div v-else-if="rows.length === 0" class="ui-empty">
          <i class="bx bx-user-x"></i>
          <p>Tidak ada anggota Karyawan Periode di buku ini.</p>
        </div>
        <label v-for="row in rows" :key="row.id"
          class="flex items-center gap-3 px-3 py-2 border-b border-(--border-soft) last:border-b-0 cursor-pointer hover:bg-(--bg-elevated)">
          <input type="checkbox" class="ui-checkbox"
            :checked="!!selected[row.id]" @change="toggle(row.id)" />
          <span class="flex-1 text-sm text-(--text-main)">{{ row.name }}</span>
          <span class="text-xs font-mono text-(--text-muted)">{{ row.nip || '-' }}</span>
          <span class="ui-badge"
            :class="row.roster_days > 0 ? 'ui-badge-primary' : 'ui-badge-neutral'">
            {{ row.roster_days }} hari
          </span>
        </label>
      </div>

      <p class="ui-help">
        {{ selectedCount }} karyawan dipilih. Pilihan awal kosong — centang yang ingin diproses.
      </p>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="isProcessing" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isProcessing"
        :disabled="isLoading || selectedCount === 0" @click="process">
        {{ submitLabel }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'

const props = defineProps({
  show: { type: Boolean, default: false },
  periodId: { type: [String, Number], default: '' },
  startDate: { type: String, default: '' },
  endDate: { type: String, default: '' },
  workBaseId: { type: [String, Number, null], default: null },
  // Endpoint dapat diarahkan ke modul lain (mis. auto-sync) tanpa
  // membuat komponen salinan; default tetap endpoint manual-sync.
  employeesEndpoint: { type: String, default: '/api/v1/attendance/manual-sync/employees' },
  actionEndpoint: { type: String, default: '/api/v1/attendance/manual-sync/worktime' },
  title: { type: String, default: 'Hitung Waktu Kerja — Pilih Karyawan' },
  submitLabel: { type: String, default: 'Hitung Waktu Kerja' },
  groupCodes: { type: Array, default: () => [] },
})

const emit = defineEmits(['close', 'processed'])

const { get, post } = useApi()

const rows = ref([])
const selected = ref({})
const search = ref('')
const isLoading = ref(false)
const isProcessing = ref(false)
const errorMessage = ref('')

let searchTimer = null
// Penanda request terakhir: respons pencarian lama tidak boleh menimpa yang baru.
let loadSeq = 0

const selectedCount = computed(() =>
  Object.values(selected.value).filter(Boolean).length,
)

const allVisibleSelected = computed(() =>
  rows.value.length > 0 && rows.value.every((row) => selected.value[row.id]),
)

function buildQuery() {
  const query = new URLSearchParams()
  const values = {
    period_id: props.periodId,
    work_base_id: props.workBaseId,
    start_date: props.startDate,
    end_date: props.endDate,
    search: search.value,
  }
  for (const [key, value] of Object.entries(values)) {
    if (value !== undefined && value !== null && value !== '') {
      query.set(key, String(value))
    }
  }
  for (const code of props.groupCodes || []) {
    if (code) query.append('group_codes[]', code)
  }
  return query
}

async function load({ resetSelection = false } = {}) {
  const seq = ++loadSeq

  if (!props.periodId || !props.workBaseId || !props.startDate || !props.endDate) {
    if (seq === loadSeq) {
      isLoading.value = false
      errorMessage.value = 'Periode, rentang tanggal, dan work base harus terisi.'
    }
    return
  }

  isLoading.value = true
  errorMessage.value = ''

  try {
    const res = await get(`${props.employeesEndpoint}?${buildQuery()}`)
    if (seq !== loadSeq) return
    rows.value = res.data || []
    if (resetSelection) selected.value = {}
  } catch (e) {
    if (seq === loadSeq) errorMessage.value = e.message || 'Gagal memuat daftar karyawan.'
  } finally {
    if (seq === loadSeq) isLoading.value = false
  }
}

function toggle(id) {
  selected.value = { ...selected.value, [id]: !selected.value[id] }
}

function toggleAllVisible() {
  const target = !allVisibleSelected.value
  const next = { ...selected.value }
  for (const row of rows.value) {
    next[row.id] = target
  }
  selected.value = next
}

async function process() {
  const ids = Object.entries(selected.value)
    .filter(([, checked]) => checked)
    .map(([id]) => Number(id))

  if (ids.length === 0) return

  isProcessing.value = true
  errorMessage.value = ''

  try {
    const payload = {
      period_id: props.periodId,
      work_base_id: props.workBaseId,
      start_date: props.startDate,
      end_date: props.endDate,
      employee_ids: ids,
    }
    if ((props.groupCodes || []).length > 0) {
      payload.group_codes = [...props.groupCodes]
    }
    const res = await post(props.actionEndpoint, payload)

    if (res.success === false) {
      errorMessage.value = res.message || 'Sebagian record gagal diproses.'
      return
    }

    emit('processed', { message: res.message, stats: res.stats })
    emit('close')
  } catch (e) {
    // 422 (mis. karyawan di luar daftar periode) tampil di dalam modal.
    errorMessage.value = e.message || 'Gagal memproses hitung waktu kerja.'
  } finally {
    isProcessing.value = false
  }
}

// Scope bisa berubah saat modal terbuka — muat ulang dan kosongkan pilihan.
const scopeKey = computed(() => [
  props.periodId,
  props.workBaseId,
  props.startDate,
  props.endDate,
  (props.groupCodes || []).join(','),
].join('|'))

watch(scopeKey, () => {
  if (!props.show) return
  selected.value = {}
  load({ resetSelection: true })
})

watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      clearTimeout(searchTimer)
      rows.value = []
      selected.value = {}
      search.value = ''
      errorMessage.value = ''
      load({ resetSelection: true })
    } else {
      clearTimeout(searchTimer)
      loadSeq++
      isLoading.value = false
    }
  },
)

watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => load(), 300)
})

onBeforeUnmount(() => clearTimeout(searchTimer))
</script>
