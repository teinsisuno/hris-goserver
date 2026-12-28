<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useDate } from '../../../../../composables/useDate'
import { useCurrency } from '../../../../../composables/useCurrency'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import BankImportModal from './BankImportModal.vue'

/**
 * Tab **Kompensasi** — uang kompensasi PKWT per kontrak (keputusan K4/K8).
 *
 * Endpoint-nya baru (Core): sebelumnya hanya ada di sisi Supervisor dan itupun
 * membaca kolom yang sudah dipindah, jadi halaman Admin memanggil endpoint hantu.
 * Di sini yang ditampilkan adalah **status bayar** tiap kontrak karyawan ini:
 * nominal (rumus L1), potongan, dan tanggal bayar.
 *
 * Aksi tulisnya dua, bukan CRUD bebas: **Tandai Dibayar** dan **Batalkan**.
 * Baris kompensasi lahir dari pembayaran — tidak ada "tambah kompensasi" tanpa
 * kontrak, sebab satu kontrak hanya punya satu catatan (indeks unik).
 */
const props = defineProps({
  employeeId: { type: [Number, String], required: true },
})

const emit = defineEmits(['bank-updated'])

const { get, patch } = useApi()
const { format: formatDate } = useDate()
const { format: formatRupiah } = useCurrency()
const permission = usePermissionStore()
const notification = useNotificationStore()

const items = ref([])
const loading = ref(true)
const busyId = ref(null)
const showBankImport = ref(false)

const canManage = computed(() => permission.canUpdate('employee_compensations'))

const paidCount = computed(() => items.value.filter((row) => row.is_compensation_paid).length)

const headers = [
  { key: 'contract_number', label: 'No. Kontrak' },
  { key: 'period', label: 'Periode Kontrak' },
  { key: 'duration_months', label: 'Durasi', align: 'right' },
  { key: 'nominal', label: 'Nominal', align: 'right' },
  { key: 'potongan', label: 'Potongan', align: 'right' },
  { key: 'status', label: 'Status', align: 'right' },
]

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/compensations`)
    items.value = res.data || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

async function markPaid(row) {
  busyId.value = row.id

  try {
    const res = await patch(`/api/v1/employees/compensation/${row.id}/mark-paid`, {})
    notification.success(res.message || 'Kompensasi ditandai dibayar.')
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menandai kompensasi.')
  } finally {
    busyId.value = null
  }
}

async function markUnpaid(row) {
  busyId.value = row.id

  try {
    const res = await patch(`/api/v1/employees/compensation/${row.id}/mark-unpaid`, {})
    notification.success(res.message || 'Status kompensasi dikembalikan.')
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal membatalkan pembayaran kompensasi.')
  } finally {
    busyId.value = null
  }
}

async function onBankImported() {
  await fetchItems()
  emit('bank-updated')
}

onMounted(fetchItems)

defineExpose({ refresh: fetchItems })
</script>

<template>
  <BaseCard padding="p-0">
    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <div>
        <h2 class="text-sm font-semibold text-(--text-main)">Kompensasi PKWT</h2>
        <p class="text-xs text-(--text-muted)">
          {{ paidCount }} dari {{ items.length }} kontrak sudah dibayar
        </p>
      </div>

      <BaseButton
        v-if="canManage"
        variant="secondary"
        size="sm"
        @click="showBankImport = true"
      >
        <template #icon-left><i class="bx bx-upload text-base"></i></template>
        Upload Data Bank
      </BaseButton>
    </div>

    <p v-if="!canManage" class="p-3 text-sm text-(--text-muted) border-b border-(--border-soft)">
      Anda hanya dapat melihat status kompensasi — penandaan bayar memerlukan izin
      <strong class="text-(--text-main)">manage compensations</strong>.
    </p>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada kontrak untuk karyawan ini."
    >
      <template #item.contract_number="{ item }">
        <div>
          <p class="text-sm font-medium text-(--text-main)">{{ item.contract_number }}</p>
          <p class="text-xs text-(--text-muted)">{{ item.contract_type_label || '—' }}</p>
        </div>
      </template>

      <template #item.period="{ item }">
        {{ formatDate(item.start_date) }} – {{ item.end_date ? formatDate(item.end_date) : 'tanpa batas' }}
      </template>

      <template #item.duration_months="{ item }">
        {{ item.duration_months ? `${item.duration_months} bln` : '—' }}
      </template>

      <template #item.nominal="{ item }">
        {{ formatRupiah(item.amount ?? item.nominal) }}
      </template>

      <template #item.potongan="{ item }">
        {{ formatRupiah(item.potongan) }}
      </template>

      <template #item.status="{ item }">
        <div class="flex items-center justify-end gap-2">
          <div class="text-right">
            <Badge :variant="!item.is_compensable ? 'neutral' : (item.is_compensation_paid ? 'success' : 'warning')">
              {{ !item.is_compensable ? 'Tidak berlaku' : (item.is_compensation_paid ? 'Dibayar' : 'Belum dibayar') }}
            </Badge>
            <p v-if="item.is_compensation_paid" class="text-xs text-(--text-muted) mt-1">
              {{ formatDate(item.compensation_paid_at) }}
            </p>
          </div>

          <button
            v-if="canManage && item.is_compensable && !item.is_compensation_paid"
            class="ui-row-action ui-row-action-primary"
            title="Tandai sudah dibayar"
            :disabled="busyId === item.id"
            @click.stop="markPaid(item)"
          >
            <i class="bx bx-check text-lg"></i>
          </button>

          <button
            v-if="canManage && item.is_compensable && item.is_compensation_paid"
            class="ui-row-action ui-row-action-danger"
            title="Batalkan pembayaran"
            :disabled="busyId === item.id"
            @click.stop="markUnpaid(item)"
          >
            <i class="bx bx-undo text-lg"></i>
          </button>
        </div>
      </template>
    </DataTable>

    <BankImportModal
      :show="showBankImport"
      @close="showBankImport = false"
      @imported="onBankImported"
    />
  </BaseCard>
</template>
