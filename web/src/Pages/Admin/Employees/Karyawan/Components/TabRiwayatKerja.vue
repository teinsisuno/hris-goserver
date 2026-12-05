<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useDate } from '../../../../../composables/useDate'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useAuthStore } from '../../../../../Stores/auth'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import StatusBadge from '../../../../../Components/StatusBadge.vue'
import ModalPergerakan from '../../PengelolaanKaryawan/Components/ModalPergerakan.vue'
import ModalKoreksiPeriode from './ModalKoreksiPeriode.vue'
import ModalRekrutmenBaru from './ModalRekrutmenBaru.vue'
import ModalPeriodeLampau from './ModalPeriodeLampau.vue'

/**
 * Tab **Riwayat Pekerjaan** — timeline penempatan karyawan (dokumen 04 E12).
 *
 * Inilah pengganti halaman "Riwayat Jabatan": jabatan dan bagian berjalan
 * dibaca dari periode kerja, bukan tabel riwayat tersendiri — supaya tidak ada
 * dua catatan mutasi yang isinya bisa berbeda.
 *
 * Sejak rancangan ulang Pengelolaan Karyawan (keputusan K3), tab ini juga tempat
 * **menambah dan mengoreksi** periode:
 *
 *   - **Rekrutmen Baru** = periode **pertama** untuk karyawan yang belum punya
 *     riwayat sama sekali (`change_reason = initial`). Tombolnya hanya tampil
 *     saat tabel kosong.
 *   - **Tambah** = 6 tombol pergerakan (`ModalPergerakan`). Bukan CRUD bebas:
 *     periode baru hanya lahir dari mesin masa kerja, supaya anti-tumpang-tindih
 *     dan pewarisan `tenure_start_date` tidak bisa dilewati.
 *   - **Koreksi** = `ModalKoreksiPeriode` — sejak 19 Nov 2026 menyunting
 *     **seluruh kolom** periode (penempatan, status, jenis kontrak, alasan,
 *     tanggal, acuan masa kerja, siklus payroll, grade, catatan).
 *   - **Hapus** = hanya periode terakhir yang belum dirujuk transaksi; server
 *     menyebut penghalangnya.
 *   - **Batalkan Pengakhiran** = kebalikannya: karyawan yang sudah resign/PHK
 *     dikembalikan menjadi **tidak resign** (periode terakhir dibuka lagi,
 *     pengakhiran dihapus lunak, karyawan aktif kembali). Tombol ini **hanya**
 *     ada di tab ini — permintaan pemilik produk 20 Okt 2026 — sebab di sinilah
 *     HR melihat periode mana yang tertutup pengakhiran.
 *
 * Kolom "Acuan Masa Kerja" (`tenure_start_date`) sengaja ditampilkan: dari situ
 * terlihat bahwa mutasi tidak memutus masa kerja, sedangkan rekrut ulang
 * memulainya dari nol — dan koreksi tidak boleh mengubahnya.
 */
const props = defineProps({
  employeeId: { type: [Number, String], required: true },
  // Payload Detail Karyawan — dibutuhkan modal pergerakan (status & jenis kontrak berjalan).
  employee: { type: Object, default: null },
})

const emit = defineEmits(['termination-cancelled'])

const { get, patch, destroy } = useApi()
const { format: formatDate } = useDate()
const permission = usePermissionStore()
const notification = useNotificationStore()

const items = ref([])
const loading = ref(true)

const modal = ref({ kind: null, action: null, period: null })
const deleteTarget = ref(null)
const deleting = ref(false)
const togglingId = ref(null)

// Pengakhiran yang masih berlaku — dibaca terpisah dari riwayat periode karena
// izinnya berbeda (`view employee movements` vs `manage employee movements`).
const terminations = ref([])
const cancelTarget = ref(null)
const cancelling = ref(false)

const auth = useAuthStore()
const canMove = computed(() => permission.canCreate('employee_movements'))
const canViewTerminations = computed(() => permission.canView('employee_movements'))
// Membatalkan pengakhiran adalah Update, bukan Create.
const canTerminate = computed(() => permission.canUpdate('employee_movements'))
// CRUD manual (rekrutmen, periode lampau, koreksi, hapus, switch periode)
// adalah jalur perbaikan superadmin — tombol pergerakan tetap milik HR.
const canManual = computed(() => auth.isSuperadmin)

/** Hanya satu periode boleh aktif — server menolak menyalakan yang kedua. */
const activeRow = computed(() => items.value.find((row) => row.periode_aktif) ?? null)

function switchDisabled(item) {
  if (!canManual.value || togglingId.value !== null) return true
  // Periode yang sedang aktif boleh dimatikan; periode lain hanya bisa
  // dinyalakan setelah tidak ada periode aktif lain.
  return !item.periode_aktif && !!activeRow.value
}

function switchTitle(item) {
  if (!canManual.value) return 'Hanya superadmin yang dapat mengubah periode aktif secara manual.'
  if (togglingId.value !== null) return 'Menyimpan…'
  if (item.periode_aktif) return 'Nonaktifkan periode ini.'
  if (activeRow.value) {
    const start = formatDate(activeRow.value.start_date)
    return `Periode ${start} masih aktif. Nonaktifkan periode itu dulu untuk memilih periode ini.`
  }
  return 'Jadikan periode ini aktif.'
}

async function toggleActive(item, event) {
  const desired = event.target.checked
  togglingId.value = item.id

  try {
    const res = await patch(
      `/api/v1/employees/${props.employeeId}/work-histories/${item.id}/periode-aktif`,
      { periode_aktif: desired },
    )
    notification.success(res.message || 'Status periode aktif diperbarui.')
    await fetchItems()
  } catch (e) {
    event.target.checked = !!item.periode_aktif
    notification.error(e.message || 'Gagal mengubah periode aktif.')
  } finally {
    togglingId.value = null
  }
}

/** Tombol pergerakan — semuanya menulis periode kerja baru. */
const AKSI_PERGERAKAN = [
  { key: 'promotion', label: 'Promosi', reason: 'promotion', icon: 'bx bx-trending-up' },
  { key: 'demotion', label: 'Demosi', reason: 'demotion', icon: 'bx bx-trending-down' },
  { key: 'mutation', label: 'Mutasi', reason: 'mutation', icon: 'bx bx-shuffle' },
  { key: 'rotation', label: 'Rotasi', reason: 'rotation', icon: 'bx bx-refresh' },
  { key: 'transfer', label: 'Transfer', reason: 'transfer', icon: 'bx bx-buildings' },
  // Pengangkatan mengubah **bentuk hubungan kerja** (HL → kontrak, kontrak → tetap),
  // bukan penempatan — satu-satunya tombol yang menyentuh status kepegawaian.
  { key: 'appointment', label: 'Pengangkatan', reason: 'appointment', icon: 'bx bx-up-arrow-alt' },
]

const isNonaktif = computed(() => props.employee !== null && !props.employee?.is_active)

/** Konfirmasi hapus berbeda untuk baris historis: server sengaja melewati cek data. */
const deleteMessage = computed(() => {
  const start = formatDate(deleteTarget.value?.start_date)
  const end = deleteTarget.value?.end_date ? formatDate(deleteTarget.value.end_date) : 'berjalan'

  if (deleteTarget.value?.change_reason === 'historical') {
    return `Hapus periode historis ${start} – ${end}? Periode ini dihapus tanpa pemeriksaan roster/kehadiran/gaji/pengakhiran; data yang menunjuk ke periode ini akan kehilangan penempatannya.`
  }

  return `Hapus periode ${start} – ${end}? Periode yang sudah punya roster, kehadiran, gaji, atau pengakhiran akan ditolak server.`
})

/**
 * Pengakhiran terakhir yang **masih berlaku**: ia harus menunjuk periode terakhir
 * dan periode itu masih tertutup. Kalau karyawan sudah punya periode sesudahnya
 * (rekrut ulang), pengakhiran lama bukan lagi alasan statusnya dan banner tidak
 * ditampilkan.
 */
const activeTermination = computed(() => {
  const latest = items.value[0]
  if (!latest || !latest.end_date) return null

  return terminations.value.find((row) => row.work_history_id === latest.id) ?? null
})

/**
 * Karyawan tetap sudah berada di puncak bentuk hubungan kerja, jadi Pengangkatan
 * tidak punya tujuan. Dipakai untuk menonaktifkan tombolnya **dan** menjelaskan
 * sebabnya lewat `title`, karena tombol mati tanpa alasan hanya membingungkan.
 */
const sudahTetap = computed(() => props.employee?.placement?.employment_status === 'permanent')

const headers = [
  { key: 'work_base', label: 'Base Kerja' },
  { key: 'position', label: 'Jabatan' },
  { key: 'department', label: 'Bagian' },
  { key: 'employment_status_label', label: 'Status' },
  { key: 'contract_type_label', label: 'Tipe Kontrak' },
  { key: 'start_date', label: 'Mulai' },
  { key: 'end_date', label: 'Berakhir' },
  { key: 'tenure_start_date', label: 'Acuan Masa Kerja' },
  { key: 'change_reason_label', label: 'Alasan' },
  { key: 'periode_aktif', label: 'Periode Aktif', sortable: false, width: '130px' },
  { key: 'aksi', label: '', align: 'right', sortable: false, width: '90px' },
]

function pergerakanDisabled(aksi) {
  return isNonaktif.value || (aksi.reason === 'appointment' && sudahTetap.value)
}

async function fetchItems() {
  loading.value = true

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/work-histories`)
    items.value = res.data || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

async function fetchTerminations() {
  if (!canViewTerminations.value) {
    terminations.value = []
    return
  }

  try {
    const res = await get(`/api/v1/employees/${props.employeeId}/terminations`)
    terminations.value = res.data || []
  } catch {
    terminations.value = []
  }
}

function openMovement(aksi) {
  modal.value = { kind: 'movement', action: aksi, period: null }
}

function openCorrection(period) {
  modal.value = { kind: 'correction', action: null, period }
}

function closeModal() {
  modal.value = { kind: null, action: null, period: null }
}

/** Pergerakan & koreksi sama-sama mengubah periode — muat ulang tab ini saja. */
async function onSaved() {
  closeModal()
  await Promise.all([fetchItems(), fetchTerminations()])
}

/**
 * Batalkan pengakhiran: karyawan kembali tidak resign. Halaman induk ikut dimuat
 * ulang lewat `termination-cancelled`, karena badge "Aktif" dan tombol Pengakhiran
 * di kepala halaman berasal dari payload karyawan, bukan dari tab ini.
 */
async function confirmCancelTermination() {
  if (!cancelTarget.value) return

  cancelling.value = true

  try {
    const res = await destroy(
      `/api/v1/employees/${props.employeeId}/terminations/${cancelTarget.value.id}`,
    )
    notification.success(res.message || 'Pengakhiran dibatalkan.')
    cancelTarget.value = null
    await Promise.all([fetchItems(), fetchTerminations()])
    emit('termination-cancelled')
  } catch (e) {
    notification.error(e.message || 'Gagal membatalkan pengakhiran.')
  } finally {
    cancelling.value = false
  }
}

async function confirmDelete() {
  if (!deleteTarget.value) return

  deleting.value = true

  try {
    const res = await destroy(`/api/v1/employees/${props.employeeId}/work-histories/${deleteTarget.value.id}`)
    notification.success(res.message || 'Periode kerja dihapus.')
    deleteTarget.value = null
    await fetchItems()
  } catch (e) {
    notification.error(e.message || 'Gagal menghapus periode kerja.')
  } finally {
    deleting.value = false
  }
}

onMounted(() => Promise.all([fetchItems(), fetchTerminations()]))

defineExpose({ refresh: fetchItems })
</script>

<template>
  <BaseCard padding="p-0">
    <!--
      Karyawan yang sudah diakhiri: hanya di tab ini pengakhiran bisa dibatalkan,
      karena di sinilah HR melihat periode terakhir yang tertutup olehnya.
    -->
    <div
      v-if="activeTermination"
      class="flex flex-wrap items-start justify-between gap-3 p-3 border-b border-(--danger)/20 bg-(--danger)/5"
    >
      <div class="flex items-start gap-2">
        <i class="bx bx-log-out text-lg text-(--danger) mt-0.5"></i>
        <div>
          <p class="text-sm font-semibold text-(--text-main)">
            Pengakhiran kerja tercatat: {{ activeTermination.termination_type_label }}
          </p>
          <p class="text-xs text-(--text-muted)">
            Efektif {{ formatDate(activeTermination.effective_date) }} (hari kerja terakhir) — periode
            terakhir tertutup pada tanggal itu sehingga karyawan berstatus nonaktif.
            <span v-if="activeTermination.reason">Alasan: {{ activeTermination.reason }}.</span>
          </p>
        </div>
      </div>

      <BaseButton
        v-if="canTerminate"
        variant="warning"
        size="sm"
        :disabled="cancelling"
        @click="cancelTarget = activeTermination"
      >
        <template #icon-left><i class="bx bx-undo text-base"></i></template>
        Batalkan Pengakhiran
      </BaseButton>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
      <div>
        <h2 class="text-sm font-semibold text-(--text-main)">Riwayat Pekerjaan</h2>
        <p class="text-xs text-(--text-muted)">{{ items.length }} periode</p>
      </div>

      <div v-if="canMove || canManual" class="flex flex-wrap gap-2">
        <!--
          Karyawan tanpa riwayat sama sekali: periode pertamanya dicatat lewat
          Rekrutmen Baru. Ini CRUD manual, jadi hanya superadmin.
        -->
        <BaseButton
          v-if="canManual && items.length === 0"
          variant="primary"
          size="sm"
          :disabled="isNonaktif"
          @click="modal = { kind: 'recruitment', action: null, period: null }"
        >
          <template #icon-left><i class="bx bx-user-plus text-base"></i></template>
          Rekrutmen Baru
        </BaseButton>

        <BaseButton
          v-if="canManual && items.length > 0"
          variant="primary"
          size="sm"
          @click="modal = { kind: 'historical', action: null, period: null }"
        >
          <template #icon-left><i class="bx bx-time-back text-base"></i></template>
          Tambah Periode Lampau
        </BaseButton>

        <template v-if="canMove">
          <BaseButton
            v-for="aksi in AKSI_PERGERAKAN"
            :key="aksi.key"
            variant="secondary"
            size="sm"
            :disabled="pergerakanDisabled(aksi)"
            :title="aksi.reason === 'appointment' && sudahTetap
              ? 'Status karyawan ini sudah Tetap — tidak ada pengangkatan yang tersedia.'
              : undefined"
            @click="openMovement(aksi)"
          >
            <template #icon-left><i :class="[aksi.icon, 'text-base']"></i></template>
            {{ aksi.label }}
          </BaseButton>
        </template>
      </div>
    </div>

    <p v-if="!canMove && !canManual" class="p-3 text-sm text-(--text-muted) border-b border-(--border-soft)">
      Anda tidak memiliki izin untuk menambah atau mengoreksi periode kerja.
    </p>

    <DataTable
      :headers="headers"
      :items="items"
      :loading="loading"
      empty-text="Belum ada periode kerja."
    >
      <template #item.work_base="{ item }">
        <span v-if="item.work_base">{{ item.work_base.code }} — {{ item.work_base.name }}</span>
        <span v-else class="text-(--text-muted)">Belum ditempatkan</span>
      </template>

      <template #item.position="{ item }">{{ item.position || '-' }}</template>
      <template #item.department="{ item }">{{ item.department || '-' }}</template>

      <template #item.employment_status_label="{ item }">
        <StatusBadge
          :label="item.employment_status_label"
          :warna="item.employment_status_warna"
          :kode="item.employment_status"
        />
      </template>

      <template #item.contract_type_label="{ item }">
        <Badge v-if="item.contract_type_label" :variant="item.contract_type_warna || 'neutral'">
          {{ item.contract_type_label }}
        </Badge>
        <span v-else class="text-(--text-soft)">—</span>
      </template>

      <template #item.start_date="{ item }">
        {{ formatDate(item.start_date) }}
      </template>

      <template #item.end_date="{ item }">
        <span v-if="item.end_date">{{ formatDate(item.end_date) }}</span>
        <span v-else class="text-(--text-soft)">Berjalan</span>
      </template>

      <template #item.tenure_start_date="{ item }">
        {{ item.tenure_start_date ? formatDate(item.tenure_start_date) : '-' }}
      </template>

      <template #item.change_reason_label="{ item }">
        {{ item.change_reason_label || '-' }}
      </template>

      <template #item.periode_aktif="{ item }">
        <label
          class="inline-flex items-center gap-2"
          :class="switchDisabled(item) ? 'cursor-not-allowed' : 'cursor-pointer'"
          :title="switchTitle(item)"
        >
          <span class="relative inline-flex items-center">
            <input
              type="checkbox"
              class="sr-only peer"
              :checked="!!item.periode_aktif"
              :disabled="switchDisabled(item)"
              @change="toggleActive(item, $event)"
            />
            <span class="ui-switch peer-checked:bg-(--primary)"></span>
            <span class="ui-switch-knob peer-checked:translate-x-4"></span>
          </span>
          <span
            class="text-xs"
            :class="item.periode_aktif ? 'font-medium text-(--text-main)' : 'text-(--text-muted)'"
          >
            {{ item.periode_aktif ? 'Aktif' : 'Nonaktif' }}
          </span>
        </label>
      </template>

      <template #item.aksi="{ item }">
        <div v-if="canManual" class="flex items-center justify-end gap-1">
          <button
            class="ui-row-action ui-row-action-primary"
            title="Koreksi periode"
            @click.stop="openCorrection(item)"
          >
            <i class="bx bx-edit-alt text-lg"></i>
          </button>

          <button
            class="ui-row-action ui-row-action-danger"
            title="Hapus periode"
            @click.stop="deleteTarget = item"
          >
            <i class="bx bx-trash text-lg"></i>
          </button>
        </div>
      </template>
    </DataTable>

    <ModalRekrutmenBaru
      :show="modal.kind === 'recruitment'"
      :employee-id="employeeId"
      @close="closeModal"
      @success="onSaved"
    />

    <ModalPergerakan
      :show="modal.kind === 'movement'"
      :employee="employee"
      :reason="modal.action?.reason ?? ''"
      @close="closeModal"
      @success="onSaved"
    />

    <ModalKoreksiPeriode
      :show="modal.kind === 'correction'"
      :employee-id="employeeId"
      :period="modal.period"
      :periods="items"
      @close="closeModal"
      @success="onSaved"
    />

    <ModalPeriodeLampau
      :show="modal.kind === 'historical'"
      :employee-id="employeeId"
      :periods="items"
      @close="closeModal"
      @success="onSaved"
    />

    <ConfirmDialog
      :show="!!deleteTarget"
      title="Hapus Periode Kerja"
      :message="deleteMessage"
      confirm-text="Hapus"
      variant="danger"
      :loading="deleting"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />

    <ConfirmDialog
      :show="!!cancelTarget"
      title="Batalkan Pengakhiran"
      :message="`Batalkan pengakhiran ${cancelTarget?.termination_type_label ?? ''} efektif ${formatDate(cancelTarget?.effective_date)}? Karyawan kembali berstatus aktif dan periode terakhirnya dibuka menjadi periode berjalan. Catatan pengakhirannya dihapus (masih bisa dipulihkan dari database).`"
      confirm-text="Batalkan Pengakhiran"
      variant="warning"
      :loading="cancelling"
      @confirm="confirmCancelTermination"
      @cancel="cancelTarget = null"
    />
  </BaseCard>
</template>
