<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useDate } from '../../../../composables/useDate'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { usePermissionStore } from '../../../../Stores/permission'
import { useNotificationStore } from '../../../../Stores/notification'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import Badge from '../../../../Components/Badge.vue'
import StatusBadge from '../../../../Components/StatusBadge.vue'
import Dropdown from '../../../../Components/Dropdown.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import ModalPengakhiran from './Components/ModalPengakhiran.vue'
import ModalRekrutUlang from './Components/ModalRekrutUlang.vue'

/**
 * Halaman **Pengelolaan Karyawan** — pusat informasi karyawan satu buku.
 *
 * Bentuk yang dikunci pemilik produk (`notes/pengelolaan-karyawan-ulang.md` K1–K8):
 *
 *   1. isinya **daftar karyawan work base**, tanpa filter selain pencarian;
 *      karyawan resign/nonaktif ikut tampil dan statusnya terbaca dari barisnya;
 *   2. kolomnya lima: kode, nama, status kepegawaian, status resign, status kontrak;
 *   3. klik baris **pindah halaman** ke profil (`employees/:id`), bukan menampilkan
 *      profil inline — daftar dan profil adalah dua halaman berbeda (K7);
 *   4. aksi baris **Pengakhiran** memakai `ModalPengakhiran` yang sudah ada;
 *   5. profil (tab Riwayat Pekerjaan/Gaji/Kontrak/Kompensasi/Keluarga/Dokumen)
 *      tinggal di halaman profil, bukan di sini.
 *
 * Pencarian, paginasi, dan **pengurutan** semuanya **di server**
 * (`/api/v1/employees/management`): buku bisa berisi ratusan karyawan, jadi memuat
 * semuanya lalu menyaring di peramban bukan pilihan. Karena berpaginasi, mengurutkan
 * di peramban hanya akan mengurutkan baris halaman yang sedang tampil — jadi tabel
 * memakai `server-sort` dan klik kepala kolom memicu permintaan ulang ke server.
 */
const route = useRoute()
const router = useRouter()
const { get } = useApi()
const { format: formatDate } = useDate()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()
const notification = useNotificationStore()

/** Lima aksi pengakhiran — semuanya berbagi satu modal (`ModalPengakhiran`). */
const AKSI_PENGAKHIRAN = [
  { key: 'resign', label: 'Resign', type: 'resign', icon: 'bx bx-log-out' },
  { key: 'fired', label: 'PHK', type: 'fired', icon: 'bx bx-user-x' },
  { key: 'retirement', label: 'Pensiun', type: 'retirement', icon: 'bx bx-time-five' },
  { key: 'contract_end', label: 'Habis Kontrak', type: 'contract_end', icon: 'bx bx-calendar-x' },
  { key: 'death', label: 'Meninggal', type: 'death', icon: 'bx bx-plus-medical' },
]

// Tab baru diserahkan setelah daftar work base selesai dimuat — kalau tidak,
// `PageTabs` akan menormalkan URL ke tab kosong sebelum daftarnya siap.
const ready = ref(false)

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

const rows = ref([])
const loading = ref(false)
const search = ref('')
const pagination = ref(null)

/** Urutan aktif — dikerjakan server (lihat `fetchRows`). */
const sort = ref({ key: '', direction: 'asc' })

/** Modal pengakhiran: `{ show, employee, type }`. */
const termination = ref({ show: false, employee: null, type: '' })

/** Modal rekrut ulang: `{ show, employee }`. */
const rehire = ref({ show: false, employee: null })

const canTerminate = computed(() => permission.canCreate('employee_movements'))

// Rehire menulis periode kerja sekaligus kontrak, jadi butuh kedua izin create.
// Modal-nya membaca opsi dan periode terakhir lewat endpoint ber-scope
// `employees` (prefill bagian/jabatan/status), jadi tombolnya ikut menuntut
// izin view itu — tanpa izin tersebut modalnya hanya menghasilkan 403.
const canRehire = computed(
  () => permission.canView('employees')
    && permission.canCreate('employee_movements')
    && permission.canCreate('employee_contracts'),
)

const headers = [
  { key: 'employee_code', label: 'Kode' },
  { key: 'name', label: 'Nama' },
  { key: 'employment_status_label', label: 'Employee Status' },
  { key: 'resign_status', label: 'Resign Status', sortable: false },
  { key: 'contract_status', label: 'Kontrak Status', sortable: false },
  { key: 'actions', label: 'Aksi', align: 'right', sortable: false },
]

let searchTimer = null
/** Kunci permintaan terakhir — mencegah dua permintaan identik beruntun. */
let lastKey = null

async function fetchRows(page = 1, force = false) {
  const workBaseId = activeWorkBase.value?.id

  if (!workBaseId) {
    rows.value = []
    pagination.value = null
    lastKey = null
    return
  }

  const key = `${workBaseId}|${page}|${search.value.trim()}|${sort.value.key}|${sort.value.direction}`

  // Tab yang baru siap dan `onMounted` bisa memicu permintaan yang sama; satu
  // saja yang dijalankan. `force` dipakai setelah menulis (pengakhiran).
  if (!force && key === lastKey) return
  lastKey = key

  loading.value = true

  try {
    const params = new URLSearchParams()
    params.set('work_base_id', workBaseId)
    params.set('page', page)
    if (search.value.trim()) params.set('search', search.value.trim())
    if (sort.value.key) {
      params.set('sort', sort.value.key)
      params.set('direction', sort.value.direction)
    }

    const res = await get(`/api/v1/employees/management?${params.toString()}`)
    rows.value = res.data || []

    const meta = res.meta || {}
    pagination.value = {
      current_page: meta.current_page ?? 1,
      last_page: meta.last_page ?? 1,
      total: meta.total ?? rows.value.length,
    }
  } catch (e) {
    notification.error(e.message || 'Gagal memuat daftar karyawan.')
    rows.value = []
    pagination.value = null
    // Permintaan gagal tidak boleh dianggap "sudah dimuat" — biar bisa dicoba lagi.
    lastKey = null
  } finally {
    loading.value = false
  }
}

function onSearchInput() {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => fetchRows(1), 300)
}

/**
 * Klik kepala kolom → urutkan **seluruh isi buku**, bukan hanya halaman ini.
 * Urutan dikerjakan server, jadi kembali ke halaman 1 (urutan lama tidak berlaku lagi).
 */
function onSort({ key, direction }) {
  sort.value = { key, direction }
  fetchRows(1)
}

/** Klik baris = pindah halaman ke profil, langsung di tab Riwayat Pekerjaan (K7). */
function openEmployee(row) {
  router.push(`/admin/employees/${row.id}?tab=riwayat-kerja`)
}

function openTermination(row, aksi) {
  termination.value = { show: true, employee: row, type: aksi.type }
}

function closeTermination() {
  termination.value = { show: false, employee: null, type: '' }
}

/** Pengakhiran menutup periode kerja: barisnya berubah status, jadi muat ulang. */
async function onTerminationSuccess() {
  closeTermination()
  await fetchRows(pagination.value?.current_page ?? 1, true)
}

function openRehire(row) {
  rehire.value = { show: true, employee: row }
}

function closeRehire() {
  rehire.value = { show: false, employee: null }
}

/** Rehire mengaktifkan kembali karyawan: muat ulang barisnya. */
async function onRehireSuccess() {
  closeRehire()
  await fetchRows(pagination.value?.current_page ?? 1, true)
}

// Berganti buku berarti berganti kumpulan karyawan; pencarian lama tidak relevan.
watch(activeKey, () => {
  search.value = ''
  fetchRows(1)
})

onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab yang sekarang
  // supaya bookmark yang beredar tidak mati (sama seperti halaman Daftar Karyawan).
  const legacy = route.query.work_base
  if (legacy && !route.query.tab) {
    router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
    return
  }

  await fetchRows(1)
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Pengelolaan Karyawan</h1>
        <p class="ui-page-sub">
          <template v-if="activeWorkBase">
            Daftar karyawan {{ activeWorkBase.code }} — {{ activeWorkBase.name }}. Klik baris untuk
            membuka profil, riwayat pekerjaan, gaji, kontrak, dan kompensasinya.
          </template>
          <template v-else>
            Daftar karyawan per work base beserta status kepegawaian dan kontraknya
          </template>
        </p>
      </div>
    </div>

    <!-- Satu-satunya penyaring: pencarian. Tanpa filter status (K1). -->
    <BaseCard padding="p-3">
      <div class="relative max-w-md">
        <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <i class="bx bx-search text-base"></i>
        </div>
        <input
          v-model="search"
          type="search"
          class="ui-input ui-input-icon"
          placeholder="Cari nama, kode, NIP, atau NIK…"
          @input="onSearchInput"
        />
      </div>
    </BaseCard>

    <BaseCard padding="p-0">
      <DataTable
        :headers="headers"
        :items="rows"
        :loading="loading"
        :pagination="pagination"
        server-sort
        empty-text="Belum ada karyawan di work base ini."
        @row-click="openEmployee"
        @sort="onSort"
        @page-change="fetchRows"
      >
        <template #item.employee_code="{ item }">
          <span class="font-medium">{{ item.employee_code || '—' }}</span>
        </template>

        <template #item.name="{ item }">
          <div class="min-w-0">
            <p class="text-sm font-medium text-(--text-main) truncate">{{ item.name }}</p>
            <p class="text-xs text-(--text-muted) truncate">
              {{ [item.nip ? `NIP ${item.nip}` : null, item.position].filter(Boolean).join(' · ') || '—' }}
            </p>
          </div>
        </template>

        <template #item.employment_status_label="{ item }">
          <StatusBadge
            v-if="item.employment_status_label"
            :label="item.employment_status_label"
            :warna="item.employment_status_warna"
            :kode="item.employment_status"
          />
          <!--
            Status kepegawaian yang kosong (warisan impor) **bukan** berarti belum
            ditempatkan: baris ini ada di daftar sebuah buku, jadi ia sudah ditempatkan
            (S15). Yang terbaca dari barisnya ketika statusnya kosong adalah status
            keluarnya — Resign/PHK/Pensiun/Habis Kontrak/Meninggal.
            "Belum ditempatkan" disimpan untuk karyawan yang belum punya riwayat kerja
            sama sekali (kolam di papan Employee Placement), dan mereka tidak pernah
            muncul di daftar per buku ini.
          -->
          <StatusBadge
            v-else-if="item.termination"
            :label="item.termination.termination_type_label"
            :warna="item.termination.termination_type_warna || 'danger'"
            :kode="item.termination.termination_type"
          />
          <span v-else class="text-(--text-soft)">—</span>
        </template>

        <template #item.resign_status="{ item }">
          <div v-if="item.termination" class="flex flex-col gap-1">
            <Badge :variant="item.termination.termination_type_warna || 'danger'">
              {{ item.termination.termination_type_label || item.termination.termination_type }}
            </Badge>
            <span class="text-xs text-(--text-muted)">
              {{ formatDate(item.termination.effective_date) }}
            </span>
          </div>
          <span v-else class="text-(--text-soft)">Masih aktif</span>
        </template>

        <template #item.contract_status="{ item }">
          <div class="flex flex-wrap items-center gap-1">
            <Badge v-if="item.contract_type_label" :variant="item.contract_type_warna || 'neutral'">
              {{ item.contract_type_label }}
            </Badge>

            <Badge v-if="item.contract?.is_expired" variant="danger">Habis</Badge>
            <Badge v-else-if="item.contract" variant="success">Berlaku</Badge>
            <Badge v-else-if="item.contract_type_label" variant="warning">Belum ada berkas</Badge>

            <span v-if="!item.contract_type_label && !item.contract" class="text-(--text-soft)">
              Belum diunggah
            </span>
          </div>
        </template>

        <template #item.actions="{ item }">
          <div class="flex items-center justify-end" @click.stop>
            <Dropdown
              v-if="canTerminate && item.is_active && !item.termination"
              position="right"
              width="w-52"
            >
              <template #trigger>
                <button class="ui-row-action ui-row-action-danger" title="Pengakhiran masa kerja">
                  <i class="bx bx-log-out text-lg"></i>
                </button>
              </template>

              <template #content="{ close }">
                <p class="px-3 py-1 text-xs font-semibold uppercase tracking-wider text-(--text-muted)">
                  Pengakhiran
                </p>
                <button
                  v-for="aksi in AKSI_PENGAKHIRAN"
                  :key="aksi.key"
                  class="flex w-full items-center gap-2 px-3 py-2 text-sm text-(--text-main) hover:bg-(--bg-elevated)"
                  @click="openTermination(item, aksi); close()"
                >
                  <i :class="[aksi.icon, 'text-base text-(--danger)']"></i>
                  {{ aksi.label }}
                </button>
              </template>
            </Dropdown>

            <button
              v-if="canRehire && !item.is_active"
              class="ui-row-action ui-row-action-primary"
              title="Rekrut Ulang"
              @click.stop="openRehire(item)"
            >
              <i class="bx bx-user-plus text-lg"></i>
            </button>

            <button
              class="ui-row-action ui-row-action-primary"
              title="Buka profil karyawan"
              @click="openEmployee(item)"
            >
              <i class="bx bx-right-arrow-alt text-lg"></i>
            </button>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <ModalPengakhiran
      :show="termination.show"
      :employee="termination.employee"
      :termination-type="termination.type"
      @close="closeTermination"
      @success="onTerminationSuccess"
    />

    <ModalRekrutUlang
      :show="rehire.show"
      :employee="rehire.employee"
      @close="closeRehire"
      @success="onRehireSuccess"
    />
  </div>
</template>
