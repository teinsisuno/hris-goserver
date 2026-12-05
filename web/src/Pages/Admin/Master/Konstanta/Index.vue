<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermission } from '../../../../composables/usePermission'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import Badge from '../../../../Components/Badge.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'

/**
 * Halaman **Konstanta** — pengelompokan keluarga kode eksternal shift.
 *
 * Yang dikelola di sini **bukan** seluruh isi tabel `konstanta`: hanya grup
 * `shift_external_code`, yaitu pasangan keluarga ↔ kode yang dipakai
 * `sch_shifts.external_code` dan roster. Grup lain (status kepegawaian, tipe
 * kontrak, dst.) masih dikelola seeder.
 *
 * Bentuk datanya satu tabel, bukan dua: **keluarga adalah baris** dengan
 * `parent_kode` kosong, anggotanya baris dengan `parent_kode` terisi. Karena itu
 * tabel di bawah menampilkan keduanya sekaligus — keluarga lebih dulu (urutan
 * dari server sudah mengelompok), anggotanya menyusul di bawahnya.
 *
 * Dua hal yang tidak bisa dilakukan dari halaman ini, dan sengaja:
 *
 *   - **Kode tidak bisa diubah** setelah dibuat. Nilai itu tersimpan di
 *     `sch_shifts.external_code` dan roster; menggantinya memutus jadwal yang
 *     sudah ada tanpa jejak.
 *   - **Kode yang masih dipakai tidak bisa dihapus** (shift maupun roster).
 *     Jalannya adalah menonaktifkan — kode lama tetap dikenali `familyOf()`
 *     supaya hitungan kehadiran periode yang sudah lewat tidak berubah.
 */
const api = useApi()
const notification = useNotification()
const permission = usePermission()

const canCreate = computed(() => permission.canCreate('konstanta'))
const canUpdate = computed(() => permission.canUpdate('konstanta'))
const canDelete = computed(() => permission.canDelete('konstanta'))

const ENDPOINT = '/api/v1/konstanta/shift-external-codes'

/**
 * Varian `Badge.vue`. `info` sengaja tidak ada — di `Badge.vue` varian itu
 * dipetakan ke kelas yang sama dengan `primary`.
 */
const WARNA = [
  { value: 'primary', label: 'Primary' },
  { value: 'success', label: 'Success' },
  { value: 'warning', label: 'Warning' },
  { value: 'danger', label: 'Danger' },
  { value: 'neutral', label: 'Neutral' },
]

const items = ref([])
const loading = ref(false)
const saving = ref(false)

const cari = ref('')
const filterKeluarga = ref('')

const showForm = ref(false)
/** `'keluarga'` = baris tanpa induk, `'kode'` = anggota sebuah keluarga. */
const mode = ref('kode')
const editingId = ref(null)
const errors = ref({})

const hapusTarget = ref(null)

const form = reactive({
  kode: '',
  label: '',
  parent_kode: '',
  urutan: null,
  warna: 'primary',
  is_active: true,
})

const headers = [
  { key: 'keluarga', label: 'Keluarga', width: '190px' },
  { key: 'kode', label: 'Kode', width: '110px' },
  { key: 'label', label: 'Nama' },
  { key: 'urutan', label: '#', width: '70px', align: 'right' },
  { key: 'dipakai', label: 'Dipakai', width: '170px' },
  { key: 'is_active', label: 'Status', width: '100px' },
  { key: 'aksi', label: 'Aksi', width: '100px', sortable: false, align: 'right' },
]

/** Baris keluarga — `parent_kode` kosong. */
const keluarga = computed(() => items.value.filter((item) => item.is_family))

const keluargaOptions = computed(() =>
  keluarga.value.map((item) => ({
    value: item.kode,
    label: `${item.label} (${item.kode})`,
  }))
)

const tampil = computed(() => {
  const kata = cari.value.trim().toLowerCase()
  const keluargaTerpilih = filterKeluarga.value

  return items.value.filter((item) => {
    if (keluargaTerpilih) {
      const milikKeluarga = item.is_family
        ? item.kode === keluargaTerpilih
        : item.parent_kode === keluargaTerpilih

      if (!milikKeluarga) return false
    }

    if (!kata) return true

    return [item.kode, item.label, item.family_label]
      .filter(Boolean)
      .some((teks) => String(teks).toLowerCase().includes(kata))
  })
})

const judulModal = computed(() => {
  if (editingId.value) {
    return mode.value === 'keluarga' ? 'Ubah Keluarga' : 'Ubah Kode'
  }

  return mode.value === 'keluarga' ? 'Tambah Keluarga' : 'Tambah Kode'
})

function angka(nilai) {
  return Number(nilai || 0).toLocaleString('id-ID')
}

async function muat() {
  loading.value = true

  try {
    const response = await api.get(ENDPOINT)
    items.value = response.data || []
  } catch (error) {
    notification.error(error.message || 'Gagal memuat konstanta.')
  } finally {
    loading.value = false
  }
}

function resetForm() {
  form.kode = ''
  form.label = ''
  form.parent_kode = ''
  form.urutan = null
  form.warna = mode.value === 'keluarga' ? 'primary' : 'neutral'
  form.is_active = true
  errors.value = {}
}

function bukaTambahKeluarga() {
  if (!canCreate.value) return
  mode.value = 'keluarga'
  editingId.value = null
  resetForm()
  showForm.value = true
}

function bukaTambahKode() {
  if (!canCreate.value) return
  mode.value = 'kode'
  editingId.value = null
  resetForm()
  // Keluarga pertama dipilih lebih dulu supaya HR tidak perlu memilih dari nol.
  form.parent_kode = keluarga.value[0]?.kode || ''
  showForm.value = true
}

function bukaUbah(item) {
  if (!canUpdate.value) return
  mode.value = item.is_family ? 'keluarga' : 'kode'
  editingId.value = item.id
  errors.value = {}

  form.kode = item.kode
  form.label = item.label
  form.parent_kode = item.parent_kode || ''
  form.urutan = item.urutan
  form.warna = item.warna || 'neutral'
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

  // Keluarga tidak punya induk; anggota wajib punya. Dikirim eksplisit supaya
  // server tidak perlu menebak — `null` berarti "baris ini keluarga".
  const payload = {
    kode: form.kode,
    label: form.label,
    parent_kode: mode.value === 'keluarga' ? null : form.parent_kode || null,
    warna: form.warna || null,
    is_active: form.is_active,
  }

  if (form.urutan !== null && form.urutan !== '') {
    payload.urutan = Number(form.urutan)
  }

  try {
    if (editingId.value) {
      await api.put(`${ENDPOINT}/${editingId.value}`, payload)
      notification.success('Perubahan disimpan.')
    } else {
      await api.post(ENDPOINT, payload)
      notification.success(mode.value === 'keluarga' ? 'Keluarga ditambahkan.' : 'Kode ditambahkan.')
    }

    tutupForm()
    await muat()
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
    await api.destroy(`${ENDPOINT}/${target.id}`)
    notification.success(`"${target.kode}" dihapus.`)
    await muat()
  } catch (error) {
    // Penjaga hapus menjawab 422 dengan alasan yang menyebut angkanya —
    // pesan itu yang ditampilkan, bukan pesan umum.
    notification.error(error.message || 'Gagal menghapus.')
  } finally {
    hapusTarget.value = null
  }
}

onMounted(muat)
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Konstanta</h1>
        <p class="ui-page-sub">
          Pengelompokan keluarga kode eksternal shift. Keluarga menentukan rumus lembur
          dan hitungan kehadiran, jadi kode yang keliru keluarganya ikut salah di payroll.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" :disabled="!canCreate" @click="bukaTambahKeluarga">
          <template #icon-left><i class="bx bx-layer-plus text-lg"></i></template>
          Tambah Keluarga
        </BaseButton>
        <BaseButton variant="primary" :disabled="!canCreate" @click="bukaTambahKode">
          <template #icon-left><i class="bx bx-plus text-lg"></i></template>
          Tambah Kode
        </BaseButton>
      </div>
    </div>

    <!-- Penyaring: keluarga dulu, baru pencarian — satu keluarga jarang berisi
         lebih dari lima kode, jadi menyaring keluarga lebih sering dipakai. -->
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
          />
        </div>

        <select
          v-model="filterKeluarga"
          class="w-full sm:w-56 h-9 px-3 text-sm rounded-md border border-(--border-strong) bg-(--bg-elevated) text-(--text-main) focus:outline-none focus:ring-2 focus:ring-(--primary-glow) focus:border-(--primary)"
        >
          <option value="">Semua keluarga</option>
          <option v-for="kel in keluarga" :key="kel.id" :value="kel.kode">
            {{ kel.label }} ({{ kel.kode }})
          </option>
        </select>

        <div class="sm:ml-auto">
          <BaseButton variant="secondary" @click="muat">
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
        empty-text="Belum ada kode eksternal. Tambahkan keluarga lebih dulu."
      >
        <template #item.keluarga="{ item }">
          <div :class="item.is_family ? '' : 'pl-4'">
            <Badge :variant="item.is_family ? item.warna || 'primary' : 'neutral'">
              {{ item.is_family ? item.label : item.family_label }}
            </Badge>
            <span v-if="item.is_family" class="block mt-1 text-xs text-(--text-muted)">Keluarga</span>
          </div>
        </template>

        <template #item.kode="{ item }">
          <span class="font-mono text-sm text-(--text-main)">{{ item.kode }}</span>
        </template>

        <template #item.label="{ item }">
          <span :class="item.is_family ? 'font-medium text-(--text-main)' : 'text-(--text-main)'">
            {{ item.label }}
          </span>
        </template>

        <template #item.dipakai="{ item }">
          <span v-if="item.usage.shifts === 0 && item.usage.rosters === 0" class="text-sm text-(--text-soft)">
            Belum dipakai
          </span>
          <span v-else class="text-sm text-(--text-muted)">
            {{ angka(item.usage.shifts) }} shift · {{ angka(item.usage.rosters) }} roster
          </span>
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
            placeholder="Contoh: P3"
            required
            :disabled="Boolean(editingId)"
            :error="errors.kode?.[0]"
            :helper="editingId ? 'Kode tidak bisa diubah setelah dibuat.' : 'Huruf besar, tanpa spasi.'"
          />
          <TextInput v-model="form.label" label="Nama" placeholder="Contoh: Pagi 3" required :error="errors.label?.[0]" />
        </div>

        <div v-if="mode === 'kode'">
          <SelectInput
            v-model="form.parent_kode"
            label="Keluarga"
            :options="keluargaOptions"
            placeholder="Pilih keluarga"
            required
            :error="errors.parent_kode?.[0]"
          />
        </div>
        <p v-else class="text-sm text-(--text-muted)">
          Baris ini menjadi <strong>keluarga</strong>. Keluarga baru belum ikut validasi jam kerja
          (Pagi/Siang/Malam) — aturan jam itu masih melekat pada <code>P</code>, <code>S</code>, dan
          <code>ML</code>.
        </p>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <SelectInput v-model="form.warna" label="Warna" :options="WARNA" :error="errors.warna?.[0]" />
          <TextInput
            v-model="form.urutan"
            type="number"
            label="Urutan"
            placeholder="Otomatis"
            :error="errors.urutan?.[0]"
            helper="Kosongkan untuk melanjutkan urutan keluarga ini."
          />
        </div>

        <label class="flex items-center gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) cursor-pointer">
          <input v-model="form.is_active" type="checkbox" class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)" />
          <span class="text-sm text-(--text-main)">
            Aktif
            <span class="block text-xs text-(--text-muted)">
              Yang nonaktif tidak lagi ditawarkan untuk shift baru, tetapi kode lama tetap dikenali
              pada roster dan payroll yang sudah berjalan.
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
      title="Hapus Kode Eksternal"
      :message="`Hapus '${hapusTarget?.kode}'? Kode yang masih dipakai shift atau roster akan ditolak server — nonaktifkan saja bila masih terpakai.`"
      variant="danger"
      confirm-text="Ya, Hapus"
      @confirm="hapus"
      @cancel="hapusTarget = null"
    />
  </div>
</template>
