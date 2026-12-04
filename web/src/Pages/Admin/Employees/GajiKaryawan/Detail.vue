<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useCurrency } from '../../../../composables/useCurrency'
import { usePermissionStore } from '../../../../Stores/permission'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Badge from '../../../../Components/Badge.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import SalaryFormModal from './Components/SalaryFormModal.vue'
import { IconArrowLeft, IconPencil, IconPlus, IconTrash } from '../../../../Components/Icons/index.js'

/**
 * Halaman **Detail Gaji Karyawan** — riwayat lengkap satu karyawan.
 *
 * Isinya dua hal yang berbeda dan sengaja dipisah:
 *   - **Riwayat nilai** (tabel): satu baris per perubahan, berlaku menurut
 *     tanggal efektif. Yang bertanda "Berlaku" dipakai perhitungan hari ini;
 *     baris lama tetap tersimpan supaya periode lampau bisa dibuka ulang.
 *   - **Hak periode berjalan** (panel kanan): komponen apa yang karyawan ini
 *     terima. Hak diatur di Pengelolaan Gaji, bukan di sini — tapi ditampilkan
 *     karena nilai untuk komponen yang tidak berhak tidak ikut dihitung.
 *
 * Record lama boleh diubah dan dihapus (permintaan pemilik produk 3 Okt 2026).
 * Setiap tulis menghitung ulang `is_latest` di server.
 */
const route = useRoute()
const router = useRouter()
const api = useApi()
const notification = useNotification()
const { format: formatRupiah } = useCurrency()
const permission = usePermissionStore()

const employeeId = route.params.id

const loading = ref(false)
const records = ref([])
const columns = ref([])
const changeTypes = ref([])
const entitlements = ref([])
const period = ref(null)
const employee = ref(null)

const showForm = ref(false)
const editing = ref(null)
const saving = ref(false)
const formErrors = ref({})
const deleteTarget = ref(null)
const deleting = ref(false)

const canEdit = computed(() => permission.canUpdate('employee_salaries'))

const latest = computed(() => records.value.find((record) => record.is_latest) || null)

/** Kolom hak: komponen konektor beserta status haknya di periode berjalan. */
const entitlementRows = computed(() =>
  columns.value.map((column) => ({
    ...column,
    entitled: entitlements.value.includes(column.component_id),
    value: Number(latest.value?.nilai?.[column.slot] ?? 0),
  }))
)

const headers = computed(() => [
  { key: 'effective_date', label: 'Tanggal Efektif' },
  { key: 'change_type_label', label: 'Tipe' },
  ...columns.value.map((column) => ({
    key: `nilai.${column.slot}`,
    label: column.name,
    align: 'right',
  })),
  { key: 'total', label: 'Total', align: 'right' },
  { key: 'is_latest', label: 'Status', align: 'right', sortable: false },
  { key: 'aksi', label: '', align: 'right', sortable: false, width: '100px' },
])

/**
 * Record yang berlaku sebelum record yang sedang diubah (atau sebelum record
 * terbaru, saat menambah) — dipakai form untuk menampilkan nilai warisan.
 */
const previousRecord = computed(() => {
  const before = editing.value?.effective_date

  if (!before) return latest.value

  return records.value.find((record) => record.effective_date < before) || null
})

async function load() {
  loading.value = true

  try {
    const response = await api.get(`/api/v1/employees/${employeeId}/salary-records`)

    records.value = response.data || []
    columns.value = response.columns || []
    entitlements.value = response.entitlements || []
    period.value = response.period || null
    employee.value = response.employee || null
  } catch (error) {
    notification.error(error.message || 'Gagal memuat riwayat gaji.')
    records.value = []
  } finally {
    loading.value = false
  }
}

async function loadChangeTypes() {
  try {
    const response = await api.get('/api/v1/employees/salary-records/catalog')
    changeTypes.value = response.change_types || []

    if (!columns.value.length) columns.value = response.data || []
  } catch {
    changeTypes.value = []
  }
}

function openCreate() {
  editing.value = null
  formErrors.value = {}
  showForm.value = true
}

function openEdit(record) {
  editing.value = record
  formErrors.value = {}
  showForm.value = true
}

async function submitForm(payload) {
  saving.value = true
  formErrors.value = {}

  try {
    const response = editing.value
      ? await api.put(`/api/v1/employees/salary-records/${editing.value.id}`, payload)
      : await api.post('/api/v1/employees/salary-records', {
          ...payload,
          employee_id: Number(employeeId),
        })

    showForm.value = false
    notification.success(response.message || 'Gaji disimpan.')

    if (response.inherited?.length) {
      notification.info(
        `${response.inherited.length} kolom diwarisi dari record sebelumnya: `
          + response.inherited.join(', ')
      )
    }

    await load()
  } catch (error) {
    if (error.response?.status === 422) {
      formErrors.value = error.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(error.message || 'Gagal menyimpan gaji.')
    }
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  if (!deleteTarget.value) return

  deleting.value = true

  try {
    await api.destroy(`/api/v1/employees/salary-records/${deleteTarget.value.id}`)

    notification.success('Record gaji dihapus.')
    deleteTarget.value = null
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghapus record gaji.')
  } finally {
    deleting.value = false
  }
}

onMounted(async () => {
  await loadChangeTypes()
  await load()
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Riwayat Gaji</h1>
        <p class="ui-page-sub">
          <template v-if="employee">
            {{ employee.name }}
            <template v-if="employee.nip"> · {{ employee.nip }}</template>
            <template v-if="employee.work_base"> · {{ employee.work_base }}</template>
          </template>
          <template v-else>Riwayat perubahan gaji karyawan</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="router.push('/admin/employees/gaji-karyawan')">
          <template #icon-left><IconArrowLeft class="w-4 h-4" /></template>
          Kembali
        </BaseButton>

        <BaseButton v-if="canEdit" variant="primary" @click="openCreate">
          <template #icon-left><IconPlus class="w-4 h-4" /></template>
          Tambah Gaji
        </BaseButton>
      </div>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div class="lg:col-span-2">
        <BaseCard padding="p-0">
          <div class="flex items-center justify-between p-3 border-b border-(--border-soft)">
            <h2 class="text-sm font-semibold text-(--text-main)">Riwayat Perubahan</h2>
            <span class="text-xs text-(--text-muted)">{{ records.length }} record</span>
          </div>

          <DataTable
            :headers="headers"
            :items="records"
            :loading="loading"
            empty-text="Belum ada record gaji untuk karyawan ini."
          >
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
              <div class="flex justify-end">
                <Badge :variant="item.is_latest ? 'success' : 'neutral'">
                  {{ item.is_latest ? 'Berlaku' : 'Riwayat' }}
                </Badge>
              </div>
            </template>

            <template #item.aksi="{ item }">
              <div v-if="canEdit" class="flex items-center justify-end gap-1">
                <button
                  class="ui-row-action ui-row-action-primary"
                  title="Ubah"
                  @click="openEdit(item)"
                >
                  <IconPencil class="w-4 h-4" />
                </button>
                <button
                  class="ui-row-action ui-row-action-danger"
                  title="Hapus"
                  @click="deleteTarget = item"
                >
                  <IconTrash class="w-4 h-4" />
                </button>
              </div>
            </template>
          </DataTable>
        </BaseCard>
      </div>

      <div>
        <BaseCard padding="p-0">
          <div class="flex items-center justify-between p-3 border-b border-(--border-soft)">
            <h2 class="text-sm font-semibold text-(--text-main)">Hak Komponen</h2>
            <span v-if="period" class="text-xs text-(--text-muted)">{{ period.name }}</span>
          </div>

          <ul v-if="entitlementRows.length" class="divide-y divide-(--border-soft)">
            <li
              v-for="row in entitlementRows"
              :key="row.component_id"
              class="flex items-center justify-between gap-3 px-3 py-2"
            >
              <div>
                <p class="text-sm text-(--text-main)">{{ row.name }}</p>
                <p class="text-xs text-(--text-muted)">{{ formatRupiah(row.value) }}</p>
              </div>
              <Badge :variant="row.entitled ? 'success' : 'warning'">
                {{ row.entitled ? 'Berhak' : 'Belum' }}
              </Badge>
            </li>
          </ul>

          <p v-else class="p-3 text-sm text-(--text-muted)">
            Belum ada komponen konektor aktif di katalog.
          </p>

          <div class="p-3 border-t border-(--border-soft)">
            <p class="text-xs text-(--text-muted)">
              Hak ditentukan di halaman
              <RouterLink
                class="text-(--primary) hover:underline"
                to="/admin/employees/salaries"
              >
                Pengelolaan Gaji
              </RouterLink>.
              Nilai untuk komponen yang belum menjadi hak tidak ikut dihitung.
            </p>
          </div>
        </BaseCard>
      </div>
    </div>

    <SalaryFormModal
      :show="showForm"
      :record="editing"
      :employee="employee"
      :columns="columns"
      :change-types="changeTypes"
      :previous="previousRecord"
      :saving="saving"
      :errors="formErrors"
      @close="showForm = false"
      @submit="submitForm"
    />

    <ConfirmDialog
      :show="Boolean(deleteTarget)"
      title="Hapus Record Gaji"
      :message="`Record gaji bertanggal ${deleteTarget?.effective_date} akan dihapus. Nilai yang berlaku setelahnya tidak ikut berubah.`"
      confirm-text="Ya, Hapus"
      variant="danger"
      :loading="deleting"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </div>
</template>
