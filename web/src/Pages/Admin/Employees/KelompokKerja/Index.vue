<script setup>
/**
 * Kelompok Kerja — papan kanban dua tab di menu Data Karyawan.
 *
 *   Tab Bagian    : kolom bagian, kartu pekerjaan   (membaca struktur organisasi)
 *   Tab Pekerjaan : kolom pekerjaan, kartu karyawan (membaca siapa ada di mana)
 *
 * Kedua tab membaca sumber yang sama — penempatan berjalan di `employee_work_histories` —
 * jadi seluruh papan dimuat sekali lalu dibagikan ke kedua board. Berpindah tab tidak
 * memicu permintaan baru.
 *
 * Tab hidup di alamat halaman (`?tab=`) supaya bisa ditautkan dan selamat dari muat
 * ulang. Daftar tabnya statis, jadi tidak ada masalah "tab dinamis belum termuat"
 * yang perlu ditahan seperti di halaman Daftar Karyawan.
 */
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BagianBoard from './Components/BagianBoard.vue'
import PekerjaanBoard from './Components/PekerjaanBoard.vue'

const { get } = useApi()
const notification = useNotificationStore()
const permission = usePermissionStore()
const route = useRoute()

const TABS = [
  { key: 'bagian', label: 'Bagian', icon: 'bx bx-folder-open' },
  { key: 'pekerjaan', label: 'Pekerjaan', icon: 'bx bx-briefcase' },
]

const loading = ref(true)
const departments = ref([])
const positions = ref([])
const workBases = ref([])
const employees = ref([])

// Menu ini dijaga `manage employee grouping`, jadi pemegangnya memang boleh menulis.
// Pemeriksaan tetap ada supaya halaman tidak menawarkan aksi yang akan ditolak server.
const canEdit = computed(() => permission.can('manage employee grouping'))

const activeTab = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  return TABS.some((tab) => tab.key === value) ? value : TABS[0].key
})

async function fetchBoard() {
  loading.value = true

  try {
    const res = await get('/api/v1/employees/working-groups')
    const data = res.data ?? {}

    departments.value = data.departments ?? []
    positions.value = data.positions ?? []
    workBases.value = data.work_bases ?? []
    employees.value = data.employees ?? []
  } catch (error) {
    notification.addNotification(error.message || 'Gagal memuat papan kelompok kerja.', 'error')
  } finally {
    loading.value = false
  }
}

onMounted(fetchBoard)
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="TABS" :query="'tab'" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Kelompok Kerja</h1>
        <p class="ui-page-sub">
          <template v-if="activeTab === 'bagian'">
            Pekerjaan dikelompokkan per bagian
          </template>
          <template v-else>
            Karyawan dikelompokkan per pekerjaan
          </template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="secondary" :disabled="loading" @click="fetchBoard">
          <template #icon-left>
            <i class="bx bx-refresh text-base" aria-hidden="true"></i>
          </template>
          Muat Ulang
        </BaseButton>
      </div>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner" role="status" aria-label="Memuat"></div>
      <p>Memuat papan kelompok kerja…</p>
    </div>

    <template v-else>
      <BagianBoard
        v-if="activeTab === 'bagian'"
        :departments="departments"
        :positions="positions"
        :employees="employees"
        :can-rename="canEdit"
        @saved="fetchBoard"
      />

      <PekerjaanBoard
        v-else
        :positions="positions"
        :departments="departments"
        :work-bases="workBases"
        :employees="employees"
        :can-rename="canEdit"
        @saved="fetchBoard"
      />
    </template>
  </div>
</template>
