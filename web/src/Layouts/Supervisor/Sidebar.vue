<script setup>
import { ref, watch, computed } from 'vue'
import { useRoute } from 'vue-router'
import { usePermissionStore } from '../../Stores/permission'
import { useCompanyStore } from '../../Stores/company'
import BrandLogo from '../../Components/BrandLogo.vue'

const props = defineProps({
  collapsed: Boolean,
})

const route = useRoute()

const permission = usePermissionStore()
const company = useCompanyStore()

// Setiap item menu menyatakan SATU permission — tidak ada nama role di sini.
const supervisorMenus = computed(() => [
  {
    title: 'Dashboard',
    icon: 'bx bx-home',
    route: '/supervisor',
    permission: 'view supervisor dashboard',
  },
  {
    title: 'Data Master',
    icon: 'bx bx-server',
    route: '/supervisor/master',
    permission: 'manage supervisor data',
  },
  {
    title: 'Data Karyawan',
    icon: 'bx bx-user',
    children: [
      { title: 'Karyawan', icon: 'bx bx-group', route: '/supervisor/employee-data/karyawan', permission: 'view employees' },
      { title: 'Kontrak Kerja', icon: 'bx bx-file-blank', route: '/supervisor/employee-data/kontrak-kerja', permission: 'view employee contracts' },
      { title: 'Kompensasi', icon: 'bx bx-gift', route: '/supervisor/employee-data/kompensasi', permission: 'view compensations' },
      { title: 'BPJS Karyawan', icon: 'bx bx-shield-plus', route: '/supervisor/employee-data/bpjs-karyawan', permission: 'view employee bpjs' },
      { title: 'PPh Karyawan', icon: 'bx bx-receipt', route: '/supervisor/employee-data/pph-karyawan', permission: 'view employee tax' },
      { title: 'Karyawan Group', icon: 'bx bx-layer', route: '/supervisor/employee-data/karyawan-group', permission: 'manage employee grouping' },
    ],
  },
  {
    title: 'Jadwal Kerja',
    icon: 'bx bx-calendar-event',
    children: [
      { title: 'Jadwal Umum', icon: 'bx bx-calendar', route: '/supervisor/schedule/roster', permission: 'view rosters' },
      { title: 'Pola & Jadwal Kerja', icon: 'bx bx-time-five', route: '/supervisor/schedule/work-patterns', permission: 'view work patterns' },
      { title: 'Shift', icon: 'bx bx-transfer-alt', route: '/supervisor/schedule/shifts', permission: 'view shifts' },
      { title: 'Buat Jadwal', icon: 'bx bx-calendar-plus', route: '/supervisor/schedule/roster/generate', permission: 'manage rosters' },
    ],
  },
  {
    title: 'Pengelolaan Cuti',
    icon: 'bx bx-umbrella',
    children: [
      { title: 'Generate Cuti Tahunan', icon: 'bx bx-magic-wand', route: '/supervisor/leave/generate', permission: 'generate leave quota' },
      { title: 'Pengajuan Cuti', icon: 'bx bx-calendar-edit', route: '/supervisor/leave/requests', permission: 'view leave' },
      { title: 'Pembatalan Cuti', icon: 'bx bx-calendar-x', route: '/supervisor/leave/cancellations', permission: 'cancel leave' },
      { title: 'Saldo Cuti', icon: 'bx bx-bar-chart-square', route: '/supervisor/leave/balances', permission: 'view leave' },
      { title: 'Rekap Cuti', icon: 'bx bx-archive', route: '/supervisor/leave/recap', permission: 'view leave' },
    ],
  },
  {
    title: 'Absensi',
    icon: 'bx bx-calendar-check',
    children: [
      { title: 'Import', icon: 'bx bx-upload', route: '/supervisor/attendance/import', permission: 'import supervisor attendance' },
      { title: 'Data Absensi', icon: 'bx bx-file', route: '/supervisor/attendance', permission: 'view supervisor attendance' },
      { title: 'Roster Autolog', icon: 'bx bx-grid-alt', route: '/supervisor/attendance/roster', permission: 'manage roster autolog' },
      // { title: 'Lembur Staf', icon: 'bx bx-time', route: '/supervisor/attendance/overtime' },
      // { title: 'Rekap Absensi', icon: 'bx bx-table', route: '/supervisor/attendance/recap' },
      { title: 'Snapshot', icon: 'bx bx-camera', route: '/supervisor/attendance/snapshot', permission: 'view supervisor snapshot' },
    ],
  },
  {
    title: 'Penggajian',
    icon: 'bx bx-money',
    children: [
      { title: 'Gaji Karyawan', icon: 'bx bx-cog', route: '/supervisor/payroll', permission: 'view supervisor payroll' },
      { title: 'Slip Gaji', icon: 'bx bx-file', route: '/supervisor/payroll/slip', permission: 'view supervisor payslips' },
      { title: 'Perhitungan THR', icon: 'bx bx-gift', route: '/supervisor/payroll/thr', permission: 'view supervisor thr' },
    ],
  },
  {
    title: 'Laporan',
    icon: 'bx bxs-report',
    route: '/supervisor/reports',
    permission: 'view supervisor reports',
  },
])

const menuItems = computed(() => {
  return supervisorMenus.value
    .filter(parent => parent.visible !== false)
    .map(parent => {
      if (parent.children) {
        const filteredChildren = parent.children.filter(child => {
          if (child.visible === false) return false
          if (child.permission && !permission.can(child.permission)) return false
          return true
        })
        if (filteredChildren.length === 0) return null
        return { ...parent, children: filteredChildren }
      }
      if (parent.permission && !permission.can(parent.permission)) return null
      return parent
    })
    .filter(parent => parent !== null)
})

const openMenus = ref({})

// Tooltip sidebar ciut: dirender sekali dengan position:fixed supaya tidak
// terpotong oleh nav yang scroll (nav butuh overflow-y:auto di layar pendek).
const tip = ref({ show: false, text: '', y: 0 })

function showTip(event, text) {
  if (! props.collapsed) return
  const rect = event.currentTarget.getBoundingClientRect()
  tip.value = { show: true, text, y: rect.top + rect.height / 2 }
}

function hideTip() {
  tip.value = { ...tip.value, show: false }
}

function toggleMenu(menuTitle) {
  if (props.collapsed) return
  openMenus.value[menuTitle] = !openMenus.value[menuTitle]
}

function isMenuOpen(menuTitle) {
  return openMenus.value[menuTitle] || false
}

function isActive(url) {
  if (!url || url === '#') return false
  const currentPath = route.path
  if (currentPath === url) return true
  if (url === '/supervisor') return currentPath === url
  if (currentPath.startsWith(url + '/')) return true
  return false
}

function hasActiveChild(children) {
  if (!children) return false
  return children.some(child => isActive(child.route))
}

watch(
  () => route.path,
  () => {
    menuItems.value.forEach(item => {
      if (item.children && hasActiveChild(item.children)) {
        openMenus.value[item.title] = true
      }
    })
  },
  { immediate: true }
)
</script>

<template>
  <aside
    :class="[
      'fixed left-0 top-0 h-full bg-(--bg-sidebar) z-30 border-r border-(--border-soft)',
      'transition-all duration-300',
      collapsed ? 'app-sidebar-collapsed' : 'app-sidebar',
    ]"
  >
    <div class="app-sidebar-head flex items-center px-3 border-b border-(--border-soft) sticky top-0 bg-(--bg-sidebar) z-10">
      <div
        :class="[
          'flex items-center w-full transition-all duration-300',
          collapsed ? 'justify-center' : 'justify-start',
        ]"
      >
        <BrandLogo size="md" />
        <transition name="fade">
          <span v-show="!collapsed" class="ml-2.5 text-base font-bold text-(--text-main) truncate min-w-0">
            {{ company.name }}
          </span>
        </transition>
      </div>
    </div>

    <nav
      :class="[
        'app-nav px-3 pt-1.5 pb-4 space-y-0.5 overflow-y-auto overflow-x-hidden',
      ]"
    >
      <template v-for="item in menuItems" :key="item.title">
        <div v-if="item.children">
          <button
            @click="toggleMenu(item.title)"
            class="relative group w-full h-9 flex items-center justify-start px-2.5 rounded-md transition-all duration-200"
            :class="[
              isMenuOpen(item.title) || hasActiveChild(item.children)
                ? 'bg-(--primary)/10 text-(--primary) font-semibold shadow-[inset_3px_0_0_0_var(--primary)]'
                : 'text-(--text-muted) hover:bg-(--bg-elevated) hover:text-(--text-main)',
            ]"
            @mouseenter="showTip($event, item.title)"
            @mouseleave="hideTip"
          >
            <i :class="[item.icon, 'text-xl shrink-0', collapsed ? 'mx-auto' : 'mr-2.5']"></i>
            <span v-show="!collapsed" class="text-sm font-medium flex-1 text-left truncate">{{ item.title }}</span>
            <i
              v-show="!collapsed"
              :class="[
                'bx text-sm shrink-0 transition-transform duration-200',
                isMenuOpen(item.title) ? 'bx-chevron-down rotate-180' : 'bx-chevron-right',
              ]"
            ></i>
          </button>

          <div
            v-show="!collapsed && isMenuOpen(item.title)"
            class="mt-0.5 ml-3 space-y-0.5 border-l border-(--border-soft) pl-1.5"
          >
            <router-link
              v-for="child in item.children"
              :key="child.title"
              :to="child.route !== '#' ? child.route : ''"
              :class="[
                'flex items-start gap-2 px-2.5 py-1.5 rounded-md text-xs leading-snug transition-all duration-200',
                child.route === '#'
                  ? 'opacity-40 pointer-events-none text-(--text-muted)'
                  : isActive(child.route)
                    ? 'bg-(--primary)/10 text-(--primary) font-semibold shadow-[inset_3px_0_0_0_var(--primary)]'
                    : 'text-(--text-muted) hover:bg-(--bg-elevated) hover:text-(--text-main)',
              ]"
              @click.prevent="child.route === '#' ? null : undefined"
            >
              <i :class="[child.icon, 'text-base shrink-0 mt-px']"></i>
              <span class="min-w-0">{{ child.title }}</span>
            </router-link>
          </div>
        </div>

        <router-link
          v-else
          :to="item.route"
          class="relative group w-full h-9 flex items-center justify-start px-2.5 rounded-md transition-all duration-200"
          :class="
            isActive(item.route)
              ? 'bg-(--primary)/10 text-(--primary) font-semibold shadow-[inset_3px_0_0_0_var(--primary)]'
              : 'text-(--text-muted) hover:bg-(--bg-elevated) hover:text-(--text-main)'
          "
          @mouseenter="showTip($event, item.title)"
          @mouseleave="hideTip"
        >
          <i :class="[item.icon, 'text-xl shrink-0', collapsed ? 'mx-auto' : 'mr-2.5']"></i>
          <span v-show="!collapsed" class="text-sm font-medium truncate">{{ item.title }}</span>
        </router-link>
      </template>
    </nav>

    <!-- Tooltip sidebar ciut (fixed → tidak terpotong nav yang scroll) -->
    <transition name="fade">
      <div
        v-if="collapsed && tip.show"
        class="fixed left-[calc(var(--sidebar-w-collapsed)+0.5rem)] -translate-y-1/2 px-2.5 py-1 rounded-md text-xs font-medium bg-(--text-main) text-(--bg-main) shadow-lg whitespace-nowrap z-50 pointer-events-none"
        :style="{ top: tip.y + 'px' }"
      >
        {{ tip.text }}
      </div>
    </transition>
  </aside>
</template>
