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
 * Modal **Tambah Periode Lampau** di tab Riwayat Pekerjaan.
 *
 * Menyisipkan satu periode penempatan lama tanpa menutup/mengubah periode
 * berjalan. Penjagaan sebenarnya di server (`recordHistorical`):
 *
 *   - periode bertumpang-tindih ditolak, celah diperbolehkan;
 *   - tanggal berakhir wajib;
 *   - Acuan Masa Kerja ditentukan HR; kosong berarti mulai dari tanggal
 *     periode itu sendiri.
 *
 * HL (`contract_type = 'harian_lepas'`) dan jeda > 2 bulan hanya menjadi
 * peringatan lembut: HR tetap yang memutuskan tanggal Acuan Masa Kerja.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employeeId: { type: [Number, String], required: true },
  // Seluruh periode karyawan ini (terbaru dulu) — untuk prefill dan peringatan jeda.
  periods: { type: Array, default: () => [] },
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

/** Sedang mengisi form dari periode terbaru — jangan picu pemuatan ulang jabatan. */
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
  } catch {
    contractTypes.value = []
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
  const newest = props.periods?.[0]
  form.value = {
    ...emptyForm(),
    work_base_id: terisi(newest?.work_base?.id),
    department_id: terisi(newest?.department_id),
    position_id: terisi(newest?.position_id),
    employment_status: terisi(newest?.employment_status),
    contract_type: terisi(newest?.contract_type),
    payroll_cycle: terisi(newest?.payroll_cycle),
    salary_grade_id: terisi(newest?.salary_grade_id),
  }

  hydrating = true
  await loadOptions()
  hydrating = false
})

/** HL tidak berhak cuti — peringatan bila HR mewariskan tenure lebih awal. */
const hlTenureWarning = computed(() =>
  form.value.contract_type === 'harian_lepas'
  && form.value.tenure_start_date
  && form.value.tenure_start_date < form.value.start_date
)

/** Jeda > 1 bulan ke periode berikutnya — sebaiknya tidak mewarisi tenure. */
const gapTenureWarning = computed(() => {
  if (!form.value.start_date || !form.value.end_date || !form.value.tenure_start_date) return false
  if (form.value.tenure_start_date >= form.value.start_date) return false

  const successor = (props.periods || [])
    .filter((row) => row.start_date > form.value.start_date)
    .sort((a, b) => a.start_date.localeCompare(b.start_date))[0]
  if (!successor) return false

  const end = new Date(form.value.end_date)
  const batas = new Date(end)
  batas.setMonth(batas.getMonth() + 1)

  return new Date(successor.start_date) > batas
})

async function submit() {
  submitting.value = true
  errors.value = {}

  const payload = Object.fromEntries(
    Object.entries(form.value).map(([key, value]) => [key, value === '' ? null : value]),
  )

  try {
    const res = await post(
      `/api/v1/employees/${props.employeeId}/work-histories/historical`,
      payload,
    )

    notification.success(res.message || 'Periode lampau ditambahkan.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.status === 422) {
      errors.value = e.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(e.message || 'Gagal menambah periode lampau.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal
    :show="show"
    title="Tambah Periode Lampau"
    size="xl"
    :closeable="!submitting"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <p class="text-xs text-(--text-muted)">
        Catatan: HL = status <strong class="text-(--text-main)">Kontrak</strong> + tipe
        <strong class="text-(--text-main)">Harian Lepas</strong>. HL tidak berhak cuti; isi Acuan Masa
        Kerja = tanggal mulai. Jika jeda ke kontrak berikutnya lebih dari 1 bulan, sebaiknya juga tidak
        mewarisi masa kerja. Periode tidak boleh bertumpang-tindih; celah tanggal diperbolehkan.
      </p>

      <p v-if="hlTenureWarning" class="text-sm p-3 rounded-md bg-(--warning)/10 border border-(--warning)/20 text-(--text-main)">
        <i class="bx bx-error-circle mr-1 text-(--warning)"></i>
        HL tidak berhak cuti — sebaiknya Acuan Masa Kerja = tanggal mulai.
      </p>

      <p v-if="gapTenureWarning" class="text-sm p-3 rounded-md bg-(--warning)/10 border border-(--warning)/20 text-(--text-main)">
        <i class="bx bx-error-circle mr-1 text-(--warning)"></i>
        Jeda ke kontrak berikutnya lebih dari 1 bulan — sebaiknya Acuan Masa Kerja = tanggal mulai.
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
          helper="Wajib. Periode lampau harus punya tanggal berakhir."
          required
        />

        <TextInput
          v-model="form.tenure_start_date"
          type="date"
          label="Acuan Masa Kerja"
          :error="errors.tenure_start_date?.[0]"
          helper="Kosongkan bila tidak mewarisi masa kerja; isi tanggal lebih awal bila masa kerja menerus."
        />

        <SelectInput
          v-model="form.payroll_cycle"
          label="Siklus Payroll"
          :options="payrollCycles"
          :disabled="submitting"
          :error="errors.payroll_cycle?.[0]"
          placeholder="Ikuti periode terbaru"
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
          placeholder="Catatan periode (opsional)"
        ></textarea>
        <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="submitting" @click="submit">Simpan Periode</BaseButton>
    </template>
  </BaseModal>
</template>
