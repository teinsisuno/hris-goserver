<script setup>
import { ref, onMounted } from 'vue'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import TextInput from '../../../Components/TextInput.vue'
import { computed } from 'vue'
import { useApi } from '../../../composables/useApi'
import { useNotification } from '../../../composables/useNotification'
import { usePermission } from '../../../composables/usePermission'
import { useCompanyStore } from '../../../Stores/company'

const { get, post, loading } = useApi()
const notification = useNotification()
const permission = usePermission()
const companyStore = useCompanyStore()
const canUpdate = computed(() => permission.canUpdate('company_profile'))

const form = ref({
  company_name: '',
  company_npwp: '',
  company_address: '',
  company_phone: '',
  company_email: '',
  company_website: '',
  
  branch_name: '',
  branch_code: '',
  branch_address: '',
  branch_phone: '',
  branch_email: '',
  branch_pic_name: '',
  branch_hr_name: '',
  branch_pic_ttd: null,
  remove_pic_ttd: false,

  logo: null
})

const currentLogoUrl = ref(null)
const fileInput = ref(null)
const currentPicTtdUrl = ref(null)
const picTtdInput = ref(null)

onMounted(async () => {
  await fetchProfile()
})

async function fetchProfile() {
  try {
    const response = await get('/api/organization/company-profile')
    const company = response.data.company
    const branch = response.data.branch
    
    if (company) {
      form.value.company_name = company.name || ''
      form.value.company_npwp = company.npwp || ''
      form.value.company_address = company.address || ''
      form.value.company_phone = company.phone || ''
      form.value.company_email = company.email || ''
      form.value.company_website = company.website || ''
      currentLogoUrl.value = company.logo_path ? `/storage/${company.logo_path}` : null
    }

    if (branch) {
      form.value.branch_name = branch.name || ''
      form.value.branch_code = branch.code || ''
      form.value.branch_address = branch.address || ''
      form.value.branch_phone = branch.phone || ''
      form.value.branch_email = branch.email || ''
      form.value.branch_pic_name = branch.pic_name || ''
      form.value.branch_hr_name = branch.hr_name || ''
      currentPicTtdUrl.value = branch.pic_ttd ? `/storage/${branch.pic_ttd}` : null
    }
  } catch (error) {
    notification.error('Gagal memuat data profil perusahaan')
  }
}

function onFileChange(e) {
  const file = e.target.files[0]
  if (file) {
    form.value.logo = file
    currentLogoUrl.value = URL.createObjectURL(file)
  }
}

function onPicTtdChange(e) {
  const file = e.target.files[0]
  if (file) {
    form.value.branch_pic_ttd = file
    form.value.remove_pic_ttd = false
    currentPicTtdUrl.value = URL.createObjectURL(file)
  }
}

function removePicTtd() {
  form.value.branch_pic_ttd = null
  form.value.remove_pic_ttd = true
  currentPicTtdUrl.value = null
  if (picTtdInput.value) {
    picTtdInput.value.value = ''
  }
}

async function saveProfile() {
  const formData = new FormData()
  for (const key in form.value) {
    if (key === 'branch_pic_ttd' && !(form.value[key] instanceof File)) continue
    if (form.value[key] !== null && form.value[key] !== undefined) {
      formData.append(key, form.value[key])
    }
  }

  try {
    const response = await post('/api/organization/company-profile', formData)
    notification.success(response.message)
    // Clear logo file input state but keep preview
    form.value.logo = null
    form.value.branch_pic_ttd = null
    form.value.remove_pic_ttd = false
    if (fileInput.value) {
      fileInput.value.value = ''
    }
    if (picTtdInput.value) {
      picTtdInput.value.value = ''
    }
    // reload to get exact path from server
    await fetchProfile()
    // refresh store company agar logo & nama langsung ter-update di landing/login/sidebar
    companyStore.fetchCompany(true)
  } catch (error) {
    notification.error(error.response?.data?.message || 'Terjadi kesalahan')
  }
}
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Profil Perusahaan</h1>
        <p class="text-(--text-muted) text-sm mt-1">Kelola identitas perusahaan dan cabang untuk instance ini.</p>
      </div>
      <BaseButton @click="saveProfile" :loading="loading" :disabled="!canUpdate" icon="bx bx-save" variant="primary">
        Simpan Profil
      </BaseButton>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <!-- Company Profile -->
      <BaseCard title="Data Perusahaan">
        <div class="space-y-4">
          <div class="flex items-center gap-4 mb-6">
            <div class="w-24 h-24 rounded-lg bg-(--bg-elevated) border border-(--border-soft) flex items-center justify-center overflow-hidden shrink-0">
              <img v-if="currentLogoUrl" :src="currentLogoUrl" alt="Logo" class="w-full h-full object-contain" />
              <i v-else class="bx bx-buildings text-3xl text-(--text-muted)"></i>
            </div>
            <div>
              <label class="block text-sm font-medium text-(--text-main) mb-1">Logo Perusahaan</label>
              <input 
                type="file" 
                ref="fileInput"
                accept="image/*"
                :disabled="!canUpdate"
                @change="onFileChange"
                class="block w-full text-sm text-(--text-muted) file:mr-4 file:py-2 file:px-4 file:rounded-md file:border-0 file:text-sm file:font-semibold file:bg-(--primary-glow) file:text-(--primary) hover:file:bg-(--primary-glow)"
              />
              <p class="text-xs text-(--text-muted) mt-1">Format: JPG, PNG, GIF (Max 2MB)</p>
            </div>
          </div>

          <TextInput v-model="form.company_name" label="Nama Perusahaan" required />
          <TextInput v-model="form.company_npwp" label="NPWP" />
          
          <div>
            <label class="block text-sm font-medium text-(--text-main) mb-1">Alamat</label>
            <textarea 
              v-model="form.company_address" 
              class="w-full rounded-md border border-(--border-soft) bg-(--bg-main) px-3 py-2 text-sm text-(--text-main) focus:border-(--primary) focus:ring-1 focus:ring-(--primary) transition-colors"
              rows="3"
            ></textarea>
          </div>

          <div class="grid grid-cols-2 gap-4">
            <TextInput v-model="form.company_phone" label="No. Telepon" />
            <TextInput v-model="form.company_email" label="Email" type="email" />
          </div>
          
          <TextInput v-model="form.company_website" label="Website" />
        </div>
      </BaseCard>

      <!-- Branch Profile -->
      <BaseCard title="Data Cabang">
        <div class="space-y-4">
          <div class="grid grid-cols-2 gap-4">
            <TextInput v-model="form.branch_name" label="Nama Cabang" required />
            <TextInput v-model="form.branch_code" label="Kode Cabang" />
          </div>

          <div>
            <label class="block text-sm font-medium text-(--text-main) mb-1">Alamat Cabang</label>
            <textarea 
              v-model="form.branch_address" 
              class="w-full rounded-md border border-(--border-soft) bg-(--bg-main) px-3 py-2 text-sm text-(--text-main) focus:border-(--primary) focus:ring-1 focus:ring-(--primary) transition-colors"
              rows="3"
            ></textarea>
          </div>

          <div class="grid grid-cols-2 gap-4">
            <TextInput v-model="form.branch_phone" label="No. Telepon Cabang" />
            <TextInput v-model="form.branch_email" label="Email Cabang" type="email" />
          </div>

          <div class="grid grid-cols-2 gap-4">
            <TextInput v-model="form.branch_pic_name" label="Nama PIC / Pimpinan Cabang" />
            <TextInput v-model="form.branch_hr_name" label="Nama HR" />
          </div>

          <div class="flex items-start gap-4">
            <div class="w-32 h-20 rounded-md bg-(--bg-elevated) border border-(--border-soft) flex items-center justify-center overflow-hidden shrink-0">
              <img v-if="currentPicTtdUrl" :src="currentPicTtdUrl" alt="PIC TTD" class="w-full h-full object-contain" />
              <i v-else class="bx bx-edit text-2xl text-(--text-muted)"></i>
            </div>
            <div class="flex-1 min-w-0">
              <label class="block text-sm font-medium text-(--text-main) mb-1">PIC TTD (Tanda Tangan)</label>
              <input
                type="file"
                ref="picTtdInput"
                accept="image/jpeg,image/png"
                :disabled="!canUpdate"
                @change="onPicTtdChange"
                class="block w-full text-sm text-(--text-muted) file:mr-4 file:py-2 file:px-4 file:rounded-md file:border-0 file:text-sm file:font-semibold file:bg-(--primary-glow) file:text-(--primary) hover:file:bg-(--primary-glow)"
              />
              <p class="text-xs text-(--text-muted) mt-1">Format: JPG, PNG (Max 2MB)</p>
              <button
                v-if="currentPicTtdUrl"
                type="button"
                @click="removePicTtd"
                class="mt-2 text-xs font-medium text-(--danger) hover:underline"
              >
                Hapus tanda tangan
              </button>
            </div>
          </div>
        </div>
      </BaseCard>
    </div>
  </div>
</template>
