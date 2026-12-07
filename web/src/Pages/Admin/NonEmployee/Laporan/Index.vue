<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { fetchFileBlob, saveBlob } from '../../../../composables/useFileBlob'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import SelectInput from '../../../../Components/SelectInput.vue'

/**
 * Halaman **Laporan PPh Non Karyawan** — matriks 12 bulan per penerima.
 *
 * Bentuk laporan masih menunggu contoh dari HR; karena itu halaman ini sengaja
 * dibuat netral (matriks + subtotal kategori) supaya mudah disesuaikan tanpa
 * mengubah data atau API.
 */
const api = useApi()
const route = useRoute()
const notification = useNotification()
const permission = usePermissionStore()
const workBase = useWorkBaseStore()

const ready = ref(false)
const loading = ref(false)
const exporting = ref(false)

const year = ref('')
const availableYears = ref([])
const search = ref('')
const rows = ref([])
const stats = ref({})
const byCategory = ref([])
const monthNames = ref(['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'])
const monthlyTotals = ref([])

const detail = ref(null)
const showDetail = ref(false)

const canExport = computed(() => permission.canView('non_employee_export'))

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

const yearOptions = computed(() => availableYears.value.map((value) => ({ value: String(value), label: String(value) })))

const headers = computed(() => {
  const list = [
    { key: 'name', label: 'Penerima', width: '220px' },
    { key: 'category_label', label: 'Kategori', width: '160px' },
  ]
  monthNames.value.forEach((label, index) => {
    list.push({ key: `m${index + 1}`, label, width: '76px', align: 'right', sortable: false })
  })
  list.push({ key: 'total_pph', label: 'Total PPh', width: '110px', align: 'right', sortable: false })
  list.push({ key: 'total_bruto', label: 'Total Bruto', width: '120px', align: 'right', sortable: false })
  return list
})

const items = computed(() =>
  rows.value.map((row) => {
    const flat = {
      non_employee_id: row.non_employee_id,
      code: row.code,
      name: row.name,
      category: row.category,
      category_label: row.category_label,
      total_pph: fmtShort(row.total_pph_report),
      total_bruto: fmtShort(row.total_bruto),
    }
    for (let month = 1; month <= 12; month += 1) {
      const cell = row.monthly_pph?.[String(month)]
      flat[`m${month}`] = cell?.has_data ? fmtShort(cell.pph_amount) : '—'
    }
    return flat
  })
)

const statCards = computed(() => [
  { label: 'Penerima', value: stats.value.total_penerima ?? 0, icon: 'bx bx-group', tone: 'text-(--primary)' },
  { label: 'Bruto setahun', value: fmtShort(stats.value.total_bruto), icon: 'bx bx-wallet', tone: 'text-(--text-main)' },
  { label: 'PPh setahun', value: fmtShort(stats.value.total_pph), icon: 'bx bx-receipt', tone: 'text-(--danger)' },
  { label: 'Dipotong', value: fmtShort(stats.value.total_dipotong), icon: 'bx bx-minus-circle', tone: 'text-(--text-main)' },
])

function fmtShort(value) {
  const number = Number(value || 0)
  if (!number) return '—'
  if (number >= 1_000_000) return `Rp${(number / 1_000_000).toFixed(1)}jt`
  if (number >= 1_000) return `Rp${Math.round(number / 1_000)}rb`
  return `Rp${number}`
}

function fmtFull(value) {
  return 'Rp ' + Number(value || 0).toLocaleString('id-ID')
}

function methodVariant(method) {
  if (method === 'bukan_pegawai') return 'primary'
  if (method === 'ter_bulanan') return 'warning'
  if (method === 'ter_harian') return 'info'
  return 'neutral'
}

async function load() {
  if (!activeWorkBase.value?.id || !year.value) return
  loading.value = true
  try {
    const params = new URLSearchParams({
      year: String(year.value),
      work_base_id: String(activeWorkBase.value.id),
    })
    if (search.value.trim()) params.set('search', search.value.trim())

    const response = await api.get(`/api/v1/non-employees/pph/annual?${params.toString()}`)
    rows.value = response.rows ?? []
    stats.value = response.stats ?? {}
    byCategory.value = response.by_category ?? []
    monthlyTotals.value = response.monthly_totals ?? []
    if (Array.isArray(response.monthNames) && response.monthNames.length === 12) {
      monthNames.value = response.monthNames
    }

    const years = response.availableYears ?? []
    availableYears.value = years
  } catch (error) {
    notification.error(error.message || 'Gagal memuat laporan PPh non karyawan.')
  } finally {
    loading.value = false
  }
}

function openDetail(item) {
  const row = rows.value.find((candidate) => candidate.non_employee_id === item?.non_employee_id)
  if (!row) return
  detail.value = row
  showDetail.value = true
}

async function exportAnnual() {
  if (!activeWorkBase.value?.id || !year.value || exporting.value) return
  exporting.value = true
  try {
    const params = new URLSearchParams({
      year: String(year.value),
      work_base_id: String(activeWorkBase.value.id),
    })
    if (search.value.trim()) params.set('search', search.value.trim())
    const blob = await fetchFileBlob(`/api/v1/non-employees/pph/annual/export?${params.toString()}`)
    saveBlob(blob, `Laporan_PPh_Non_Karyawan_${year.value}.xlsx`)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor laporan.')
  } finally {
    exporting.value = false
  }
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(load, 400)
})

watch([year, () => activeWorkBase.value?.id], load)

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  year.value = String(new Date().getFullYear())
  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Laporan PPh Non Karyawan</h1>
        <p class="ui-page-sub">
          Matriks PPh 21 per penerima, 12 bulan
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" :disabled="loading" @click="load">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>
        <BaseButton v-if="canExport" variant="outline" :disabled="exporting" @click="exportAnnual">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Ekspor
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-3">
      <div class="flex flex-wrap items-end gap-3">
        <SelectInput v-model="year" label="Tahun" class="w-40" :options="yearOptions" placeholder="Pilih tahun" />
        <div class="min-w-[220px] flex-1">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari penerima</label>
          <input v-model="search" type="search" class="ui-input w-full" placeholder="Nama, kode, NIK, atau NPWP…" />
        </div>
        <span class="text-xs text-(--text-muted) pb-2">Rekap tahunan · Klik baris untuk detail bulanan</span>
      </div>
    </BaseCard>

    <div class="grid grid-cols-2 gap-2 md:grid-cols-4">
      <div v-for="card in statCards" :key="card.label" class="ui-card flex items-center gap-3">
        <i :class="[card.icon, card.tone, 'text-xl']"></i>
        <div>
          <div :class="['text-base font-semibold', card.tone]">{{ card.value }}</div>
          <div class="text-xs text-(--text-muted)">{{ card.label }}</div>
        </div>
      </div>
    </div>

    <div class="ui-card border-(--border-soft) bg-(--bg-elevated) flex items-start gap-2 text-xs text-(--text-muted)">
      <i class="bx bx-info-circle text-base mt-0.5"></i>
      <p>
        Bentuk laporan ini masih menunggu contoh dari HR. Angka diambil langsung dari pencatatan
        PPh Non Karyawan; tidak ada data karyawan yang tercampur di sini.
      </p>
    </div>

    <BaseCard padding="p-0">
      <div class="flex items-center justify-between gap-3 p-3 border-b border-(--border-soft)">
        <div>
          <p class="text-sm font-semibold text-(--text-main)">Matriks PPh 12 Bulan</p>
          <p class="text-xs text-(--text-muted)">Nilai yang tampil adalah PPh terutang per masa.</p>
        </div>
        <Badge v-if="year" variant="neutral">Tahun {{ year }}</Badge>
      </div>

      <div class="p-3">
        <DataTable
          :headers="headers"
          :items="items"
          :loading="loading"
          empty-text="Belum ada penghasilan non karyawan pada tahun & buku ini"
          @rowClick="openDetail"
        >
          <template #item.name="{ item }">
            <div class="font-medium text-(--text-main)">{{ item.name }}</div>
            <div class="text-xs text-(--text-muted) whitespace-nowrap">{{ item.code }}</div>
          </template>

          <template #item.category_label="{ item }">
            <Badge :variant="methodVariant(item.category)">{{ item.category_label }}</Badge>
          </template>

          <template #item.total_pph="{ value }">
            <span class="font-semibold text-(--danger)">{{ value }}</span>
          </template>
        </DataTable>
      </div>
    </BaseCard>

    <BaseCard v-if="byCategory.length" padding="p-3">
      <p class="text-sm font-semibold text-(--text-main) mb-2">Subtotal per Kategori</p>
      <div class="overflow-x-auto">
        <table class="ui-table">
          <thead>
            <tr>
              <th>Kategori</th>
              <th class="ui-table-num">Penerima</th>
              <th class="ui-table-num">Bruto</th>
              <th class="ui-table-num">PPh</th>
              <th class="ui-table-num">Dipotong</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in byCategory" :key="item.category">
              <td>{{ item.label }}</td>
              <td class="ui-table-num">{{ item.count }}</td>
              <td class="ui-table-num">{{ fmtFull(item.gross_income) }}</td>
              <td class="ui-table-num">{{ fmtFull(item.pph_amount) }}</td>
              <td class="ui-table-num">{{ fmtFull(item.pph_deducted) }}</td>
            </tr>
            <tr>
              <td class="font-semibold">Total</td>
              <td class="ui-table-num font-semibold">{{ stats.total_penerima ?? 0 }}</td>
              <td class="ui-table-num font-semibold">{{ fmtFull(stats.total_bruto) }}</td>
              <td class="ui-table-num font-semibold">{{ fmtFull(stats.total_pph) }}</td>
              <td class="ui-table-num font-semibold">{{ fmtFull(stats.total_dipotong) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <BaseModal :show="showDetail" title="Detail Bulanan" @close="showDetail = false">
      <div v-if="detail" class="space-y-3">
        <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
          <p class="font-medium text-(--text-main)">{{ detail.name }}</p>
          <p class="text-xs text-(--text-muted)">
            {{ detail.code }} · {{ detail.category_label }}
            <template v-if="detail.ptkp_status"> · PTKP {{ detail.ptkp_status }}</template>
            <template v-if="!detail.has_npwp"> · tanpa NPWP</template>
          </p>
        </div>

        <div class="overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th>Bulan</th>
                <th class="ui-table-num">Bruto</th>
                <th class="ui-table-num">PPh</th>
                <th class="ui-table-num">Dipotong</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="cell in detail.monthly_pph ? Object.keys(detail.monthly_pph).map((key) => ({ month: Number(key), ...detail.monthly_pph[key] })) : []" :key="cell.month">
                <td>{{ monthNames[cell.month - 1] }}</td>
                <template v-if="cell.has_data">
                  <td class="ui-table-num">{{ fmtFull(cell.gross_income) }}</td>
                  <td class="ui-table-num">{{ fmtFull(cell.pph_amount) }}</td>
                  <td class="ui-table-num">{{ fmtFull(cell.pph_amount - (cell.is_dtp ? cell.pph_amount : 0)) }}</td>
                </template>
                <template v-else>
                  <td class="ui-table-num text-(--text-soft)">—</td>
                  <td class="ui-table-num text-(--text-soft)">—</td>
                  <td class="ui-table-num text-(--text-soft)">—</td>
                </template>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="secondary" @click="showDetail = false">Tutup</BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
