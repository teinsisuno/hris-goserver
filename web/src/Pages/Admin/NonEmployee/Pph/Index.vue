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
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'

/**
 * Halaman **PPh Non Karyawan** — pencatatan penghasilan per masa dan PPh 21-nya.
 *
 * Semua angka pajak dihitung server (pratinjau memakai fungsi yang sama dengan
 * penyimpanan), jadi layar ini tidak pernah mengirim PPh sendiri.
 */
const api = useApi()
const route = useRoute()
const notification = useNotification()
const permission = usePermissionStore()
const workBase = useWorkBaseStore()

const ready = ref(false)
const loading = ref(false)
const saving = ref(false)
const previewing = ref(false)
const recalculating = ref(false)
const exporting = ref(false)

const periods = ref([])
const periodId = ref('')
const rows = ref([])
const stats = ref({})
const byCategory = ref([])
const config = ref(null)
const search = ref('')
const category = ref('')

const options = ref([])

const showForm = ref(false)
const editing = ref(null)
const form = ref(emptyForm())
const preview = ref(null)
const errors = ref({})

const canCreate = computed(() => permission.canCreate('non_employee_income'))
const canUpdate = computed(() => permission.canUpdate('non_employee_income'))
const canDelete = computed(() => permission.canDelete('non_employee_income'))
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
const activePeriod = computed(() => periods.value.find((period) => String(period.id) === String(periodId.value)) ?? null)

const periodOptions = computed(() =>
  periods.value.map((period) => ({ value: String(period.id), label: period.name }))
)

const categoryOptions = [
  { value: '', label: 'Semua kategori' },
  { value: 'freelance', label: 'Freelance / Tenaga Ahli' },
  { value: 'intern', label: 'Intern / Magang' },
  { value: 'komisaris', label: 'Komisaris' },
]

const employeeOptions = computed(() =>
  options.value
    .filter((item) => item.is_active)
    .map((item) => ({ value: String(item.id), label: `${item.code} · ${item.name}` }))
)

const selectedEmployee = computed(
  () => options.value.find((item) => String(item.id) === String(form.value.non_employee_id)) ?? null
)

const methodOfForm = computed(
  () => editing.value?.calc_method || selectedEmployee.value?.calc_method || ''
)
const needsDays = computed(() => methodOfForm.value === 'ter_harian')

const headers = [
  { key: 'name', label: 'Penerima', width: '240px' },
  { key: 'category_label', label: 'Kategori', width: '160px' },
  { key: 'gross_income', label: 'Bruto', width: '110px', align: 'right' },
  { key: 'dpp', label: 'DPP', width: '110px', align: 'right' },
  { key: 'tax_rate', label: 'Tarif', width: '76px', align: 'right' },
  { key: 'pph_amount', label: 'PPh', width: '110px', align: 'right' },
  { key: 'is_dtp', label: 'DTP', width: '76px', align: 'center' },
  { key: 'pph_deducted', label: 'Dipotong', width: '110px', align: 'right' },
  { key: 'net_income', label: 'Netto', width: '110px', align: 'right' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '96px' },
]

const statCards = computed(() => [
  { label: 'Penerima', value: stats.value.total_penerima ?? 0, icon: 'bx bx-group', tone: 'text-(--primary)' },
  { label: 'Sudah dicatat', value: stats.value.total_dicatat ?? 0, icon: 'bx bx-check-circle', tone: 'text-(--success)' },
  { label: 'Bruto', value: fmtShort(stats.value.total_bruto), icon: 'bx bx-wallet', tone: 'text-(--text-main)' },
  { label: 'PPh', value: fmtShort(stats.value.total_pph), icon: 'bx bx-receipt', tone: 'text-(--danger)' },
  { label: 'Dipotong', value: fmtShort(stats.value.total_dipotong), icon: 'bx bx-minus-circle', tone: 'text-(--text-main)' },
])

function emptyForm() {
  return {
    non_employee_id: '',
    honorarium: 0,
    tunjangan: 0,
    lain_lain: 0,
    hari_kerja: 0,
    is_dtp: false,
    payment_date: '',
    reference_no: '',
    notes: '',
  }
}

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

async function fetchPeriods() {
  try {
    const response = await api.get('/api/v1/non-employees/periods')
    periods.value = response.data ?? []
    if (!periodId.value && periods.value.length) {
      periodId.value = String(periods.value[0].id)
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar masa payroll.')
  }
}

async function fetchOptions() {
  if (!activeWorkBase.value?.id) {
    options.value = []
    return
  }
  try {
    const params = new URLSearchParams({
      work_base_id: String(activeWorkBase.value.id),
      active: '1',
    })
    const response = await api.get(`/api/v1/non-employees/options?${params.toString()}`)
    options.value = response.data ?? []
  } catch {
    options.value = []
  }
}

async function load() {
  if (!activeWorkBase.value?.id || !periodId.value) return
  loading.value = true
  try {
    const params = new URLSearchParams({
      period_id: String(periodId.value),
      work_base_id: String(activeWorkBase.value.id),
    })
    if (search.value.trim()) params.set('search', search.value.trim())
    if (category.value) params.set('category', category.value)

    const response = await api.get(`/api/v1/non-employees/pph/recap?${params.toString()}`)
    rows.value = response.rows ?? []
    stats.value = response.stats ?? {}
    byCategory.value = response.by_category ?? []
    config.value = response.config ?? null
  } catch (error) {
    notification.error(error.message || 'Gagal memuat rekap PPh non karyawan.')
  } finally {
    loading.value = false
  }
}

function openCreate(row = null) {
  if (!canCreate.value) return
  editing.value = null
  preview.value = null
  errors.value = {}
  form.value = emptyForm()
  if (row) form.value.non_employee_id = String(row.non_employee_id)
  showForm.value = true
}

async function openEdit(row) {
  if (!canUpdate.value || !row.has_record) return
  editing.value = row
  preview.value = null
  errors.value = {}
  form.value = {
    non_employee_id: String(row.non_employee_id),
    honorarium: row.honorarium ?? 0,
    tunjangan: row.tunjangan ?? 0,
    lain_lain: row.lain_lain ?? 0,
    hari_kerja: row.hari_kerja ?? 0,
    is_dtp: !!row.is_dtp,
    payment_date: row.payment_date ?? '',
    reference_no: row.reference_no ?? '',
    notes: row.notes ?? '',
  }
  showForm.value = true
}

function requestBody() {
  const value = form.value
  return {
    non_employee_id: Number(value.non_employee_id || 0),
    period_id: Number(periodId.value || 0),
    work_base_id: Number(activeWorkBase.value?.id || 0),
    honorarium: Number(value.honorarium || 0),
    tunjangan: Number(value.tunjangan || 0),
    lain_lain: Number(value.lain_lain || 0),
    hari_kerja: Number(value.hari_kerja || 0),
    is_dtp: !!value.is_dtp,
    payment_date: value.payment_date || '',
    reference_no: value.reference_no || '',
    notes: value.notes || '',
  }
}

async function runPreview() {
  if (!form.value.non_employee_id || previewing.value) return
  previewing.value = true
  errors.value = {}
  try {
    const response = await api.post('/api/v1/non-employees/pph/preview', requestBody())
    preview.value = response.data ?? null
  } catch (error) {
    const fields = error?.response?.data?.errors
    errors.value = fields
      ? Object.fromEntries(Object.entries(fields).map(([key, list]) => [key, Array.isArray(list) ? list[0] : String(list)]))
      : {}
    notification.error(error.message || 'Gagal menghitung pratinjau.')
  } finally {
    previewing.value = false
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  errors.value = {}
  try {
    const response = editing.value
      ? await api.put(`/api/v1/non-employees/pph/incomes/${editing.value.id}`, requestBody())
      : await api.post('/api/v1/non-employees/pph/incomes', requestBody())

    notification.success(response.message ?? 'Penghasilan dicatat.')
    showForm.value = false
    await load()
  } catch (error) {
    const fields = error?.response?.data?.errors
    errors.value = fields
      ? Object.fromEntries(Object.entries(fields).map(([key, list]) => [key, Array.isArray(list) ? list[0] : String(list)]))
      : {}
    notification.error(error.message || 'Gagal menyimpan penghasilan.')
  } finally {
    saving.value = false
  }
}

async function destroy() {
  if (!canDelete.value || !editing.value) return
  if (!confirm('Hapus catatan penghasilan masa ini?')) return
  try {
    const response = await api.destroy(`/api/v1/non-employees/pph/incomes/${editing.value.id}`)
    notification.success(response.message ?? 'Penghasilan dihapus.')
    showForm.value = false
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghapus penghasilan.')
  }
}

async function recalculate() {
  if (!periodId.value || !activeWorkBase.value?.id || recalculating.value) return
  if (!confirm('Hitung ulang PPh seluruh baris pada masa ini memakai tarif & data terbaru?')) return
  recalculating.value = true
  try {
    const response = await api.post('/api/v1/non-employees/pph/recalculate', {
      period_id: Number(periodId.value),
      work_base_id: activeWorkBase.value.id,
    })
    notification.success(response.message ?? 'PPh dihitung ulang.')
    if (response.errors?.length) {
      notification.warning(`${response.errors.length} baris dilewati: ${response.errors[0]}`)
    }
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghitung ulang.')
  } finally {
    recalculating.value = false
  }
}

async function exportRecap() {
  if (!periodId.value || !activeWorkBase.value?.id || exporting.value) return
  exporting.value = true
  try {
    const params = new URLSearchParams({
      period_id: String(periodId.value),
      work_base_id: String(activeWorkBase.value.id),
    })
    if (category.value) params.set('category', category.value)
    if (search.value.trim()) params.set('search', search.value.trim())
    const blob = await fetchFileBlob(`/api/v1/non-employees/pph/recap/export?${params.toString()}`)
    const name = activePeriod.value?.name ?? 'masa'
    saveBlob(blob, `Rekap_PPh_Non_Karyawan_${name.replace(/\s+/g, '_')}.xlsx`)
  } catch (error) {
    notification.error(error.message || 'Gagal mengekspor rekap.')
  } finally {
    exporting.value = false
  }
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(load, 400)
})

watch(category, load)
watch([periodId, () => activeWorkBase.value?.id], () => {
  fetchOptions()
  load()
})
watch(
  () => form.value.non_employee_id,
  () => {
    preview.value = null
    if (!needsDays.value) form.value.hari_kerja = 0
  }
)

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  await Promise.all([fetchPeriods(), fetchOptions()])
  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">PPh Non Karyawan</h1>
        <p class="ui-page-sub">
          Pencatatan penghasilan &amp; PPh 21 per masa — bukan slip gaji
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
          <template v-if="config"> · konfigurasi PPh #{{ config.id }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" :disabled="loading" @click="load">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>
        <BaseButton v-if="canUpdate" variant="outline" :disabled="recalculating || !rows.length" @click="recalculate">
          <template #icon-left><i class="bx bx-revision text-lg"></i></template>
          Hitung ulang masa
        </BaseButton>
        <BaseButton v-if="canExport" variant="outline" :disabled="exporting" @click="exportRecap">
          <template #icon-left><i class="bx bx-download text-lg"></i></template>
          Ekspor
        </BaseButton>
        <BaseButton v-if="canCreate" variant="primary" @click="openCreate()">
          <template #icon-left><i class="bx bx-plus text-lg"></i></template>
          Catat Penghasilan
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-3">
      <div class="flex flex-wrap items-end gap-3">
        <SelectInput v-model="periodId" label="Masa" class="w-56" :options="periodOptions" placeholder="Pilih masa" />
        <SelectInput v-model="category" label="Kategori" class="w-52" :options="categoryOptions" />
        <div class="min-w-[200px] flex-1">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari penerima</label>
          <input v-model="search" type="search" class="ui-input w-full" placeholder="Nama, kode, NIK, atau NPWP…" />
        </div>
        <span class="text-xs text-(--text-muted) pb-2">
          {{ stats.total_dicatat ?? 0 }} dari {{ stats.total_penerima ?? 0 }} sudah dicatat
        </span>
      </div>
    </BaseCard>

    <div class="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-5">
      <div v-for="card in statCards" :key="card.label" class="ui-card flex items-center gap-3">
        <i :class="[card.icon, card.tone, 'text-xl']"></i>
        <div>
          <div :class="['text-base font-semibold', card.tone]">{{ card.value }}</div>
          <div class="text-xs text-(--text-muted)">{{ card.label }}</div>
        </div>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="flex items-center justify-between gap-3 p-3 border-b border-(--border-soft)">
        <div>
          <p class="text-sm font-semibold text-(--text-main)">Rekap PPh per Masa</p>
          <p class="text-xs text-(--text-muted)">
            Penerima tanpa catatan tetap tampil supaya HR tahu siapa yang tertinggal.
          </p>
        </div>
        <Badge v-if="activePeriod" variant="neutral">{{ activePeriod.name }}</Badge>
      </div>

      <div class="p-3">
        <DataTable
          :headers="headers"
          :items="rows"
          :loading="loading"
          empty-text="Belum ada non karyawan aktif di buku ini"
        >
          <template #item.name="{ item }">
            <div class="flex items-center gap-2">
              <span class="font-medium text-(--text-main)">{{ item.name }}</span>
              <Badge v-if="!item.has_record" variant="warning">Belum dicatat</Badge>
              <Badge v-else-if="!item.is_active" variant="neutral">Nonaktif</Badge>
            </div>
            <div class="text-xs text-(--text-muted) flex items-center gap-1.5 whitespace-nowrap">
              {{ item.code }}
              <span class="px-1 py-0.5 rounded bg-(--bg-elevated) font-mono text-[10px]">{{ item.ptkp_status }}</span>
              <i v-if="!item.has_npwp" class="bx bx-id-card text-(--danger)" title="Tanpa NPWP"></i>
            </div>
          </template>

          <template #item.category_label="{ item }">
            <Badge :variant="methodVariant(item.calc_method)">{{ item.category_label }}</Badge>
            <div class="text-[11px] text-(--text-muted) mt-0.5">{{ item.calc_method_label }}</div>
          </template>

          <template #item.gross_income="{ value }">{{ fmtShort(value) }}</template>
          <template #item.dpp="{ value }">{{ fmtShort(value) }}</template>
          <template #item.tax_rate="{ value }">{{ Number(value || 0).toFixed(2) }}%</template>
          <template #item.pph_amount="{ item }">{{ item.has_record ? fmtShort(item.pph_amount) : '—' }}</template>

          <template #item.is_dtp="{ item }">
            <Badge v-if="item.has_record && item.is_dtp" variant="success">DTP</Badge>
            <span v-else class="text-(--text-muted)">—</span>
          </template>

          <template #item.pph_deducted="{ item }">{{ item.has_record ? fmtShort(item.pph_deducted) : '—' }}</template>
          <template #item.net_income="{ item }">{{ item.has_record ? fmtShort(item.net_income) : '—' }}</template>

          <template #item.actions="{ item }">
            <div class="flex items-center justify-end gap-1">
              <button
                v-if="canCreate && !item.has_record"
                class="ui-row-action ui-row-action-primary"
                title="Catat penghasilan"
                @click="openCreate(item)"
              >
                <i class="bx bx-plus text-lg"></i>
              </button>
              <button
                v-if="canUpdate && item.has_record"
                class="ui-row-action ui-row-action-primary"
                title="Ubah"
                @click="openEdit(item)"
              >
                <i class="bx bx-pencil text-lg"></i>
              </button>
            </div>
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
          </tbody>
        </table>
      </div>
    </BaseCard>

    <BaseModal
      :show="showForm"
      :title="editing ? 'Ubah Penghasilan' : 'Catat Penghasilan'"
      @close="showForm = false"
    >
      <div class="space-y-4">
        <SelectInput
          v-model="form.non_employee_id"
          label="Penerima"
          required
          :options="employeeOptions"
          placeholder="Pilih penerima"
          :disabled="!!editing"
          :error="errors.non_employee_id"
        />

        <div v-if="selectedEmployee" class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3 text-xs">
          <p class="font-medium text-(--text-main)">{{ selectedEmployee.name }} · {{ selectedEmployee.code }}</p>
          <p class="text-(--text-muted) mt-0.5">
            {{ selectedEmployee.category_label }}
            <template v-if="selectedEmployee.ptkp_status"> · PTKP {{ selectedEmployee.ptkp_status }}</template>
            · {{ selectedEmployee.has_npwp ? 'punya NPWP' : 'tanpa NPWP' }}
          </p>
        </div>

        <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
          <TextInput v-model="form.honorarium" type="number" label="Honorarium / fee" :error="errors.honorarium" />
          <TextInput v-model="form.tunjangan" type="number" label="Tunjangan" :error="errors.tunjangan" />
          <TextInput v-model="form.lain_lain" type="number" label="Lain-lain" :error="errors.lain_lain" />
        </div>

        <TextInput
          v-if="needsDays"
          v-model="form.hari_kerja"
          type="number"
          label="Hari kerja"
          helper="Wajib untuk metode TER Harian: bruto dibagi hari kerja, lalu tarif harian dikenakan per hari."
          :error="errors.hari_kerja"
        />

        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <TextInput v-model="form.payment_date" type="date" label="Tanggal bayar" :error="errors.payment_date" />
          <TextInput v-model="form.reference_no" label="No. referensi" placeholder="Kuitansi / invoice" :error="errors.reference_no" />
        </div>

        <div>
          <label class="ui-label">Catatan</label>
          <textarea v-model="form.notes" class="ui-textarea w-full" rows="2"></textarea>
        </div>

        <label class="flex items-start gap-2 rounded-md border border-(--border-soft) p-3">
          <input v-model="form.is_dtp" type="checkbox" class="ui-checkbox mt-0.5" />
          <span class="text-sm text-(--text-main)">
            PPh ditanggung pemerintah (DTP)
            <span class="block text-xs text-(--text-muted)">
              Pajak tetap tercatat &amp; dilaporkan, tetapi tidak dipotong dari penerima.
            </span>
          </span>
        </label>

        <div v-if="preview" class="rounded-md border border-(--primary)/40 bg-(--primary-soft) p-3">
          <p class="text-xs font-semibold text-(--text-main) mb-1">Hasil perhitungan server</p>
          <div class="grid grid-cols-2 gap-x-4 gap-y-1 text-xs text-(--text-main) md:grid-cols-3">
            <span>Bruto</span><span class="text-right font-medium">{{ fmtFull(preview.gross_income) }}</span>
            <span>DPP ({{ Number(preview.dpp_percent || 0).toFixed(0) }}%)</span><span class="text-right">{{ fmtFull(preview.dpp) }}</span>
            <span>Tarif</span><span class="text-right">{{ Number(preview.tax_rate || 0).toFixed(2) }}%</span>
            <span>PPh</span><span class="text-right font-semibold">{{ fmtFull(preview.pph_amount) }}</span>
            <span>Dipotong</span><span class="text-right">{{ fmtFull(preview.pph_deducted) }}</span>
            <span>Netto</span><span class="text-right">{{ fmtFull(preview.net_income) }}</span>
          </div>
        </div>
      </div>

      <template #footer>
        <div class="flex w-full items-center justify-between gap-2">
          <BaseButton v-if="editing" variant="danger" size="sm" @click="destroy">Hapus baris</BaseButton>
          <span v-else></span>
          <div class="flex items-center gap-2">
            <BaseButton variant="ghost" :loading="previewing" :disabled="!form.non_employee_id" @click="runPreview">
              Hitung pratinjau
            </BaseButton>
            <BaseButton variant="secondary" @click="showForm = false">Batal</BaseButton>
            <BaseButton variant="primary" :loading="saving" @click="save">
              {{ editing ? 'Simpan perubahan' : 'Simpan' }}
            </BaseButton>
          </div>
        </div>
      </template>
    </BaseModal>
  </div>
</template>
