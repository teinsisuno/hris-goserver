import { defineAsyncComponent } from 'vue'

/**
 * Registry kelompok & halaman modul Laporan.
 *
 * Satu kelompok = satu submenu Laporan (tampil sebagai rail ikon vertikal).
 * Satu halaman = satu laporan (setara satu sheet pada file export grup).
 *
 * Halaman belum diberi `component` sampai instruksi masing-masing halaman
 * datang; sampai saat itu halaman menampilkan placeholder.
 */
export const laporanGroups = [
  {
    key: 'absensi',
    label: 'Laporan Absensi',
    icon: 'bx bx-file',
    pages: [
      {
        key: 'gaji',
        label: 'Laporan Gaji',
        icon: 'bx bx-money',
        title: 'Laporan Gaji',
        configKey: 'gaji',
        component: defineAsyncComponent(() => import('./Gaji/Index.vue')),
      },
      {
        key: 'uang-makan',
        label: 'Laporan Uang Makan',
        icon: 'bx bx-food-menu',
        title: 'Laporan Uang Makan',
        configKey: 'uang-makan',
        component: defineAsyncComponent(() => import('./UangMakan/Index.vue')),
      },
      {
        key: 'kompensasi',
        label: 'Laporan Kompensasi',
        icon: 'bx bx-gift',
        title: 'Laporan Kompensasi',
        component: defineAsyncComponent(() => import('./Kompensasi/Index.vue')),
      },
      {
        key: 'resume-gaji',
        label: 'Resume Gaji',
        icon: 'bx bx-list-ol',
        title: 'Resume Gaji',
        configKey: 'resume-gaji',
        component: defineAsyncComponent(() => import('./ResumeGaji/Index.vue')),
      },
      {
        key: 'rekap-gaji',
        label: 'Rekap Gaji',
        icon: 'bx bx-table',
        title: 'Rekap Gaji',
        configKey: 'rekap-gaji',
        groupsOnly: true,
        component: defineAsyncComponent(() => import('./RekapGaji/Index.vue')),
      },
    ],
  },
  {
    key: 'absensi-staff',
    label: 'Absensi Staff',
    icon: 'bx bx-id-card',
    // Pengaturan umum kelompok (berlaku untuk semua halaman di group ini).
    configKey: 'absensi-staff',
    pages: [
      {
        key: 'laporan-absensi',
        label: 'Laporan Absensi Staff',
        icon: 'bx bx-file',
        title: 'Laporan Absensi Staff',
        component: defineAsyncComponent(() => import('./AbsensiStaff/Index.vue')),
      },
      {
        key: 'um-lembur-staff',
        label: 'Laporan UM dan Lembur Staff',
        icon: 'bx bx-food-menu',
        title: 'Laporan UM dan Lembur Staff',
        component: defineAsyncComponent(() => import('./LemburStaff/Index.vue')),
      },
      {
        key: 'resume-um-staff',
        label: 'Resume UM Staff',
        icon: 'bx bx-list-ol',
        title: 'Resume UM Staff',
        component: defineAsyncComponent(() => import('./ResumeUmStaff/Index.vue')),
      },
      {
        key: 'rekap-absensi-staff',
        label: 'Rekap Absensi Staff',
        icon: 'bx bx-table',
        title: 'Rekap Absensi Staff',
        component: defineAsyncComponent(() => import('./RekapAbsensiStaff/Index.vue')),
      },
    ],
  },
  {
    // Submenu single page — mengikuti Laporan BPJS lama (docs/detail_bpjs.xlsx).
    key: 'rincian-bpjs',
    label: 'Rincian BPJS',
    icon: 'bx bx-shield-quarter',
    pages: [
      {
        key: 'rincian-bpjs',
        label: 'Rincian BPJS',
        icon: 'bx bx-shield-quarter',
        title: 'Rincian BPJS',
        configKey: 'rincian-bpjs',
        component: defineAsyncComponent(() => import('./RincianBpjs/Index.vue')),
      },
    ],
  },
  {
    // Submenu single page — mengikuti Rekap PPh & Kompensasi lama.
    key: 'pph-kompensasi',
    label: 'PPh dan Kompensasi',
    icon: 'bx bx-receipt',
    pages: [
      {
        key: 'pph-kompensasi',
        label: 'PPh dan Kompensasi',
        icon: 'bx bx-receipt',
        title: 'PPh dan Kompensasi',
        configKey: 'pph-kompensasi',
        customExport: true,
        component: defineAsyncComponent(() => import('./PphKompensasi/Index.vue')),
      },
    ],
  },
]

export function findLaporanGroup(key) {
  return laporanGroups.find((group) => group.key === key) || null
}

export function findLaporanPage(groupKey, pageKey) {
  const group = findLaporanGroup(groupKey)
  if (!group) return null
  return group.pages.find((page) => page.key === pageKey) || null
}
