<script setup>
import { ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import Badge from '../../../../../Components/Badge.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import ContractForm from '../Form.vue'

/**
 * Modal **Kelola** — riwayat kontrak satu karyawan, lengkap dengan tambah/ubah/hapus.
 *
 * Riwayatnya ditampilkan terbaru di atas supaya kontrak yang sedang berlaku langsung
 * terlihat. Tabelnya `<table class="ui-table">` mentah (bukan `DataTable`) karena
 * ini tabel rincian di dalam modal, bukan daftar data utama halaman — uistyle §4.5.5.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employee: { type: Object, default: null },
})

const emit = defineEmits(['close', 'changed'])

const { get, destroy } = useApi()
const notification = useNotificationStore()

const loading = ref(false)
const printing = ref(false)
const contracts = ref([])
const mode = ref('list') // list | form
const editing = ref(null)
const confirmTarget = ref(null)

async function load() {
  if (!props.employee) return

  loading.value = true
  try {
    const res = await get(`/api/v1/employees/${props.employee.id}/contracts`)
    contracts.value = res.data || []
  } catch {
    notification.addNotification('Gagal memuat riwayat kontrak.', 'error')
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.employee],
  ([show]) => {
    if (show) {
      mode.value = 'list'
      editing.value = null
      load()
    }
  },
  { immediate: true }
)

function openCreate() {
  editing.value = null
  mode.value = 'form'
}

function openEdit(contract) {
  editing.value = contract
  mode.value = 'form'
}

async function afterSave() {
  mode.value = 'list'
  editing.value = null
  await load()
  emit('changed')
}

async function confirmDelete() {
  const target = confirmTarget.value
  confirmTarget.value = null

  try {
    await destroy(`/api/v1/employees/${props.employee.id}/contracts/${target.id}`)
    notification.addNotification('Kontrak dihapus.', 'success')
    await load()
    emit('changed')
  } catch (e) {
    notification.addNotification(e.response?.data?.message || 'Gagal menghapus kontrak.', 'error')
  }
}

function badgeVariant(contract) {
  if (contract.days_left === null || contract.days_left === undefined) return 'neutral'
  if (contract.days_left < 0) return 'danger'
  if (contract.days_left <= 15) return 'warning'
  return 'success'
}

/**
 * Cetak **Perjanjian Kerja** satu kontrak.
 *
 * Endpoint mengembalikan HTML utuh (bukan JSON), jadi diambil lewat `fetch`
 * mentah lalu ditulis ke jendela baru — pola yang sama dengan cetak Form Cuti.
 * Jendela itulah yang memanggil `window.print()` begitu dokumennya selesai
 * dimuat, sehingga HR melihat pratinjaunya lebih dulu sebelum menekan Cetak.
 */
async function printContract(contract) {
  if (!props.employee || printing.value) return

  printing.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(
      `/api/v1/employees/${props.employee.id}/contracts/${contract.id}/print`,
      { headers: token ? { Authorization: `Bearer ${token}` } : {} }
    )

    if (!res.ok) throw new Error('Gagal memuat dokumen perjanjian kerja.')

    const html = await res.text()
    const win = window.open('', '_blank', 'width=900,height=700')

    if (!win) {
      notification.addNotification('Popup diblokir browser. Izinkan popup untuk mencetak.', 'error')
      return
    }

    win.document.write(html)
    win.document.close()
  } catch (e) {
    notification.addNotification(e.message || 'Gagal mencetak perjanjian kerja.', 'error')
  } finally {
    printing.value = false
  }
}
</script>

<template>
  <BaseModal
    :show="show"
    size="xl"
    :title="mode === 'form' ? (editing ? 'Ubah Kontrak' : 'Tambah Kontrak') : 'Riwayat Kontrak'"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <!-- Identitas karyawan supaya jelas kontrak siapa yang sedang dikelola -->
      <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
        <p class="text-sm font-semibold text-(--text-main)">{{ employee?.name }}</p>
        <p class="text-xs text-(--text-muted)">
          {{ employee?.nip || employee?.employee_code }} ·
          {{ employee?.department?.name || 'Tanpa bagian' }} ·
          <Badge :variant="employee?.contract_type_warna || 'neutral'">
            {{ employee?.contract_type_label || '—' }}
          </Badge>
        </p>
      </div>

      <ContractForm
        v-if="mode === 'form'"
        :contract="editing"
        :employee="employee"
        :has-contract-history="contracts.length > 0"
        @success="afterSave"
        @cancel="mode = 'list'"
      />

      <template v-else>
        <div class="flex items-center justify-between gap-3">
          <p class="text-sm text-(--text-muted)">
            {{ contracts.length }} kontrak tercatat
          </p>
          <BaseButton size="sm" variant="primary" @click="openCreate">
            <template #icon-left><i class="bx bx-plus"></i></template>
            Tambah Kontrak
          </BaseButton>
        </div>

        <div v-if="loading" class="ui-empty">
          <div class="ui-spinner"></div>
          <p>Memuat riwayat kontrak…</p>
        </div>

        <div v-else-if="!contracts.length" class="ui-empty">
          <i class="bx bx-file-blank"></i>
          <p>Belum ada kontrak untuk karyawan ini</p>
        </div>

        <div v-else class="overflow-x-auto rounded-md border border-(--border-soft)">
          <table class="ui-table">
            <thead>
              <tr>
                <th>No. Kontrak</th>
                <th>Tipe</th>
                <th>Mulai</th>
                <th>Berakhir</th>
                <th>Sisa</th>
                <th>Status Kontrak</th>
                <th class="text-right">Aksi</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="contract in contracts" :key="contract.id">
                <td>
                  <span class="font-medium text-(--text-main)">{{ contract.contract_number }}</span>
                  <Badge v-if="contract.is_latest" variant="primary" class="ms-2">Berlaku</Badge>
                </td>
                <td>{{ contract.contract_type_label }}</td>
                <td>{{ contract.start_date || '—' }}</td>
                <td>{{ contract.end_date || 'Tanpa batas' }}</td>
                <td>
                  <Badge v-if="contract.end_date" :variant="badgeVariant(contract)">
                    {{ contract.days_left }} hari
                  </Badge>
                  <span v-else class="text-(--text-soft)">—</span>
                </td>
                <td>
                  <Badge :variant="contract.status_warna || 'neutral'">
                    {{ contract.status_label || '—' }}
                  </Badge>
                </td>
                <td>
                  <div class="flex items-center justify-end gap-1">
                    <button
                      class="ui-row-action"
                      title="Cetak perjanjian kerja"
                      :disabled="printing"
                      @click="printContract(contract)"
                    >
                      <i class="bx bx-printer"></i>
                    </button>
                    <button
                      class="ui-row-action ui-row-action-primary"
                      title="Ubah"
                      @click="openEdit(contract)"
                    >
                      <i class="bx bx-pencil"></i>
                    </button>
                    <button
                      class="ui-row-action ui-row-action-danger"
                      title="Hapus"
                      @click="confirmTarget = contract"
                    >
                      <i class="bx bx-trash"></i>
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>
  </BaseModal>

  <ConfirmDialog
    :show="!!confirmTarget"
    title="Hapus Kontrak"
    :message="`Hapus kontrak ${confirmTarget?.contract_number}? Kontrak sebelumnya akan diangkat kembali menjadi kontrak yang berlaku.`"
    @confirm="confirmDelete"
    @cancel="confirmTarget = null"
  />
</template>
