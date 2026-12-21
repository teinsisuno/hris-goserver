// Katalog submenu sidebar admin yang dapat diatur tampil/sembunyikan lewat
// Pengaturan > Umum. Route harus sama dengan yang ada di Layouts/Admin/Sidebar.vue
// dan daftar izin di backend (sidebarHideableRoutes).
export const SIDEBAR_MENU_GROUPS = [
  {
    key: 'employees',
    title: 'Data Karyawan',
    items: [
      { title: 'Daftar Karyawan', route: '/admin/employees/daftar-karyawan' },
      { title: 'Uji Query Periode', route: '/admin/employees/uji-periode' },
      { title: 'Pengelolaan Karyawan', route: '/admin/employees/pengelolaan-karyawan' },
      { title: 'Group Karyawan', route: '/admin/employees/grouping' },
      { title: 'Kelompok Kerja', route: '/admin/employees/kelompok-kerja' },
      { title: 'Kontrak Kerja', route: '/admin/employees/contracts' },
      { title: 'Kompensasi', route: '/admin/employees/kompensasi' },
      { title: 'Pengelolaan Gaji', route: '/admin/employees/salaries' },
      { title: 'Gaji Karyawan', route: '/admin/employees/gaji-karyawan' },
      { title: 'Karyawan Titipan', route: '/admin/employees/karyawan-titipan' },
      { title: 'Karyawan Extra', route: '/admin/employees/karyawan-extra' },
    ],
  },
  {
    key: 'attendance',
    title: 'Kehadiran',
    items: [
      { title: 'Import Kehadiran', route: '/admin/attendance/import' },
      { title: 'Manual Sync', route: '/admin/attendance/manual-sync' },
      { title: 'Auto Sync Kehadiran', route: '/admin/attendance/auto-sync' },
      { title: 'Hitung Lembur dan UM', route: '/admin/attendance/hitung-lebur-dan-um' },
      { title: 'Resume Kehadiran', route: '/admin/attendance/recap' },
      { title: 'Consecutive Day', route: '/admin/attendance/consecutive' },
      { title: 'Raw Finger', route: '/admin/attendance/raw-finger' },
      { title: 'Deteksi Kehadiran', route: '/admin/attendance/deteksi' },
      { title: 'Konfigurasi Kehadiran', route: '/admin/attendance/configs' },
    ],
  },
]
