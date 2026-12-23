<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { useCurrency } from '../../../../composables/useCurrency'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { usePermissionStore } from '../../../../Stores/permission'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import Badge from '../../../../Components/Badge.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import Pagination from '../../../../Components/Table/Pagination.vue'
import SalaryFormModal from './Components/SalaryFormModal.vue'
import { IconDownload, IconEye, IconPlus, IconUpload } from '../../../../Components/Icons/index.js'

/**
 * Halaman **Gaji Karyawan** — tempat angka gaji ditulis.
 *
 * Satu baris = satu karyawan dengan **record gajinya yang berlaku**
 * (`is_latest`) — bukan satu baris per periode, karena nilainya berlaku menurut
 * tanggal efektif, bukan per periode. Menelusuri riwayat dan mengubahnya ada di
 * halaman Detail.
 *
 * Barisnya adalah **karyawan**, bukan record gaji: karyawan aktif di work base
 * terpilih yang gajinya belum pernah diisi tetap muncul dengan penanda "Belum
 * diisi" dan sel bernilai `—` (bukan Rp 0 — nol adalah nilai yang disengaja).
 * Tanpa itu, HR tidak punya cara melihat siapa yang tertinggal.
 *
 * Halaman ini pasangannya **Pengelolaan Gaji**, dan pembagiannya sengaja tegas:
 * di sana *hak* komponen ditentukan (centang), di sini *nilainya* ditulis.
 * Nilai untuk komponen yang tidak dicentang **tidak ikut dihitung** — itu
 * sebabnya form menandai kolom yang belum menjadi hak.
 */
const route = useRoute()
const router = useRouter()
const api = useApi()
const notification = useNotification()
const { format: formatRupiah } = useCurrency()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

const ENDPOINT = '/api/v1/employees/salary-records'

const ready = ref(false)
const loading = ref(false)
const rows = ref([])
const columns = ref([])
const changeTypes = ref([])
const pagination = ref({ current_page: 1, last_page: 1, per_page: 25, total: 0 })
const currentPage = ref(1)
const search = ref('')
const changeType = ref('')

const showForm = ref(false)
const saving = ref(false)
const exporting = ref(false)
const formErrors = ref({})

const canEdit = computed(() => permission.canUpdate('employee_salaries'))

// ── Tab work base ────────────────────────────────────────────────────────
// Tab aktif hidup di URL (`?tab=CODE`) supaya tautan yang dibagikan menampilkan
// hal yang sama. Daftar tab ditahan sampai work base selesai dimuat, kalau tidak
// `PageTabs` menormalkan URL ke tab kosong.
const tabs = computed(() => {
  if (!ready.value) return []

  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && tabs.value.some((tab) => tab.key === value)) return value

  return tabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))

/** Kolom tabel: karyawan, satu kolom per komponen konektor, lalu metadata. */
const headers = computed(() => [
  { key: 'employee', label: 'Karyawan' },
  ...columns.value.map((column) => ({
    key: `nilai.${column.slot}`,
    label: column.name,
    align: 'right',
  })),
  { key: 'effective_date', label: 'Tanggal Efektif' },
  { key: 'change_type_label', label: 'Tipe' },
  { key: 'aksi', label: '', align: 'right', sortable: false, width: '80px' },
])

async function load() {
  loading.value = true

  try {
    const params = new URLSearchParams()
    params.set('page', currentPage.value)
    params.set('per_page', pagination.value.per_page || 25)
    if (activeWorkBase.value?.id) params.set('work_base_id', activeWorkBase.value.id)
    if (search.value) params.set('search', search.value)
    if (changeType.value) params.set('change_type', changeType.value)

    const response = await api.get(`${ENDPOINT}?${params}`)

    rows.value = response.data || []
    columns.value = response.columns || []
    changeTypes.value = response.change_types || []
    pagination.value = response.meta || {}
  } catch (error) {
    notification.error(error.message || 'Gagal memuat data gaji.')
    rows.value = []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  formErrors.value = {}
  showForm.value = true
}

async function exportData() {
  exporting.value = true
  try {
    const token = localStorage.getItem('token')
    const res = await fetch(`${ENDPOINT}/export`, {
      headers: { Authorization: `Bearer ${token}` },
    })

    if (!res.ok) throw new Error('Gagal export')

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url

    const disposition = res.headers.get('Content-Disposition') || ''
    const name = disposition.match(/filename="?([^"]+)"?/)?.[1]
    link.download = name || `gaji-karyawan-${new Date().toISOString().slice(0, 10)}.xlsx`

    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal mengunduh berkas gaji.')
  } finally {
    exporting.value = false
  }
}

async function submitForm(payload) {
  saving.value = true
  formErrors.value = {}

  try {
    const response = await api.post(ENDPOINT, payload)

    showForm.value = false
    notification.success(response.message || 'Gaji disimpan.')

    // Kolom yang dikosongkan diisi dari record sebelumnya oleh server; sebutkan
    // supaya HR tahu apa yang tersimpan, bukan menebak dari form kosong.
    if (response.inherited?.length) {
      notification.info(
        `${response.inherited.length} kolom diwarisi dari record sebelumnya: `
          + response.inherited.join(', ')
      )
    }

    const entitled = response.entitlements?.entitled
    if (Array.isArray(entitled) && entitled.length === 0) {
      notification.warning(
        'Nilainya tersimpan, tapi belum ada komponen yang menjadi hak karyawan di periode itu — '
          + 'jalankan Mulai Periode di halaman Pengelolaan Gaji agar angkanya ikut dihitung.'
      )
    }

    await load()
  } catch (error) {
    if (error.response?.status === 422) {
      formErrors.value = error.response.data?.errors || {}
      notification.error('Periksa kembali isian yang ditandai.')
    } else {
      notification.error(error.message || 'Gagal menyimpan gaji.')
    }
  } finally {
    saving.value = false
  }
}

function handlePageChange(page) {
  currentPage.value = page
  load()
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(() => {
    currentPage.value = 1
    load()
  }, 400)
})

watch([changeType, () => activeWorkBase.value?.id], () => {
  currentPage.value = 1
  load()
})

onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab yang sekarang
  // supaya bookmark yang beredar tidak mati (sama seperti halaman Daftar Karyawan).
  const legacy = route.query.work_base
  if (legacy && !route.query.tab) {
    router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
  }

  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Gaji Karyawan</h1>
        <p class="ui-page-sub">
          Nominal komponen gaji per karyawan
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton
          v-if="permission.canView('employee_salaries')"
          variant="secondary"
          :loading="exporting"
          title="Export seluruh riwayat gaji karyawan ke Excel"
          @click="exportData"
        >
          <template #icon-left><IconDownload class="w-4 h-4" /></template>
          Export Excel
        </BaseButton>

        <BaseButton
          v-if="permission.canCreate('employee_salaries')"
          variant="secondary"
          @click="router.push('/admin/employees/gaji-karyawan/import')"
        >
          <template #icon-left><IconUpload class="w-4 h-4" /></template>
          Import Gaji
        </BaseButton>

        <BaseButton v-if="canEdit" variant="primary" @click="openCreate">
          <template #icon-left><IconPlus class="w-4 h-4" /></template>
          Tambah Gaji
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-center gap-3 p-3 border-b border-(--border-soft)">
        <input
          v-model="search"
          type="text"
          class="ui-input w-64"
          placeholder="Cari nama, kode, atau NIP…"
        />

        <SelectInput
          v-model="changeType"
          class="w-48"
          :options="[{ value: '', label: 'Semua tipe' }, ...changeTypes]"
          placeholder="Semua tipe"
        />

        <span class="text-xs text-(--text-muted)">
          {{ pagination.total ?? 0 }} karyawan
        </span>

        <BaseButton variant="ghost" size="sm" class="ml-auto" @click="load">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>
      </div>

      <DataTable
        :headers="headers"
        :items="rows"
        :loading="loading"
        empty-text="Tidak ada karyawan aktif yang cocok filter di work base ini. Gaji ditulis per karyawan, jadi daftarnya mengikuti karyawan — bukan record gaji yang sudah ada."
      >
        <template #item.employee="{ item }">
          <div class="flex items-center gap-2">
            <span class="font-medium text-(--text-main)">{{ item.employee?.name }}</span>
            <!-- Baris tanpa record gaji sengaja tetap tampil: itulah daftar
                 pekerjaan HR — siapa yang gajinya belum pernah diisi. -->
            <Badge v-if="!item.has_record" variant="warning">Belum diisi</Badge>
          </div>
          <div class="text-xs text-(--text-muted)">
            {{ item.employee?.nip || item.employee?.employee_code || '—' }}
            <template v-if="item.employee?.work_base"> · {{ item.employee.work_base }}</template>
          </div>
        </template>

        <!-- Satu slot per kolom komponen. Namanya dinamis karena jumlah komponen
             datang dari katalog — `DataTable` membaca `item[key]` datar, jadi
             `nilai.gaji_pokok` harus dilayani slot, bukan lookup bersarang. -->
        <template
          v-for="column in columns"
          :key="column.slot"
          #[`item.nilai.${column.slot}`]="{ item }"
        >
          <!-- "Belum diisi" bukan "Rp 0": nol adalah nilai yang disengaja dan
               tersimpan, sedangkan sel kosong berarti belum pernah ditulis. -->
          <span v-if="!item.has_record" class="text-(--text-muted)">—</span>
          <template v-else>{{ formatRupiah(item.nilai?.[column.slot] ?? 0) }}</template>
        </template>

        <template #item.effective_date="{ item }">
          {{ item.effective_date || '—' }}
        </template>

        <template #item.change_type_label="{ item }">
          <Badge :variant="item.change_type_warna || 'neutral'">
            {{ item.change_type_label || '—' }}
          </Badge>
        </template>

        <template #item.aksi="{ item }">
          <div class="flex items-center justify-end gap-1">
            <button
              class="ui-row-action ui-row-action-primary"
              title="Detail riwayat gaji"
              @click="router.push(`/admin/employees/gaji-karyawan/${item.employee_id}`)"
            >
              <IconEye class="w-4 h-4" />
            </button>
          </div>
        </template>
      </DataTable>

      <div v-if="(pagination.total ?? 0) > 0" class="p-3 border-t border-(--border-soft)">
        <Pagination
          :current-page="pagination.current_page ?? 1"
          :total-pages="pagination.last_page ?? 1"
          :total="pagination.total ?? 0"
          :per-page="pagination.per_page ?? 25"
          @page-change="handlePageChange"
        />
      </div>
    </BaseCard>

    <SalaryFormModal
      :show="showForm"
      :columns="columns"
      :change-types="changeTypes"
      :work-base-id="activeWorkBase?.id"
      :saving="saving"
      :errors="formErrors"
      @close="showForm = false"
      @submit="submitForm"
    />
  </div>
</template>
