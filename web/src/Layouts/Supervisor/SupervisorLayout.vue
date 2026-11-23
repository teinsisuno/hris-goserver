<script setup>
import { ref, computed } from 'vue'
import { useRoute } from 'vue-router'
import { useTheme } from '../../composables/useTheme'
import Sidebar from './Sidebar.vue'
import Topbar from './Topbar.vue'
import Footer from './Footer.vue'
import PageSettingOffcanvas from '../../Components/PageSettingOffcanvas.vue'

defineProps({
  title: { type: String, default: 'Dashboard' },
})

const route = useRoute()
const { isDark, toggle: toggleTheme } = useTheme()

const pageTitle = computed(() => route.meta?.title || 'Dashboard')

// Sama seperti AdminLayout: keadaan ciut diingat di browser (1366 × 768).
const SIDEBAR_KEY = 'hris:sidebar:collapsed'
const sidebarCollapsed = ref(localStorage.getItem(SIDEBAR_KEY) === '1')

function toggleSidebar() {
  sidebarCollapsed.value = !sidebarCollapsed.value
  localStorage.setItem(SIDEBAR_KEY, sidebarCollapsed.value ? '1' : '0')
}
</script>

<template>
  <div class="min-h-screen bg-(--bg-main) text-(--text-main) transition-colors duration-300">
    <Sidebar :collapsed="sidebarCollapsed" />

    <div :class="['transition-all duration-300', sidebarCollapsed ? 'app-content-collapsed' : 'app-content']">
      <Topbar
        :title="pageTitle"
        :is-dark="isDark"
        :sidebar-collapsed="sidebarCollapsed"
        @toggle-sidebar="toggleSidebar"
        @toggle-theme="toggleTheme"
      />

      <!-- Offcanvas pengaturan halaman (target teleport #page-setting-panel) -->
      <PageSettingOffcanvas />

      <!-- Padding halaman + tinggi minimum main datang dari .app-main
           (token §10 uistyle.md). Child TIDAK boleh menambah p-4/p-6 lagi. -->
      <main class="app-main">
        <router-view />
      </main>

      <Footer />
    </div>
  </div>
</template>
