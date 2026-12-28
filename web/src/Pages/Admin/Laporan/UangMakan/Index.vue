<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center gap-3 print-hide">
      <div class="relative w-full sm:w-64">
        <i class="bx bx-search absolute left-2.5 top-1/2 -translate-y-1/2 text-(--text-soft)"></i>
        <input
          v-model="searchQuery"
          type="text"
          class="ui-input pl-8"
          placeholder="Cari nama, group, jabatan..."
        />
      </div>

      <div class="flex items-center gap-2">
        <label class="text-xs font-medium text-(--text-muted)" for="um-section">Section</label>
        <select id="um-section" v-model="selectedSection" class="ui-select w-56">
          <option value="">Semua Section</option>
          <option v-for="section in sections" :key="section.key" :value="section.key">
            {{ section.label }}
          </option>
        </select>
      </div>

      <div class="ml-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-(--text-muted)">
        <span>{{ filteredRows.length }} karyawan</span>
        <span>·</span>
        <span>Uang makan {{ formatNumber(totals.nominals?.uang_makan) }}</span>
        <span>·</span>
        <span class="font-semibold text-(--primary)">Total {{ formatNumber(totals.total) }}</span>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat rekap uang makan.</p>
    </div>

    <div v-else-if="filteredRows.length === 0" class="ui-empty">
      <i class="bx bx-food-menu"></i>
      <p>Tidak ada data rekap uang makan untuk periode ini.</p>
    </div>

    <div v-else class="overflow-hidden rounded-md border border-(--border-soft)">
      <div class="overflow-auto" style="max-height: var(--table-max-h)">
        <table class="ui-table text-[11px] whitespace-nowrap um-table">
          <thead>
            <tr>
              <th rowspan="2" class="text-center">No</th>
              <th rowspan="2" class="text-left">Nama</th>
              <th rowspan="2" class="text-left">Group</th>
              <th rowspan="2" class="text-left">Jabatan</th>
              <th colspan="5" class="text-center bg-(--bg-elevated)">LEMBUR</th>
              <th rowspan="2" class="ui-table-num">UANG MAKAN</th>
              <th rowspan="2" class="ui-table-num">LEMBUR SABTU</th>
              <th rowspan="2" class="ui-table-num">LEMBUR MINGGU</th>
              <th rowspan="2" class="ui-table-num">INSENTIF</th>
              <th rowspan="2" class="ui-table-num">PBLT</th>
              <th rowspan="2" class="ui-table-num">REVISI</th>
              <th rowspan="2" class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">TOTAL</th>
            </tr>
            <tr>
              <th class="text-center">UM</th>
              <th class="text-center">2</th>
              <th class="text-center">FULL</th>
              <th class="text-center">1/2 HK</th>
              <th class="text-center">FULL D</th>
            </tr>
          </thead>

          <tbody>
            <tr v-for="(row, index) in filteredRows" :key="row.id" class="um-row">
              <td class="text-center text-(--text-muted)">{{ index + 1 }}</td>
              <td class="font-medium text-(--text-main)">{{ row.name }}</td>
              <td class="text-(--text-muted)">{{ row.group_name || '-' }}</td>
              <td class="text-(--text-muted)">{{ row.jabatan || '-' }}</td>

              <td class="text-center ui-table-num" :class="row.counts?.UM ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts?.UM || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts?.['2'] ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts?.['2'] || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts?.FULL ? 'font-semibold text-(--warning)' : 'text-(--text-soft)'">{{ row.counts?.FULL || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts?.HALF ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.counts?.HALF || '-' }}</td>
              <td class="text-center ui-table-num" :class="row.counts?.FULL_D ? 'font-semibold text-purple-500' : 'text-(--text-soft)'">{{ row.counts?.FULL_D || '-' }}</td>

              <td class="ui-table-num" :class="moneyClass(row.nominals?.uang_makan)">{{ formatNumber(row.nominals?.uang_makan) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.nominals?.lembur_sabtu)">{{ formatNumber(row.nominals?.lembur_sabtu) }}</td>
              <td class="ui-table-num" :class="moneyClass(row.nominals?.lembur_minggu)">{{ formatNumber(row.nominals?.lembur_minggu) }}</td>
              <td class="ui-table-num text-(--text-muted)">{{ formatNumber(row.nominals?.insentif) }}</td>
              <td class="ui-table-num text-(--text-soft)">{{ formatNumber(row.nominals?.pblt) }}</td>
              <td class="ui-table-num text-(--text-soft)">{{ formatNumber(row.nominals?.revisi) }}</td>
              <td class="ui-table-num font-bold text-(--primary) bg-(--primary)/5">{{ formatNumber(row.total) }}</td>
            </tr>
          </tbody>

          <tfoot>
            <tr class="font-bold bg-(--bg-elevated)">
              <td colspan="4" class="text-right uppercase text-xs">Total</td>
              <td class="text-center ui-table-num">{{ totals.counts?.UM || 0 }}</td>
              <td class="text-center ui-table-num">{{ totals.counts?.['2'] || 0 }}</td>
              <td class="text-center ui-table-num">{{ totals.counts?.FULL || 0 }}</td>
              <td class="text-center ui-table-num">{{ totals.counts?.HALF || 0 }}</td>
              <td class="text-center ui-table-num">{{ totals.counts?.FULL_D || 0 }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.uang_makan) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.lembur_sabtu) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.lembur_minggu) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.insentif) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.pblt) }}</td>
              <td class="ui-table-num">{{ formatNumber(totals.nominals?.revisi) }}</td>
              <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(totals.total) }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </div>

    <!-- Modal pilih section untuk export -->
    <BaseModal :show="showExportModal" title="Export Laporan Uang Makan" size="sm" @close="showExportModal = false">
      <div class="space-y-3">
        <p class="ui-help">Pilih section yang akan diekspor. Semua section terpilih digabung dalam satu sheet.</p>

        <div class="flex items-center gap-2 border-b border-(--border-soft) pb-2">
          <input id="um-export-all" type="checkbox" class="ui-checkbox" :checked="allSectionsSelected" @change="toggleAllExport" />
          <label for="um-export-all" class="text-sm font-medium text-(--text-main) cursor-pointer">Pilih semua section</label>
        </div>

        <div class="space-y-2">
          <label v-for="section in sections" :key="'exp-' + section.key" class="flex items-center gap-2 text-sm cursor-pointer">
            <input type="checkbox" class="ui-checkbox" :value="section.key" v-model="exportSectionKeys" />
            <span class="text-(--text-main)">{{ section.label }}</span>
            <span class="text-xs text-(--text-muted)">({{ section.groups?.length || 0 }} grup)</span>
          </label>
          <p v-if="sections.length === 0" class="text-xs italic text-(--text-muted)">Belum ada section.</p>
        </div>
      </div>

      <template #footer>
        <div class="flex w-full items-center justify-end gap-2">
          <BaseButton variant="ghost" @click="showExportModal = false">Batal</BaseButton>
          <BaseButton variant="primary" :loading="exporting" :disabled="exportSectionKeys.length === 0" @click="confirmExport">
            Export
          </BaseButton>
        </div>
      </template>
    </BaseModal>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import BaseModal from '@/Components/BaseModal.vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()
const notify = useNotification()

const rows = ref([])
const sections = ref([])
const loading = ref(false)
const searchQuery = ref('')
const selectedSection = ref('')

// Export per section
const showExportModal = ref(false)
const exportSectionKeys = ref([])
const exporting = ref(false)
const allSectionsSelected = computed(
  () => sections.value.length > 0 && exportSectionKeys.value.length === sections.value.length,
)

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 2 }).format(number)
}

function moneyClass(value) {
  return Number(value) > 0 ? 'font-semibold text-(--success)' : 'text-(--text-soft)'
}

const filteredRows = computed(() => {
  let list = rows.value
  if (selectedSection.value) {
    const section = sections.value.find((item) => item.key === selectedSection.value)
    const groups = new Set((section?.groups || []).map(String))
    list = list.filter((row) => groups.has(String(row.group_code || '')))
  }
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter((row) =>
      `${row.name || ''} ${row.group_name || ''} ${row.jabatan || ''}`.toLowerCase().includes(q),
    )
  }
  return list
})

const totals = computed(() => {
  const counts = { UM: 0, 2: 0, FULL: 0, HALF: 0, FULL_D: 0 }
  const nominals = { uang_makan: 0, lembur_sabtu: 0, lembur_minggu: 0, insentif: 0, pblt: 0, revisi: 0 }
  let total = 0
  for (const row of filteredRows.value) {
    for (const key of Object.keys(counts)) counts[key] += Number(row.counts?.[key]) || 0
    for (const key of Object.keys(nominals)) nominals[key] += Number(row.nominals?.[key]) || 0
    total += Number(row.total) || 0
  }
  return { counts, nominals, total, employees: filteredRows.value.length }
})

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    rows.value = []
    sections.value = []
    return
  }
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    const res = await get(`/api/v1/laporan/uang-makan?${params.toString()}`)
    rows.value = res.data || []
    sections.value = res.sections || []
    if (selectedSection.value && !sections.value.some((item) => item.key === selectedSection.value)) {
      selectedSection.value = ''
    }
  } catch (error) {
    console.error('Gagal memuat laporan uang makan', error)
    rows.value = []
    sections.value = []
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.workBaseId, props.periodId],
  fetchData,
  { immediate: true },
)

function exportData() {
  if (!props.workBaseId || !props.periodId) return
  exportSectionKeys.value = sections.value.map((section) => section.key)
  showExportModal.value = true
}

function toggleAllExport() {
  if (allSectionsSelected.value) exportSectionKeys.value = []
  else exportSectionKeys.value = sections.value.map((section) => section.key)
}

async function confirmExport() {
  if (exportSectionKeys.value.length === 0) return
  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', props.periodId)
    params.append('sections', exportSectionKeys.value.join(','))
    const res = await fetch(`/api/v1/laporan/uang-makan/export?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) throw new Error('Gagal export Excel')
    const blob = await res.blob()
    const downloadUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = downloadUrl
    link.setAttribute('download', 'Rekap_Uang_Makan.xlsx')
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(downloadUrl)
    showExportModal.value = false
    notify.success('File Excel berhasil diunduh.')
  } catch (error) {
    notify.error(error?.message || 'Gagal export Excel')
  } finally {
    exporting.value = false
  }
}

function reload() {
  return fetchData()
}

defineExpose({ reload, exportData })
</script>

<style scoped>
.um-row:hover td {
  background-color: var(--bg-hover);
}
</style>
