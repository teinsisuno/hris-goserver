<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useDate } from '../../../../composables/useDate'
import { useAuthStore } from '../../../../Stores/auth'
import { usePermissionStore } from '../../../../Stores/permission'
import { useNotificationStore } from '../../../../Stores/notification'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Badge from '../../../../Components/Badge.vue'
import StatusBadge from '../../../../Components/StatusBadge.vue'
import Dropdown from '../../../../Components/Dropdown.vue'
import TextInput from '../../../../Components/TextInput.vue'
import { IconChevronLeft, IconPencil, IconUpload, IconX } from '../../../../Components/Icons/index.js'
import {
  genderOptions,
  bloodTypeOptions,
  maritalStatusOptions,
  ptkpOptions,
} from './employeeFormOptions'
import DetailRow from './Components/DetailRow.vue'
import DetailEditControl from './Components/DetailEditControl.vue'
import TabKontrak from './Components/TabKontrak.vue'
import TabGaji from './Components/TabGaji.vue'
import TabKompensasi from './Components/TabKompensasi.vue'
import TabKeluarga from './Components/TabKeluarga.vue'
import TabDokumen from './Components/TabDokumen.vue'
import TabRiwayatKerja from './Components/TabRiwayatKerja.vue'
import ModalPengakhiran from '../PengelolaanKaryawan/Components/ModalPengakhiran.vue'
import ModalRekrutUlang from '../PengelolaanKaryawan/Components/ModalRekrutUlang.vue'

/**
 * Halaman Detail Karyawan (dokumen 04 §4).
 *
 * Susunan yang diminta pemilik produk 2 Okt 2026 (E11):
 *   - judul halaman seperti halaman lain ("Detail Karyawan"),
 *   - isi dua kolom: **kiri** foto + profil dasar, **kanan** rincian karyawan,
 *   - tab di bawahnya, karena tab di sini bagian dari halaman, bukan halamannya.
 *
 * Tab di sini **boleh ditulis** sejak rancangan ulang Pengelolaan Karyawan
 * (`notes/pengelolaan-karyawan-ulang.md` K7/K8, 19 Okt 2026) — keputusan E13
 * ("tab baca-saja") dicabut untuk Kontrak, Gaji, Riwayat Pekerjaan, dan
 * Kompensasi. Keluarga & Dokumen tetap seperti sebelumnya (K5).
 *
 * Susunan tab: **Riwayat Pekerjaan** lebih dulu, karena halaman ini dibuka dari
 * daftar Pengelolaan Karyawan (`?tab=riwayat-kerja`) dan justru riwayat itulah
 * yang dicari HR saat memeriksa status kepegawaian seseorang.
 *
 * Tiap tab memuat datanya sendiri supaya berpindah tab tidak memuat ulang yang
 * tidak perlu; halaman ini hanya menyediakan profil + id karyawan.
 */
const route = useRoute()
const router = useRouter()
const { get, post, put } = useApi()
const { format: formatDate } = useDate()
const auth = useAuthStore()
const permission = usePermissionStore()
const notification = useNotificationStore()

const employeeId = computed(() => route.params.id)

const employee = ref(null)
const loading = ref(true)

/* ── Sunting di tempat ────────────────────────────────────────────────────
 *
 * Pemilik produk (19 Nov 2026): tombol Edit Karyawan tidak lagi berpindah ke
 * halaman /edit, melainkan mengubah field identitas di tempat. Yang disunting
 * hanya identitas + biodata + bank/pajak — **Data Kepegawaian tetap baca-saja**,
 * karena penempatan & status milik riwayat kerja dan server menolaknya
 * (`prohibited` di `EmployeeApiController::update`).
 *
 * Halaman /admin/employees/:id/edit tetap ada dan tidak diubah; ia hanya tidak
 * lagi dituju dari sini.
 */
const editing = ref(false)
const submitting = ref(false)
const errors = ref({})

function emptyForm() {
  return {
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
  }
}

const form = ref(emptyForm())

const photoFile = ref(null)
const photoPreview = ref(null)
const removePhoto = ref(false)
const fileInput = ref(null)

/** Pemetaan payload bersarang (`profile.*`) ke form — sama dengan halaman Edit. */
function fillForm(data) {
  const profile = data?.profile ?? {}

  form.value = {
    employee_code: data?.employee_code ?? '',
    nip: data?.nip ?? '',
    nik: data?.nik ?? '',
    name: data?.name ?? '',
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
}

function releasePhotoPreview() {
  if (photoPreview.value?.startsWith('blob:')) URL.revokeObjectURL(photoPreview.value)
}

function resetEditState() {
  releasePhotoPreview()
  photoFile.value = null
  photoPreview.value = null
  removePhoto.value = false
  errors.value = {}
}

function startEdit() {
  fillForm(employee.value)
  photoPreview.value = employee.value?.photo_url ?? null
  errors.value = {}
  editing.value = true
}

function cancelEdit() {
  resetEditState()
  editing.value = false
}

function onPhotoChange(event) {
  const file = event.target.files?.[0]
  if (!file) return

  releasePhotoPreview()
  photoFile.value = file
  removePhoto.value = false
  photoPreview.value = URL.createObjectURL(file)
  delete errors.value.photo
}

function clearPhoto() {
  releasePhotoPreview()
  photoFile.value = null
  removePhoto.value = true
  photoPreview.value = null

  if (fileInput.value) fileInput.value.value = ''
}

onBeforeUnmount(releasePhotoPreview)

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
        // Hanya null/undefined yang dilewati. String kosong **harus** ikut
        // terkirim: kalau tidak, menghapus isian opsional (telepon, alamat,
        // rekening) tidak terjadi apa-apa saat fotonya ikut diganti — berbeda
        // dari jalur PUT JSON di bawah, yang mengirim '' apa adanya.
        if (value === null || value === undefined) return
        data.append(key, value)
      })

      if (photoFile.value) data.append('photo', photoFile.value)
      if (removePhoto.value) data.append('remove_photo', '1')

      await post(`/api/v1/employees/${employeeId.value}`, data)
    } else {
      await put(`/api/v1/employees/${employeeId.value}`, form.value)
    }

    notification.success('Data karyawan berhasil diperbarui.')
    await loadEmployee()
    resetEditState()
    editing.value = false
  } catch (e) {
    applyServerErrors(e)
  } finally {
    submitting.value = false
  }
}

// Tab Kontrak, Gaji, dan Kompensasi hanya muncul bila pemakainya memang punya
// permission modulnya — jangan tampilkan tombol yang API-nya akan menolak
// (dokumen 00 S5).
const tabs = computed(() => {
  const items = [{ key: 'riwayat-kerja', label: 'Riwayat Pekerjaan', icon: 'bx bx-history' }]

  if (permission.canView('employee_salaries')) {
    items.push({ key: 'gaji', label: 'Gaji', icon: 'bx bx-money' })
  }

  if (permission.canView('employee_contracts')) {
    items.push({ key: 'kontrak', label: 'Kontrak', icon: 'bx bx-file' })
  }

  if (permission.canView('employee_compensations')) {
    items.push({ key: 'kompensasi', label: 'Kompensasi', icon: 'bx bx-receipt' })
  }

  items.push(
    { key: 'keluarga', label: 'Keluarga', icon: 'bx bx-group' },
    { key: 'dokumen', label: 'Dokumen', icon: 'bx bx-folder' },
  )

  return items
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  return tabs.value.some((tab) => tab.key === value) ? value : tabs.value[0]?.key
})

const profile = computed(() => employee.value?.profile ?? null)
const placement = computed(() => employee.value?.placement ?? null)

const initials = computed(() =>
  (employee.value?.name || '')
    .split(' ')
    .slice(0, 2)
    .map((part) => part.charAt(0).toUpperCase())
    .join(''),
)

// "Direktur · BASE-01 — Utama · 5 tahun 7 bulan"
const ringkasanPenempatan = computed(() => {
  const parts = []

  if (placement.value?.position?.name) parts.push(placement.value.position.name)
  if (placement.value?.work_base) {
    parts.push(`${placement.value.work_base.code} — ${placement.value.work_base.name}`)
  }
  if (employee.value?.tenure?.label) parts.push(employee.value.tenure.label)

  return parts
})

const bankLine = computed(() => {
  if (!profile.value?.bank_name && !profile.value?.bank_account_number) return null

  return [profile.value.bank_name, profile.value.bank_account_number]
    .filter(Boolean)
    .join(' · ')
})

const tempatTanggalLahir = computed(() => {
  const tempat = profile.value?.place_of_birth
  const tanggal = profile.value?.date_of_birth

  if (!tempat && !tanggal) return null

  return [tempat, tanggal ? formatDate(tanggal) : null].filter(Boolean).join(', ')
})

/**
 * Profil dasar — kolom kiri, hal yang dibaca sekilas.
 *
 * `key` menandai kolom form yang dipakai saat menyunting di tempat; baris tanpa
 * `key` tetap baca-saja.
 */
const profilDasar = computed(() => [
  { label: 'Kode Karyawan', value: employee.value?.employee_code, key: 'employee_code', type: 'text' },
  { label: 'NIK', value: employee.value?.nik, key: 'nik', type: 'text', required: true },
  { label: 'NIP', value: employee.value?.nip, key: 'nip', type: 'text' },
  { label: 'Telepon', value: profile.value?.phone, key: 'phone', type: 'text' },
  { label: 'Email', value: profile.value?.email, key: 'email', type: 'email' },
])

/**
 * Rincian karyawan — kolom kanan. Disusun sebagai data, bukan markup berulang,
 * supaya menambah kolom cukup satu baris di sini.
 */
const rincian = computed(() => {
  const p = profile.value ?? {}
  const pl = placement.value ?? {}

  return [
    {
      title: 'Data Pribadi',
      rows: [
        {
          label: 'Tempat, Tanggal Lahir',
          value: tempatTanggalLahir.value,
          key: 'place_of_birth',
          type: 'place_date',
        },
        { label: 'Jenis Kelamin', value: p.gender_label, key: 'gender', type: 'select', options: genderOptions, required: true },
        { label: 'Agama', value: p.religion, key: 'religion', type: 'text' },
        { label: 'Golongan Darah', value: p.blood_type, key: 'blood_type', type: 'select', options: bloodTypeOptions },
        { label: 'Status Kawin', value: p.marital_status, key: 'marital_status', type: 'select', options: maritalStatusOptions },
        { label: 'Alamat', value: p.address, key: 'address', type: 'textarea' },
        { label: 'Kode Pos', value: p.postal_code, key: 'postal_code', type: 'text' },
      ],
    },
    {
      // Penempatan & status milik riwayat kerja — sengaja tanpa `key` supaya
      // tidak pernah berubah jadi kontrol di sini.
      title: 'Data Kepegawaian',
      rows: [
        { label: 'Base Kerja', value: pl.work_base ? `${pl.work_base.code} — ${pl.work_base.name}` : null },
        { label: 'Bagian', value: pl.department?.name },
        { label: 'Jabatan', value: pl.position?.name },
        { label: 'Status Kepegawaian', value: pl.employment_status_label },
        // HL dan Kontrak sama-sama berstatus "Kontrak" — jenis perjanjiannya yang
        // membedakan (lihat juga EmployeeProfileCard.vue di halaman pengelolaan).
        { label: 'Tipe Kontrak', value: pl.contract_type_label },
        { label: 'Siklus Payroll', value: pl.payroll_cycle_label },
        { label: 'Tanggal Masuk', value: pl.start_date ? formatDate(pl.start_date) : null },
        { label: 'Acuan Masa Kerja', value: pl.tenure_start_date ? formatDate(pl.tenure_start_date) : null },
        { label: 'Masa Kerja', value: employee.value?.tenure?.label },
        { label: 'Alasan Penempatan', value: pl.change_reason_label },
      ],
    },
    {
      title: 'Bank & Pajak',
      rows: [
        { label: 'NPWP', value: p.npwp, key: 'npwp', type: 'npwp' },
        { label: 'Status PTKP', value: p.ptkp, key: 'ptkp', type: 'select', options: ptkpOptions },
        // Saat menyunting, bank dipecah jadi dua kolom — nilai gabungan hanya
        // masuk akal untuk dibaca, bukan untuk diisi.
        ...(editing.value
          ? [
              { label: 'Nama Bank', key: 'bank_name', type: 'text' },
              { label: 'No. Rekening', key: 'bank_account_number', type: 'text' },
            ]
          : [{ label: 'Bank', value: bankLine.value }]),
        { label: 'Nama Pemilik Rekening', value: p.bank_account_name, key: 'bank_account_name', type: 'text' },
        { label: 'Cabang Bank', value: p.bank_cabang, key: 'bank_cabang', type: 'text' },
        { label: 'BPJS Ketenagakerjaan', value: p.bpjs_ketenagakerjaan, key: 'bpjs_ketenagakerjaan', type: 'text' },
        { label: 'BPJS Kesehatan', value: p.bpjs_kesehatan, key: 'bpjs_kesehatan', type: 'text' },
      ],
    },
  ]
})

async function loadEmployee() {
  const res = await get(`/api/v1/employees/${employeeId.value}`)
  employee.value = res.data
}

async function fetchEmployee() {
  loading.value = true

  try {
    await loadEmployee()
  } catch {
    employee.value = null
  } finally {
    loading.value = false
  }
}

/**
 * Muat ulang payload karyawan **tanpa** memunculkan skeleton: dipakai setelah
 * pembatalan pengakhiran di tab Riwayat Pekerjaan, supaya badge status & tombol
 * Pengakhiran di kepala halaman ikut berubah tanpa melepas tab yang sedang dibuka.
 */
async function refreshEmployee() {
  try {
    await loadEmployee()
  } catch {
    // Data lama dibiarkan tampil; kegagalan sudah dilaporkan di tab.
  }
}

/* ── Pengakhiran masa kerja ──────────────────────────────────────────── */
//
// Tombolnya ada di kepala halaman, bukan di daftar: daftar hanya punya aksi
// cepat per baris, sedangkan halaman ini tempat HR memeriksa profil sebelum
// memutuskan. Modal & endpoint-nya sama dengan yang dipakai daftar.
const AKSI_PENGAKHIRAN = [
  { key: 'resign', label: 'Resign', type: 'resign', icon: 'bx bx-log-out' },
  { key: 'fired', label: 'PHK', type: 'fired', icon: 'bx bx-user-x' },
  { key: 'retirement', label: 'Pensiun', type: 'retirement', icon: 'bx bx-time-five' },
  { key: 'contract_end', label: 'Habis Kontrak', type: 'contract_end', icon: 'bx bx-calendar-x' },
  { key: 'death', label: 'Meninggal', type: 'death', icon: 'bx bx-plus-medical' },
]

const termination = ref({ show: false, type: '' })

const canTerminate = computed(() => permission.canCreate('employee_movements'))
// Superadmin boleh mencatat pengakhiran untuk karyawan yang sudah nonaktif —
// satu-satunya jalan memperbaiki periode yang tertinggal terbuka akibat impor.
const canOpenTermination = computed(() => employee.value?.is_active || auth.isSuperadmin)

/* ── Rekrut ulang ────────────────────────────────────────────────────── */
// Rehire menulis periode kerja sekaligus kontrak, jadi butuh kedua izin create.
const rehire = ref(false)
const riwayatRef = ref(null)
const canRehire = computed(
  () => !employee.value?.is_active
    && permission.canCreate('employee_movements')
    && permission.canCreate('employee_contracts'),
)

async function onRehireSuccess() {
  rehire.value = false
  await fetchEmployee()
  // Tab Riwayat Pekerjaan memuat datanya sendiri; kalau masih terpasang, segarkan.
  riwayatRef.value?.refresh?.()
}

function openTermination(aksi) {
  termination.value = { show: true, type: aksi.type }
}

function closeTermination() {
  termination.value = { show: false, type: '' }
}

async function onTerminationSuccess() {
  closeTermination()
  await fetchEmployee()
}

onMounted(fetchEmployee)

/**
 * Halaman ini bisa berganti karyawan tanpa pernah di-mount ulang (router
 * memakai ulang komponen saat hanya parameter yang berubah). Kalau mode sunting
 * sedang terbuka, form masih berisi data karyawan sebelumnya — menyimpan akan
 * menuliskan identitas orang lain ke karyawan yang baru dibuka. Tutup mode
 * sunting dan muat ulang begitu id-nya berganti.
 */
watch(employeeId, () => {
  cancelEdit()
  fetchEmployee()
})
</script>

<template>
  <div class="ui-page">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data karyawan…</p>
    </div>

    <template v-else-if="employee">
      <div class="ui-page-head">
        <div>
          <h1 class="ui-page-title">Detail Karyawan</h1>
          <p class="ui-page-sub">{{ employee.name }} · {{ employee.employee_code }}</p>
        </div>

        <div class="ui-toolbar">
          <template v-if="editing">
            <BaseButton variant="secondary" :disabled="submitting" @click="cancelEdit">
              Batal
            </BaseButton>
            <BaseButton :loading="submitting" @click="submit">
              Simpan
            </BaseButton>
          </template>

          <template v-else>
            <BaseButton variant="ghost" @click="router.push('/admin/employees/daftar-karyawan')">
              <template #icon-left>
                <IconChevronLeft class="w-4 h-4" />
              </template>
              Kembali
            </BaseButton>

            <BaseButton :disabled="!permission.canUpdate('employees')" @click="startEdit">
              <template #icon-left>
                <IconPencil class="w-4 h-4" />
              </template>
              Edit Karyawan
            </BaseButton>
          </template>

          <Dropdown v-if="!editing && canTerminate && canOpenTermination" position="right" width="w-52">
            <template #trigger>
              <BaseButton variant="danger">
                <template #icon-left><i class="bx bx-log-out text-base"></i></template>
                Pengakhiran
              </BaseButton>
            </template>

            <template #content="{ close }">
              <p class="px-3 py-1 text-xs font-semibold uppercase tracking-wider text-(--text-muted)">
                Pengakhiran masa kerja
              </p>
              <button
                v-for="aksi in AKSI_PENGAKHIRAN"
                :key="aksi.key"
                class="flex w-full items-center gap-2 px-3 py-2 text-sm text-(--text-main) hover:bg-(--bg-elevated)"
                @click="openTermination(aksi); close()"
              >
                <i :class="[aksi.icon, 'text-base text-(--danger)']"></i>
                {{ aksi.label }}
              </button>
            </template>
          </Dropdown>

          <BaseButton v-if="!editing && canRehire" variant="primary" @click="rehire = true">
            <template #icon-left><i class="bx bx-user-plus text-base"></i></template>
            Rekrut Ulang
          </BaseButton>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
        <!-- ── Kiri: foto + profil dasar ──────────────────────────────── -->
        <BaseCard>
          <div class="flex flex-col items-center text-center">
            <button
              v-if="editing"
              type="button"
              class="w-32 h-32 rounded-md overflow-hidden border border-dashed border-(--border-strong) bg-(--bg-elevated) flex items-center justify-center hover:border-(--primary)"
              title="Klik untuk mengganti foto"
              @click="fileInput?.click()"
            >
              <img
                v-if="photoPreview"
                :src="photoPreview"
                :alt="employee.name"
                class="w-full h-full object-cover"
              />
              <span v-else class="text-3xl font-semibold text-(--text-muted)">{{ initials }}</span>
            </button>

            <div
              v-else
              class="w-32 h-32 rounded-md overflow-hidden border border-(--border-soft) bg-(--bg-elevated) flex items-center justify-center"
            >
              <img
                v-if="employee.photo_url"
                :src="employee.photo_url"
                :alt="employee.name"
                class="w-full h-full object-cover"
              />
              <span v-else class="text-3xl font-semibold text-(--text-muted)">{{ initials }}</span>
            </div>

            <input
              ref="fileInput"
              type="file"
              accept="image/jpeg,image/png,image/webp"
              class="hidden"
              @change="onPhotoChange"
            />

            <div v-if="editing" class="flex items-center gap-1 mt-2">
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

            <p v-if="editing && errors.photo" class="ui-error mt-1">{{ errors.photo }}</p>
            <p v-else-if="editing" class="ui-help mt-1">JPG, PNG, atau WEBP. Maksimal 2 MB.</p>

            <TextInput
              v-if="editing"
              v-model="form.name"
              class="mt-3 w-full"
              required
              :error="errors.name"
            />
            <h2 v-else class="mt-3 text-base font-semibold text-(--text-main)">{{ employee.name }}</h2>
            <p class="text-sm text-(--text-muted)">{{ employee.employee_code }}</p>

            <div class="flex items-center justify-center gap-2 mt-2 flex-wrap">
              <StatusBadge
                :label="placement?.employment_status_label"
                :warna="placement?.employment_status_warna"
                :kode="placement?.employment_status"
              />
              <Badge :variant="employee.is_active ? 'success' : 'danger'">
                {{ employee.is_active ? 'Aktif' : 'Nonaktif' }}
              </Badge>
            </div>

            <p v-if="ringkasanPenempatan.length" class="mt-2 text-sm text-(--text-muted)">
              {{ ringkasanPenempatan.join(' · ') }}
            </p>

            <Badge v-if="!employee.has_account" variant="neutral" class="mt-2">Tanpa akun</Badge>
          </div>

          <dl class="space-y-2 mt-4 pt-4 border-t border-(--border-soft)">
            <DetailRow
              v-for="row in profilDasar"
              :key="row.label"
              :label="row.label"
              :value="row.value"
              :editing="editing && Boolean(row.key)"
              :required="Boolean(row.required)"
            >
              <DetailEditControl v-if="row.key" :row="row" :model="form" :errors="errors" />
            </DetailRow>
          </dl>
        </BaseCard>

        <!-- ── Kanan: rincian karyawan ────────────────────────────────── -->
        <div class="md:col-span-2">
          <BaseCard>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div v-for="section in rincian" :key="section.title">
                <h3 class="text-sm font-semibold text-(--text-main) mb-3">{{ section.title }}</h3>

                <dl class="space-y-2">
                  <DetailRow
                    v-for="row in section.rows"
                    :key="row.label"
                    :label="row.label"
                    :value="row.value"
                    :editing="editing && Boolean(row.key)"
                    :required="Boolean(row.required)"
                  >
                    <DetailEditControl v-if="row.key" :row="row" :model="form" :errors="errors" />
                  </DetailRow>
                </dl>
              </div>
            </div>
          </BaseCard>
        </div>
      </div>

      <!-- ── Tab: bagian dari halaman, jadi di bawah profil ───────────── -->
      <PageTabs :tabs="tabs" :query="'tab'" aria-label="Tab detail karyawan" />

      <TabRiwayatKerja
        v-if="activeKey === 'riwayat-kerja'"
        ref="riwayatRef"
        :employee-id="employee.id"
        :employee="employee"
        @termination-cancelled="refreshEmployee"
      />
      <TabGaji v-else-if="activeKey === 'gaji'" :employee-id="employee.id" :employee="employee" />
      <TabKontrak v-else-if="activeKey === 'kontrak'" :employee-id="employee.id" :employee="employee" />
      <TabKompensasi
        v-else-if="activeKey === 'kompensasi'"
        :employee-id="employee.id"
        @bank-updated="refreshEmployee"
      />
      <TabKeluarga v-else-if="activeKey === 'keluarga'" :employee-id="employee.id" />
      <TabDokumen v-else-if="activeKey === 'dokumen'" :employee-id="employee.id" />
    </template>

    <div v-else class="ui-empty">
      <i class="bx bx-user-x"></i>
      <p>Karyawan tidak ditemukan.</p>
    </div>

    <ModalPengakhiran
      :show="termination.show"
      :employee="employee"
      :termination-type="termination.type"
      @close="closeTermination"
      @success="onTerminationSuccess"
    />

    <ModalRekrutUlang
      :show="rehire"
      :employee="employee"
      @close="rehire = false"
      @success="onRehireSuccess"
    />
  </div>
</template>
