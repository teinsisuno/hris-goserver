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
]

export function findLaporanGroup(key) {
  return laporanGroups.find((group) => group.key === key) || null
}

export function findLaporanPage(groupKey, pageKey) {
  const group = findLaporanGroup(groupKey)
  if (!group) return null
  return group.pages.find((page) => page.key === pageKey) || null
}
