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
 * Modal **Rekrutmen Baru** di tab Riwayat Pekerjaan.
 *
 * Hanya untuk karyawan yang **belum punya periode kerja sama sekali** — tombolnya
 * muncul saat tabel riwayat kosong. Periode pertama selalu `change_reason =
 * initial` dan acuan masa kerja = tanggal mulai; server menolak bila ternyata
 * sudah ada periode (mis. dibuka di dua jendela).
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employeeId: { type: [Number, String], required: true },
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

const canSeeGrades = computed(() => permission.can('view salary_grades'))

const form = ref(emptyForm())

/** Sedang mengisi form dari opsi server — jangan picu pemuatan ulang jabatan. */
let hydrating = false

function emptyForm() {
  return {
    start_date: '',
    work_base_id: '',
    department_id: '',
    position_id: '',
    employment_status: '',
    contract_type: '',
    payroll_cycle: '',
    salary_grade_id: '',
    notes: '',
  }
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
  form.value = emptyForm()

  hydrating = true
  await loadOptions()
  // Status awal mengikuti bawaan sistem bila tersedia di daftar.
  form.value.employment_status = statuses.value.some((row) => row.value === 'contract')
    ? 'contract'
    : (statuses.value[0]?.value ?? '')
  hydrating = false
})

async function submit() {
  submitting.value = true
  errors.value = {}

  const payload = Object.fromEntries(
    Object.entries(form.value).map(([key, value]) => [key, value === '' ? null : value]),
  )

  try {
    const res = await post(`/api/v1/employees/${props.employeeId}/work-histories`, payload)

    notification.success(res.message || 'Rekrutmen karyawan berhasil dicatat.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.status === 422) {
      errors.value = e.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(e.message || 'Gagal mencatat rekrutmen.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal
    :show="show"
    title="Rekrutmen Baru"
    size="xl"
    :closeable="!submitting"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <p class="text-sm text-(--text-muted)">
        Mencatat <span class="text-(--text-main) font-medium">periode kerja pertama</span> karyawan.
        Acuan masa kerja dihitung dari tanggal mulai; setelah ini perubahan penempatan dicatat
        sebagai pergerakan.
      </p>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <TextInput
          v-model="form.start_date"
          type="date"
          label="Tanggal Mulai"
          :error="errors.start_date?.[0]"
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

        <SelectInput
          v-model="form.payroll_cycle"
          label="Siklus Payroll"
          :options="payrollCycles"
          :disabled="submitting"
          :error="errors.payroll_cycle?.[0]"
          placeholder="Ikuti bawaan sistem"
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
          placeholder="Nomor surat, keterangan rekrutmen (opsional)"
        ></textarea>
        <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
      </div>

      <p v-if="errors.employee" class="ui-error">{{ errors.employee[0] }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="submitting" @click="submit">Simpan</BaseButton>
    </template>
  </BaseModal>
</template>
