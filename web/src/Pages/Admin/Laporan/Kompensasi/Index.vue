<template>
  <div class="space-y-3">
    <!-- Daftar checkbox kelompok kompensasi -->
    <div class="rounded-md border border-(--border-soft) p-3 print-hide">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">Kelompok Kompensasi</span>
        <span v-if="groups.length === 0 && !loading" class="text-xs italic text-(--text-muted)">
          Belum ada kelompok kompensasi pada work base &amp; periode ini.
        </span>

        <label
          v-for="group in groups"
          :key="group.name"
          class="flex cursor-pointer select-none items-center gap-2 rounded-md border border-(--border-soft) px-2.5 py-1.5 text-sm"
          :class="checkedGroups.includes(group.name) ? 'bg-(--primary)/10 border-(--primary)/40' : 'hover:bg-(--bg-hover)'"
        >
          <input
            type="checkbox"
            class="ui-checkbox"
            :value="group.name"
            :checked="checkedGroups.includes(group.name)"
            @change="toggleGroup(group.name, $event)"
          />
          <span class="font-medium text-(--text-main)">{{ group.name }}</span>
          <span class="text-xs text-(--text-muted)">{{ group.member_count }} karyawan</span>
        </label>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat laporan kompensasi.</p>
    </div>

    <div v-else-if="groups.length === 0" class="ui-empty">
      <i class="bx bx-gift"></i>
      <p>Belum ada kelompok kompensasi pada periode ini.</p>
    </div>

    <div v-else-if="checkedGroups.length === 0" class="ui-empty">
      <i class="bx bx-check-square"></i>
      <p>Centang kelompok kompensasi di atas untuk menampilkan datanya.</p>
    </div>

    <div v-else-if="loadingRows" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data kelompok terpilih…</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-gift"></i>
      <p>Tidak ada data untuk kelompok kompensasi terpilih.</p>
    </div>

    <template v-else>
      <div
        v-for="block in groupedRows"
        :key="block.group"
        class="overflow-hidden rounded-md border border-(--border-soft)"
      >
        <div class="flex items-center justify-between gap-2 border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2">
          <span class="text-sm font-bold uppercase text-(--text-main)">{{ block.group }}</span>
          <span class="text-xs text-(--text-muted)">{{ block.rows.length }} karyawan</span>
        </div>

        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="text-center">NO</th>
                <th class="text-left">NAMA</th>
                <th class="text-left">REKENING</th>
                <th class="text-left">BANK</th>
                <th class="text-left">CABANG</th>
                <th class="text-center">TGL MULAI</th>
                <th class="text-center">TGL AKHIR</th>
                <th class="ui-table-num">GAJI POKOK</th>
                <th class="text-center">MASA (BLN)</th>
                <th class="ui-table-num">KOMPENSASI</th>
                <th class="ui-table-num">PEMBULATAN</th>
                <th class="ui-table-num">POTONGAN</th>
                <th class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">TOTAL TERIMA</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in block.rows" :key="row.contract_id">
                <td class="text-center text-(--text-muted)">{{ index + 1 }}</td>
                <td class="font-medium text-(--text-main)">{{ row.name }}</td>
                <td class="text-(--text-muted)">{{ row.norek || '-' }}</td>
                <td class="text-(--text-muted)">{{ row.bank || '-' }}</td>
                <td class="text-(--text-muted)">{{ row.cabang || '-' }}</td>
                <td class="text-center">{{ formatDate(row.start_date) }}</td>
                <td class="text-center">{{ formatDate(row.end_date) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.gaji_pokok) }}</td>
                <td class="text-center">{{ row.duration_months }}</td>
                <td class="ui-table-num">{{ formatNumber(row.total_raw) }}</td>
                <td class="ui-table-num">{{ formatNumber(row.pembulatan) }}</td>
                <td class="ui-table-num">{{ row.potongan > 0 ? formatNumber(row.potongan) : '-' }}</td>
                <td class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">{{ formatNumber(row.terima) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-end gap-6 rounded-md border border-(--primary)/20 bg-(--primary)/5 px-3 py-2 text-sm font-bold">
        <span class="uppercase text-(--primary)">Total</span>
        <span class="text-(--text-main)">{{ rows.length }} Karyawan</span>
        <span class="text-(--text-main)">Gaji Pokok {{ formatNumber(totals.gaji_pokok) }}</span>
        <span class="text-(--text-main)">Kompensasi {{ formatNumber(totals.total_raw) }}</span>
        <span class="text-(--text-main)">Pembulatan {{ formatNumber(totals.pembulatan) }}</span>
        <span class="text-(--text-main)">Potongan {{ formatNumber(totals.potongan) }}</span>
        <span class="text-(--text-main)">Total Terima {{ formatNumber(totals.terima) }}</span>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()
const notify = useNotification()

const groups = ref([])
const checkedGroups = ref([])
const rows = ref([])
const totals = ref({})
const loading = ref(false)
const loadingRows = ref(false)

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 2 }).format(number)
}

function formatDate(v) {
  if (!v) return '-'
  const m = String(v).match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (!m) return v
  return `${m[3]}-${m[2]}-${m[1]}`
}

const groupedRows = computed(() => {
  return checkedGroups.value
    .map((group) => ({
      group,
      rows: rows.value.filter((row) => row.comp_group === group),
    }))
    .filter((block) => block.rows.length > 0)
})

function groupParams(params) {
  params.append('work_base_id', props.workBaseId)
  params.append('period_id', props.periodId)
  for (const group of checkedGroups.value) params.append('groups[]', group)
  return params
}

async function fetchGroups() {
  if (!props.workBaseId || !props.periodId) {
    groups.value = []
    checkedGroups.value = []
    rows.value = []
    totals.value = {}
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/kompensasi?${params.toString()}`)
    groups.value = res.groups || []
    checkedGroups.value = []
    rows.value = []
    totals.value = {}
  } catch (error) {
    console.error('Gagal memuat kelompok kompensasi', error)
    groups.value = []
    rows.value = []
  } finally {
    loading.value = false
  }
}

async function fetchRows() {
  if (!props.workBaseId || !props.periodId || checkedGroups.value.length === 0) {
    rows.value = []
    totals.value = {}
    return
  }
  loadingRows.value = true
  try {
    const res = await get(`/api/v1/laporan/kompensasi?${groupParams(new URLSearchParams()).toString()}`)
    rows.value = res.data || []
    totals.value = res.totals || {}
  } catch (error) {
    console.error('Gagal memuat data kompensasi', error)
    rows.value = []
    totals.value = {}
  } finally {
    loadingRows.value = false
  }
}

function toggleGroup(name, event) {
  if (event.target.checked) {
    if (!checkedGroups.value.includes(name)) checkedGroups.value = [...checkedGroups.value, name]
  } else {
    checkedGroups.value = checkedGroups.value.filter((item) => item !== name)
  }
  fetchRows()
}

watch(
  () => [props.workBaseId, props.periodId],
  fetchGroups,
  { immediate: true },
)

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  if (checkedGroups.value.length === 0) {
    notify.warning('Centang minimal satu kelompok kompensasi sebelum export.')
    return
  }
  const token = localStorage.getItem('token')
  const res = await fetch(`/api/v1/laporan/kompensasi/export?${groupParams(new URLSearchParams()).toString()}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) throw new Error('Gagal export Excel')
  const blob = await res.blob()
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = downloadUrl
  link.setAttribute('download', 'Laporan_Kompensasi.xlsx')
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(downloadUrl)
}

function reload() {
  return fetchGroups()
}

defineExpose({ reload, exportData })
</script>
