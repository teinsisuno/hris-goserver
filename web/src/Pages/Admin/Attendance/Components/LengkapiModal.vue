<template>
  <BaseModal :show="show" title="Lengkapi — Pilih Karyawan" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="errorMessage" class="p-3 rounded-md text-sm font-medium
        bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
        {{ errorMessage }}
      </div>

      <p class="ui-help">
        Proses ini melengkapi baris yang sudah punya jam, hari Minggu/libur tanpa
        scan, dan — bila dicentang — mengisi sisi jam yang kosong dari jadwal.
        Baris yang sudah lengkap tidak disentuh.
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

      <!-- Opsi isi absen -->
      <label class="flex items-center gap-2 text-sm text-(--text-main)">
        <input v-model="lengkapiAbsen" type="checkbox" class="ui-checkbox" />
        Lengkapi Absen (isi sisi jam yang kosong dari jadwal shift)
      </label>

      <p class="ui-help">
        {{ selectedCount }} karyawan dipilih. Pilihan awal kosong — centang yang ingin diproses.
      </p>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="isProcessing" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isProcessing"
        :disabled="isLoading || selectedCount === 0" @click="process">
        Proses Lengkapi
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
  groupCodes: { type: Array, default: () => [] },
})

const emit = defineEmits(['close', 'processed'])

const { get, post } = useApi()

const rows = ref([])
const selected = ref({})
const search = ref('')
const lengkapiAbsen = ref(false)
const isLoading = ref(false)
const isProcessing = ref(false)
const errorMessage = ref('')

let searchTimer = null
// Penanda request terakhir: respons dari pencarian lama tidak boleh menimpa
// hasil pencarian yang lebih baru.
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
    const res = await get(`/api/v1/attendance/manual-sync/employees?${buildQuery()}`)
    if (seq !== loadSeq) return
    rows.value = res.data || []

    // Lengkapi sengaja TIDAK memilih semua baris: HR memilih sendiri apa yang
    // akan diproses.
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

// Pilih/lepas hanya baris yang sedang tampil (hasil pencarian).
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
    const res = await post('/api/v1/attendance/manual-sync/lengkapi', {
      period_id: props.periodId,
      work_base_id: props.workBaseId,
      start_date: props.startDate,
      end_date: props.endDate,
      employee_ids: ids,
      lengkapi_absen: lengkapiAbsen.value,
    })

    // Update DB yang gagal jangan ditutup dengan pesan sukses.
    if (res.success === false) {
      errorMessage.value = res.message || 'Sebagian record gagal diproses.'
      return
    }

    emit('processed', { message: res.message, stats: res.stats })
    emit('close')
  } catch (e) {
    // 422 (mis. karyawan di luar daftar periode) tampil di dalam modal.
    errorMessage.value = e.message || 'Gagal memproses lengkapi.'
  } finally {
    isProcessing.value = false
  }
}

// Scope (periode/buku/rentang/tab) bisa berubah saat modal terbuka — mis.
// pita work base berpindah lewat URL. Muat ulang daftar dan kosongkan pilihan
// agar tidak memproses karyawan dari buku/periode yang lain.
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

// Dibuka = state bersih lalu muat ulang; pilihan awal kosong.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      clearTimeout(searchTimer)
      rows.value = []
      selected.value = {}
      search.value = ''
      lengkapiAbsen.value = false
      errorMessage.value = ''
      load({ resetSelection: true })
    } else {
      clearTimeout(searchTimer)
      // Batalkan respons yang masih berjalan supaya tidak mengubah state
      // modal yang sudah ditutup.
      loadSeq++
      isLoading.value = false
    }
  },
)

// Search server-side dengan debounce ±300 ms. Pencarian tidak mengubah pilihan.
watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => load(), 300)
})

onBeforeUnmount(() => clearTimeout(searchTimer))
</script>
