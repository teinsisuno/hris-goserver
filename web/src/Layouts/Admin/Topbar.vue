<script setup>
import { computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../../composables/useAuth'
import { usePageSettingStore } from '../../Stores/pageSetting'
import Dropdown from '../../Components/Dropdown.vue'
import NotificationBell from '../../Components/NotificationBell.vue'
import UpdateButton from '../../Components/UpdateButton.vue'

const props = defineProps({
  title: String,
  isDark: Boolean,
  sidebarCollapsed: Boolean,
})

const emit = defineEmits(['toggle-sidebar', 'toggle-theme'])

const router = useRouter()
const route = useRoute()
const auth = useAuth()
const pageSetting = usePageSettingStore()
const { user, userName, userRole, canSwitchApplication, canAccessSupervisor, logout, logoutAll } = auth

// Halaman terakhir per aplikasi diingat supaya pemilih aplikasi kembali ke sana
// (dokumen 02 §4.7 & §7.2). Disimpan di browser, bukan di server.
const ADMIN_LAST_PATH = 'hris:last-path:admin'
const SUPERVISOR_LAST_PATH = 'hris:last-path:supervisor'

onMounted(() => localStorage.setItem(ADMIN_LAST_PATH, route.fullPath))
watch(() => route.fullPath, (path) => localStorage.setItem(ADMIN_LAST_PATH, path))

const userInitial = computed(() => (user.value?.name?.charAt(0) || 'U'))

function switchToSupervisor() {
  router.push(localStorage.getItem(SUPERVISOR_LAST_PATH) || '/supervisor')
}

async function handleLogout(all = false) {
  await (all ? logoutAll() : logout())
  router.push('/login')
}
</script>

<template>
  <header class="app-topbar bg-(--bg-sidebar)/90 backdrop-blur-md border-b border-(--border-soft) flex items-center justify-between gap-3 px-3 sticky top-0 z-20 transition-colors duration-300">
    <div class="flex items-center gap-2 min-w-0">
      <button
        @click="emit('toggle-sidebar')"
        class="w-8 h-8 shrink-0 rounded-md text-(--text-muted) hover:text-(--primary) hover:bg-(--bg-elevated) flex items-center justify-center transition-colors"
        :title="sidebarCollapsed ? 'Lebarkan menu' : 'Ciutkan menu'"
      >
        <i class="bx text-xl" :class="sidebarCollapsed ? 'bx-menu' : 'bx-menu-alt-left'"></i>
      </button>

      <h1 class="text-base font-semibold text-(--text-main) truncate">{{ title }}</h1>
    </div>

    <div class="flex items-center gap-2 shrink-0">
      <!-- Pemilih aplikasi di kanan (dokumen 00 §5) -->
      <div v-if="canSwitchApplication && canAccessSupervisor" class="md:flex hidden rounded-md bg-(--bg-elevated) p-0.5">
        <div class="px-2.5 py-1 rounded-md text-xs font-medium bg-(--primary) text-white shadow">
          Admin
        </div>
        <button
          @click="switchToSupervisor"
          class="px-2.5 py-1 rounded-md text-xs font-medium text-(--text-muted) hover:text-(--text-main) transition-all"
        >
          Supervisor
        </button>
      </div>

      <UpdateButton />

      <NotificationBell :all-route="{ name: 'notifications' }" />

      <!-- Tombol pengaturan halaman. Halaman yang menaruh pemicunya sendiri di
           dalam konten (lihat `meta.pageSettingButtonInPage`) tidak ikut
           menampilkan gerigi di sini supaya tidak ada dua tombol untuk panel yang
           sama. -->
      <button
        v-if="pageSetting.hasPanel && pageSetting.canRead && !route.meta?.pageSettingButtonInPage"
        @click="pageSetting.open()"
        class="w-9 h-9 rounded-md bg-(--bg-elevated) text-(--text-muted) hover:text-(--primary) flex items-center justify-center transition-colors"
        title="Pengaturan halaman"
      >
        <i class="bx bx-cog"></i>
      </button>

      <button
        @click="emit('toggle-theme')"
        class="w-9 h-9 rounded-md bg-(--bg-elevated) text-(--text-muted) hover:text-(--primary) flex items-center justify-center transition-colors"
      >
        <i :class="isDark ? 'bx bx-sun' : 'bx bx-moon'"></i>
      </button>

      <Dropdown position="right" width="w-64" :closeOnClickOutside="true">
        <template #trigger="{ toggle, isOpen }">
          <button
            @click.stop="toggle"
            class="flex items-center gap-2 p-1 rounded-md hover:bg-(--bg-elevated) transition-colors"
          >
            <div class="w-8 h-8 bg-(--primary) rounded-md flex items-center justify-center text-white font-semibold">
              {{ userInitial }}
            </div>
            <div class="hidden md:block text-left">
              <div class="text-sm font-medium text-(--text-main)">{{ userName }}</div>
              <div class="text-xs text-(--text-muted)">{{ userRole }}</div>
            </div>
            <i class="bx bx-chevron-down text-(--text-muted)" :class="{ 'rotate-180': isOpen }"></i>
          </button>
        </template>

        <template #content="{ close }">
          <div @click.stop>
            <div class="px-4 py-3 border-b border-(--border-soft)">
              <div class="text-sm font-medium text-(--text-main)">{{ userName }}</div>
              <div class="text-xs text-(--text-muted) mt-1">{{ user?.email }}</div>
            </div>

            <router-link to="/admin/settings" @click.stop="close" class="flex items-center px-4 py-2 text-sm text-(--text-main) hover:bg-(--bg-elevated) transition-colors">
              <i class="bx bx-cog mr-3 text-lg"></i>
              Pengaturan
            </router-link>

            <div class="border-t border-(--border-soft) my-2"></div>

            <button @click.stop="close(); handleLogout(true)" class="flex items-center w-full px-4 py-2 text-sm text-(--text-main) hover:bg-(--bg-elevated) transition-colors">
              <i class="bx bx-log-out-circle mr-3 text-lg"></i>
              Keluar dari semua perangkat
            </button>

            <button @click.stop="close(); handleLogout()" class="flex items-center w-full px-4 py-2 text-sm text-(--danger) hover:bg-(--bg-elevated) transition-colors">
              <i class="bx bx-log-out mr-3 text-lg"></i>
              Logout
            </button>
          </div>
        </template>
      </Dropdown>
    </div>
  </header>
</template>

<style scoped>
.rotate-180 {
  transform: rotate(180deg);
  transition: transform 0.2s ease;
}
</style>
