<script setup>
/**
 * Kelola Master Group — isi papan Group Karyawan, dibuka dari offcanvas halaman itu.
 *
 * "Master group" = satu nilai yang bisa dimasuki karyawan (mis. `Shift Pagi`).
 * Sekumpulan master yang `group_label`-nya sama membentuk **satu tab** di papan;
 * tab itu sendiri diatur di `TabGroupingPanel.vue`.
 *
 * Endpointnya milik halaman ini (`/api/v1/employees/grouping/groups`), bukan
 * endpoint Pengaturan. Halaman Pengaturan tetap punya CRUD-nya sendiri untuk tabel
 * yang sama — duplikasi itu disengaja pemilik produk 16 Okt 2026, jadi jangan
 * "dirapikan" dengan menyatukan keduanya tanpa keputusan.
 *
 * Dua hal berbeda dari padanan di Pengaturan, dan keduanya disengaja:
 *   - hapus memakai `ConfirmDialog`, bukan dialog bawaan browser (docs/16 AH10);
 *   - server menolak hapus grup yang masih punya anggota aktif, jadi pesannya
 *     ditampilkan apa adanya supaya HR tahu harus memindahkan siapa dulu.
 */
import { onMounted, reactive, ref } from 'vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseCard from '../../../../../Components/BaseCard.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Badge from '../../../../../Components/Badge.vue'
import ConfirmDialog from '../../../../../Components/ConfirmDialog.vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotification } from '../../../../../composables/useNotification'

const ENDPOINT = '/api/v1/employees/grouping/groups'

const emit = defineEmits(['saved'])

const api = useApi()
const notification = useNotification()

const groups = ref([])
const loading = ref(false)
const saving = ref(false)
const isEditing = ref(false)
const errors = ref({})

const form = reactive({
  id: null,
  group_label: '',
  code: '',
  name: '',
  description: '',
  is_active: true,
})

const pendingDelete = ref(null)

const headers = [
  { key: 'group_label', label: 'Label' },
  { key: 'code', label: 'Kode' },
  { key: 'name', label: 'Nama Master' },
  { key: 'is_active', label: 'Status' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '96px' },
]

/** Pesan galat pertama dari server — `errors` per kolom lebih berguna daripada teks umum. */
function firstError(error) {
  const bag = error?.response?.data?.errors
  if (bag) {
    const first = Object.values(bag).flat()[0]
    if (first) return first
  }

  return error?.message || null
}

async function fetchGroups() {
  loading.value = true

  try {
    const response = await api.get(ENDPOINT)
    groups.value = response.data || []
  } catch (error) {
    notification.error(firstError(error) || 'Gagal memuat master group.')
  } finally {
    loading.value = false
  }
}

onMounted(fetchGroups)

function editGroup(item) {
  isEditing.value = true
  errors.value = {}
  form.id = item.id
  form.group_label = item.group_label || ''
  form.code = item.code || ''
  form.name = item.name || ''
  form.description = item.description || ''
  form.is_active = item.is_active !== false
}

function resetForm() {
  isEditing.value = false
  errors.value = {}
  form.id = null
  form.group_label = ''
  form.code = ''
  form.name = ''
  form.description = ''
  form.is_active = true
}

async function saveGroup() {
  saving.value = true
  errors.value = {}

  const payload = {
    group_label: form.group_label,
    code: form.code,
    name: form.name,
    description: form.description || null,
    is_active: form.is_active,
  }

  try {
    if (form.id) {
      await api.put(`${ENDPOINT}/${form.id}`, payload)
      notification.success('Master group diperbarui.')
    } else {
      await api.post(ENDPOINT, payload)
      notification.success('Master group ditambahkan.')
    }

    resetForm()
    await fetchGroups()
    // Tab papan dibangun dari label master, jadi daftar tab di halaman ikut berubah.
    emit('saved')
  } catch (error) {
    errors.value = error?.response?.data?.errors || {}
    notification.error(firstError(error) || 'Gagal menyimpan master group.')
  } finally {
    saving.value = false
  }
}

async function deleteGroup() {
  if (!pendingDelete.value) return

  try {
    await api.destroy(`${ENDPOINT}/${pendingDelete.value.id}`)
    notification.success('Master group dihapus.')
    await fetchGroups()
    emit('saved')
  } catch (error) {
    notification.error(firstError(error) || 'Gagal menghapus master group.')
  } finally {
    pendingDelete.value = null
  }
}
</script>

<template>
  <div class="space-y-4">
    <BaseCard>
      <template #title>
        {{ isEditing ? 'Ubah master group' : 'Tambah master group' }}
      </template>

      <div class="space-y-4">
        <TextInput
          v-model="form.group_label"
          label="Label Group"
          placeholder="Ex: Shift"
          required
          :error="errors.group_label?.[0]"
          helper="Master dengan label sama akan tampil sebagai satu tab di papan."
        />

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <TextInput
            v-model="form.code"
            label="Kode"
            placeholder="Ex: SFT_PAGI"
            required
            :error="errors.code?.[0]"
          />
          <TextInput
            v-model="form.name"
            label="Nama Master"
            placeholder="Ex: Shift Pagi"
            required
            :error="errors.name?.[0]"
          />
        </div>

        <TextInput
          v-model="form.description"
          label="Deskripsi"
          placeholder="Opsional"
          :error="errors.description?.[0]"
        />

        <label class="flex items-center gap-2 text-sm text-(--text-main) select-none">
          <input v-model="form.is_active" type="checkbox" class="ui-checkbox" />
          Aktif — tampil sebagai kolom di papan
        </label>

        <div class="flex gap-2">
          <BaseButton variant="primary" :loading="saving" @click="saveGroup">
            {{ isEditing ? 'Simpan Perubahan' : 'Tambah Master' }}
          </BaseButton>
          <BaseButton v-if="isEditing" variant="ghost" @click="resetForm">Batal</BaseButton>
        </div>
      </div>
    </BaseCard>

    <BaseCard>
      <template #title>Daftar Master Group</template>
      <template #subtitle>
        Satu baris = satu nilai yang bisa dimasuki karyawan. Label yang sama mengumpulkan
        beberapa master menjadi satu tab.
      </template>

      <DataTable
        :headers="headers"
        :items="groups"
        :loading="loading"
        empty-text="Belum ada master group"
      >
        <template #item.is_active="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
        </template>

        <template #item.actions="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button
              type="button"
              class="ui-row-action ui-row-action-primary"
              title="Ubah"
              @click="editGroup(item)"
            >
              <i class="bx bx-pencil text-lg"></i>
            </button>
            <button
              type="button"
              class="ui-row-action ui-row-action-danger"
              title="Hapus"
              @click="pendingDelete = item"
            >
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <ConfirmDialog
      :show="pendingDelete !== null"
      title="Hapus master group?"
      :message="pendingDelete ? `“${pendingDelete.name}” akan dihapus. Grup yang masih dipakai karyawan aktif tidak bisa dihapus.` : ''"
      confirm-text="Ya, Hapus"
      variant="danger"
      @confirm="deleteGroup"
      @cancel="pendingDelete = null"
    />
  </div>
</template>
