<template>
  <div>
    <!-- Header -->
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-xl font-semibold text-(--text-main)">Penggajian</h1>
        <p class="text-sm text-(--text-muted) mt-1">Kelola periode penggajian</p>
      </div>
      <div class="flex items-center gap-2">
        <BaseButton variant="secondary" :disabled="!canCreate" @click="openGenerate">
          <template #icon-left>
            <IconCalendarCheck class="w-4 h-4" />
          </template>
          Generate Periode
        </BaseButton>
        <BaseButton variant="primary" :disabled="!canCreate" @click="openCreate">
          <template #icon-left>
            <IconPlus class="w-4 h-4" />
          </template>
          Tambah Periode
        </BaseButton>
      </div>
    </div>

    <!-- Table -->
    <BaseCard class="overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-sm border-collapse">
          <thead>
            <tr class="bg-(--bg-elevated)">
              <th class="px-4 py-3 text-left text-xs font-semibold text-(--text-muted) uppercase">No</th>
              <th class="px-4 py-3 text-left text-xs font-semibold text-(--text-muted) uppercase">Nama</th>
              <th class="px-4 py-3 text-left text-xs font-semibold text-(--text-muted) uppercase">Kode</th>
              <th class="px-4 py-3 text-left text-xs font-semibold text-(--text-muted) uppercase">Tanggal</th>
              <th class="px-4 py-3 text-center text-xs font-semibold text-(--text-muted) uppercase">Split</th>
              <th class="px-4 py-3 text-center text-xs font-semibold text-(--text-muted) uppercase">Status</th>
              <th class="px-4 py-3 text-right text-xs font-semibold text-(--text-muted) uppercase">Aksi</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="periods.length === 0">
              <td colspan="7" class="px-4 py-12 text-center text-(--text-muted)">
                Belum ada periode. Klik "Tambah Periode" atau "Generate Periode" untuk membuat.
              </td>
            </tr>
            <tr
              v-for="(p, idx) in periods"
              :key="p.id"
              class="border-b border-(--border-soft) hover:bg-(--bg-elevated)/50 transition-colors"
            >
              <td class="px-4 py-3 text-(--text-main)">{{ idx + 1 }}</td>
              <td class="px-4 py-3 font-medium text-(--text-main)">{{ p.name }}</td>
              <td class="px-4 py-3 text-(--text-muted) font-mono text-xs">{{ p.period_code }}</td>
              <td class="px-4 py-3 text-(--text-muted)">{{ p.date_range }}</td>
              <td class="px-4 py-3 text-center">
                <Badge :variant="p.is_split ? 'warning' : 'success'">
                  {{ p.is_split ? 'Split' : 'Normal' }}
                </Badge>
              </td>
              <td class="px-4 py-3 text-center">
                <Badge :variant="p.status === 'active' ? 'success' : 'neutral'">
                  {{ p.status === 'active' ? 'Aktif' : 'Nonaktif' }}
                </Badge>
              </td>
              <td class="px-4 py-3 text-right">
                <button @click="canUpdate ? openEdit(p) : null" :disabled="!canUpdate" class="text-(--primary) hover:underline text-xs mr-3 disabled:opacity-40">Edit</button>
                <button @click="canDelete ? handleDelete(p) : null" :disabled="!canDelete" class="text-(--danger) hover:underline text-xs disabled:opacity-40">Hapus</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <!-- Modal Create/Edit -->
    <BaseModal :show="showModal" :title="editing ? 'Edit Periode' : 'Tambah Periode'" @close="closeModal">
      <div class="space-y-4">
        <TextInput v-model="form.name" label="Nama Periode" placeholder="Contoh: Juni 2026" />
        <div class="grid grid-cols-2 gap-4">
          <TextInput v-model="form.start_date" label="Tanggal Mulai" type="date" />
          <TextInput v-model="form.end_date" label="Tanggal Selesai" type="date" />
        </div>
        <TextInput v-model="form.tanggal_penggajian" label="Tanggal Penggajian" type="date" />
        <div class="flex items-center gap-3">
          <label class="flex items-center gap-2 cursor-pointer">
            <input type="checkbox" v-model="form.is_split" class="rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)" />
            <span class="text-sm text-(--text-main)">Split Periode</span>
          </label>
          <label class="flex items-center gap-2 cursor-pointer">
            <input type="checkbox" v-model="form.status_active" class="rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)" />
            <span class="text-sm text-(--text-main)">Aktif</span>
          </label>
        </div>
        <div v-if="error" class="px-3 py-2 bg-(--danger)/10 border border-(--danger)/30 rounded text-sm text-(--danger)">
          {{ error }}
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="closeModal">Batal</BaseButton>
        <BaseButton variant="primary" :disabled="saving || !(editing ? canUpdate : canCreate)" @click="handleSave">
          {{ saving ? 'Menyimpan...' : 'Simpan' }}
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Modal Generate Periode -->
    <BaseModal :show="showGenerateModal" title="Generate Periode" @close="closeGenerateModal">
      <div class="space-y-4">
        <TextInput
          :model-value="generateForm.period_year"
          @update:model-value="onGenerateYearChange"
          label="Tahun Periode"
          type="number"
          placeholder="Contoh: 2026"
        />
        <div class="grid grid-cols-2 gap-4">
          <TextInput v-model="generateForm.start_date" label="Tanggal Start Periode" type="date" />
          <TextInput v-model="generateForm.end_date" label="Tanggal Akhir Periode" type="date" />
        </div>
        <p class="text-xs text-(--text-muted)">
          Periode dibuat bulanan mulai tanggal start sampai tanggal akhir. Kode periode mengikuti bulan tanggal akhir tiap periode.
        </p>
        <label class="flex items-center gap-2 cursor-pointer">
          <input type="checkbox" v-model="generateForm.is_split" class="rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)" />
          <span class="text-sm text-(--text-main)">Split Periode (is_split)</span>
        </label>
        <div v-if="generateError" class="px-3 py-2 bg-(--danger)/10 border border-(--danger)/30 rounded text-sm text-(--danger)">
          {{ generateError }}
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="closeGenerateModal">Batal</BaseButton>
        <BaseButton variant="primary" :loading="generating" :disabled="generating || !canCreate" @click="handleGenerate">
          {{ generating ? 'Menggenerate...' : 'Generate' }}
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Locked Warning Modal (logic_payroll_baru.md §5/#11) -->
    <BaseModal :show="showLockedModal" @close="showLockedModal = false" title="Payroll Terkunci">
      <div class="p-4 space-y-4">
        <p class="text-sm text-(--text-main)">
          Tidak dapat merubah periode untuk periode payroll yang sudah di lock.
          Untuk melakukan perubahan, unlock payroll di halaman Gaji Karyawan terlebih dahulu.
        </p>
        <div class="flex justify-end gap-2">
          <BaseButton variant="secondary" @click="showLockedModal = false">Tutup</BaseButton>
          <BaseButton variant="primary" @click="goToGajiKaryawan">Unlock Payroll</BaseButton>
        </div>
      </div>
    </BaseModal>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import Badge from '@/Components/Badge.vue'
import TextInput from '@/Components/TextInput.vue'
import { IconPlus, IconCalendarCheck } from '@/Components/Icons/index.js'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { usePermissionStore } from '@/Stores/permission'

const { get, post, put, destroy } = useApi()
const notify = useNotification()
const router = useRouter()
const permission = usePermissionStore()
const canCreate = permission.canCreate('payroll_periods')
const canUpdate = permission.canUpdate('payroll_periods')
const canDelete = permission.canDelete('payroll_periods')

const periods = ref([])
const showModal = ref(false)
const editing = ref(null)
const saving = ref(false)
const error = ref('')
const showLockedModal = ref(false)
const showGenerateModal = ref(false)
const generating = ref(false)
const generateError = ref('')
const generateForm = ref({
  period_year: new Date().getFullYear(),
  start_date: '',
  end_date: '',
  is_split: false,
})

const form = ref({
  name: '',
  start_date: '',
  end_date: '',
  tanggal_penggajian: '',
  is_split: false,
  status_active: true,
})

function openCreate() {
  editing.value = null
  form.value = { name: '', start_date: '', end_date: '', tanggal_penggajian: '', is_split: false, status_active: true }
  error.value = ''
  showModal.value = true
}

function openEdit(p) {
  editing.value = p
  form.value = {
    name: p.name,
    start_date: p.start_date,
    end_date: p.end_date,
    tanggal_penggajian: p.tanggal_penggajian || '',
    is_split: p.is_split,
    status_active: p.status === 'active',
  }
  error.value = ''
  showModal.value = true
}

function closeModal() {
  showModal.value = false
  editing.value = null
}

function defaultGenerateDates(year) {
  return {
    start_date: `${year - 1}-12-25`,
    end_date: `${year}-12-24`,
  }
}

function openGenerate() {
  const year = new Date().getFullYear()
  generateForm.value = {
    period_year: year,
    ...defaultGenerateDates(year),
    is_split: false,
  }
  generateError.value = ''
  showGenerateModal.value = true
}

function closeGenerateModal() {
  showGenerateModal.value = false
  generating.value = false
}

function onGenerateYearChange(value) {
  generateForm.value.period_year = value
  const year = Number(value)
  if (Number.isInteger(year) && year >= 1900 && year <= 2999) {
    Object.assign(generateForm.value, defaultGenerateDates(year))
  }
}

async function handleGenerate() {
  generateError.value = ''
  const year = Number(generateForm.value.period_year)
  if (!Number.isInteger(year) || year < 1900 || year > 2999) {
    generateError.value = 'Tahun periode wajib diisi dengan benar.'
    return
  }
  if (!generateForm.value.start_date || !generateForm.value.end_date) {
    generateError.value = 'Tanggal start dan tanggal akhir periode wajib diisi.'
    return
  }
  if (generateForm.value.end_date < generateForm.value.start_date) {
    generateError.value = 'Tanggal akhir periode harus sama atau setelah tanggal start periode.'
    return
  }
  generating.value = true
  try {
    const res = await post('/api/v1/payroll/periods/generate', {
      period_year: year,
      start_date: generateForm.value.start_date,
      end_date: generateForm.value.end_date,
      is_split: generateForm.value.is_split,
    })
    notify.success(res?.message || 'Periode berhasil digenerate.')
    showGenerateModal.value = false
    await fetchPeriods()
  } catch (e) {
    generateError.value = e?.message || 'Gagal generate periode.'
  } finally {
    generating.value = false
  }
}

async function handleSave() {
  saving.value = true
  error.value = ''
  try {
    const payload = {
      name: form.value.name,
      start_date: form.value.start_date,
      end_date: form.value.end_date,
      tanggal_penggajian: form.value.tanggal_penggajian || null,
      is_split: form.value.is_split,
      status: form.value.status_active ? 'active' : 'inactive',
    }
    if (editing.value) {
      await put(`/api/v1/payroll/periods/${editing.value.id}`, payload)
    } else {
      await post('/api/v1/payroll/periods', payload)
    }
    closeModal()
    await fetchPeriods()
  } catch (e) {
    error.value = e?.message || 'Gagal menyimpan periode'
  } finally {
    saving.value = false
  }
}

async function handleDelete(p) {
  if (!confirm(`Hapus periode "${p.name}"?`)) return
  try {
    await destroy(`/api/v1/payroll/periods/${p.id}`)
    await fetchPeriods()
  } catch (e) {
    if (e.response?.status === 403) {
      showLockedModal.value = true
    } else {
      alert(e.message || 'Gagal menghapus periode')
    }
  }
}

function goToGajiKaryawan() {
  showLockedModal.value = false
  router.push('/admin/payroll/gaji-karyawan')
}

async function fetchPeriods() {
  try {
    const res = await get('/api/v1/payroll/periods')
    periods.value = res.data || []
  } catch (e) {
    console.error('Gagal fetch periods', e)
  }
}

onMounted(() => {
  fetchPeriods()
})
</script>
