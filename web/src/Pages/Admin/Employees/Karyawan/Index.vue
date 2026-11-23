<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import { usePermissionStore } from '../../../../Stores/permission'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import WorkBaseEmployeeGrid from './Components/WorkBaseEmployeeGrid.vue'
import EmployeePlacementBoard from './Components/EmployeePlacementBoard.vue'
import ExportModal from './Components/ExportModal.vue'
import { IconPlus, IconUpload, IconDownload } from '../../../../Components/Icons/index.js'

/**
 * Halaman Daftar Karyawan.
 *
 * Satu baris tab: tiap work base, lalu tab terakhir papan penempatan. Tab aktif
 * hidup di alamat halaman (`?tab=CODE`) sehingga tautan yang dibagikan dan muat
 * ulang menampilkan hal yang sama.
 *
 * Pita tabnya memakai varian `strip` (`PageTabs`): rata tepi di bawah topbar
 * dan ikut menempel saat digulir. Jumlah work base bisa banyak, jadi tabnya
 * tidak boleh ikut tergulir keluar layar.
 *
 * Halaman ini hanya kerangka — tab work base dan papannya masing-masing memuat
 * datanya sendiri, supaya berpindah tab tidak memuat ulang yang tidak perlu
 * (uistyle.md §4.10).
 */
const route = useRoute()
const router = useRouter()
const workBase = useWorkBaseStore()
const permission = usePermissionStore()

const PLACEMENT_KEY = 'placement'

// Tab baru diserahkan setelah daftar work base selesai dimuat.
//
// Kalau tidak ditahan, `tabs` langsung berisi satu tab (Employee Placement) dan
// `PageTabs` akan menormalkan URL ke tab itu — halaman terbuka di papan penempatan
// padahal seharusnya di work base pertama.
const ready = ref(false)

const tabs = computed(() => {
  if (!ready.value) return []

  const items = workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))

  items.push({ key: PLACEMENT_KEY, label: 'Employee Placement', icon: 'bx bx-move' })

  return items
})

// Sumber kebenaran tab aktif adalah URL; `PageTabs` menormalkan URL ke tab
// pertama begitu daftar tab terisi.
const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && tabs.value.some((tab) => tab.key === value)) return value

  return tabs.value[0]?.key ?? null
})

const isPlacement = computed(() => activeKey.value === PLACEMENT_KEY)
const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))
const activeWorkBaseLabel = computed(() => {
  const item = activeWorkBase.value
  return item ? `${item.code} — ${item.name}` : ''
})

// Modal Export hidup di halaman, bukan di grid: tombolnya memang tetangga tombol
// Import di kepala halaman, dan cakupannya mengikuti tab work base yang aktif.
const exportOpen = ref(false)

function openExport() {
  exportOpen.value = true
}

onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  // Tautan lama memakai `?work_base=CODE`; alihkan ke bentuk tab yang sekarang
  // supaya bookmark yang beredar tidak mati.
  const legacy = route.query.work_base
  if (legacy && !route.query.tab) {
    router.replace({ query: { ...route.query, tab: legacy, work_base: undefined } })
  }
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" :query="'tab'" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Daftar Karyawan</h1>
        <p class="ui-page-sub">
          <template v-if="isPlacement">
            Atur penempatan karyawan ke tiap work base
          </template>
          <template v-else-if="activeWorkBaseLabel">
            Karyawan yang berpenempatan di {{ activeWorkBaseLabel }}
          </template>
          <template v-else>
            Kelola data karyawan per work base
          </template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton
          v-if="permission.can('import employees')"
          variant="secondary"
          @click="router.push('/admin/employees/import')"
        >
          <template #icon-left>
            <IconUpload class="w-4 h-4" />
          </template>
          Import
        </BaseButton>
        <BaseButton
          v-if="permission.can('export employees')"
          variant="secondary"
          @click="openExport"
        >
          <template #icon-left>
            <IconDownload class="w-4 h-4" />
          </template>
          Export
        </BaseButton>
        <BaseButton
          v-if="permission.can('create employees')"
          variant="primary"
          @click="router.push('/admin/employees/create')"
        >
          <template #icon-left>
            <IconPlus class="w-4 h-4" />
          </template>
          Tambah Karyawan
        </BaseButton>
      </div>
    </div>

    <EmployeePlacementBoard v-if="isPlacement" />

    <WorkBaseEmployeeGrid
      v-else-if="activeWorkBase?.id"
      :work-base-id="activeWorkBase.id"
      :work-base-label="activeWorkBaseLabel"
      :work-base-code="activeWorkBase.code"
    />

    <ExportModal
      :show="exportOpen"
      :work-base-id="isPlacement ? null : activeWorkBase?.id ?? null"
      :work-base-label="isPlacement ? '' : activeWorkBaseLabel"
      @close="exportOpen = false"
    />
  </div>
</template>
