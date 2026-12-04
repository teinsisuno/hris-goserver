<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import { IconChevronLeft, IconRefresh, IconUpload, IconX } from '../../../../Components/Icons/index.js'
// Daftar opsi dipakai bersama halaman sunting-di-tempat Detail Karyawan —
// jangan menyalinnya kembali ke sini.
import {
  genderOptions,
  bloodTypeOptions,
  maritalStatusOptions,
  ptkpOptions,
} from './employeeFormOptions'

/**
 * Edit Karyawan — identitas & biodata saja.
 *
 * Penempatan dan status kepegawaian **tidak** diubah dari sini: keduanya milik
 * periode kerja, dan diubah lewat mesin masa kerja di Pergerakan Karyawan
 * (dokumen 04 B1). Backend menegakkannya dengan aturan `prohibited`, jadi
 * menyembunyikan field-nya di sini bukan satu-satunya pengaman.
 *
 * Bentuk payload `GET /employees/{id}` bersarang (`profile.*`, `placement.*`),
 * jadi pemetaan ke form dilakukan eksplisit — bukan menyalin kunci mentah.
 */
const router = useRouter()
const route = useRoute()
const notification = useNotificationStore()
const permission = usePermissionStore()
const { get, post, put } = useApi()

const employeeId = computed(() => Number(route.params.id))
const detailRoute = computed(() => `/admin/employees/${employeeId.value}`)
const LIST_ROUTE = '/admin/employees/daftar-karyawan'

const loading = ref(true)
const submitting = ref(false)
const employee = ref(null)
const errors = ref({})

const form = ref({
  employee_code: '',
  nip: '',
  nik: '',
  name: '',
  gender: '',
  place_of_birth: '',
  date_of_birth: '',
  religion: '',
  blood_type: '',
  marital_status: '',
  address: '',
  postal_code: '',
  phone: '',
  email: '',
  npwp: '',
  has_npwp: false,
  ptkp: '',
  bpjs_ketenagakerjaan: '',
  bpjs_kesehatan: '',
  bank_name: '',
  bank_account_number: '',
  bank_account_name: '',
  bank_cabang: '',
})

const photoFile = ref(null)
const photoPreview = ref(null)
const removePhoto = ref(false)
const fileInput = ref(null)

const placementSummary = computed(() => {
  const placement = employee.value?.placement
  if (!placement) return 'Belum ada penempatan berjalan'

  return [
    placement.position?.name,
    placement.department?.name,
    placement.work_base ? `${placement.work_base.code} — ${placement.work_base.name}` : null,
  ].filter(Boolean).join(' · ') || 'Belum ada penempatan berjalan'
})

// ========== PEMUATAN ==========

async function fetchEmployee() {
  loading.value = true
  try {
    const res = await get(`/api/v1/employees/${employeeId.value}`)
    const data = res.data
    const profile = data.profile ?? {}

    employee.value = data

    form.value = {
      employee_code: data.employee_code ?? '',
      nip: data.nip ?? '',
      nik: data.nik ?? '',
      name: data.name ?? '',
      gender: profile.gender ?? '',
      place_of_birth: profile.place_of_birth ?? '',
      date_of_birth: profile.date_of_birth ?? '',
      religion: profile.religion ?? '',
      blood_type: profile.blood_type ?? '',
      marital_status: profile.marital_status ?? '',
      address: profile.address ?? '',
      postal_code: profile.postal_code ?? '',
      phone: profile.phone ?? '',
      email: profile.email ?? '',
      npwp: profile.npwp ?? '',
      has_npwp: Boolean(profile.has_npwp),
      ptkp: profile.ptkp ?? '',
      bpjs_ketenagakerjaan: profile.bpjs_ketenagakerjaan ?? '',
      bpjs_kesehatan: profile.bpjs_kesehatan ?? '',
      bank_name: profile.bank_name ?? '',
      bank_account_number: profile.bank_account_number ?? '',
      bank_account_name: profile.bank_account_name ?? '',
      bank_cabang: profile.bank_cabang ?? '',
    }

    photoPreview.value = data.photo_url ?? null
  } catch (e) {
    notification.error(e.message || 'Gagal memuat data karyawan.')
    router.push(LIST_ROUTE)
  } finally {
    loading.value = false
  }
}

// ========== FOTO ==========

function onPhotoChange(event) {
  const file = event.target.files?.[0]
  if (!file) return

  if (photoPreview.value?.startsWith('blob:')) URL.revokeObjectURL(photoPreview.value)

  photoFile.value = file
  removePhoto.value = false
  photoPreview.value = URL.createObjectURL(file)
  delete errors.value.photo
}

function clearPhoto() {
  photoFile.value = null
  removePhoto.value = true

  if (photoPreview.value?.startsWith('blob:')) URL.revokeObjectURL(photoPreview.value)
  photoPreview.value = null

  if (fileInput.value) fileInput.value.value = ''
}

onBeforeUnmount(() => {
  if (photoPreview.value?.startsWith('blob:')) URL.revokeObjectURL(photoPreview.value)
})

// ========== SIMPAN ==========

function validate() {
  const next = {}

  if (!form.value.name.trim()) next.name = 'Nama Lengkap wajib diisi.'

  if (!form.value.nik.trim()) {
    next.nik = 'NIK wajib diisi.'
  } else if (form.value.nik.trim().length !== 16) {
    next.nik = 'NIK harus 16 digit.'
  }

  if (!form.value.gender) next.gender = 'Jenis Kelamin wajib dipilih.'

  errors.value = next
  return Object.keys(next).length === 0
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
  notification.error('Periksa kembali isian yang ditandai.')
}

async function submit() {
  if (!validate()) return

  submitting.value = true
  try {
    if (photoFile.value || removePhoto.value) {
      // PHP tidak mem-parsing multipart pada PUT — kirim POST + `_method=PUT`.
      const data = new FormData()
      data.append('_method', 'PUT')

      Object.entries(form.value).forEach(([key, value]) => {
        if (typeof value === 'boolean') {
          data.append(key, value ? '1' : '0')
          return
        }
        if (value === '' || value === null || value === undefined) return
        data.append(key, value)
      })

      if (photoFile.value) data.append('photo', photoFile.value)
      if (removePhoto.value) data.append('remove_photo', '1')

      await post(`/api/v1/employees/${employeeId.value}`, data)
    } else {
      await put(`/api/v1/employees/${employeeId.value}`, form.value)
    }

    notification.success('Data karyawan berhasil diperbarui.')
    router.push(detailRoute.value)
  } catch (e) {
    applyServerErrors(e)
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  if (!permission.canUpdate('employees')) {
    router.replace(LIST_ROUTE)
    return
  }

  fetchEmployee()
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">
          <template v-if="employee">Edit Karyawan — {{ employee.name }} ({{ employee.employee_code }})</template>
          <template v-else>Edit Karyawan</template>
        </h1>
        <p class="ui-page-sub">
          Penempatan berjalan: {{ placementSummary }}. Penempatan &amp; status tidak diubah dari halaman ini.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="router.push(detailRoute)">
          <template #icon-left>
            <IconChevronLeft class="w-5 h-5" />
          </template>
          Kembali
        </BaseButton>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <IconRefresh class="w-6 h-6 animate-spin" />
      <span>Memuat data karyawan...</span>
    </div>

    <template v-else-if="employee">
      <BaseCard>
        <template #title>Foto</template>

        <div class="flex items-center gap-4">
          <div class="w-20 h-20 shrink-0 rounded-md border border-(--border-soft) overflow-hidden bg-(--bg-elevated) flex items-center justify-center">
            <img v-if="photoPreview" :src="photoPreview" :alt="employee.name" class="w-full h-full object-cover">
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
                Ganti Foto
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
      </BaseCard>

      <BaseCard>
        <template #title>Identitas &amp; Biodata</template>

        <div class="space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <TextInput
              v-model="form.employee_code"
              label="Kode Karyawan"
              placeholder="Kode unik karyawan"
              helper="Kosongkan untuk memakai kode yang sekarang."
              :error="errors.employee_code"
            />
            <TextInput v-model="form.nip" label="NIP" placeholder="Nomor Induk Pegawai" :error="errors.nip" />
            <TextInput v-model="form.nik" label="NIK" placeholder="16 digit NIK KTP" required :error="errors.nik" />
            <TextInput v-model="form.name" label="Nama Lengkap" placeholder="Masukkan nama lengkap" required :error="errors.name" />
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
            <TextInput v-model="form.religion" label="Agama" placeholder="Masukkan agama" :error="errors.religion" />
            <SelectInput
              v-model="form.blood_type"
              label="Golongan Darah"
              :options="bloodTypeOptions"
              placeholder="Pilih golongan darah"
              :error="errors.blood_type"
            />
            <SelectInput
              v-model="form.marital_status"
              label="Status Kawin"
              :options="maritalStatusOptions"
              placeholder="Pilih status kawin"
              :error="errors.marital_status"
            />
            <TextInput v-model="form.email" label="Email" type="email" placeholder="Masukkan email" :error="errors.email" />
            <TextInput v-model="form.phone" label="No. Telepon" placeholder="Masukkan no. telepon" :error="errors.phone" />
            <TextInput v-model="form.postal_code" label="Kode Pos" placeholder="Kode pos" :error="errors.postal_code" />
          </div>
          <TextInput v-model="form.address" label="Alamat" placeholder="Masukkan alamat lengkap" :error="errors.address" />
        </div>
      </BaseCard>

      <BaseCard>
        <template #title>Bank &amp; Pajak</template>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <TextInput v-model="form.npwp" label="NPWP" placeholder="Nomor NPWP" :error="errors.npwp" />
          <SelectInput
            v-model="form.ptkp"
            label="Status PTKP"
            :options="ptkpOptions"
            placeholder="Pilih PTKP"
            :error="errors.ptkp"
          />
          <TextInput
            v-model="form.bpjs_ketenagakerjaan"
            label="BPJS Ketenagakerjaan"
            placeholder="Nomor BPJS Ketenagakerjaan"
            :error="errors.bpjs_ketenagakerjaan"
          />
          <TextInput
            v-model="form.bpjs_kesehatan"
            label="BPJS Kesehatan"
            placeholder="Nomor BPJS Kesehatan"
            :error="errors.bpjs_kesehatan"
          />
          <TextInput v-model="form.bank_name" label="Nama Bank" placeholder="BCA, BRI, Mandiri..." :error="errors.bank_name" />
          <TextInput v-model="form.bank_account_number" label="No. Rekening" placeholder="Nomor rekening" :error="errors.bank_account_number" />
          <TextInput v-model="form.bank_account_name" label="Nama Pemilik Rekening" placeholder="Nama sesuai rekening" :error="errors.bank_account_name" />
          <TextInput v-model="form.bank_cabang" label="Cabang Bank" placeholder="Cabang bank" :error="errors.bank_cabang" />
        </div>

        <label class="flex items-center gap-2 text-sm text-(--text-main) mt-4">
          <input v-model="form.has_npwp" type="checkbox" class="ui-checkbox">
          Karyawan memiliki NPWP
        </label>
      </BaseCard>

      <div class="flex justify-end ui-toolbar">
        <BaseButton variant="secondary" @click="router.push(detailRoute)">
          Batal
        </BaseButton>
        <BaseButton :loading="submitting" @click="submit">
          Simpan Perubahan
        </BaseButton>
      </div>
    </template>
  </div>
</template>
