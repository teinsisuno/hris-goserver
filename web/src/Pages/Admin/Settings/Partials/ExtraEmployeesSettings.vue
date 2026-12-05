<script setup>
import { ref, reactive, onMounted } from 'vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import TextInput from '../../../../Components/TextInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import { IconPencil, IconPlus } from '../../../../Components/Icons/index.js'
import { useNotification } from '../../../../composables/useNotification'
import { useApi } from '../../../../composables/useApi'
import { usePermission } from '../../../../composables/usePermission'
import Badge from '../../../../Components/Badge.vue'

const notification = useNotification()
const api = useApi()
const { canCreate, canUpdate, canDelete } = usePermission()

const records = ref([])
const isEditing = ref(false)

const form = reactive({
  id: null,
  nama: '',
  kode: '',
  nik: '',
  nik_tku: '',
  account: '',
  status_ptkp: '',
  gender: '',
  komponen_gaji: {
    gaji_pokok: 0,
    premi: 0,
    tj_mk: 0,
    tunjangan: 0,
    ttl_bpjs: 0,
    ttl_pph: 0,
    total_gaji: 0,
    cashbon: 0,
    total_terima: 0,
  },
})

const tableHeaders = [
  { key: 'nama', label: 'Nama' },
  { key: 'kode', label: 'Kode' },
  { key: 'nik', label: 'NIK' },
  { key: 'nik_tku', label: 'NIK TKU' },
  { key: 'account', label: 'Account' },
  { key: 'status_ptkp', label: 'PTKP' },
  { key: 'gender', label: 'L/P' },
  { key: 'total_gaji', label: 'Total Gaji' },
  { key: 'total_terima', label: 'Total Terima' },
  { key: 'actions', label: 'Aksi', sortable: false, width: '100px' },
]

function formatRupiah(val) {
  if (!val && val !== 0) return '-'
  return 'Rp ' + Number(val).toLocaleString('id-ID')
}

async function fetchRecords() {
  try {
    const response = await api.get('/api/v1/employees/karyawan-extra')
    records.value = response.data || []
  } catch (err) {
    notification.error('Gagal mengambil data karyawan titipan')
  }
}

onMounted(() => {
  fetchRecords()
})

function editRecord(item) {
  isEditing.value = true
  form.id = item.id
  form.nama = item.nama
  form.kode = item.kode || ''
  form.nik = item.nik || ''
  form.nik_tku = item.nik_tku || ''
  form.account = item.account || ''
  form.status_ptkp = item.status_ptkp || ''
  form.gender = item.gender || ''
  if (item.komponen_gaji) {
    form.komponen_gaji = { ...form.komponen_gaji, ...item.komponen_gaji }
  }
}

function resetForm() {
  isEditing.value = false
  form.id = null
  form.nama = ''
  form.kode = ''
  form.nik = ''
  form.nik_tku = ''
  form.account = ''
  form.status_ptkp = ''
  form.gender = ''
  form.komponen_gaji = {
    gaji_pokok: 0,
    premi: 0,
    tj_mk: 0,
    tunjangan: 0,
    ttl_bpjs: 0,
    ttl_pph: 0,
    total_gaji: 0,
    cashbon: 0,
    total_terima: 0,
  }
}

async function saveRecord() {
  if (!form.nama) {
    notification.error('Nama wajib diisi!')
    return
  }

  const payload = {
    nama: form.nama,
    kode: form.kode || null,
    nik: form.nik || null,
    nik_tku: form.nik_tku || null,
    account: form.account || null,
    status_ptkp: form.status_ptkp || null,
    gender: form.gender || null,
    komponen_gaji: form.komponen_gaji,
  }

  try {
    if (form.id) {
      await api.put(`/api/v1/employees/karyawan-extra/${form.id}`, payload)
      notification.success('Karyawan titipan berhasil diupdate')
    } else {
      await api.post('/api/v1/employees/karyawan-extra', payload)
      notification.success('Karyawan titipan berhasil ditambahkan')
    }
    resetForm()
    fetchRecords()
  } catch (err) {
    const errorMsg = err.response?.data?.message || 'Gagal menyimpan data'
    notification.error(errorMsg)
  }
}

async function deleteRecord(id) {
  if (confirm('Yakin hapus karyawan titipan ini?')) {
    try {
      await api.destroy(`/api/v1/employees/karyawan-extra/${id}`)
      notification.success('Karyawan titipan berhasil dihapus')
      fetchRecords()
    } catch (err) {
      notification.error('Gagal menghapus data')
    }
  }
}
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <!-- Form Area -->
    <div class="lg:col-span-1">
      <BaseCard>
        <template #title>{{ isEditing ? 'Edit Karyawan Titipan' : 'Tambah Karyawan Titipan' }}</template>

        <div class="space-y-4 mt-2">
          <TextInput
            v-model="form.nama"
            label="Nama"
            placeholder="Nama karyawan"
            required
          />

          <TextInput
            v-model="form.kode"
            label="Kode (Opsional)"
            placeholder="Kode unik (boleh kosong)"
          />

          <div class="grid grid-cols-2 gap-3">
            <TextInput
              v-model="form.nik"
              label="NIK"
              placeholder="Nomor Induk Kependudukan"
            />
            <TextInput
              v-model="form.nik_tku"
              label="NIK TKU"
              placeholder="NIK TKU"
            />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <TextInput
              v-model="form.account"
              label="Account"
              placeholder="No. rekening"
            />
            <TextInput
              v-model="form.status_ptkp"
              label="Status PTKP"
              placeholder="TK/0, K/1, ..."
            />
          </div>

          <div>
            <label class="block text-sm font-medium text-(--text-main) mb-1">Gender</label>
            <select
              v-model="form.gender"
              class="w-full h-10 px-3 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm focus:ring-2 focus:ring-(--primary) focus:border-transparent outline-none transition-all cursor-pointer"
            >
              <option value="">-</option>
              <option value="L">Laki-laki (L)</option>
              <option value="P">Perempuan (P)</option>
            </select>
          </div>

          <!-- Komponen Gaji -->
          <div class="border-t border-(--border-soft) pt-3">
            <h4 class="text-sm font-semibold text-(--text-main) mb-3">Komponen Gaji</h4>
            <div class="grid grid-cols-2 gap-3">
              <TextInput
                v-model.number="form.komponen_gaji.gaji_pokok"
                label="Gaji Pokok"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.premi"
                label="Premi"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.tj_mk"
                label="Tj. MK"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.tunjangan"
                label="Tunjangan"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.ttl_bpjs"
                label="Total BPJS"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.ttl_pph"
                label="Total PPh"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.total_gaji"
                label="Total Gaji"
                type="number"
                placeholder="0"
              />
              <TextInput
                v-model.number="form.komponen_gaji.cashbon"
                label="Cashbon"
                type="number"
                placeholder="0"
              />
            </div>
            <div class="mt-3">
              <TextInput
                v-model.number="form.komponen_gaji.total_terima"
                label="Total Terima"
                type="number"
                placeholder="0"
              />
            </div>
          </div>

          <div class="flex gap-2 pt-3 border-t border-(--border-soft)">
            <BaseButton
              variant="primary"
              size="md"
              class="flex-1"
              :disabled="isEditing ? !canUpdate('karyawan_extra') : !canCreate('karyawan_extra')"
              @click="saveRecord"
            >
              {{ isEditing ? 'Simpan Perubahan' : 'Tambah' }}
            </BaseButton>
            <BaseButton v-if="isEditing" variant="secondary" size="md" @click="resetForm">
              Batal
            </BaseButton>
          </div>
        </div>
      </BaseCard>
    </div>

    <!-- Table Area -->
    <div class="lg:col-span-2">
      <BaseCard>
        <template #title>Daftar Karyawan Titipan (EXTRA EMP)</template>
        <template #actions>
          <BaseButton v-if="isEditing" variant="secondary" size="sm" @click="resetForm">
            <template #icon-left>
              <IconPlus class="w-4 h-4" />
            </template>
            Tambah Baru
          </BaseButton>
        </template>

        <DataTable :headers="tableHeaders" :items="records" class="mt-4">
          <template #item.nik="{ item }">
            <span class="text-sm font-mono text-(--text-muted)">
              {{ item.nik || '-' }}
            </span>
          </template>

          <template #item.nik_tku="{ item }">
            <span class="text-sm font-mono text-(--text-muted)">
              {{ item.nik_tku || '-' }}
            </span>
          </template>

          <template #item.account="{ item }">
            <span class="text-sm text-(--text-muted)">
              {{ item.account || '-' }}
            </span>
          </template>

          <template #item.status_ptkp="{ item }">
            <span class="text-sm text-(--text-muted)">
              {{ item.status_ptkp || '-' }}
            </span>
          </template>

          <template #item.gender="{ item }">
            <span class="text-sm text-(--text-muted)">
              {{ item.gender || '-' }}
            </span>
          </template>

          <template #item.total_gaji="{ item }">
            <span class="text-sm font-medium text-(--text-main)">
              {{ formatRupiah(item.komponen_gaji?.total_gaji) }}
            </span>
          </template>

          <template #item.total_terima="{ item }">
            <span class="text-sm font-medium text-(--text-main)">
              {{ formatRupiah(item.komponen_gaji?.total_terima) }}
            </span>
          </template>

          <template #item.actions="{ item }">
            <div class="flex items-center gap-2">
              <button
                :disabled="!canUpdate('karyawan_extra')"
                @click="editRecord(item)"
                class="p-1 text-(--text-muted) hover:text-(--color-primary) transition-colors disabled:opacity-40"
                title="Edit"
              >
                <IconPencil class="w-4 h-4" />
              </button>
              <button
                :disabled="!canDelete('karyawan_extra')"
                @click="deleteRecord(item.id)"
                class="p-1 text-(--text-muted) hover:text-red-500 transition-colors disabled:opacity-40"
                title="Hapus"
              >
                <i class="bx bx-trash text-lg"></i>
              </button>
            </div>
          </template>
        </DataTable>

        <div v-if="records.length === 0" class="text-center py-8 text-sm text-(--text-muted)">
          Belum ada data karyawan titipan. Klik "Tambah Baru" untuk menambahkan.
        </div>
      </BaseCard>
    </div>
  </div>
</template>
