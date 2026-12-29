<script setup>
import { ref, watch, computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { usePermissionStore } from '../../Stores/permission'
import { useCompanyStore } from '../../Stores/company'
import { useSidebarMenuStore } from '../../Stores/sidebarMenu'
import BrandLogo from '../../Components/BrandLogo.vue'

const props = defineProps({
  collapsed: Boolean,
})

const route = useRoute()
const permission = usePermissionStore()
const company = useCompanyStore()
const sidebarMenu = useSidebarMenuStore()

onMounted(() => {
  sidebarMenu.load()
})

// Setiap item menu menyatakan SATU permission. Tidak ada nama role di sini —
// penetapan siapa boleh apa dilakukan dari halaman Admin (dokumen 03 §4.8, M10–M12).
const allMenus = [
  {
    title: 'Dashboard',
    icon: 'bx bx-home',
    route: '/admin',
    permission: 'view admin dashboard',
  },
  {
    title: 'Data Master',
    icon: 'bx bx-data',
    children: [
      { title: 'Pengaturan Cuti', icon: 'bx bx-cog', route: '/admin/leave/settings', resource: 'leave_settings' },
      { title: 'Konstanta', icon: 'bx bx-list-ul', route: '/admin/master/konstanta', permission: 'view konstanta', resource: 'konstanta' },
      { title: 'Konstanta Sistem', icon: 'bx bx-list-check', route: '/admin/master/konstanta-sistem', permission: 'view konstanta', resource: 'konstanta' },
    ],
  },
  {
    title: 'Perusahaan',
    icon: 'bx bx-building-house',
    children: [
      { title: 'Profil Perusahaan', icon: 'bx bx-building', route: '/admin/organization/company-profile', permission: 'manage company profile', resource: 'company_profile' },
      { title: 'Work Base', icon: 'bx bx-buildings', route: '/admin/organization/work-bases', permission: 'view work bases', resource: 'work_bases' },
      { title: 'Departemen', icon: 'bx bx-folder-open', route: '/admin/organization/departments', permission: 'view departments', resource: 'departments' },
      { title: 'Jabatan', icon: 'bx bx-briefcase', route: '/admin/organization/positions', permission: 'view positions', resource: 'positions' },
    ],
  },
  {
    title: 'Data Karyawan',
    icon: 'bx bx-group',
    children: [
      { title: 'Daftar Karyawan', icon: 'bx bx-user', route: '/admin/employees/daftar-karyawan', permission: 'view employees', resource: 'employees' },
      { title: 'Uji Query Periode', icon: 'bx bx-test-tube', route: '/admin/employees/uji-periode', permission: 'view employees', resource: 'employees' },
      { title: 'Pengelolaan Karyawan', icon: 'bx bx-transfer-alt', route: '/admin/employees/pengelolaan-karyawan', permission: 'view employee movements', resource: 'employee_movements' },
      { title: 'Group Karyawan', icon: 'bx bx-layer', route: '/admin/employees/grouping', permission: 'manage employee grouping', resource: 'employee_grouping' },
      { title: 'Kelompok Kerja', icon: 'bx bx-sitemap', route: '/admin/employees/kelompok-kerja', permission: 'manage employee grouping', resource: 'employee_grouping' },
      { title: 'Kontrak Kerja', icon: 'bx bx-file', route: '/admin/employees/contracts', permission: 'view employee contracts', resource: 'employee_contracts' },
      { title: 'Kompensasi', icon: 'bx bx-gift', route: '/admin/employees/kompensasi', permission: 'view compensations', resource: 'employee_compensations' },
      { title: 'Pengelolaan Gaji', icon: 'bx bx-money', route: '/admin/employees/salaries', permission: 'view employee salaries', resource: 'employee_salaries' },
      { title: 'Gaji Karyawan', icon: 'bx bx-receipt', route: '/admin/employees/gaji-karyawan', permission: 'view employee salaries', resource: 'employee_salaries' },
      { title: 'Karyawan Titipan', icon: 'bx bx-user-plus', route: '/admin/employees/karyawan-titipan', permission: 'view karyawan titipan', resource: 'karyawan_titipan' },
      { title: 'Karyawan Extra', icon: 'bx bx-id-card', route: '/admin/employees/karyawan-extra', permission: 'view karyawan titipan', resource: 'karyawan_extra' },
    ],
  },
  {
    title: 'Jadwal Kerja',
    icon: 'bx bx-calendar',
    children: [
      { title: 'Jadwal Umum', icon: 'bx bx-calendar', route: '/admin/schedule/roster', permission: 'view rosters', resource: 'rosters' },
      { title: 'Pola & Jadwal Kerja', icon: 'bx bx-time-five', route: '/admin/schedule/work-patterns', permission: 'view work patterns', resource: 'work_patterns' },
      { title: 'Shift', icon: 'bx bx-transfer-alt', route: '/admin/schedule/shifts', permission: 'view shifts', resource: 'shifts' },
      { title: 'Kalender', icon: 'bx bx-calendar', route: '/admin/schedule/calendars', permission: 'view calendars', resource: 'calendars' },
      { title: 'Buat Jadwal', icon: 'bx bx-calendar-plus', route: '/admin/schedule/roster/generate', permission: 'manage rosters', resource: 'rosters', scope: 'create' },
    ],
  },
  {
    // Kasbon bukan alur pengajuan: satu halaman daftar per periode, dan payroll
    // yang mengambil potongannya. Karena itu tidak ada submenu.
    title: 'Kasbon',
    icon: 'bx bx-wallet',
    route: '/admin/kasbon',
    resource: 'kasbon',
  },
  {
    title: 'Pengelolaan Cuti',
    icon: 'bx bx-calendar-check',
    children: [
      { title: 'Generate Cuti Tahunan', icon: 'bx bx-magic-wand', route: '/admin/leave/generate', resource: 'leave_quota' },
      { title: 'Pengajuan Cuti', icon: 'bx bx-calendar-edit', route: '/admin/leave/requests', resource: 'leave' },
      { title: 'Pembatalan Cuti', icon: 'bx bx-calendar-x', route: '/admin/leave/cancellations', resource: 'leave' },
      { title: 'Saldo Cuti', icon: 'bx bx-bar-chart-square', route: '/admin/leave/balances', resource: 'leave' },
      { title: 'Rekap Cuti', icon: 'bx bx-archive', route: '/admin/leave/recap', resource: 'leave' },
      { title: 'Kalender Cuti', icon: 'bx bx-calendar', route: '/admin/leave/calendar', resource: 'leave' },
      { title: 'Riwayat Mutasi Cuti', icon: 'bx bx-history', route: '/admin/leave/ledger', resource: 'leave' },
    ],
  },
  {
    title: 'Kehadiran',
    icon: 'bx bx-calendar-check',
    children: [
      { title: 'Import Kehadiran', icon: 'bx bx-upload', route: '/admin/attendance/import', resource: 'attendance_logs', scope: 'view' },
      { title: 'Manual Sync', icon: 'bx bx-transfer', route: '/admin/attendance/manual-sync', resource: 'attendances', scope: 'view' },
      { title: 'Auto Sync Kehadiran', icon: 'bx bx-sync', route: '/admin/attendance/auto-sync', resource: 'attendances', scope: 'view' },
      { title: 'Hitung Lembur dan UM', icon: 'bx bx-calculator', route: '/admin/attendance/hitung-lembur-dan-um', resource: 'overtime', scope: 'view' },
      { title: 'Resume Kehadiran', icon: 'bx bx-file', route: '/admin/attendance/recap', resource: 'attendances', scope: 'view' },
      { title: 'Consecutive Day', icon: 'bx bx-calendar-star', route: '/admin/attendance/consecutive', resource: 'consecutive_days', scope: 'view' },
      { title: 'Raw Finger', icon: 'bx bx-fingerprint', route: '/admin/attendance/raw-finger', resource: 'attendance_logs', scope: 'view' },
      { title: 'Deteksi Kehadiran', icon: 'bx bx-scan', route: '/admin/attendance/deteksi', resource: 'attendance_logs', scope: 'view' },
      { title: 'Konfigurasi Kehadiran', icon: 'bx bx-cog', route: '/admin/attendance/configs', resource: 'attendance_configs', scope: 'view' },
    ],
  },
  {
    title: 'Pengelolaan BPJS',
    icon: 'bx bx-health',
    children: [
      { title: 'Keanggotaan', icon: 'bx bx-group', route: '/admin/payroll/bpjs/keanggotaan', resource: 'bpjs_membership', scope: 'view' },
      { title: 'Iuran BPJS', icon: 'bx bx-calculator', route: '/admin/payroll/bpjs/iuran', resource: 'bpjs_contributions', scope: 'view' },
      { title: 'Konfigurasi BPJS', icon: 'bx bx-cog', route: '/admin/payroll/bpjs/konfigurasi', resource: 'bpjs_configs', scope: 'view' },
    ],
  },

  {
    title: 'PPh 21',
    icon: 'bx bx-receipt',
    children: [
      { title: 'Pajak Karyawan', icon: 'bx bx-user-pin', route: '/admin/pph/pajak-karyawan', resource: 'pph_roster', scope: 'view' },
      { title: 'Laporan Pajak Tahunan', icon: 'bx bx-bar-chart-alt-2', route: '/admin/pph/laporan-tahunan', resource: 'pph_report', scope: 'view' },
      { title: 'Konfigurasi Pajak Karyawan', icon: 'bx bx-cog', route: '/admin/pph/konfigurasi', resource: 'pph_configs', scope: 'view' },
    ],
  },
  {
    title: 'Non Karyawan',
    icon: 'bx bx-user-voice',
    children: [
      { title: 'Data Non Karyawan', icon: 'bx bx-id-card', route: '/admin/non-employee', resource: 'non_employees', scope: 'view' },
      { title: 'PPh Non Karyawan', icon: 'bx bx-receipt', route: '/admin/non-employee/pph', resource: 'non_employee_income', scope: 'view' },
      { title: 'Laporan PPh Non Karyawan', icon: 'bx bx-bar-chart-alt-2', route: '/admin/non-employee/laporan', resource: 'non_employee_report', scope: 'view' },
    ],
  },
  {
    title: 'Payroll',
    icon: 'bx bx-money',
    children: [
      { title: 'Konfigurasi Payroll', icon: 'bx bx-cog', route: '/admin/payroll/configs', resource: 'payroll_configs', scope: 'view' },
      { title: 'Periode Penggajian', icon: 'bx bx-time', route: '/admin/payroll/periods/crud', resource: 'payroll_periods', scope: 'view' },
      { title: 'Gaji Karyawan', icon: 'bx bx-calculator', route: '/admin/payroll/gaji-karyawan', resource: 'payroll_records', scope: 'view' },
      { title: 'Transfer Bank', icon: 'bx bx-send', route: '/admin/payroll/transfer-bank', resource: 'payroll_records', scope: 'view' },
      { title: 'Slip Gaji', icon: 'bx bx-file', route: '/admin/payroll/slip', resource: 'payroll_payslips', scope: 'view' },
      { title: 'Perhitungan THR', icon: 'bx bx-gift', route: '/admin/payroll/thr', resource: 'payroll_thr', scope: 'view' },
    ],
  },
  {
    // Menu Laporan BARU — menggantikan menu 'Laporan' lama (yang tetap tampil
    // sampai seluruh halaman laporan baru selesai). Lihat docs/laporan_baru.md.
    title: 'Laporan (new)',
    icon: 'bx bx-bar-chart-alt-2',
    children: [
      { title: 'Laporan Absensi', icon: 'bx bx-file', route: '/admin/laporan/absensi', resource: 'reports', scope: 'view' },
      { title: 'Absensi Staff', icon: 'bx bx-id-card', route: '/admin/laporan/absensi-staff', resource: 'reports', scope: 'view' },
      { title: 'Rincian BPJS', icon: 'bx bx-shield-quarter', route: '/admin/laporan/rincian-bpjs', resource: 'reports', scope: 'view' },
      { title: 'PPh dan Kompensasi', icon: 'bx bx-receipt', route: '/admin/laporan/pph-kompensasi', resource: 'reports', scope: 'view' },
    ],
  },
  {
    title: 'Laporan',
    icon: 'bx bxs-report',
    children: [
      { title: 'Lembur & Uang Makan', icon: 'bx bx-food-menu', route: '/admin/reports/lembur-uang-makan', resource: 'reports', scope: 'view' },
      { title: 'Laporan Kehadiran', icon: 'bx bx-calendar-check', route: '/admin/reports/kehadiran', resource: 'reports', scope: 'view' },
      { title: 'Laporan Payroll', icon: 'bx bx-money', route: '/admin/reports/payroll', resource: 'payroll_reports', scope: 'view' },
      { title: 'Laporan BPJS', icon: 'bx bx-shield-quarter', route: '/admin/reports/bpjs', resource: 'payroll_reports', scope: 'view' },
      { title: 'Rekap Uang Makan', icon: 'bx bx-food-menu', route: '/admin/reports/rekap-uang-makan', resource: 'reports', scope: 'view' },
      { title: 'Rekap Gaji', icon: 'bx bx-money', route: '/admin/reports/rekap-gaji', resource: 'payroll_reports', scope: 'view' },
      { title: 'Rekap Kerja', icon: 'bx bx-briefcase', route: '/admin/reports/rekap-kerja', resource: 'reports', scope: 'view' },
      { title: 'Laporan Cuti', icon: 'bx bx-calendar-check', route: '/admin/reports/cuti', resource: 'reports', scope: 'view' },
      { title: 'Rekap PPH & Kompensasi', icon: 'bx bx-receipt', route: '/admin/reports/rekap-pph-kompensasi', resource: 'payroll_reports', scope: 'view' },
      { title: 'Statistik', icon: 'bx bx-bar-chart-alt-2', route: '/admin/statistik', resource: 'reports', scope: 'view' },
    ],
  },
  {
    title: 'Commissioning',
    icon: 'bx bx-check-shield',
    route: '/admin/commissioning',
    resources: ['commissioning', 'commissioning_dev', 'commissioning_hr'],
  },
  {
    title: 'Settings',
    icon: 'bx bx-cog',
    children: [
      { title: 'Pengaturan', icon: 'bx bx-cog', route: '/admin/settings', permission: 'manage page settings', resource: 'settings' },
      { title: 'User Management', icon: 'bx bx-user-pin', route: '/admin/user-management', permission: 'manage admins', resource: 'admins' },
    ],
  },
  {
    title: 'File Manager',
    icon: 'bx bx-folder',
    route: '/admin/file-manager',
    permission: 'manage file manager',
  },
]

function canOpen(item) {
  if (item.resources) {
    return item.resources.some((resource) => permission.canView(resource))
  }
  if (item.resource) {
    const scope = item.scope || 'view'
    const allowed = {
      view: permission.canView,
      create: permission.canCreate,
      update: permission.canUpdate,
      delete: permission.canDelete,
    }[scope]
    return allowed ? allowed(item.resource) : false
  }
  if (item.permission) return permission.can(item.permission)
  return true
}

const menuItems = computed(() => {
  return allMenus
    .filter(parent => parent.visible !== false)
    .map(parent => {
      if (parent.children) {
        const filteredChildren = parent.children.filter(child => {
          if (child.visible === false) return false
          if (sidebarMenu.hiddenRoutes.includes(child.route)) return false
          return canOpen(child)
        })
        if (filteredChildren.length === 0) return null
        return { ...parent, children: filteredChildren }
      }
      if (!canOpen(parent)) return null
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
  if (url === '/admin') return currentPath === url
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
