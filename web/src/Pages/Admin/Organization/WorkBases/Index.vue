<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Work Base &amp; Lokasi</h1>
        <p class="ui-page-sub">
          Pengelompokan karyawan sebelum grouping, beserta titik lokasi absensinya.
          Kode <span class="font-medium text-(--text-main)">BASE-NN</span> dibuat otomatis dan tidak bisa diubah.
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton
          variant="secondary"
          :disabled="!canCreate || !workBases.length"
          @click="openPointCreate"
        >
          <template #icon-left>
            <i class="bx bx-map-pin text-lg"></i>
          </template>
          Tambah Lokasi
        </BaseButton>
        <BaseButton variant="primary" :disabled="!canCreate" @click="openWorkBaseCreate">
          <template #icon-left>
            <i class="bx bx-plus text-lg"></i>
          </template>
          Tambah Work Base
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-0" class="overflow-hidden">
      <!-- Toolbar -->
      <div class="p-3 border-b border-(--border-soft) flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="relative w-full sm:w-72">
          <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
            <i class="bx bx-search text-lg"></i>
          </span>
          <input
            v-model="searchQuery"
            type="text"
            class="ui-input ui-input-icon"
            placeholder="Cari kode atau nama work base..."
            @keyup.enter="fetchWorkBases"
          />
        </div>
        <BaseButton variant="secondary" @click="fetchWorkBases">
          <template #icon-left>
            <i class="bx bx-refresh text-lg" :class="{ 'animate-spin': loading }"></i>
          </template>
          Refresh
        </BaseButton>
      </div>

      <!-- Baris work base, langsung diikuti baris lokasinya (ul > li) -->
      <DataTable
        :headers="headers"
        :items="workBases"
        :loading="loading"
        :sub-items="pointsOf"
        empty-text="Belum ada work base"
      >
        <template #item.code="{ item }">
          <span class="font-mono text-sm text-(--text-main)">{{ item.code }}</span>
        </template>

        <template #item.name="{ item }">
          <div class="flex items-start gap-3">
            <div class="w-8 h-8 shrink-0 rounded-md bg-(--bg-elevated) border border-(--border-soft) flex items-center justify-center text-(--text-muted)">
              <i class="bx bx-buildings text-lg"></i>
            </div>
            <div class="min-w-0">
              <div class="font-medium text-(--text-main)">{{ item.name }}</div>
              <div class="text-xs text-(--text-soft)">{{ item.address || 'Tanpa alamat' }}</div>
              <div v-if="item.is_primary" class="flex flex-wrap items-center gap-1.5 mt-1">
                <Badge variant="primary">Base utama</Badge>
                <span class="text-xs text-(--text-muted)">kode terkunci · tidak bisa dihapus</span>
              </div>
              <div v-if="!item.points?.length" class="text-xs text-(--text-muted) mt-1">
                <i class="bx bx-info-circle mr-1"></i>Belum ada titik lokasi
              </div>
            </div>
          </div>
        </template>

        <template #item.type_label="{ item }">
          <Badge variant="neutral">{{ item.type_label || item.type || '-' }}</Badge>
        </template>

        <template #item.is_active="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
        </template>

        <template #item.aksi="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button
              class="ui-row-action ui-row-action-primary"
              :disabled="!canUpdate"
              :title="item.is_primary ? 'Edit nama work base utama' : 'Edit nama / status work base'"
              @click="openWorkBaseEdit(item)"
            >
              <i class="bx bx-edit-alt text-lg"></i>
            </button>
          </div>
        </template>

        <!-- Baris anak: titik lokasi milik work base di atasnya -->
        <template #subrow.code="{ sub }">
          <div class="flex items-center gap-2 pl-6">
            <i class="bx bx-map-pin text-(--text-soft)"></i>
            <span class="text-sm text-(--text-main)">{{ sub.name }}</span>
          </div>
        </template>

        <template #subrow.name="{ sub }">
          <span class="text-xs text-(--text-muted)">
            {{ sub.latitude }}, {{ sub.longitude }}
          </span>
        </template>

        <template #subrow.type_label="{ sub }">
          <span class="text-xs text-(--text-muted)">Radius {{ sub.radius_meters }} m</span>
        </template>

        <template #subrow.is_active="{ sub }">
          <div class="flex flex-wrap items-center gap-1.5">
            <Badge v-if="sub.is_primary" variant="primary">Utama</Badge>
            <Badge :variant="sub.is_active ? 'success' : 'neutral'">{{ sub.is_active ? 'Aktif' : 'Nonaktif' }}</Badge>
          </div>
        </template>

        <template #subrow.aksi="{ sub, item }">
          <div class="flex items-center justify-end gap-1">
            <button class="ui-row-action ui-row-action-primary" :disabled="!canUpdate" title="Edit titik lokasi" @click="openPointEdit(item, sub)">
              <i class="bx bx-edit-alt text-lg"></i>
            </button>
            <button class="ui-row-action ui-row-action-danger" :disabled="!canDelete" title="Hapus titik lokasi" @click="openPointDelete(item, sub)">
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Modal Work Base -->
    <BaseModal :show="wbModalOpen" :title="wbModalTitle" size="lg" @close="closeWorkBaseModal">
      <div class="space-y-4">
        <div class="ui-field">
          <label class="ui-label" for="wb-code">Kode</label>
          <input
            id="wb-code"
            :value="wbForm.id ? wbForm.code : 'Dibuat otomatis (BASE-NN)'"
            class="ui-input bg-(--bg-elevated)"
            disabled
          />
          <p class="ui-help">Kode dikunci setelah dibuat karena dipakai di laporan dan ekspor.</p>
        </div>

        <TextInput
          v-model="wbForm.name"
          label="Nama Work Base"
          placeholder="Contoh: Pabrik Utama"
          required
          :error="wbErrors.name?.[0]"
        />

        <div
          v-if="wbForm.id && wbForm.is_primary"
          class="flex items-start gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-elevated)"
        >
          <i class="bx bx-lock-alt text-(--primary) text-lg mt-0.5"></i>
          <p class="text-xs text-(--text-muted)">
            <span class="font-medium text-(--text-main)">Work base utama (BASE-01).</span>
            Hanya nama yang bisa diubah; jenis, alamat, zona waktu, dan status ikut terkunci.
          </p>
        </div>

        <!-- Jenis/alamat/zona waktu ditetapkan sekali saat dibuat, lalu terkunci. -->
        <template v-if="!wbForm.id">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <SelectInput v-model="wbForm.type" label="Jenis" :options="typeOptions" :error="wbErrors.type?.[0]" />
            <SelectInput v-model="wbForm.timezone" label="Zona Waktu" :options="timezoneOptions" :error="wbErrors.timezone?.[0]" />
          </div>

          <div class="ui-field">
            <label class="ui-label" for="wb-address">Alamat</label>
            <textarea
              id="wb-address"
              v-model="wbForm.address"
              class="ui-textarea"
              placeholder="Alamat lengkap work base (bukan titik absensi)"
            ></textarea>
            <p v-if="wbErrors.address" class="ui-error">{{ wbErrors.address[0] }}</p>
          </div>
        </template>

        <label
          v-if="!wbForm.is_primary"
          class="flex items-center gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-card) cursor-pointer"
        >
          <span class="relative inline-flex items-center">
            <input v-model="wbForm.is_active" type="checkbox" class="sr-only peer" />
            <span class="ui-switch peer-checked:bg-(--primary)"></span>
            <span class="ui-switch-knob peer-checked:translate-x-4"></span>
          </span>
          <span class="flex flex-col">
            <span class="text-sm font-medium text-(--text-main)">Status Aktif</span>
            <span class="text-xs text-(--text-muted)">Work base nonaktif tidak dipakai sebagai tab di halaman pengelolaan karyawan.</span>
          </span>
        </label>

        <p v-if="wbErrors.is_active?.[0]" class="ui-error">{{ wbErrors.is_active[0] }}</p>

        <p v-if="wbForm.id && !wbForm.is_primary" class="ui-help">
          Jenis, alamat, dan zona waktu ditetapkan saat dibuat dan tidak bisa diubah. Work base juga tidak bisa
          dihapus — nonaktifkan bila tidak dipakai lagi, dan hanya setelah karyawannya dipindahkan.
        </p>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="closeWorkBaseModal">Batal</BaseButton>
        <BaseButton variant="primary" :loading="wbSaving" @click="submitWorkBase">
          {{ wbForm.id ? 'Simpan Perubahan' : 'Tambah Work Base' }}
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Modal Lokasi -->
    <BaseModal :show="pointModalOpen" :title="pointForm.id ? 'Edit Lokasi' : 'Tambah Lokasi'" size="xl" @close="closePointModal">
      <div class="space-y-4">
        <div v-if="pointForm.id" class="ui-field">
          <label class="ui-label">Work Base</label>
          <input :value="pointForm.work_base_label" class="ui-input bg-(--bg-elevated)" disabled />
          <p class="ui-help">Titik lokasi tidak bisa dipindah ke work base lain. Hapus lalu tambahkan ulang bila perlu.</p>
        </div>

        <!-- Dropdown hanya muncul bila work base lebih dari satu -->
        <SelectInput
          v-else-if="workBases.length > 1"
          v-model="pointForm.work_base_id"
          label="Work Base"
          :options="workBaseOptions"
          required
          :error="pointErrors.work_base_id?.[0]"
        />
        <div v-else class="ui-field">
          <label class="ui-label">Work Base</label>
          <input :value="pointForm.work_base_label" class="ui-input bg-(--bg-elevated)" disabled />
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <TextInput
            v-model="pointForm.name"
            label="Nama Titik"
            placeholder="Contoh: Gerbang Utama"
            required
            :error="pointErrors.name?.[0]"
          />
          <div class="ui-field">
            <label class="ui-label ui-label-required" for="point-radius">Radius Absensi (meter)</label>
            <input
              id="point-radius"
              v-model.number="pointForm.radius_meters"
              type="number"
              min="1"
              max="10000"
              class="ui-input"
            />
            <p v-if="pointErrors.radius_meters" class="ui-error">{{ pointErrors.radius_meters[0] }}</p>
            <p v-else class="ui-help">Lingkaran di peta menunjukkan area absensi yang diterima.</p>
          </div>
        </div>

        <div class="ui-field">
          <label class="ui-label ui-label-required">Titik di Peta</label>
          <MapPicker
            :latitude="pointForm.latitude"
            :longitude="pointForm.longitude"
            :radius="pointForm.radius_meters"
            @update:coords="({ lat, lng }) => { pointForm.latitude = lat; pointForm.longitude = lng }"
          />
          <p v-if="pointErrors.latitude || pointErrors.longitude" class="ui-error">
            {{ (pointErrors.latitude || pointErrors.longitude)[0] }}
          </p>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <label class="flex items-start gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-card)" :class="pointIsCurrentPrimary ? 'opacity-70' : 'cursor-pointer'">
            <input v-model="pointForm.is_primary" type="checkbox" class="ui-checkbox mt-0.5" :disabled="pointIsCurrentPrimary" />
            <span class="flex flex-col">
              <span class="text-sm font-medium text-(--text-main)">Jadikan titik utama</span>
              <span class="text-xs text-(--text-muted)">
                {{ pointIsCurrentPrimary
                  ? 'Titik ini titik utama saat ini. Jadikan titik lain utama untuk memindahkan.'
                  : 'Hanya satu titik utama per work base.' }}
              </span>
            </span>
          </label>

          <label class="flex items-center gap-3 p-3 rounded-md border border-(--border-soft) bg-(--bg-card) cursor-pointer">
            <span class="relative inline-flex items-center">
              <input v-model="pointForm.is_active" type="checkbox" class="sr-only peer" />
              <span class="ui-switch peer-checked:bg-(--primary)"></span>
              <span class="ui-switch-knob peer-checked:translate-x-4"></span>
            </span>
            <span class="flex flex-col">
              <span class="text-sm font-medium text-(--text-main)">Status Aktif</span>
              <span class="text-xs text-(--text-muted)">Titik nonaktif tetap tersimpan untuk riwayat.</span>
            </span>
          </label>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="closePointModal">Batal</BaseButton>
        <BaseButton variant="primary" :loading="pointSaving" @click="submitPoint">
          {{ pointForm.id ? 'Simpan Perubahan' : 'Tambah Lokasi' }}
        </BaseButton>
      </template>
    </BaseModal>

    <!-- Konfirmasi hapus -->
    <ConfirmDialog
      :show="deleteOpen"
      title="Hapus Titik Lokasi"
      :message="deleteMessage"
      variant="danger"
      confirm-text="Ya, Hapus Titik"
      :loading="deleting"
      @confirm="confirmDelete"
      @cancel="closeDelete"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { usePermission } from '../../../../composables/usePermission'
import { useNotificationStore } from '../../../../Stores/notification'

import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import MapPicker from '../../../../Components/MapPicker.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import Badge from '../../../../Components/Badge.vue'

const { get, post, put, destroy } = useApi()
const permission = usePermission()
const notification = useNotificationStore()

const canCreate = computed(() => permission.canCreate('work_bases'))
const canUpdate = computed(() => permission.canUpdate('work_bases'))
const canDelete = computed(() => permission.canDelete('work_bases'))

// Label kolom sengaja mencakup dua tingkat: baris work base, lalu baris lokasinya.
const headers = [
  { key: 'code', label: 'Kode / Titik', width: '180px' },
  { key: 'name', label: 'Work Base / Koordinat' },
  { key: 'type_label', label: 'Jenis / Radius', width: '150px' },
  { key: 'is_active', label: 'Status', width: '170px' },
  { key: 'aksi', label: 'Aksi', sortable: false, align: 'right', width: '110px' },
]

const typeOptions = [
  { value: 'plant', label: 'Pabrik' },
  { value: 'office', label: 'Kantor' },
  { value: 'project', label: 'Proyek' },
]

const timezoneOptions = [
  { value: 'Asia/Jakarta', label: 'Asia/Jakarta (WIB)' },
  { value: 'Asia/Makassar', label: 'Asia/Makassar (WITA)' },
  { value: 'Asia/Jayapura', label: 'Asia/Jayapura (WIT)' },
]

// Titik awal peta = Kusmajalengka, supaya peta tidak mulai di tengah laut.
const DEFAULT_LAT = -6.833333
const DEFAULT_LNG = 108.233333

const workBases = ref([])
const loading = ref(true)
const searchQuery = ref('')

const wbModalOpen = ref(false)
const wbSaving = ref(false)
const wbErrors = ref({})

const pointModalOpen = ref(false)
const pointSaving = ref(false)
const pointErrors = ref({})

const deleteOpen = ref(false)
const deleting = ref(false)
const deleteTarget = ref(null)

const emptyWorkBaseForm = () => ({
  id: null,
  code: '',
  name: '',
  type: 'plant',
  address: '',
  timezone: 'Asia/Jakarta',
  is_primary: false,
  is_active: true,
})

const wbForm = ref(emptyWorkBaseForm())

const emptyPointForm = () => ({
  id: null,
  work_base_id: null,
  work_base_label: '',
  name: '',
  latitude: DEFAULT_LAT,
  longitude: DEFAULT_LNG,
  radius_meters: 100,
  is_primary: false,
  is_active: true,
})

const pointForm = ref(emptyPointForm())
const pointIsCurrentPrimary = ref(false)

const wbModalTitle = computed(() => {
  if (! wbForm.value.id) return 'Tambah Work Base'
  return wbForm.value.is_primary ? 'Edit Nama Work Base Utama' : 'Edit Work Base'
})

const workBaseOptions = computed(() => workBases.value.map((item) => ({
  value: item.id,
  label: `${item.code} — ${item.name}`,
})))

// Hanya titik lokasi yang bisa dihapus; work base dipensiunkan lewat nonaktif.
const deleteMessage = computed(() => {
  if (! deleteTarget.value) return ''
  return `Hapus titik lokasi "${deleteTarget.value.point.name}" dari ${deleteTarget.value.workBase.code}?`
})

function pointsOf(item) {
  return item.points ?? []
}

async function fetchWorkBases() {
  loading.value = true
  try {
    const params = new URLSearchParams()
    if (searchQuery.value) params.set('search', searchQuery.value)
    const query = params.toString()

    const response = await get(`/api/organization/work-bases${query ? `?${query}` : ''}`)
    workBases.value = response?.data ?? []
  } catch (error) {
    notification.error(error?.response?.data?.message || 'Gagal memuat data work base')
  } finally {
    loading.value = false
  }
}

/* ── Work base ─────────────────────────────────────────────────────────── */

function openWorkBaseCreate() {
  wbForm.value = emptyWorkBaseForm()
  wbErrors.value = {}
  wbModalOpen.value = true
}

function openWorkBaseEdit(item) {
  wbForm.value = {
    id: item.id,
    code: item.code,
    name: item.name,
    type: item.type || 'plant',
    address: item.address || '',
    timezone: item.timezone || 'Asia/Jakarta',
    is_primary: !!item.is_primary,
    is_active: !!item.is_active,
  }
  wbErrors.value = {}
  wbModalOpen.value = true
}

function closeWorkBaseModal() {
  wbModalOpen.value = false
}

async function submitWorkBase() {
  wbSaving.value = true
  wbErrors.value = {}

  // Saat mengubah: hanya nama (BASE-01) atau nama + status (work base lain).
  // Jenis/alamat/zona waktu hanya dikirim saat membuat, karena setelah itu terkunci.
  const payload = wbForm.value.id
    ? (wbForm.value.is_primary
        ? { name: wbForm.value.name }
        : { name: wbForm.value.name, is_active: wbForm.value.is_active })
    : {
        name: wbForm.value.name,
        type: wbForm.value.type,
        address: wbForm.value.address,
        timezone: wbForm.value.timezone,
        is_active: wbForm.value.is_active,
      }

  try {
    if (wbForm.value.id) {
      await put(`/api/organization/work-bases/${wbForm.value.id}`, payload)
      notification.success('Work base berhasil diperbarui')
    } else {
      const response = await post('/api/organization/work-bases', payload)
      notification.success(`Work base ${response?.data?.code ?? ''} berhasil ditambahkan`.trim())
    }

    closeWorkBaseModal()
    await fetchWorkBases()
  } catch (error) {
    if (error?.response?.status === 422) {
      wbErrors.value = error.response.data?.errors ?? {}
    }
    notification.error(error?.response?.data?.message || 'Gagal menyimpan work base')
  } finally {
    wbSaving.value = false
  }
}

/* ── Titik lokasi ──────────────────────────────────────────────────────── */

function openPointCreate() {
  const first = workBases.value[0]
  if (! first) {
    notification.info('Tambahkan work base terlebih dahulu.')
    return
  }

  pointForm.value = {
    ...emptyPointForm(),
    work_base_id: first.id,
    work_base_label: `${first.code} — ${first.name}`,
  }
  pointIsCurrentPrimary.value = false
  pointErrors.value = {}
  pointModalOpen.value = true
}

function openPointEdit(workBase, point) {
  pointForm.value = {
    id: point.id,
    work_base_id: workBase.id,
    work_base_label: `${workBase.code} — ${workBase.name}`,
    name: point.name,
    latitude: point.latitude,
    longitude: point.longitude,
    radius_meters: point.radius_meters ?? 100,
    is_primary: !!point.is_primary,
    is_active: !!point.is_active,
  }
  pointIsCurrentPrimary.value = !!point.is_primary
  pointErrors.value = {}
  pointModalOpen.value = true
}

function closePointModal() {
  pointModalOpen.value = false
}

async function submitPoint() {
  pointSaving.value = true
  pointErrors.value = {}

  const payload = {
    name: pointForm.value.name,
    latitude: pointForm.value.latitude,
    longitude: pointForm.value.longitude,
    radius_meters: Number(pointForm.value.radius_meters) || 100,
    is_primary: pointForm.value.is_primary,
    is_active: pointForm.value.is_active,
  }

  try {
    if (pointForm.value.id) {
      await put(`/api/organization/work-bases/${pointForm.value.work_base_id}/points/${pointForm.value.id}`, payload)
      notification.success('Titik lokasi berhasil diperbarui')
    } else {
      await post(`/api/organization/work-bases/${pointForm.value.work_base_id}/points`, payload)
      notification.success('Titik lokasi berhasil ditambahkan')
    }

    closePointModal()
    await fetchWorkBases()
  } catch (error) {
    if (error?.response?.status === 422) {
      pointErrors.value = error.response.data?.errors ?? {}
    }
    notification.error(error?.response?.data?.message || 'Gagal menyimpan titik lokasi')
  } finally {
    pointSaving.value = false
  }
}

/* ── Hapus ─────────────────────────────────────────────────────────────── */

function openPointDelete(workBase, point) {
  deleteTarget.value = { workBase, point }
  deleteOpen.value = true
}

function closeDelete() {
  deleteOpen.value = false
  deleteTarget.value = null
}

async function confirmDelete() {
  if (! deleteTarget.value) return

  deleting.value = true
  const { workBase, point } = deleteTarget.value

  try {
    await destroy(`/api/organization/work-bases/${workBase.id}/points/${point.id}`)
    notification.success('Titik lokasi berhasil dihapus')

    closeDelete()
    await fetchWorkBases()
  } catch (error) {
    notification.error(error?.response?.data?.message || 'Gagal menghapus data')
  } finally {
    deleting.value = false
  }
}

onMounted(fetchWorkBases)
</script>
