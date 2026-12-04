<template>
  <BaseModal :show="show" title="Push Prepare — Pilih Karyawan / Group" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="errorMessage" class="p-3 rounded-md text-sm font-medium
        bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
        {{ errorMessage }}
      </div>

      <p class="ui-help">
        Push ini akan menimpa baris <code>att_prepares</code> karyawan terpilih pada
        rentang tanggal. Baris terkunci dilewati. LM/lembur dinolkan; late tidak diubah.
      </p>

      <!-- Mode pilihan -->
      <div class="flex items-center gap-2">
        <BaseButton :variant="mode === 'employees' ? 'primary' : 'secondary'" size="sm"
          @click="setMode('employees')">
          Pilih Karyawan
        </BaseButton>
        <BaseButton :variant="mode === 'groups' ? 'primary' : 'secondary'" size="sm"
          @click="setMode('groups')">
          Per Group
        </BaseButton>
      </div>

      <!-- Mode karyawan -->
      <template v-if="mode === 'employees'">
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
          {{ selectedCount }} karyawan dipilih.
        </p>
      </template>

      <!-- Mode group -->
      <template v-else>
        <div v-if="isLoadingGroups" class="ui-empty">
          <div class="ui-spinner"></div>
          <p>Memuat group…</p>
        </div>
        <div v-else-if="groups.masters.length === 0" class="ui-empty">
          <i class="bx bx-group"></i>
          <p>Belum ada group yang dikonfigurasi.</p>
        </div>
        <div v-else class="rounded-md border border-(--border-soft) max-h-80 overflow-y-auto">
          <template v-for="label in groups.labels" :key="label">
            <div class="px-3 py-1.5 text-xs font-semibold uppercase tracking-wide text-(--text-muted) bg-(--bg-elevated)">
              {{ label }}
            </div>
            <label v-for="master in mastersByLabel(label)" :key="master.code"
              class="flex items-center gap-3 px-3 py-2 border-b border-(--border-soft) last:border-b-0 cursor-pointer hover:bg-(--bg-elevated)">
              <input type="checkbox" class="ui-checkbox"
                :checked="selectedGroups.includes(master.code)" @change="toggleGroup(master.code)" />
              <span class="flex-1 text-sm text-(--text-main)">{{ master.name }}</span>
              <span class="text-xs font-mono text-(--text-muted)">{{ master.code }}</span>
            </label>
          </template>
        </div>

        <p class="ui-help">
          {{ selectedGroups.length }} group dipilih
          <span v-if="selectedGroups.length > 0"> · {{ rows.length }} karyawan pada group terpilih</span>.
        </p>
      </template>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="isPushing" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isPushing"
        :disabled="isLoading || !hasSelection" @click="push">
        Push Prepare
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
})

const emit = defineEmits(['close', 'processed'])

const { get, post } = useApi()

const mode = ref('employees')
const rows = ref([])
const selected = ref({})
const search = ref('')
const groups = ref({ labels: [], masters: [] })
const selectedGroups = ref([])
const isLoading = ref(false)
const isLoadingGroups = ref(false)
const isPushing = ref(false)
const errorMessage = ref('')

let searchTimer = null
// Penanda request terakhir: respons dari pencarian lama tidak boleh menimpa
// hasil pencarian yang lebih baru.
let loadSeq = 0

const selectedCount = computed(() =>
  Object.values(selected.value).filter(Boolean).length,
)

const hasSelection = computed(() =>
  mode.value === 'employees' ? selectedCount.value > 0 : selectedGroups.value.length > 0,
)

const allVisibleSelected = computed(() =>
  rows.value.length > 0 && rows.value.every((row) => selected.value[row.id]),
)

function mastersByLabel(label) {
  return groups.value.masters.filter((master) => master.group_label === label)
}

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
  if (mode.value === 'groups') {
    for (const code of selectedGroups.value) {
      if (code) query.append('group_codes[]', code)
    }
  }
  return query
}

async function load() {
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
  } catch (e) {
    if (seq === loadSeq) errorMessage.value = e.message || 'Gagal memuat daftar karyawan.'
  } finally {
    if (seq === loadSeq) isLoading.value = false
  }
}

async function loadGroups() {
  isLoadingGroups.value = true
  try {
    const res = await get('/api/v1/attendance/manual-sync/groups')
    groups.value = {
      labels: res.labels || [],
      masters: res.masters || [],
    }
  } catch (e) {
    errorMessage.value = e.message || 'Gagal memuat daftar group.'
  } finally {
    isLoadingGroups.value = false
  }
}

function setMode(next) {
  if (mode.value === next) return
  mode.value = next
  errorMessage.value = ''
  // Muat ulang daftar: mode group memakai filter group_codes[] untuk preview.
  load()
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

function toggleGroup(code) {
  const next = selectedGroups.value.includes(code)
    ? selectedGroups.value.filter((item) => item !== code)
    : [...selectedGroups.value, code]
  selectedGroups.value = next
  load()
}

async function push() {
  if (!hasSelection.value) return

  isPushing.value = true
  errorMessage.value = ''

  const base = {
    period_id: props.periodId,
    work_base_id: props.workBaseId,
    start_date: props.startDate,
    end_date: props.endDate,
  }
  const body = mode.value === 'employees'
    ? {
        ...base,
        employee_ids: Object.entries(selected.value)
          .filter(([, checked]) => checked)
          .map(([id]) => Number(id)),
      }
    : { ...base, group_codes: [...selectedGroups.value] }

  try {
    const res = await post('/api/v1/attendance/manual-sync/push-prepare', body)

    if (res.success === false) {
      errorMessage.value = res.message || 'Push Prepare gagal.'
      return
    }

    emit('processed', { message: res.message, pushed: res.pushed, skipped: res.skipped })
    emit('close')
  } catch (e) {
    // 422 (mis. karyawan di luar daftar periode) tampil di dalam modal.
    errorMessage.value = e.message || 'Gagal memproses Push Prepare.'
  } finally {
    isPushing.value = false
  }
}

// Scope (periode/buku/rentang) bisa berubah saat modal terbuka — muat ulang
// agar tidak mempush karyawan dari buku/periode yang lain.
const scopeKey = computed(() => [
  props.periodId,
  props.workBaseId,
  props.startDate,
  props.endDate,
].join('|'))

watch(scopeKey, () => {
  if (!props.show) return
  selected.value = {}
  selectedGroups.value = []
  load()
})

// Dibuka = state bersih lalu muat ulang. Pilihan awal kosong: HR memilih sendiri.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      clearTimeout(searchTimer)
      mode.value = 'employees'
      rows.value = []
      selected.value = {}
      search.value = ''
      groups.value = { labels: [], masters: [] }
      selectedGroups.value = []
      errorMessage.value = ''
      loadGroups()
      load()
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
  if (mode.value !== 'employees') return
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => load(), 300)
})

onBeforeUnmount(() => clearTimeout(searchTimer))
</script>
