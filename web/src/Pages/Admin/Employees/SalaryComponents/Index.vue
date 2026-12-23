<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import Badge from '../../../../Components/Badge.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import TemplateConfigEditor from './Components/TemplateConfigEditor.vue'
import { IconArrowLeft, IconPlus } from '../../../../Components/Icons/index.js'

/**
 * Halaman **Komponen Gaji** — katalognya.
 *
 * Katalog tidak menyimpan nilai per karyawan: isinya jenis komponen dan
 * parameternya. Yang menentukan di mana nilainya tinggal adalah `template` —
 * `nominal` di katalog, `konektor` di salah satu slot `employee_salaries`,
 * `persentase`/`hitungan` dihitung. Karena itu HR bisa menambah atau menutup
 * komponen tanpa mengubah tabel.
 *
 * Form-nya berubah mengikuti `template` — lihat `TemplateConfigEditor`.
 */
const router = useRouter()
const api = useApi()
const notification = useNotification()

const ENDPOINT = '/api/v1/payroll/salary-components'

const TEMPLATE_OPTIONS = [
  { value: 'nominal', label: 'Nominal — satu nilai tetap untuk semua' },
  { value: 'persentase', label: 'Persentase — persen × dasar' },
  { value: 'hitungan', label: 'Hitungan — masa kerja bertingkat' },
  { value: 'konektor', label: 'Konektor — nilai per karyawan (satu slot)' },
]

const TEMPLATE_LABEL = {
  nominal: 'Nominal',
  persentase: 'Persentase',
  hitungan: 'Hitungan',
  konektor: 'Konektor',
}

const TEMPLATE_VARIANT = {
  nominal: 'neutral',
  persentase: 'info',
  hitungan: 'warning',
  konektor: 'neutral',
}

const items = ref([])
const loading = ref(false)
const showForm = ref(false)
const saving = ref(false)
const editingId = ref(null)
const errors = ref({})

const deleteTarget = ref(null)

const form = reactive({
  code: '',
  name: '',
  type: 'allowance',
  template: 'nominal',
  urutan: 0,
  is_taxable: true,
  is_active: true,
  is_default: false,
  description: '',
  konfigurasi: {},
})

const headers = [
  { key: 'urutan', label: '#', width: '60px', align: 'right' },
  { key: 'code', label: 'Kode', width: '160px' },
  { key: 'name', label: 'Nama' },
  { key: 'type', label: 'Tipe', width: '110px' },
  { key: 'template', label: 'Template', width: '120px' },
  { key: 'is_active', label: 'Status', width: '100px' },
  { key: 'aksi', label: 'Aksi', width: '100px', sortable: false, align: 'right' },
]

const modalTitle = computed(() => (editingId.value ? 'Ubah Komponen Gaji' : 'Tambah Komponen Gaji'))

async function fetchItems() {
  loading.value = true

  try {
    const response = await api.get(ENDPOINT)
    items.value = response.data || []
  } catch (error) {
    notification.error(error.message || 'Gagal memuat komponen gaji.')
  } finally {
    loading.value = false
  }
}

function resetForm() {
  form.code = ''
  form.name = ''
  form.type = 'allowance'
  form.template = 'nominal'
  form.urutan = items.value.length * 10
  form.is_taxable = true
  form.is_active = true
  form.is_default = false
  form.description = ''
  form.konfigurasi = {}
  errors.value = {}
}

function openCreate() {
  editingId.value = null
  resetForm()
  showForm.value = true
}

function openEdit(item) {
  editingId.value = item.id
  errors.value = {}
  form.code = item.code
  form.name = item.name
  form.type = item.type
  form.template = item.template || 'nominal'
  form.urutan = item.urutan ?? 0
  form.is_taxable = Boolean(item.is_taxable)
  form.is_active = Boolean(item.is_active)
  form.is_default = Boolean(item.is_default)
  form.description = item.description || ''
  form.konfigurasi = item.konfigurasi || {}
  showForm.value = true
}

function onTemplateChange(value) {
  if (value === form.template) return

  form.template = value
  form.konfigurasi =
    value === 'hitungan'
      ? { child: 'masa_kerja_bertingkat', tingkatan: {}, tingkat: [] }
      : {}
}

async function save() {
  saving.value = true
  errors.value = {}

  const payload = { ...form }
  if (payload.template === 'hitungan') {
    payload.konfigurasi = {
      child: 'masa_kerja_bertingkat',
      ...(payload.konfigurasi || {}),
    }
  }

  try {
    if (editingId.value) {
      await api.put(`${ENDPOINT}/${editingId.value}`, payload)
      notification.success('Komponen diperbarui.')
    } else {
      await api.post(ENDPOINT, payload)
      notification.success('Komponen dibuat.')
    }

    showForm.value = false
    await fetchItems()
  } catch (error) {
    if (error.response?.status === 422) {
      errors.value = error.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(error.message || 'Gagal menyimpan komponen.')
    }
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  if (!deleteTarget.value) return

  try {
    await api.destroy(`${ENDPOINT}/${deleteTarget.value.id}`)
    notification.success('Komponen dihapus.')
    await fetchItems()
  } catch (error) {
    notification.error(error.message || 'Gagal menghapus komponen.')
  } finally {
    deleteTarget.value = null
  }
}

function fieldError(key) {
  const value = errors.value[key]
  return Array.isArray(value) ? value[0] : value
}

onMounted(fetchItems)
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Komponen Gaji</h1>
        <p class="ui-page-sub">
          Daftar jenis komponen yang bisa diberikan ke karyawan. Nominalnya diisi per periode di
          halaman Pengelolaan Gaji.
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="secondary" @click="router.push('/admin/employees/salaries')">
          <template #icon-left><IconArrowLeft class="w-4 h-4" /></template>
          Kembali
        </BaseButton>
        <BaseButton variant="primary" @click="openCreate">
          <template #icon-left><IconPlus class="w-4 h-4" /></template>
          Tambah Komponen
        </BaseButton>
      </div>
    </div>

    <BaseCard>
      <template #title>Daftar Komponen</template>

      <DataTable
        :headers="headers"
        :items="items"
        :loading="loading"
        empty-text="Belum ada komponen gaji."
      >
        <template #item.type="{ value }">
          <Badge :variant="value === 'allowance' ? 'success' : 'danger'">
            {{ value === 'allowance' ? 'Pendapatan' : 'Potongan' }}
          </Badge>
        </template>

        <template #item.template="{ value }">
          <Badge :variant="TEMPLATE_VARIANT[value] || 'neutral'">
            {{ TEMPLATE_LABEL[value] || value }}
          </Badge>
        </template>

        <template #item.is_active="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
        </template>

        <template #item.aksi="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button class="ui-row-action ui-row-action-primary" title="Ubah" @click="openEdit(item)">
              <i class="bx bx-edit-alt text-lg"></i>
            </button>
            <button class="ui-row-action ui-row-action-danger" title="Hapus" @click="deleteTarget = item">
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <BaseModal :show="showForm" :title="modalTitle" size="lg" @close="showForm = false">
      <div class="space-y-4">
        <div class="grid grid-cols-2 gap-3">
          <TextInput v-model="form.code" label="Kode" placeholder="TUNJANGAN_JABATAN" :error="fieldError('code')" required />
          <TextInput v-model="form.name" label="Nama" placeholder="Tunjangan Jabatan" :error="fieldError('name')" required />
          <SelectInput
            v-model="form.type"
            label="Tipe"
            :options="[{ value: 'allowance', label: 'Pendapatan' }, { value: 'deduction', label: 'Potongan' }]"
            :error="fieldError('type')"
          />
          <TextInput v-model="form.urutan" type="number" label="Urutan" helper="Menentukan urutan kolom di grid." />
        </div>

        <SelectInput
          :model-value="form.template"
          label="Template"
          :options="TEMPLATE_OPTIONS"
          :error="fieldError('template')"
          @update:model-value="onTemplateChange"
        />

        <TemplateConfigEditor
          v-model:konfigurasi="form.konfigurasi"
          :template="form.template"
          :self-id="editingId"
          :components="items"
        />

        <TextInput v-model="form.description" label="Keterangan" :error="fieldError('description')" />

        <div class="flex flex-wrap gap-4">
          <label class="flex items-center gap-2 text-sm text-(--text-main)">
            <input type="checkbox" class="ui-checkbox" v-model="form.is_taxable" />
            Kena pajak
          </label>
          <label class="flex items-center gap-2 text-sm text-(--text-main)">
            <input type="checkbox" class="ui-checkbox" v-model="form.is_active" />
            Aktif
          </label>
          <label class="flex items-center gap-2 text-sm text-(--text-main)">
            <input type="checkbox" class="ui-checkbox" v-model="form.is_default" />
            Otomatis untuk karyawan baru
          </label>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="showForm = false">Batal</BaseButton>
        <BaseButton variant="primary" :loading="saving" @click="save">Simpan</BaseButton>
      </template>
    </BaseModal>

    <ConfirmDialog
      :show="Boolean(deleteTarget)"
      title="Hapus Komponen Gaji"
      :message="`Hapus komponen ${deleteTarget?.name ?? ''}? Komponen yang sudah dipakai di data gaji karyawan akan ditolak — tutup saja supaya riwayat periode lama tidak hilang.`"
      confirm-text="Hapus"
      cancel-text="Batal"
      variant="danger"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </div>
</template>
