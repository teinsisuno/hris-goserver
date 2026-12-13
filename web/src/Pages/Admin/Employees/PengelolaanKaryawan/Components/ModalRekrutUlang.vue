<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import SearchableSelect from '../../../../../Components/SearchableSelect.vue'
import TextInput from '../../../../../Components/TextInput.vue'

/**
 * Modal **Rekrut Ulang** — dipakai dari daftar Pengelolaan Karyawan dan dari
 * kepala halaman profil.
 *
 * Rehire bukan pergerakan biasa: karyawan sudah keluar, jadi server membuat
 * periode kerja **baru**, kontrak **baru**, dan menghitung ulang masa kerja dari
 * tanggal mulai kontrak baru. Modal ini hanya mengumpulkan data periode baru;
 * penjagaan tanggal, tumpang-tindih, dan kontrak ada di `recordRehire`.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employee: { type: Object, default: null },
})

const emit = defineEmits(['close', 'success'])

const { get, post } = useApi()
const permission = usePermissionStore()
const notification = useNotificationStore()

const submitting = ref(false)
const errors = ref({})

const workBases = ref([])
const departments = ref([])
const positions = ref([])
const statuses = ref([])
const contractTypes = ref([])
const payrollCycles = ref([])
const salaryGrades = ref([])

const canSeeGrades = computed(() => permission.canView('salary_grades'))
const needsDuration = computed(() => form.value.contract_type === 'pkwt')

const form = ref(emptyForm())

/** Sedang mengisi form dari periode terakhir — jangan picu pemuatan ulang jabatan. */
let hydrating = false

function emptyForm() {
  return {
    start_date: '',
    work_base_id: '',
    department_id: '',
    position_id: '',
    employment_status: '',
    contract_type: '',
    contract_duration_months: '',
    payroll_cycle: '',
    salary_grade_id: '',
    contract_number: '',
    notes: '',
  }
}

function terisi(value) {
  return value === null || value === undefined ? '' : value
}

function todayStr() {
  const now = new Date()
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 10)
}

function dayAfter(dateStr) {
  const [year, month, day] = String(dateStr).split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, day + 1)).toISOString().slice(0, 10)
}

/** Sehari setelah periode terakhir berakhir, atau hari ini — mana yang lebih lambat. */
function defaultStart(endDate) {
  const today = todayStr()
  if (!endDate) return today

  const next = dayAfter(endDate)
  return next > today ? next : today
}

async function loadOptions() {
  try {
    const res = await get('/api/v1/employees/options')
    const data = res.data || {}

    workBases.value = (data.work_bases || []).map((row) => ({
      value: row.id,
      label: `${row.code} — ${row.name}`,
    }))
    departments.value = (data.departments || []).map((row) => ({ value: row.id, label: row.name }))
    statuses.value = data.active_employment_statuses || []
    payrollCycles.value = data.payroll_cycles || []
  } catch (e) {
    notification.error(e.message || 'Gagal memuat pilihan penempatan.')
  }

  try {
    const res = await get('/api/v1/konstanta/options')
    contractTypes.value = res.data?.contract_type || []
  } catch {
    contractTypes.value = []
  }

  if (canSeeGrades.value) {
    try {
      const res = await get('/api/v1/settings/salary-grades')
      salaryGrades.value = (res.data || []).map((grade) => ({ value: grade.id, label: grade.name }))
    } catch {
      salaryGrades.value = []
    }
  }

  await loadPositions()
}

async function loadPositions() {
  const params = form.value.department_id ? `?department_id=${form.value.department_id}` : ''

  try {
    const res = await get(`/api/organization/positions/options${params}`)
    positions.value = (res.data || []).map((row) => ({ value: row.id, label: row.name }))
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
  form.value = emptyForm()
  hydrating = true

  try {
    const res = await get(`/api/v1/employees/${props.employee.id}/work-histories`)
    const periods = res.data || []
    const newest = periods[0]

    form.value = {
      ...emptyForm(),
      work_base_id: terisi(newest?.work_base?.id),
      department_id: terisi(newest?.department_id),
      position_id: terisi(newest?.position_id),
      employment_status: terisi(newest?.employment_status),
      contract_type: terisi(newest?.contract_type),
      payroll_cycle: terisi(newest?.payroll_cycle),
      salary_grade_id: terisi(newest?.salary_grade_id),
      start_date: defaultStart(newest?.end_date || ''),
    }

    await loadOptions()

    // Pengakhiran menulis status terminal (resign/PHK/...) ke periode terakhir,
    // sedangkan dropdown hanya berisi status aktif. Pertahankan prefill hanya
    // bila nilainya masih aktif; kalau tidak, pakai status aktif dari periode
    // sebelumnya, atau biarkan kosong agar validasi wajib terlihat.
    const aktif = new Set(statuses.value.map((status) => status.value))
    if (!aktif.has(form.value.employment_status)) {
      const sebelumnya = periods.find((period) => aktif.has(period.employment_status))
      form.value.employment_status = sebelumnya?.employment_status || ''
    }
  } catch (e) {
    notification.error(e.message || 'Gagal memuat periode terakhir karyawan.')
  } finally {
    hydrating = false
  }
})

async function submit() {
  errors.value = {}

  const next = {}
  if (!form.value.start_date) next.start_date = ['Tanggal mulai wajib diisi.']
  if (!form.value.work_base_id) next.work_base_id = ['Base kerja wajib dipilih.']
  if (!form.value.employment_status) next.employment_status = ['Status kepegawaian wajib dipilih.']
  if (!form.value.contract_type) next.contract_type = ['Tipe kontrak wajib dipilih.']
  const months = Number(form.value.contract_duration_months)
  if (needsDuration.value && (!Number.isFinite(months) || months <= 0)) {
    next.contract_duration_months = ['Durasi kontrak (bulan) wajib untuk PKWT.']
  }
  errors.value = next
  if (Object.keys(next).length) return

  submitting.value = true

  const payload = Object.fromEntries(
    Object.entries(form.value).map(([key, value]) => [
      key,
      value === '' || value === null || value === undefined ? null : value,
    ]),
  )
  if (!needsDuration.value) payload.contract_duration_months = null

  try {
    const res = await post(`/api/v1/employees/${props.employee.id}/rehire`, payload)
    notification.success(res.message || 'Karyawan berhasil direkrut ulang.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.status === 422) {
      errors.value = e.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(e.message || 'Gagal menyimpan rekrut ulang.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal
    :show="show"
    title="Rekrut Ulang Karyawan"
    size="xl"
    :closeable="!submitting"
    @close="emit('close')"
  >
    <div v-if="employee" class="space-y-4">
      <div class="p-3 rounded-md bg-(--primary)/10 border border-(--primary)/20">
        <p class="text-sm text-(--text-main) font-medium">
          <i class="bx bx-user-plus mr-1"></i>
          {{ employee.name }}<span v-if="employee.employee_code"> · {{ employee.employee_code }}</span>
        </p>
        <p class="text-xs text-(--text-muted) mt-1">
          Masa kerja dihitung ulang dari tanggal mulai kontrak baru. Periode dan pengakhiran lama
          tetap tersimpan sebagai riwayat.
        </p>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <TextInput
          v-model="form.start_date"
          type="date"
          label="Tanggal Mulai"
          :error="errors.start_date?.[0]"
          helper="Dipakai untuk periode kerja, kontrak, dan acuan masa kerja baru."
          required
        />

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

        <SelectInput
          v-model="form.contract_type"
          label="Tipe Kontrak"
          :options="contractTypes"
          :disabled="submitting"
          :error="errors.contract_type?.[0]"
          placeholder="Pilih tipe kontrak"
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

        <TextInput
          v-if="needsDuration"
          v-model="form.contract_duration_months"
          type="number"
          min="1"
          label="Durasi Kontrak (bulan)"
          :error="errors.contract_duration_months?.[0]"
          helper="Tanggal berakhir dihitung sistem: tanggal mulai + durasi, tanggal yang sama."
          required
        />

        <TextInput
          v-model="form.contract_number"
          label="Nomor Kontrak"
          :error="errors.contract_number?.[0]"
          helper="Kosongkan agar sistem membuat nomor otomatis."
        />

        <SelectInput
          v-model="form.payroll_cycle"
          label="Siklus Payroll"
          :options="payrollCycles"
          :disabled="submitting"
          :error="errors.payroll_cycle?.[0]"
          placeholder="Ikuti periode terakhir"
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
          placeholder="Nomor surat, pertimbangan, atau keterangan lain (opsional)"
        ></textarea>
        <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
      </div>

      <p v-if="errors.employee" class="ui-error">{{ errors.employee[0] }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="submitting" @click="submit">
        Simpan Rekrut Ulang
      </BaseButton>
    </template>
  </BaseModal>
</template>
