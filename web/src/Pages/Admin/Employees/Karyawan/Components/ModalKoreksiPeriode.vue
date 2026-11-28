<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useDate } from '../../../../../composables/useDate'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import SearchableSelect from '../../../../../Components/SearchableSelect.vue'
import TextInput from '../../../../../Components/TextInput.vue'

/**
 * Modal **Koreksi Periode** di tab Riwayat Pekerjaan.
 *
 * Sejak 19 Nov 2026 seluruh kolom periode bisa disunting (permintaan pemilik
 * produk), bukan lagi empat bidang. Penjagaan sebenarnya tetap di server
 * (`WorkHistoryService::correctPeriod()`):
 *
 *   - periode yang sudah dirujuk roster/kehadiran/gaji hanya boleh dikoreksi
 *     catatannya;
 *   - periode yang ditutup pengakhiran: tanggal berakhir & status miliknya;
 *   - status berakhir hanya lewat alur pengakhiran;
 *   - tanggal tidak boleh menumpuk periode lain. **Celah** diizinkan, tetapi
 *     modal memperingatkannya karena itu memutus kesinambungan penempatan.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employeeId: { type: [Number, String], required: true },
  period: { type: Object, default: null },
  // Seluruh periode karyawan ini — dipakai menghitung peringatan celah.
  periods: { type: Array, default: () => [] },
})

const emit = defineEmits(['close', 'success'])

const { get, patch } = useApi()
const { format: formatDate } = useDate()
const permission = usePermissionStore()
const notification = useNotificationStore()

const submitting = ref(false)
const errors = ref({})

const workBases = ref([])
const departments = ref([])
const positions = ref([])
const statuses = ref([])
const contractTypes = ref([])
const changeReasons = ref([])
const payrollCycles = ref([])
const salaryGrades = ref([])

const canSeeGrades = computed(() => permission.can('view salary_grades'))

const form = ref(emptyForm())

/** Sedang mengisi form dari baris yang dipilih — jangan picu pemuatan ulang jabatan. */
let hydrating = false

function emptyForm() {
  return {
    start_date: '',
    end_date: '',
    tenure_start_date: '',
    work_base_id: '',
    department_id: '',
    position_id: '',
    employment_status: '',
    contract_type: '',
    change_reason: '',
    payroll_cycle: '',
    salary_grade_id: '',
    notes: '',
  }
}

function terisi(value) {
  return value === null || value === undefined ? '' : value
}

async function loadOptions() {
  try {
    const res = await get('/api/v1/employees/options')
    const data = res.data || {}

    workBases.value = (data.work_bases || []).map((w) => ({
      value: w.id,
      label: `${w.code} — ${w.name}`,
    }))
    departments.value = (data.departments || []).map((d) => ({ value: d.id, label: d.name }))
    statuses.value = data.active_employment_statuses || []
    payrollCycles.value = data.payroll_cycles || []
  } catch (e) {
    notification.error(e.message || 'Gagal memuat pilihan penempatan.')
  }

  try {
    const res = await get('/api/v1/konstanta/options')
    contractTypes.value = res.data?.contract_type || []
    // `historical` hanya lahir dari tombol Tambah Periode Lampau — jangan
    // bisa dipilih lewat Koreksi (server juga menolaknya).
    changeReasons.value = (res.data?.change_reason || []).filter((row) => row.value !== 'historical')
  } catch {
    contractTypes.value = []
    changeReasons.value = []
  }

  await loadPositions()

  if (canSeeGrades.value) {
    try {
      const res = await get('/api/v1/settings/salary-grades')
      salaryGrades.value = (res.data || []).map((grade) => ({ value: grade.id, label: grade.name }))
    } catch {
      salaryGrades.value = []
    }
  }
}

async function loadPositions() {
  const params = form.value.department_id ? `?department_id=${form.value.department_id}` : ''

  try {
    const res = await get(`/api/organization/positions/options${params}`)
    positions.value = (res.data || []).map((p) => ({ value: p.id, label: p.name }))
  } catch {
    positions.value = []
  }
}

// Berganti bagian berarti daftar jabatannya ikut berganti.
watch(() => form.value.department_id, (value, previous) => {
  if (hydrating || value === previous) return

  form.value.position_id = ''
  loadPositions()
})

watch(() => props.show, async (open) => {
  if (!open) return

  errors.value = {}
  form.value = {
    start_date: terisi(props.period?.start_date),
    end_date: terisi(props.period?.end_date),
    tenure_start_date: terisi(props.period?.tenure_start_date),
    work_base_id: terisi(props.period?.work_base?.id),
    department_id: terisi(props.period?.department_id),
    position_id: terisi(props.period?.position_id),
    employment_status: terisi(props.period?.employment_status),
    contract_type: terisi(props.period?.contract_type),
    change_reason: terisi(props.period?.change_reason),
    payroll_cycle: terisi(props.period?.payroll_cycle),
    salary_grade_id: terisi(props.period?.salary_grade_id),
    notes: terisi(props.period?.notes),
  }

  hydrating = true
  await loadOptions()
  hydrating = false
})

/**
 * Peringatan celah: koreksi boleh meninggalkan celah, tetapi HR perlu tahu
 * bahwa hari-hari itu tidak lagi punya penempatan.
 */
const gapWarning = computed(() => {
  const start = form.value.start_date
  if (!start) return null

  const lain = (props.periods || []).filter((row) => row.id !== props.period?.id)
  const selisihHari = (a, b) => Math.round((Date.parse(b) - Date.parse(a)) / 86400000)

  const sebelum = lain
    .filter((row) => row.end_date && row.end_date < start)
    .sort((a, b) => b.end_date.localeCompare(a.end_date))[0]

  if (sebelum) {
    const celah = selisihHari(sebelum.end_date, start) - 1
    if (celah > 0) {
      return `Celah ${celah} hari setelah periode yang berakhir ${formatDate(sebelum.end_date)}.`
    }
  }

  const sesudah = lain
    .filter((row) => row.start_date > start)
    .sort((a, b) => a.start_date.localeCompare(b.start_date))[0]

  if (sesudah) {
    if (!form.value.end_date) {
      return `Tanggal berakhir kosong berarti periode berjalan — akan menumpuk periode yang mulai ${formatDate(sesudah.start_date)}.`
    }

    const celah = selisihHari(form.value.end_date, sesudah.start_date) - 1
    if (celah > 0) {
      return `Celah ${celah} hari sebelum periode yang mulai ${formatDate(sesudah.start_date)}.`
    }
  }

  return null
})

async function submit() {
  submitting.value = true
  errors.value = {}

  const payload = Object.fromEntries(
    Object.entries(form.value).map(([key, value]) => [key, value === '' ? null : value]),
  )

  try {
    const res = await patch(
      `/api/v1/employees/${props.employeeId}/work-histories/${props.period.id}`,
      payload,
    )

    notification.success(res.message || 'Periode kerja dikoreksi.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.status === 422) {
      errors.value = e.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(e.message || 'Gagal mengoreksi periode kerja.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal
    :show="show"
    title="Koreksi Periode Kerja"
    size="xl"
    :closeable="!submitting"
    @close="emit('close')"
  >
    <div v-if="period" class="space-y-4">
      <p v-if="gapWarning" class="text-sm p-3 rounded-md bg-(--warning)/10 border border-(--warning)/20 text-(--text-main)">
        <i class="bx bx-error-circle mr-1 text-(--warning)"></i>{{ gapWarning }}
      </p>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <SearchableSelect
          v-model="form.work_base_id"
          label="Base Kerja"
          :options="workBases"
          :disabled="submitting"
          :error="errors.work_base_id?.[0]"
          placeholder="Cari base kerja…"
        />

        <SelectInput
          v-model="form.employment_status"
          label="Status Kepegawaian"
          :options="statuses"
          :disabled="submitting"
          :error="errors.employment_status?.[0]"
          placeholder="Pilih status"
          helper="Status berakhir (resign, PHK, pensiun) hanya lewat tombol Pengakhiran."
        />

        <SearchableSelect
          v-model="form.department_id"
          label="Bagian"
          :options="departments"
          :disabled="submitting"
          :error="errors.department_id?.[0]"
          placeholder="Cari bagian…"
        />

        <SearchableSelect
          v-model="form.position_id"
          label="Jabatan"
          :options="positions"
          :disabled="submitting"
          :error="errors.position_id?.[0]"
          placeholder="Cari jabatan…"
        />

        <SelectInput
          v-model="form.contract_type"
          label="Tipe Kontrak"
          :options="contractTypes"
          :disabled="submitting"
          :error="errors.contract_type?.[0]"
          placeholder="Pilih tipe kontrak"
        />

        <SelectInput
          v-model="form.change_reason"
          label="Alasan"
          :options="changeReasons"
          :disabled="submitting"
          :error="errors.change_reason?.[0]"
          placeholder="Pilih alasan"
        />

        <TextInput
          v-model="form.start_date"
          type="date"
          label="Tanggal Mulai"
          :error="errors.start_date?.[0]"
          required
        />

        <TextInput
          v-model="form.end_date"
          type="date"
          label="Tanggal Berakhir"
          :error="errors.end_date?.[0]"
          helper="Kosongkan hanya bila periode ini kembali menjadi periode berjalan."
        />

        <TextInput
          v-model="form.tenure_start_date"
          type="date"
          label="Acuan Masa Kerja"
          :error="errors.tenure_start_date?.[0]"
          helper="Hanya berlaku untuk periode ini — periode sesudahnya menyimpan acuannya sendiri."
        />

        <SelectInput
          v-model="form.payroll_cycle"
          label="Siklus Payroll"
          :options="payrollCycles"
          :disabled="submitting"
          :error="errors.payroll_cycle?.[0]"
          placeholder="Ikuti periode sebelumnya"
        />

        <SelectInput
          v-if="canSeeGrades && salaryGrades.length"
          v-model="form.salary_grade_id"
          label="Grade Gaji"
          :options="salaryGrades"
          :disabled="submitting"
          :error="errors.salary_grade_id?.[0]"
          placeholder="Tanpa grade"
        />
      </div>

      <div class="ui-field">
        <label class="ui-label">Catatan</label>
        <textarea
          v-model="form.notes"
          rows="3"
          class="ui-textarea"
          placeholder="Alasan koreksi / catatan periode (opsional)"
        ></textarea>
        <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
      </div>

      <p v-if="errors.period" class="ui-error">{{ errors.period[0] }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="submitting" @click="submit">Simpan Koreksi</BaseButton>
    </template>
  </BaseModal>
</template>
