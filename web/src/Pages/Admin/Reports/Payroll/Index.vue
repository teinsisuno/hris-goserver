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
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useReportOptions } from '@/composables/useReportOptions'
import PageTabs from '@/Components/PageTabs.vue'
import TabPayroll from './TabPayroll.vue'
import TabResume from './TabResume.vue'

/**
 * **Laporan Payroll** — per buku.
 *
 * Urutan baku S15: **work_base → Karyawan Periode → filter**. Setiap tab menerima
 * `workBaseId` dan mengirimkannya ke API; tanpa buku tab tidak memuat data.
 *
 * Tab **Kirim ALL** dipindahkan ke menu Payroll → Transfer Bank karena memuat
 * aksi tulis data payroll (tanggal transaksi, cabang, keterangan transfer).
 * Halaman laporan ini tetap read-only.
 */
const route = useRoute()
const reportOptions = useReportOptions()

const ready = ref(false)
const activeTab = ref('payroll')

const viewTabs = [
  { key: 'payroll', label: 'Payroll', icon: 'bx bx-table' },
  { key: 'resume', label: 'Resume', icon: 'bx bx-list-ul' },
]

const workBaseTabs = computed(() => {
  if (!ready.value) return []

  return reportOptions.workBases.value.map((item) => ({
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

const activeWorkBase = computed(() => reportOptions.findByCode(activeKey.value))

onMounted(async () => {
  await reportOptions.load()
  ready.value = true
})
</script>
