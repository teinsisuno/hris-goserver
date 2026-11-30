<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useDate } from '../../../../../composables/useDate'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import ContractForm from '../../Contracts/Form.vue'

/**
 * Tab **Kontrak** — riwayat kontrak + CRUD (keputusan K7 & K8, menggantikan E13).
 *
 * Formulirnya **bukan komponen baru**: `Contracts/Form.vue` dipakai ulang di dalam
 * modal, supaya aturan yang sudah ada tetap satu tempat — terutama bahwa jenis
 * perjanjian dimiliki riwayat kerja, dan perpanjangan tidak boleh memindahkannya
 * dari sini (itu pergerakan karyawan).
 *
 * Izin mengikuti endpoint, bukan halaman: tombol Tambah hanya muncul dengan
 * `create employee contracts`, Edit dengan `edit employee contracts`, Hapus dengan
 * `delete employee contracts` (dokumen 00 S5).
 */
const props = defineProps({
  employeeId: { type: [Number, String], required: true },
  // Payload Detail Karyawan — dipakai form untuk tahu jenis kontrak yang diwarisi.
  employee: { type: Object, default: null },
})

const { get, destroy } = useApi()
const { format: formatDate } = useDate()
const permission = usePermissionStore()
const notification = useNotificationStore()

const items = ref([])
const loading = ref(true)

const showForm = ref(false)
const editing = ref(null)
const deleteTarget = ref(null)
const deleting = ref(false)

const canCreate = computed(() => permission.can('create employee contracts'))
const canEdit = computed(() => permission.can('edit employee contracts'))
const canDelete = computed(() => permission.can('delete employee contracts'))

const headers = [
  { key: 'contract_number', label: 'No. Kontrak' },
  { key: 'contract_type_label', label: 'Tipe' },
  { key: 'start_date', label: 'Mulai' },
  { key: 'end_date', label: 'Berakhir' },
  { key: 'status', label: 'Status', align: 'right' },
]

/**
 * Bentuk karyawan yang dibaca `Contracts/Form.vue`: `id` untuk endpoint,
 * `contract_type` untuk jenis warisan, dan `latest_contract` untuk membedakan
 * kontrak pertama dari perpanjangan.
 */
const formEmployee = computed(() => ({
  id: props.employeeId,
  name: props.employee?.name,
  // Jenis dibaca dari riwayat kerja terbaru (`GET /employees/{id}` menyediakan
  // `contract_type`; `placement` hanya ada bila periodenya masih berjalan).
  contract_type: props.employee?.contract_type ?? props.employee?.placement?.contract_type ?? null,
  latest_contract: items.value.find((item) => item.is_latest) ?? null,
}))

/**
 * Badge status membaca kolom `status` kontrak (`active`, `expired`, …), bukan
 * `is_latest`. `is_latest` hanya menandai kontrak terakhir, sehingga kontrak
 * yang sudah berakhir pun tampil "Berlaku" — itu yang menyesatkan.
 */
function contractStatusLabel(item) {
  if (item.status_label) return item.status_label
  if (item.days_left !== null && item.days_left !== undefined && item.days_left < 0) return 'Berakhir'
  return item.is_latest ? 'Berlaku' : 'Riwayat'
}

function contractStatusVariant(item) {
  if (item.status_warna) return item.status_warna
  if (item.days_left !== null && item.days_left !== undefined && item.days_left < 0) return 'danger'
  return item.is_latest ? 'success' : 'neutral'
}

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/contracts`)
    items.value = res.data || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editing.value = null
  showForm.value = true
}

function openEdit(item) {
  editing.value = item
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editing.value = null
}

/** Muat ulang **tab ini saja** — bukan seluruh halaman Detail. */
async function onSaved() {
  closeForm()
  await fetchItems()
}

async function confirmDelete() {
  if (!deleteTarget.value) return

  deleting.value = true

  try {
    await destroy(`/api/v1/employees/${props.employeeId}/contracts/${deleteTarget.value.id}`)
    notification.success('Kontrak dihapus.')
    deleteTarget.value = null
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menghapus kontrak.')
  } finally {
    deleting.value = false
  }
}

onMounted(fetchItems)

defineExpose({ refresh: fetchItems })
</script>

<template>
  <BaseCard padding="p-0">
    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <div>
        <h2 class="text-sm font-semibold text-(--text-main)">Riwayat Kontrak</h2>
        <p class="text-xs text-(--text-muted)">{{ items.length }} kontrak</p>
      </div>

      <BaseButton v-if="canCreate" variant="primary" size="sm" @click="openCreate">
        <template #icon-left><i class="bx bx-plus text-base"></i></template>
        Tambah
      </BaseButton>
    </div>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada data kontrak."
    >
      <template #item.contract_type_label="{ item }">
        <Badge :variant="item.contract_type_warna || 'neutral'">{{ item.contract_type_label }}</Badge>
      </template>

      <template #item.start_date="{ item }">
        {{ formatDate(item.start_date) }}
      </template>

      <template #item.end_date="{ item }">
        <span v-if="item.end_date">{{ formatDate(item.end_date) }}</span>
        <span v-else class="text-(--text-muted)">Tanpa batas</span>
      </template>

      <template #item.status="{ item }">
        <div class="flex items-center justify-end gap-2">
          <span
            v-if="item.days_left !== null && item.days_left !== undefined && item.days_left >= 0 && item.days_left <= 90"
            class="text-xs text-(--warning)"
          >
            {{ item.days_left }} hari lagi
          </span>
          <Badge :variant="contractStatusVariant(item)">
            {{ contractStatusLabel(item) }}
          </Badge>

          <button
            v-if="canEdit"
            class="ui-row-action ui-row-action-primary"
            title="Ubah kontrak"
            @click.stop="openEdit(item)"
          >
            <i class="bx bx-edit-alt text-lg"></i>
          </button>

          <button
            v-if="canDelete"
            class="ui-row-action ui-row-action-danger"
            title="Hapus kontrak"
            @click.stop="deleteTarget = item"
          >
            <i class="bx bx-trash text-lg"></i>
          </button>
        </div>
      </template>
    </DataTable>

    <BaseModal
      :show="showForm"
      :title="editing ? 'Ubah Kontrak' : 'Tambah Kontrak'"
      size="lg"
      :closeable="true"
      @close="closeForm"
    >
      <ContractForm
        v-if="showForm"
        :contract="editing"
        :employee="formEmployee"
        :has-contract-history="items.length > 0"
        @success="onSaved"
        @cancel="closeForm"
      />
    </BaseModal>

    <ConfirmDialog
      :show="!!deleteTarget"
      title="Hapus Kontrak"
      :message="`Hapus kontrak ${deleteTarget?.contract_number ?? ''}? Riwayat kontrak ini tidak lagi tampil di tab Kontrak.`"
      confirm-text="Hapus"
      variant="danger"
      :loading="deleting"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </BaseCard>
</template>
