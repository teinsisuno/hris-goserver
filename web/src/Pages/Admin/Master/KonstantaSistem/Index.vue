<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermissionStore } from '../../../../Stores/permission'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import Badge from '../../../../Components/Badge.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'

/**
 * Halaman **Konstanta Sistem** — CRUD tujuh grup nilai referensi selain
 * `shift_external_code` (halaman Konstanta yang lama).
 *
 * Nilai di sini dipakai langsung oleh data historis, jadi `kode` tidak bisa
 * diubah setelah dibuat dan kode yang masih dipakai tidak bisa dihapus.
 * Yang bisa diubah: nama, urutan, warna, dan status aktif.
 */
const api = useApi()
const notification = useNotification()
const permission = usePermissionStore()

const ENDPOINT = '/api/v1/konstanta/groups'

const WARNA = [
  { value: '', label: 'Tanpa warna' },
  { value: 'primary', label: 'Primary' },
  { value: 'success', label: 'Success' },
  { value: 'warning', label: 'Warning' },
  { value: 'danger', label: 'Danger' },
  { value: 'neutral', label: 'Neutral' },
  { value: 'info', label: 'Info' },
]

const groups = ref([])
const group = ref('')
const groupInfo = ref(null)
const rows = ref([])
const loading = ref(false)
const saving = ref(false)
const cari = ref('')

const showForm = ref(false)
const editingId = ref(null)
const errors = ref({})
const hapusTarget = ref(null)

const form = reactive({
  kode: '',
  label: '',
  urutan: null,
  warna: 'neutral',
  is_active: true,
})

const canCreate = computed(() => permission.canCreate('konstanta'))
const canUpdate = computed(() => permission.canUpdate('konstanta'))
const canDelete = computed(() => permission.canDelete('konstanta'))

const headers = [
  { key: 'kode', label: 'Kode', width: '180px' },
  { key: 'label', label: 'Nama' },
  { key: 'urutan', label: '#', width: '70px', align: 'right' },
  { key: 'dipakai', label: 'Dipakai', width: '150px', sortable: false },
  { key: 'is_active', label: 'Status', width: '100px' },
  { key: 'aksi', label: 'Aksi', width: '100px', sortable: false, align: 'right' },
]

const tampil = computed(() => {
  const kata = cari.value.trim().toLowerCase()
  if (!kata) return rows.value
  return rows.value.filter((item) =>
    [item.kode, item.label].filter(Boolean).some((teks) => String(teks).toLowerCase().includes(kata)),
  )
})

const judulModal = computed(() => (editingId.value ? 'Ubah Konstanta' : 'Tambah Konstanta'))

function angka(nilai) {
  return Number(nilai || 0).toLocaleString('id-ID')
}

function rincian(item) {
  return (item.usage?.by || []).map((x) => `${x.label}: ${x.count}`).join(', ')
}

async function muatGrup() {
  try {
    const response = await api.get(ENDPOINT)
    groups.value = response.data || []
    if (!group.value && groups.value.length) group.value = groups.value[0].key
  } catch (error) {
    notification.error(error.message || 'Gagal memuat grup konstanta.')
  }
}

async function muatBaris() {
  if (!group.value) return
  loading.value = true

  try {
    const response = await api.get(`${ENDPOINT}/${group.value}`)
    rows.value = response.data?.rows || []
    groupInfo.value = response.data?.group || null
  } catch (error) {
    notification.error(error.message || 'Gagal memuat konstanta.')
  } finally {
    loading.value = false
  }
}

async function pilihGrup(key) {
  if (group.value === key) return
  group.value = key
  cari.value = ''
  await muatBaris()
}

async function muatUlang() {
  await muatGrup()
  await muatBaris()
}

function resetForm() {
  form.kode = ''
  form.label = ''
  form.urutan = null
  form.warna = 'neutral'
  form.is_active = true
  errors.value = {}
}

function bukaTambah() {
  if (!canCreate.value) return
  editingId.value = null
  resetForm()
  showForm.value = true
}

function bukaUbah(item) {
  if (!canUpdate.value) return
  editingId.value = item.id
  errors.value = {}
  form.kode = item.kode
  form.label = item.label
  form.urutan = item.urutan
  form.warna = item.warna || ''
  form.is_active = item.is_active
  showForm.value = true
}

function tutupForm() {
  showForm.value = false
  setTimeout(() => {
    editingId.value = null
    resetForm()
  }, 200)
}

async function simpan() {
  if (editingId.value ? !canUpdate.value : !canCreate.value) return
  saving.value = true
  errors.value = {}

  const payload = {
    kode: form.kode,
    label: form.label,
    warna: form.warna || null,
    is_active: form.is_active,
  }
  if (form.urutan !== null && form.urutan !== '') payload.urutan = Number(form.urutan)

  try {
    if (editingId.value) {
      await api.put(`${ENDPOINT}/${group.value}/${editingId.value}`, payload)
      notification.success('Perubahan disimpan.')
    } else {
      await api.post(`${ENDPOINT}/${group.value}`, payload)
      notification.success('Konstanta ditambahkan.')
    }
    tutupForm()
    await muatUlang()
  } catch (error) {
    if (error.response?.status === 422) {
      errors.value = error.response.data?.errors || {}
      notification.error(error.message || 'Periksa kembali isian.')
    } else {
      notification.error(error.message || 'Gagal menyimpan.')
    }
  } finally {
    saving.value = false
  }
}

async function hapus() {
  if (!canDelete.value) return
  const target = hapusTarget.value
  if (!target) return

  try {
    await api.destroy(`${ENDPOINT}/${group.value}/${target.id}`)
    notification.success(`"${target.kode}" dihapus.`)
    await muatUlang()
  } catch (error) {
    // Server menolak dengan alasan yang menyebut jumlah pemakaian.
    notification.error(error.message || 'Gagal menghapus.')
  } finally {
    hapusTarget.value = null
  }
}

onMounted(async () => {
  await muatGrup()
  await muatBaris()
})
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Konstanta Sistem</h1>
        <p class="ui-page-sub">
          Nilai referensi yang dipakai data karyawan, kontrak, dan gaji. Kode yang sudah
          dipakai tidak bisa diubah atau dihapus — nonaktifkan saja bila tidak dipakai lagi.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="primary" :disabled="!canCreate" @click="bukaTambah">
          <template #icon-left><i class="bx bx-plus text-lg"></i></template>
          Tambah
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-3">
      <div class="flex flex-wrap gap-2">
        <button
          v-for="item in groups"
          :key="item.key"
          type="button"
          class="h-9 px-3 rounded-md text-sm border transition-colors"
          :class="group === item.key
            ? 'border-(--primary) bg-(--primary)/10 text-(--primary) font-medium'
            : 'border-(--border-soft) bg-(--bg-elevated) text-(--text-main) hover:border-(--primary)/50'"
          @click="pilihGrup(item.key)"
        >
          {{ item.label }}
          <span class="ml-1 text-xs text-(--text-muted)">{{ item.total }}</span>
        </button>
      </div>
    </BaseCard>

    <BaseCard padding="p-3">
      <div class="flex flex-col sm:flex-row sm:items-center gap-3">
        <div class="relative w-full sm:w-64">
          <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
            <i class="bx bx-search text-lg"></i>
          </div>
          <input
            v-model="cari"
            type="text"
            placeholder="Cari kode atau nama…"
            class="w-full h-9 pl-10 pr-3 text-sm rounded-md border border-(--border-strong) bg-(--bg-elevated) text-(--text-main) placeholder:text-(--text-soft) focus:outline-none focus:ring-2 focus:ring-(--primary-glow) focus:border-(--primary) transition-all"
          >
        </div>
        <p v-if="groupInfo" class="text-xs text-(--text-muted) sm:ml-2">{{ groupInfo.description }}</p>
        <div class="sm:ml-auto">
          <BaseButton variant="secondary" @click="muatUlang">
            <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
            Refresh
          </BaseButton>
        </div>
      </div>
    </BaseCard>

    <BaseCard padding="p-0">
      <DataTable
        :headers="headers"
        :items="tampil"
        :loading="loading"
        empty-text="Belum ada konstanta pada grup ini."
      >
        <template #item.kode="{ item, value }">
          <span class="font-mono text-sm text-(--text-main)" :class="item.is_active ? '' : 'opacity-60'">{{ value }}</span>
        </template>

        <template #item.label="{ item, value }">
          <span :class="item.is_active ? 'text-(--text-main)' : 'text-(--text-muted) opacity-60'">{{ value }}</span>
        </template>

        <template #item.dipakai="{ item }">
          <span v-if="item.usage?.total" class="text-sm text-(--text-muted)" :title="rincian(item)">
            {{ angka(item.usage.total) }} data
          </span>
          <span v-else class="text-sm text-(--text-soft)">Belum dipakai</span>
        </template>

        <template #item.is_active="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
        </template>

        <template #item.aksi="{ item }">
          <div class="flex items-center justify-end gap-2">
            <button
              class="w-8 h-8 flex items-center justify-center rounded-md text-(--text-muted) hover:text-(--primary) hover:bg-(--primary)/10 transition-colors disabled:opacity-50 disabled:cursor-not-allowed disabled:hover:text-(--text-muted) disabled:hover:bg-transparent"
              title="Ubah"
              :disabled="!canUpdate"
              @click="bukaUbah(item)"
            >
              <i class="bx bx-edit-alt text-lg"></i>
            </button>
            <button
              class="w-8 h-8 flex items-center justify-center rounded-md text-(--text-muted) hover:text-red-600 hover:bg-red-600/10 transition-colors disabled:opacity-50 disabled:cursor-not-allowed disabled:hover:text-(--text-muted) disabled:hover:bg-transparent"
              title="Hapus"
              :disabled="!canDelete"
              @click="hapusTarget = item"
            >
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <BaseModal :show="showForm" :title="judulModal" size="md" @close="tutupForm">
      <div class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <TextInput
            v-model="form.kode"
            label="Kode"
            placeholder="Contoh: kontrak_harian"
            required
            :disabled="Boolean(editingId)"
            :error="errors.kode?.[0]"
            :helper="editingId ? 'Kode tidak bisa diubah setelah dibuat.' : 'Huruf, angka, garis bawah, atau strip.'"
          />
          <TextInput
            v-model="form.label"
            label="Nama"
            placeholder="Contoh: Kontrak Harian"
            required
            :error="errors.label?.[0]"
          />
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <SelectInput v-model="form.warna" label="Warna" :options="WARNA" :error="errors.warna?.[0]" />
          <TextInput
            v-model="form.urutan"
            type="number"
            label="Urutan"
            placeholder="Otomatis"
            :error="errors.urutan?.[0]"
            helper="Kosongkan untuk melanjutkan urutan grup ini."
          />
        </div>

        <label class="flex items-center gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) cursor-pointer">
          <input v-model="form.is_active" type="checkbox" class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)">
          <span class="text-sm text-(--text-main)">
            Aktif
            <span class="block text-xs text-(--text-muted)">
              Yang nonaktif tidak lagi ditawarkan di formulir baru, tetapi data lama tetap terbaca.
            </span>
          </span>
        </label>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="tutupForm">Batal</BaseButton>
        <BaseButton variant="primary" :disabled="saving || (editingId ? !canUpdate : !canCreate)" @click="simpan">
          <span v-if="saving" class="w-4 h-4 border-2 border-white/30 border-t-white rounded-full animate-spin mr-2"></span>
          {{ editingId ? 'Simpan Perubahan' : 'Simpan' }}
        </BaseButton>
      </template>
    </BaseModal>

    <ConfirmDialog
      :show="Boolean(hapusTarget)"
      title="Hapus Konstanta"
      :message="`Hapus '${hapusTarget?.kode}'? Kode yang masih dipakai data historis akan ditolak server — nonaktifkan saja bila masih terpakai.`"
      variant="danger"
      confirm-text="Ya, Hapus"
      @confirm="hapus"
      @cancel="hapusTarget = null"
    />
  </div>
</template>
