<template>
  <div class="ui-page">
    <!-- Tab work base: buku kerja yang sedang dipegang, hidup di URL (`?tab=CODE`). -->
    <div class="print-hide">
      <PageTabs :tabs="workBaseTabs" query="tab" variant="strip" />
    </div>

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Laporan Payroll</h1>
        <p class="ui-page-sub">
          Laporan payroll karyawan, resume per bagian, dan daftar transfer — dibaca per buku.
          Karyawannya diambil dari work base terpilih yang masuk daftar Karyawan Periode.
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>
    </div>

    <!-- Tab laporan -->
    <PageTabs v-model="activeTab" :tabs="viewTabs" class="print-hide" />

    <TabPayroll v-if="activeTab === 'payroll'" :work-base-id="activeWorkBase?.id ?? null" />
    <TabResume v-else-if="activeTab === 'resume'" :work-base-id="activeWorkBase?.id ?? null" />
    <TabKirimAll v-else-if="activeTab === 'kirim-all'" :work-base-id="activeWorkBase?.id ?? null" />
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useWorkBaseStore } from '@/Stores/workBase'
import PageTabs from '@/Components/PageTabs.vue'
import TabPayroll from './TabPayroll.vue'
import TabResume from './TabResume.vue'
import TabKirimAll from './TabKirimAll.vue'

/**
 * **Laporan Payroll** — per buku.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter**. Setiap tab menerima
 * `workBaseId` dan mengirimkannya ke API; tanpa buku tab tidak memuat data.
 *
 * Tab **Kirim Audit** dan **Kirim Kemilau/Bank** tidak lagi ditampilkan: keduanya
 * membaca `supervisor_breakdowns` yang belum pernah terisi, sehingga selalu kosong.
 * Daftar transfer tetap tersedia di tab **Kirim ALL** (nominal `gaji_bersih`).
 */
const route = useRoute()
const workBase = useWorkBaseStore()

const ready = ref(false)
const activeTab = ref('payroll')

const viewTabs = [
  { key: 'payroll', label: 'Payroll', icon: 'bx bx-table' },
  { key: 'resume', label: 'Resume', icon: 'bx bx-list-ul' },
  { key: 'kirim-all', label: 'Kirim ALL', icon: 'bx bx-send' },
]

const workBaseTabs = computed(() => {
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

  if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value

  return workBaseTabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
})
</script>
