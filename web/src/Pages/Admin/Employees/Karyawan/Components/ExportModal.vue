<script setup>

import { ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'

/**
 * Modal **Export Data Karyawan** di halaman Daftar Karyawan.
 *
 * Isinya sengaja hanya dua centang + satu dropdown, karena yang perlu dipilih HR
 * saat mengunduh bukan seluruh penyaring layar melainkan **siapa yang masuk berkas**:
 *
 *   - tanpa centang & tanpa pilihan → **semua karyawan**, termasuk yang nonaktif;
 *   - centang **Aktif di periode** saja   → `is_active=1`;
 *   - centang **Tidak aktif di periode** saja → `is_active=0`;
 *   - keduanya dicentang            → sama dengan tanpa centang (semua).
 *
 * `is_active` di sini berarti **aktif pada periode payroll terpilih**: baris
 * riwayat kerja dengan `periode_aktif = 1` di work base ini yang rentangnya
 * beririsan dengan periode (`pay_period_id`). Status akun dipakai dropdown
 * karyawan lewat parameter lain (`account_active`).
 *
 * Work base tidak dipilih di sini: berkasnya mengikuti tab yang sedang dibuka
 * (`workBaseId`), sesuai urutan baku "work base dulu, baru penyaring lain"
 * (`AGENTS.md`). Di tab Employee Placement tidak ada work base, jadi yang diekspor
 * adalah seluruh karyawan.
 *
 * Hasilnya mengikuti template impor karyawan (`sample_data/DATA_KARYAWAN_2.xlsx`),
 * sehingga berkasnya bisa diimpor kembali.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  workBaseId: { type: [Number, String], default: null },
  workBaseLabel: { type: String, default: '' },
  payPeriodId: { type: [Number, String], default: null },
})

const emit = defineEmits(['close'])

const { get } = useApi()
const notification = useNotificationStore()

const onlyActive = ref(false)
const onlyResign = ref(false)
const employmentStatus = ref('')
const exporting = ref(false)
const statusOptions = ref([])

/** Pilihan status kepegawaian datang dari server (`konstanta`), bukan disalin di sini. */
async function fetchStatusOptions() {
  try {
    const res = await get('/api/v1/employees/options')
    statusOptions.value = res.data?.employment_statuses || []
  } catch (e) {
    notification.addNotification(e.message || 'Gagal memuat pilihan status kepegawaian.', 'error')
  }
}

// Setiap kali modal dibuka, penyaringnya kembali kosong: export berikutnya tidak
// diam-diam memakai centang dari export sebelumnya.
watch(() => props.show, (open) => {
  if (!open) return

  onlyActive.value = false
  onlyResign.value = false
  employmentStatus.value = ''

  if (statusOptions.value.length === 0) fetchStatusOptions()
})

function params() {
  const query = new URLSearchParams()

  if (props.workBaseId) {
    query.set('work_base_id', props.workBaseId)
  } else {
    // Tab penempatan tidak punya buku — lintas buku harus dinyatakan eksplisit
    // sejak `work_base_id` wajib untuk daftar karyawan.
    query.set('all_work_bases', '1')
  }

  if (props.payPeriodId) query.set('pay_period_id', props.payPeriodId)

  // Hanya kalau pilihannya **satu** dari dua: keduanya berarti semua karyawan,
  // dan mengirim `is_active` untuk itu justru mempersempit hasil.
  if (onlyActive.value !== onlyResign.value) {
    query.set('is_active', onlyActive.value ? '1' : '0')
  }

  if (employmentStatus.value) query.set('employment_status', employmentStatus.value)

  return query
}

async function exportData() {
  exporting.value = true

  try {
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/employees/export?${params().toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })

    if (!res.ok) throw new Error('Gagal export')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url

    // Nama berkas diambil dari server supaya penandaan waktunya sama dengan yang
    // dipakai backend; cadangan dipakai kalau header itu tidak terbaca.
    const disposition = res.headers.get('Content-Disposition') || ''
    const nama = disposition.match(/filename="?([^"]+)"?/)?.[1]
    link.download = nama || `data-karyawan-${new Date().toISOString().slice(0, 10)}.xlsx`

    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)

    emit('close')
  } catch {
    notification.addNotification('Gagal mengunduh berkas data karyawan.', 'error')
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" title="Export Data Karyawan" size="md" @close="emit('close')">
    <div class="space-y-4">
      <p class="ui-help">
        Berkas mengikuti template impor karyawan (kolom A–AD), jadi bisa diimpor kembali.
        <template v-if="workBaseLabel">
          Cakupan: work base <strong>{{ workBaseLabel }}</strong>.
        </template>
        <template v-else>
          Cakupan: seluruh work base.
        </template>
      </p>

      <div class="ui-field">
        <label class="ui-label">Keaktifan di Periode Payroll</label>

        <div class="flex flex-wrap gap-4">
          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input v-model="onlyActive" type="checkbox" class="ui-checkbox">
            <span class="text-sm text-(--text-main)">Aktif di periode</span>
          </label>

          <label class="inline-flex items-center gap-2 cursor-pointer">
            <input v-model="onlyResign" type="checkbox" class="ui-checkbox">
            <span class="text-sm text-(--text-main)">Tidak aktif di periode</span>
          </label>
        </div>

        <p class="ui-help">
          Tanpa centang, atau keduanya dicentang, berarti semua karyawan tanpa terkecuali.
        </p>
      </div>

      <div class="ui-field">
        <label class="ui-label">Status Kepegawaian</label>
        <select v-model="employmentStatus" class="ui-select">
          <option value="">Semua status kepegawaian</option>
          <option v-for="opt in statusOptions" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </option>
        </select>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="exporting" @click="exportData">
        <template #icon-left>
          <i class="bx bx-download"></i>
        </template>
        Export
      </BaseButton>
    </template>
  </BaseModal>
</template>
