<script setup>
/**
 * Pengaturan Grouping — offcanvas berisi dua CRUD yang menentukan isi papan:
 * Master Group (nilai yang bisa dimasuki karyawan) dan Tab Grouping (kolom apa
 * saja yang tampil).
 *
 * Diletakkan di halaman ini, bukan di halaman Pengaturan, karena di sinilah
 * keduanya dipakai: pemegang `manage employee grouping` mengurus grup yang
 * dipakainya sendiri tanpa berpindah halaman atau membuka izin tambahan.
 *
 * Sub-tabnya sengaja tidak ditulis ke URL: `?tab=` sudah dipakai pita tab work
 * base di halaman ini (dokumen 16 §5.3 butir 5 melarang keduanya digabung), dan
 * panel ini keadaan sementara — bukan halaman yang perlu ditautkan.
 */
import { ref, watch } from 'vue'
import Offcanvas from '../../../../../Components/Offcanvas.vue'
import PageTabs from '../../../../../Components/PageTabs.vue'
import MasterGroupPanel from './MasterGroupPanel.vue'
import TabGroupingPanel from './TabGroupingPanel.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'saved'])

const SUB_TABS = [
  { key: 'masters', label: 'Master Group', icon: 'bx bx-collection' },
  { key: 'tabs', label: 'Tab Grouping', icon: 'bx bx-layer' },
]

const subTab = ref('masters')

// Tab dibangun dari master, jadi urutan kerjanya master dulu. Dibuka ulang =
// kembali ke langkah pertama, bukan menyisakan sub-tab terakhir sesi sebelumnya.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) subTab.value = 'masters'
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Grouping"
    subtitle="Master group & tab yang muncul di papan"
    size="lg"
    @close="emit('close')"
  >
    <PageTabs v-model="subTab" :tabs="SUB_TABS" />

    <MasterGroupPanel v-if="subTab === 'masters'" @saved="emit('saved')" />
    <TabGroupingPanel v-else @saved="emit('saved')" />
  </Offcanvas>
</template>
