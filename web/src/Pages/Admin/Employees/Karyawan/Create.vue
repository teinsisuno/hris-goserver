<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Stepper from '../../../../Components/Stepper.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import { IconChevronLeft, IconPlus, IconTrash, IconUpload, IconX } from '../../../../Components/Icons/index.js'

/**
 * Wizard Tambah Karyawan — Data Pribadi → Kepegawaian → Keluarga → Ringkasan.
 *
 * Satu payload dikirim **sekali** ke `POST /api/v1/employees`; backend yang
 * memecahnya ke `employees` + `employee_profiles` + `employee_work_histories`
 * dalam satu transaksi. Keluarga ikut di payload yang sama — dulu disimpan lewat
 * loop `POST .../families` terpisah dengan `catch {}` yang menelan galat,
 * sehingga karyawan bisa tersimpan tanpa keluarganya.
 *
 * Payload dikirim sebagai FormData karena membawa foto; `useApi.post()` sudah
 * menangani FormData (tidak memasang Content-Type JSON).
 */
const router = useRouter()
const notification = useNotificationStore()
const { get, post } = useApi()

const LIST_ROUTE = '/admin/employees/daftar-karyawan'

const steps = [
  { label: 'Data Pribadi' },
  { label: 'Data Kepegawaian' },
  { label: 'Data Keluarga' },
  { label: 'Ringkasan' },
]

const currentStep = ref(1)
const submitting = ref(false)
const errors = ref({})

const form = ref({
  // Identitas
  employee_code: '',
  nip: '',
  nik: '',
  name: '',
  // Biodata
  gender: '',
  place_of_birth: '',
  date_of_birth: '',
  email: '',
  phone: '',
  address: '',
  // Kepegawaian (periode kerja `initial`)
  department_id: '',
  position_id: '',
  work_base_id: '',
  employment_status: '',
  contract_type: '',
  payroll_cycle: '',
  join_date: '',
  tenure_start_date: '',
  ptkp: '',
  // Bank
  bank_name: '',
  bank_account_number: '',
  bank_account_name: '',
  bank_cabang: '',
})

const familyMembers = ref([])
const photoFile = ref(null)
const photoPreview = ref(null)
const fileInput = ref(null)

const departments = ref([])
const positions = ref([])
const workBases = ref([])
const employmentStatuses = ref([])
const contractTypes = ref([])
const payrollCycles = ref([])
const loadingOrganization = ref(false)
const loadingPositions = ref(false)

// ========== OPSI ==========

const genderOptions = [
  { value: 'L', label: 'Laki-laki' },
  { value: 'P', label: 'Perempuan' },
]

const ptkpOptions = [
  { value: 'TK/0', label: 'TK/0 - Tidak Kawin, 0 tanggungan' },
  { value: 'TK/1', label: 'TK/1 - Tidak Kawin, 1 tanggungan' },
  { value: 'TK/2', label: 'TK/2 - Tidak Kawin, 2 tanggungan' },
  { value: 'TK/3', label: 'TK/3 - Tidak Kawin, 3 tanggungan' },
  { value: 'K/0', label: 'K/0 - Kawin, 0 tanggungan' },
  { value: 'K/1', label: 'K/1 - Kawin, 1 tanggungan' },
  { value: 'K/2', label: 'K/2 - Kawin, 2 tanggungan' },
  { value: 'K/3', label: 'K/3 - Kawin, 3 tanggungan' },
]

const familyRelationOptions = [
  { value: 'spouse', label: 'Pasangan' },
  { value: 'child', label: 'Anak' },
  { value: 'parent', label: 'Orang Tua' },
  { value: 'sibling', label: 'Saudara' },
  { value: 'other', label: 'Lainnya' },
]

const departmentOptions = computed(() =>
  departments.value.map((d) => ({ value: d.id, label: d.name }))
)

const positionOptions = computed(() =>
  positions.value.map((p) => ({ value: p.id, label: p.name }))
)

const workBaseOptions = computed(() =>
  workBases.value.map((base) => ({ value: base.id, label: `${base.code} — ${base.name}` }))
)

// Status & siklus payroll dibaca dari tabel `konstanta`, bukan disalin di Vue —
// status baru yang ditambah di halaman Konstanta langsung tersedia di sini.
const employmentStatusOptions = computed(() =>
  employmentStatuses.value.map((row) => ({ value: row.value, label: row.label }))
)

const contractTypeOptions = computed(() =>
  contractTypes.value.map((row) => ({ value: row.value, label: row.label }))
)

const payrollCycleOptions = computed(() =>
  payrollCycles.value.map((row) => ({ value: row.value, label: row.label }))
)

// ========== RINGKASAN ==========

const labelOf = (options, value) =>
  options.find((option) => String(option.value) === String(value))?.label ?? ''

const summaryPlacement = computed(() => ({
  workBase: labelOf(workBaseOptions.value, form.value.work_base_id),
  department: labelOf(departmentOptions.value, form.value.department_id) || '-',
  position: labelOf(positionOptions.value, form.value.position_id) || '-',
  status: labelOf(employmentStatusOptions.value, form.value.employment_status),
  payrollCycle: labelOf(payrollCycleOptions.value, form.value.payroll_cycle) || '-',
}))

// ========== PEMUATAN DATA ==========

async function loadOrganization() {
  loadingOrganization.value = true
  try {
    const [departmentRes, workBaseRes] = await Promise.all([
      get('/api/organization/departments/options'),
      get('/api/organization/work-bases/options'),
    ])
    departments.value = departmentRes.data || []
    workBases.value = workBaseRes.data || []
  } catch (e) {
    notification.error(e.message || 'Gagal memuat data bagian dan base kerja.')
  } finally {
    loadingOrganization.value = false
  }
}

async function loadConstants() {
  try {
    const res = await get('/api/v1/employees/options')
    employmentStatuses.value = res.data?.employment_statuses || []
    contractTypes.value = res.data?.contract_types || []
    payrollCycles.value = res.data?.payroll_cycles || []
  } catch (e) {
    notification.error(e.message || 'Gagal memuat pilihan status kepegawaian.')
  }
}

// Jabatan selalu di bawah bagian, jadi dimuat ulang saat bagian berganti.
async function loadPositions(departmentId) {
  if (!departmentId) {
    positions.value = []
    return
  }

  loadingPositions.value = true
  try {
    const res = await get(`/api/organization/positions/options?department_id=${departmentId}`)
    positions.value = res.data || []
  } catch {
    positions.value = []
  } finally {
    loadingPositions.value = false
  }
}

watch(() => form.value.department_id, (departmentId, previous) => {
  if (previous !== undefined) form.value.position_id = ''
  delete errors.value.position_id
  loadPositions(departmentId)
})

// ========== FOTO ==========

function onPhotoChange(event) {
  const file = event.target.files?.[0]
  if (!file) return

  photoFile.value = file
  if (photoPreview.value) URL.revokeObjectURL(photoPreview.value)
  photoPreview.value = URL.createObjectURL(file)
  delete errors.value.photo
}

function clearPhoto() {
  photoFile.value = null
  if (photoPreview.value) {
    URL.revokeObjectURL(photoPreview.value)
    photoPreview.value = null
  }
  if (fileInput.value) fileInput.value.value = ''
}

onBeforeUnmount(() => {
  if (photoPreview.value) URL.revokeObjectURL(photoPreview.value)
})

// ========== KELUARGA ==========

function addFamilyMember() {
  familyMembers.value.push({
    name: '',
    relation: '',
    gender: '',
    nik: '',
    date_of_birth: '',
    education: '',
    occupation: '',
    is_dependent: false,
    is_emergency_contact: false,
    emergency_phone: '',
  })
}

function removeFamilyMember(index) {
  familyMembers.value.splice(index, 1)
  // Nomor baris bergeser — galat per baris tidak lagi menunjuk baris yang benar.
  Object.keys(errors.value)
    .filter((key) => key.startsWith('families.'))
    .forEach((key) => delete errors.value[key])
}

// ========== VALIDASI PER LANGKAH ==========

const REQUIRED_BY_STEP = {
  1: [
    { field: 'name', label: 'Nama Lengkap' },
    { field: 'nik', label: 'NIK' },
    { field: 'gender', label: 'Jenis Kelamin' },
  ],
  2: [
    { field: 'work_base_id', label: 'Base Kerja' },
    { field: 'employment_status', label: 'Status Kepegawaian' },
    { field: 'join_date', label: 'Tanggal Masuk' },
  ],
}

function validateStep(step) {
  const next = { ...errors.value }
  let valid = true

  for (const { field, label } of REQUIRED_BY_STEP[step] ?? []) {
    delete next[field]
    if (!String(form.value[field] ?? '').trim()) {
      next[field] = `${label} wajib diisi.`
      valid = false
    }
  }

  if (step === 1) {
    // Pesan "wajib diisi" dari loop di atas jangan ditimpa saat NIK kosong.
    const nik = String(form.value.nik ?? '').trim()
    if (nik !== '' && nik.length !== 16) {
      next.nik = 'NIK harus 16 digit.'
      valid = false
    }
  }

  if (step === 3) {
    Object.keys(next)
      .filter((key) => key.startsWith('families.'))
      .forEach((key) => delete next[key])

    familyMembers.value.forEach((member, index) => {
      const filled = Object.entries(member).some(([, value]) =>
        typeof value === 'boolean' ? value : String(value ?? '').trim() !== ''
      )
      if (!filled) return

      if (!member.name.trim()) {
        next[`families.${index}.name`] = 'Nama anggota wajib diisi.'
        valid = false
      }
      if (!member.relation) {
        next[`families.${index}.relation`] = 'Hubungan wajib dipilih.'
        valid = false
      }
      if (!member.gender) {
        next[`families.${index}.gender`] = 'Jenis kelamin wajib dipilih.'
        valid = false
      }
    })
  }

  errors.value = next
  return valid
}

// ========== NAVIGASI ==========

function nextStep() {
  if (!validateStep(currentStep.value)) return
  if (currentStep.value < steps.length) currentStep.value++
}

function prevStep() {
  if (currentStep.value > 1) currentStep.value--
}

function goToStep(step) {
  currentStep.value = step
}

// ========== SIMPAN ==========

// Dipakai untuk melompat ke langkah yang memuat galat server.
const FIELD_STEP = {
  employee_code: 1, nip: 1, nik: 1, name: 1, gender: 1, photo: 1,
  place_of_birth: 1, date_of_birth: 1, email: 1, phone: 1, address: 1,
  department_id: 2, position_id: 2, work_base_id: 2, employment_status: 2,
  contract_type: 2, payroll_cycle: 2, join_date: 2, tenure_start_date: 2, ptkp: 2,
  bank_name: 2, bank_account_number: 2, bank_account_name: 2, bank_cabang: 2,
}

function firstErrorStep(fields) {
  return fields.reduce((lowest, field) => {
    const step = field.startsWith('families') ? 3 : (FIELD_STEP[field] ?? 1)
    return Math.min(lowest, step)
  }, steps.length)
}

function buildFormData() {
  const data = new FormData()

  // Field kosong sengaja tidak dikirim — semuanya nullable di backend, jadi
  // "tidak ada" dan "kosong" berarti sama.
  Object.entries(form.value).forEach(([key, value]) => {
    if (value === '' || value === null || value === undefined) return
    data.append(key, value)
  })

  if (photoFile.value) data.append('photo', photoFile.value)

  familyMembers.value
    .filter((member) => member.name.trim())
    .forEach((member, index) => {
      Object.entries(member).forEach(([key, value]) => {
        // Boolean harus 1/0 — aturan `boolean` Laravel menolak string "true"/"false".
        if (typeof value === 'boolean') {
          data.append(`families[${index}][${key}]`, value ? '1' : '0')
          return
        }
        if (value === '' || value === null || value === undefined) return
        data.append(`families[${index}][${key}]`, value)
      })
    })

  return data
}

function applyServerErrors(error) {
  const serverErrors = error.response?.data?.errors

  if (!serverErrors) {
    notification.error(error.message || 'Gagal menyimpan data karyawan.')
    return
  }

  const flat = {}
  Object.entries(serverErrors).forEach(([field, messages]) => {
    flat[field] = Array.isArray(messages) ? messages[0] : String(messages)
  })

  errors.value = { ...errors.value, ...flat }
  currentStep.value = firstErrorStep(Object.keys(flat))
  notification.error('Periksa kembali isian yang ditandai.')
}

function resetForm() {
  Object.keys(form.value).forEach((key) => {
    form.value[key] = ''
  })
  familyMembers.value = []
  positions.value = []
  clearPhoto()
  errors.value = {}
  currentStep.value = 1
}

async function submit(keepGoing = false) {
  // Seluruh langkah diperiksa lagi: pengguna bisa melompat mundur lewat stepper
  // dan mengosongkan isian setelah langkahnya dilewati.
  for (const step of [1, 2, 3]) {
    if (!validateStep(step)) {
      currentStep.value = step
      return
    }
  }

  submitting.value = true
  try {
    const res = await post('/api/v1/employees', buildFormData())
    const employee = res.data

    if (keepGoing) {
      notification.success(`Karyawan ${employee.name} berhasil ditambahkan.`)
      resetForm()
      return
    }

    notification.success(`Karyawan ${employee.name} berhasil ditambahkan.`)
    router.push(`/admin/employees/${employee.id}`)
  } catch (e) {
    applyServerErrors(e)
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  loadOrganization()
  loadConstants()
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Tambah Karyawan</h1>
        <p class="ui-page-sub">
          Data pribadi, penempatan awal, dan keluarga disimpan sekaligus sebagai satu karyawan.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="router.push(LIST_ROUTE)">
          <template #icon-left>
            <IconChevronLeft class="w-5 h-5" />
          </template>
          Kembali
        </BaseButton>
      </div>
    </div>

    <BaseCard>
      <Stepper
        :steps="steps"
        :current-step="currentStep"
        clickable
        class="mb-6"
        @step-click="goToStep"
      />

      <!-- ── Langkah 1: Data Pribadi ─────────────────────────────────── -->
      <div v-if="currentStep === 1" class="space-y-4">
        <h2 class="text-base font-semibold text-(--text-main)">Data Pribadi</h2>

        <div class="flex items-center gap-4">
          <div class="w-20 h-20 shrink-0 rounded-md border border-(--border-soft) overflow-hidden bg-(--bg-elevated) flex items-center justify-center">
            <img v-if="photoPreview" :src="photoPreview" alt="Pratinjau foto" class="w-full h-full object-cover">
            <i v-else class="bx bx-user text-3xl text-(--text-soft)"></i>
          </div>
          <div>
            <div class="ui-toolbar">
              <input
                ref="fileInput"
                type="file"
                accept="image/jpeg,image/png,image/webp"
                class="hidden"
                @change="onPhotoChange"
              >
              <BaseButton variant="secondary" size="sm" @click="fileInput?.click()">
                <template #icon-left>
                  <IconUpload class="w-4 h-4" />
                </template>
                Pilih Foto
              </BaseButton>
              <BaseButton v-if="photoPreview" variant="ghost" size="sm" @click="clearPhoto">
                <template #icon-left>
                  <IconX class="w-4 h-4" />
                </template>
                Hapus
              </BaseButton>
            </div>
            <p class="ui-help mt-1">JPG, PNG, atau WEBP. Maksimal 2 MB.</p>
            <p v-if="errors.photo" class="ui-error">{{ errors.photo }}</p>
          </div>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <TextInput
            v-model="form.employee_code"
            label="Kode Karyawan"
            placeholder="Kosongkan untuk dibuat otomatis"
            helper="Otomatis berformat EMP{YY}{0001} bila dikosongkan."
            :error="errors.employee_code"
          />
          <TextInput v-model="form.nip" label="NIP" placeholder="Nomor Induk Pegawai" :error="errors.nip" />
          <TextInput
            v-model="form.nik"
            label="NIK"
            placeholder="16 digit NIK KTP"
            required
            :error="errors.nik"
          />
          <TextInput
            v-model="form.name"
            label="Nama Lengkap"
            placeholder="Masukkan nama lengkap"
            required
            :error="errors.name"
          />
          <SelectInput
            v-model="form.gender"
            label="Jenis Kelamin"
            :options="genderOptions"
            placeholder="Pilih jenis kelamin"
            required
            :error="errors.gender"
          />
          <TextInput v-model="form.date_of_birth" label="Tanggal Lahir" type="date" :error="errors.date_of_birth" />
          <TextInput v-model="form.place_of_birth" label="Tempat Lahir" placeholder="Masukkan tempat lahir" :error="errors.place_of_birth" />
          <TextInput v-model="form.email" label="Email" type="email" placeholder="Masukkan email" :error="errors.email" />
          <TextInput v-model="form.phone" label="No. Telepon" placeholder="Masukkan no. telepon" :error="errors.phone" />
        </div>
        <TextInput v-model="form.address" label="Alamat" placeholder="Masukkan alamat lengkap" :error="errors.address" />
      </div>

      <!-- ── Langkah 2: Data Kepegawaian ─────────────────────────────── -->
      <div v-if="currentStep === 2" class="space-y-4">
        <h2 class="text-base font-semibold text-(--text-main)">Data Kepegawaian</h2>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <SelectInput
            v-model="form.department_id"
            label="Bagian"
            :options="departmentOptions"
            placeholder="Pilih bagian"
            :disabled="loadingOrganization"
            :error="errors.department_id"
          />
          <SelectInput
            v-model="form.position_id"
            label="Jabatan"
            :options="positionOptions"
            placeholder="Pilih jabatan"
            :disabled="!form.department_id || loadingPositions"
            :helper="!form.department_id ? 'Pilih bagian terlebih dahulu.' : ''"
            :error="errors.position_id"
          />
          <SelectInput
            v-model="form.work_base_id"
            label="Base Kerja"
            :options="workBaseOptions"
            placeholder="Pilih base kerja"
            required
            :disabled="loadingOrganization"
            :error="errors.work_base_id"
          />
          <SelectInput
            v-model="form.employment_status"
            label="Status Kepegawaian"
            :options="employmentStatusOptions"
            placeholder="Pilih status"
            required
            :error="errors.employment_status"
          />
          <SelectInput
            v-model="form.contract_type"
            label="Tipe Kontrak"
            :options="contractTypeOptions"
            placeholder="Pilih tipe kontrak (opsional)"
            :error="errors.contract_type"
          />
          <SelectInput
            v-model="form.payroll_cycle"
            label="Siklus Payroll"
            :options="payrollCycleOptions"
            placeholder="Pilih siklus payroll"
            :error="errors.payroll_cycle"
          />
          <SelectInput
            v-model="form.ptkp"
            label="Status PTKP"
            :options="ptkpOptions"
            placeholder="Pilih PTKP"
            :error="errors.ptkp"
          />
          <TextInput
            v-model="form.join_date"
            label="Tanggal Masuk"
            type="date"
            required
            :error="errors.join_date"
          />
          <TextInput
            v-model="form.tenure_start_date"
            label="Acuan Masa Kerja"
            type="date"
            helper="Kosongkan bila sama dengan tanggal masuk."
            :error="errors.tenure_start_date"
          />
        </div>

        <div class="pt-4 border-t border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main) mb-3">Data Bank (Opsional)</h3>
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <TextInput v-model="form.bank_name" label="Nama Bank" placeholder="BCA, BRI, Mandiri..." :error="errors.bank_name" />
            <TextInput v-model="form.bank_account_number" label="No. Rekening" placeholder="Nomor rekening" :error="errors.bank_account_number" />
            <TextInput v-model="form.bank_account_name" label="Nama Pemilik Rekening" placeholder="Nama sesuai rekening" :error="errors.bank_account_name" />
            <TextInput v-model="form.bank_cabang" label="Cabang Bank" placeholder="Cabang bank" :error="errors.bank_cabang" />
          </div>
        </div>
      </div>

      <!-- ── Langkah 3: Data Keluarga ────────────────────────────────── -->
      <div v-if="currentStep === 3" class="space-y-4">
        <div class="flex items-start justify-between gap-3">
          <div>
            <h2 class="text-base font-semibold text-(--text-main)">Data Keluarga</h2>
            <p class="text-sm text-(--text-muted)">
              Opsional — bisa ditambahkan nanti dari tab Keluarga di halaman Detail.
            </p>
          </div>
          <BaseButton variant="secondary" size="sm" @click="addFamilyMember">
            <template #icon-left>
              <IconPlus class="w-4 h-4" />
            </template>
            Tambah Anggota
          </BaseButton>
        </div>

        <div v-if="familyMembers.length === 0" class="ui-empty">
          Belum ada anggota keluarga.
        </div>

        <div
          v-for="(member, index) in familyMembers"
          :key="index"
          class="border border-(--border-soft) rounded-md p-4 space-y-4"
        >
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm font-medium text-(--text-main)">Anggota Keluarga {{ index + 1 }}</p>
            <button
              type="button"
              class="ui-row-action ui-row-action-danger"
              title="Hapus anggota"
              @click="removeFamilyMember(index)"
            >
              <IconTrash class="w-4 h-4" />
            </button>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <TextInput
              v-model="member.name"
              label="Nama"
              placeholder="Masukkan nama"
              required
              :error="errors[`families.${index}.name`]"
            />
            <SelectInput
              v-model="member.relation"
              label="Hubungan"
              :options="familyRelationOptions"
              placeholder="Pilih hubungan"
              required
              :error="errors[`families.${index}.relation`]"
            />
            <SelectInput
              v-model="member.gender"
              label="Jenis Kelamin"
              :options="genderOptions"
              placeholder="Pilih jenis kelamin"
              required
              :error="errors[`families.${index}.gender`]"
            />
            <TextInput v-model="member.nik" label="NIK" placeholder="NIK anggota (opsional)" :error="errors[`families.${index}.nik`]" />
            <TextInput v-model="member.date_of_birth" label="Tanggal Lahir" type="date" :error="errors[`families.${index}.date_of_birth`]" />
            <TextInput v-model="member.education" label="Pendidikan" placeholder="SD, SMP, SMA, S1..." :error="errors[`families.${index}.education`]" />
            <TextInput v-model="member.occupation" label="Pekerjaan" placeholder="Pekerjaan" :error="errors[`families.${index}.occupation`]" />
            <TextInput
              v-model="member.emergency_phone"
              label="Telepon Darurat"
              placeholder="No. telepon yang bisa dihubungi"
              :error="errors[`families.${index}.emergency_phone`]"
            />
          </div>

          <div class="ui-toolbar">
            <label class="flex items-center gap-2 text-sm text-(--text-main)">
              <input v-model="member.is_dependent" type="checkbox" class="ui-checkbox">
              Tanggungan PTKP
            </label>
            <label class="flex items-center gap-2 text-sm text-(--text-main)">
              <input v-model="member.is_emergency_contact" type="checkbox" class="ui-checkbox">
              Kontak Darurat
            </label>
          </div>
        </div>
      </div>

      <!-- ── Langkah 4: Ringkasan ────────────────────────────────────── -->
      <div v-if="currentStep === 4" class="space-y-4">
        <h2 class="text-base font-semibold text-(--text-main)">Ringkasan</h2>
        <p class="text-sm text-(--text-muted)">
          Periksa kembali sebelum disimpan. Data tersimpan sekaligus dalam satu transaksi.
        </p>

        <div class="flex items-center gap-4">
          <div class="w-16 h-16 shrink-0 rounded-md border border-(--border-soft) overflow-hidden bg-(--bg-elevated) flex items-center justify-center">
            <img v-if="photoPreview" :src="photoPreview" alt="Pratinjau foto" class="w-full h-full object-cover">
            <i v-else class="bx bx-user text-2xl text-(--text-soft)"></i>
          </div>
          <div>
            <p class="text-base font-semibold text-(--text-main)">{{ form.name || '-' }}</p>
            <p class="text-sm text-(--text-muted)">
              {{ form.employee_code || 'Kode dibuat otomatis' }} · NIK {{ form.nik || '-' }}
            </p>
          </div>
        </div>

        <div class="pt-4 border-t border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main) mb-3">Data Pribadi</h3>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <p class="ui-label">Jenis Kelamin</p>
              <p class="text-sm text-(--text-main)">{{ labelOf(genderOptions, form.gender) || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Tempat, Tanggal Lahir</p>
              <p class="text-sm text-(--text-main)">{{ form.place_of_birth || '-' }}, {{ form.date_of_birth || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Email</p>
              <p class="text-sm text-(--text-main)">{{ form.email || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">No. Telepon</p>
              <p class="text-sm text-(--text-main)">{{ form.phone || '-' }}</p>
            </div>
            <div class="sm:col-span-2">
              <p class="ui-label">Alamat</p>
              <p class="text-sm text-(--text-main)">{{ form.address || '-' }}</p>
            </div>
          </div>
        </div>

        <div class="pt-4 border-t border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main) mb-3">Data Kepegawaian</h3>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <p class="ui-label">Base Kerja</p>
              <p class="text-sm text-(--text-main)">{{ summaryPlacement.workBase || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Bagian</p>
              <p class="text-sm text-(--text-main)">{{ summaryPlacement.department }}</p>
            </div>
            <div>
              <p class="ui-label">Jabatan</p>
              <p class="text-sm text-(--text-main)">{{ summaryPlacement.position }}</p>
            </div>
            <div>
              <p class="ui-label">Status Kepegawaian</p>
              <p class="text-sm text-(--text-main)">{{ summaryPlacement.status || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Siklus Payroll</p>
              <p class="text-sm text-(--text-main)">{{ summaryPlacement.payrollCycle }}</p>
            </div>
            <div>
              <p class="ui-label">Tanggal Masuk</p>
              <p class="text-sm text-(--text-main)">{{ form.join_date || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Acuan Masa Kerja</p>
              <p class="text-sm text-(--text-main)">{{ form.tenure_start_date || form.join_date || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Status PTKP</p>
              <p class="text-sm text-(--text-main)">{{ form.ptkp || '-' }}</p>
            </div>
          </div>
        </div>

        <div class="pt-4 border-t border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main) mb-3">Bank</h3>
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <p class="ui-label">Nama Bank</p>
              <p class="text-sm text-(--text-main)">{{ form.bank_name || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">No. Rekening</p>
              <p class="text-sm text-(--text-main)">{{ form.bank_account_number || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Nama Pemilik Rekening</p>
              <p class="text-sm text-(--text-main)">{{ form.bank_account_name || '-' }}</p>
            </div>
            <div>
              <p class="ui-label">Cabang Bank</p>
              <p class="text-sm text-(--text-main)">{{ form.bank_cabang || '-' }}</p>
            </div>
          </div>
        </div>

        <div class="pt-4 border-t border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main) mb-3">
            Data Keluarga
            <span class="font-normal text-(--text-muted)">
              ({{ familyMembers.filter((member) => member.name.trim()).length }} anggota)
            </span>
          </h3>
          <ul v-if="familyMembers.some((member) => member.name.trim())" class="space-y-1">
            <li
              v-for="(member, index) in familyMembers.filter((item) => item.name.trim())"
              :key="index"
              class="text-sm text-(--text-main)"
            >
              {{ member.name }} · {{ labelOf(familyRelationOptions, member.relation) || '-' }}
              <span v-if="member.is_dependent" class="text-(--text-muted)">· tanggungan PTKP</span>
            </li>
          </ul>
          <p v-else class="text-sm text-(--text-muted)">Belum ada anggota keluarga.</p>
        </div>
      </div>

      <!-- ── Navigasi ────────────────────────────────────────────────── -->
      <div class="flex justify-between mt-6 pt-4 border-t border-(--border-soft)">
        <BaseButton v-if="currentStep > 1" variant="secondary" @click="prevStep">
          Sebelumnya
        </BaseButton>
        <div v-else />

        <div class="ui-toolbar">
          <BaseButton v-if="currentStep < steps.length" @click="nextStep">
            Selanjutnya
          </BaseButton>
          <template v-else>
            <BaseButton variant="secondary" :loading="submitting" @click="submit(true)">
              Simpan &amp; Tambah Lagi
            </BaseButton>
            <BaseButton :loading="submitting" @click="submit(false)">
              Simpan Karyawan
            </BaseButton>
          </template>
        </div>
      </div>
    </BaseCard>
  </div>
</template>
