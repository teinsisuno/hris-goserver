<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useCurrency } from '../../../../../composables/useCurrency'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import SalaryFormModal from '../../GajiKaryawan/Components/SalaryFormModal.vue'

/**
 * Tab **Gaji** — riwayat nilai gaji + CRUD (keputusan K6 & K8, menggantikan E13).
 *
 * Isinya **riwayat gaji** (`employee_salaries`, bertanggal efektif), bukan hak
 * komponen per periode: satu baris = satu perubahan nilai, dan yang bertanda
 * "Berlaku" dipakai perhitungan hari ini. Hak komponennya tetap diatur di
 * Pengelolaan Gaji.
 *
 * Formulirnya memakai ulang `GajiKaryawan/Components/SalaryFormModal.vue` — bukan
 * komponen baru — supaya aturan "sel kosong = warisi record sebelumnya" dan
 * penandaan "belum menjadi hak" tetap satu tempat.
 */
const props = defineProps({
  employeeId: { type: [Number, String], required: true },
  employee: { type: Object, default: null },
})

const { get, put, post, destroy } = useApi()
const { format: formatRupiah } = useCurrency()
const permission = usePermissionStore()
const notification = useNotificationStore()

const items = ref([])
const columns = ref([])
const changeTypes = ref([])
const entitlements = ref([])
const period = ref(null)
const loading = ref(true)

const showForm = ref(false)
const editing = ref(null)
const saving = ref(false)
const formErrors = ref({})
const deleteTarget = ref(null)
const deleting = ref(false)

const canEdit = computed(() => permission.canUpdate('employee_salaries'))

const latest = computed(() => items.value.find((row) => row.is_latest) || null)

/** Nilai record terbaru, hanya untuk kolom yang punya komponen konektor. */
const latestValues = computed(() =>
  columns.value
    .map((column) => ({
      slot: column.slot,
      name: column.name,
      value: Number(latest.value?.nilai?.[column.slot] ?? 0),
      entitled: entitlements.value.includes(column.component_id),
    }))
    .filter((entry) => entry.value > 0 || !entry.entitled)
)

const headers = computed(() => [
  { key: 'effective_date', label: 'Tanggal Efektif' },
  { key: 'change_type_label', label: 'Tipe' },
  ...columns.value.map((column) => ({ key: `nilai.${column.slot}`, label: column.name, align: 'right' })),
  { key: 'total', label: 'Total', align: 'right' },
  { key: 'is_latest', label: 'Status', align: 'right', sortable: false },
  { key: 'aksi', label: '', align: 'right', sortable: false, width: '90px' },
])

/**
 * Record yang berlaku sebelum record yang sedang diubah (atau sebelum record
 * terbaru saat menambah) — sumber nilai warisan di form.
 */
const previousRecord = computed(() => {
  const before = editing.value?.effective_date

  if (!before) return latest.value

  return items.value.find((row) => row.effective_date < before) || null
})

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/salary-records`)
    items.value = res.data || []
    columns.value = res.columns || []
    entitlements.value = res.entitlements || []
    period.value = res.period || null
  } catch {
    items.value = []
    columns.value = []
  } finally {
    loading.value = false
  }
}

async function loadChangeTypes() {
  try {
    const res = await get('/api/v1/employees/salary-records/catalog')
    changeTypes.value = res.change_types || []
    if (!columns.value.length) columns.value = res.data || []
  } catch {
    changeTypes.value = []
  }
}

function openCreate() {
  editing.value = null
  formErrors.value = {}
  showForm.value = true
}

function openEdit(row) {
  editing.value = row
  formErrors.value = {}
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editing.value = null
}

async function submitForm(payload) {
  saving.value = true
  formErrors.value = {}

  try {
    const res = editing.value
      ? await put(`/api/v1/employees/salary-records/${editing.value.id}`, payload)
      : await post('/api/v1/employees/salary-records', {
          ...payload,
          employee_id: Number(props.employeeId),
        })

    closeForm()
    notification.success(res.message || 'Gaji disimpan.')
    await fetchItems()
  } catch (e) {
    if (e.response?.status === 422) {
      formErrors.value = e.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(e.message || 'Gagal menyimpan gaji.')
    }
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  if (!deleteTarget.value) return

  deleting.value = true

  try {
    await destroy(`/api/v1/employees/salary-records/${deleteTarget.value.id}`)
    notification.success('Record gaji dihapus.')
    deleteTarget.value = null
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menghapus record gaji.')
  } finally {
    deleting.value = false
  }
}

onMounted(async () => {
  await loadChangeTypes()
  await fetchItems()
})

defineExpose({ refresh: fetchItems })
</script>

<template>
  <BaseCard padding="p-0">
    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <div>
        <h2 class="text-sm font-semibold text-(--text-main)">Gaji</h2>
        <p class="text-xs text-(--text-muted)">
          <template v-if="period">Hak periode {{ period.name }} · </template>
          {{ items.length }} record
        </p>
      </div>

      <BaseButton v-if="canEdit" variant="primary" size="sm" @click="openCreate">
        <template #icon-left><i class="bx bx-plus text-base"></i></template>
        Tambah
      </BaseButton>
    </div>

    <div
      v-if="latestValues.length"
      class="grid grid-cols-2 md:grid-cols-4 gap-4 p-3 border-b border-(--border-soft)"
    >
      <div v-for="entry in latestValues" :key="entry.slot">
        <p class="text-xs text-(--text-muted)">{{ entry.name }}</p>
        <p class="text-sm font-semibold text-(--text-main)">{{ formatRupiah(entry.value) }}</p>
        <p v-if="!entry.entitled" class="text-[11px] text-(--warning)">
          Belum menjadi hak
        </p>
      </div>
      <div>
        <p class="text-xs text-(--text-muted)">Total</p>
        <p class="text-sm font-semibold text-(--text-main)">{{ formatRupiah(latest?.total) }}</p>
      </div>
    </div>

    <p v-else-if="!loading" class="p-3 text-sm text-(--text-muted) border-b border-(--border-soft)">
      Belum ada nilai gaji untuk karyawan ini. Nilainya ditulis di halaman
      <strong class="text-(--text-main)">Gaji Karyawan</strong>; komponen yang menjadi haknya
      diatur di <strong class="text-(--text-main)">Pengelolaan Gaji</strong>.
    </p>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada riwayat gaji."
    >
      <!-- Satu slot per kolom komponen. Namanya dinamis karena jumlah komponen
           datang dari katalog — `DataTable` membaca `item[key]` datar, jadi
           `nilai.gaji_pokok` harus dilayani slot, bukan lookup bersarang. -->
      <template
        v-for="column in columns"
        :key="column.slot"
        #[`item.nilai.${column.slot}`]="{ item }"
      >
        {{ formatRupiah(item.nilai?.[column.slot] ?? 0) }}
      </template>

      <template #item.change_type_label="{ item }">
        <Badge :variant="item.change_type_warna || 'neutral'">
          {{ item.change_type_label || '—' }}
        </Badge>
      </template>

      <template #item.total="{ item }">
        <span class="font-semibold">{{ formatRupiah(item.total) }}</span>
      </template>

      <template #item.is_latest="{ item }">
        <div class="flex items-center justify-end gap-2">
          <Badge :variant="item.is_latest ? 'success' : 'neutral'">
            {{ item.is_latest ? 'Berlaku' : 'Riwayat' }}
          </Badge>

          <button
            v-if="canEdit"
            class="ui-row-action ui-row-action-primary"
            title="Ubah record gaji"
            @click.stop="openEdit(item)"
          >
            <i class="bx bx-edit-alt text-lg"></i>
          </button>

          <button
            v-if="canEdit"
            class="ui-row-action ui-row-action-danger"
            title="Hapus record gaji"
            @click.stop="deleteTarget = item"
          >
            <i class="bx bx-trash text-lg"></i>
          </button>
        </div>
      </template>
    </DataTable>

    <SalaryFormModal
      :show="showForm"
      :record="editing"
      :employee="employee"
      :columns="columns"
      :change-types="changeTypes"
      :previous="previousRecord"
      :saving="saving"
      :errors="formErrors"
      @close="closeForm"
      @submit="submitForm"
    />

    <ConfirmDialog
      :show="!!deleteTarget"
      title="Hapus Record Gaji"
      :message="`Hapus record gaji bertanggal efektif ${deleteTarget?.effective_date ?? ''}? Perhitungan periode yang memakai record ini akan berubah.`"
      confirm-text="Hapus"
      variant="danger"
      :loading="deleting"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </BaseCard>
</template>
