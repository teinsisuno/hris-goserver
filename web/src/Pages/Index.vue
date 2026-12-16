<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { RouterLink } from 'vue-router'
import { useCompanyStore } from '../Stores/company'
import { useTheme } from '../composables/useTheme'
import BrandLogo from '../Components/BrandLogo.vue'
import BaseButton from '../Components/BaseButton.vue'
import BaseModal from '../Components/BaseModal.vue'
import Badge from '../Components/Badge.vue'

const company = useCompanyStore()
const { isDark, toggle } = useTheme()

/* ── Modal legal ─────────────────────────────────────────────────────── */
const showPrivacy = ref(false)
const showTerms = ref(false)

/* ── Modal bantuan layar penuh: null | 'fitur' | 'petunjuk' ──────────── */
const helpMode = ref(null)

const helpTitle = computed(() =>
  helpMode.value === 'fitur' ? 'Fitur' : 'Petunjuk Penggunaan'
)

function openHelp(mode) {
  helpMode.value = mode
  if (mode === 'petunjuk') activeGuideId.value = GUIDE[0].id
  nextTick(() => {
    if (contentEl.value) contentEl.value.scrollTop = 0
    if (helpBodyEl.value) helpBodyEl.value.scrollTop = 0
  })
}

function closeHelp() {
  helpMode.value = null
}

function onKeydown(e) {
  if (e.key === 'Escape') closeHelp()
}

watch(helpMode, (val) => {
  if (val) {
    document.body.style.overflow = 'hidden'
    document.addEventListener('keydown', onKeydown)
  } else {
    document.body.style.overflow = ''
    document.removeEventListener('keydown', onKeydown)
  }
})

onBeforeUnmount(() => {
  document.body.style.overflow = ''
  document.removeEventListener('keydown', onKeydown)
})

/* ── Isi modal "Fitur" ───────────────────────────────────────────────── */
const FEATURES = [
  {
    icon: 'bx bx-calendar-check',
    title: 'Kehadiran & Jadwal',
    desc: 'Impor log mesin absen, sinkronkan per periode, susun pola kerja dan shift, lalu pantau resume kehadiran serta hari kerja berurutan.',
    tags: ['Import', 'Sync', 'Shift'],
  },
  {
    icon: 'bx bx-time-five',
    title: 'Roster & Work Base',
    desc: 'Jadwal disusun per work base lewat tab di halaman, sehingga muat ulang dan tautan yang dibagikan menampilkan data yang sama.',
    tags: ['Roster', 'Tab Work Base'],
  },
  {
    icon: 'bx bx-calculator',
    title: 'Payroll',
    desc: 'Hitung gaji dari komponen tetap dan variabel tiap karyawan, lengkap dengan periode, penguncian, dan slip gaji siap cetak.',
    tags: ['Slip Gaji', 'THR'],
  },
  {
    icon: 'bx bx-credit-card',
    title: 'Kasbon',
    desc: 'Daftar kasbon per periode dicatat HR, lalu potongannya diambil payroll saat gaji dihitung.',
    tags: ['Approval', 'Angsuran'],
  },
  {
    icon: 'bx bx-calendar-edit',
    title: 'Cuti & Izin',
    desc: 'Generate saldo cuti tahunan, proses pengajuan dan pembatalan, lalu pantau sisa saldo serta rekapnya per periode.',
    tags: ['Saldo', 'Rekap'],
  },
  {
    icon: 'bx bx-shield-quarter',
    title: 'BPJS & PPh 21',
    desc: 'Kelola keanggotaan dan iuran BPJS, atur konfigurasi PPh, lalu jalankan perhitungan pajak bulanan maupun tahunan.',
    tags: ['Iuran', 'TER'],
  },
  {
    icon: 'bx bx-bar-chart-alt-2',
    title: 'Laporan',
    desc: 'Laporan kehadiran, payroll, pajak, dan BPJS sampai rekap gaji, uang makan, serta kompensasi — siap diekspor untuk audit.',
    tags: ['Export', 'Rekap'],
  },
  {
    icon: 'bx bx-user-check',
    title: 'Peran & Izin',
    desc: 'Akses ditentukan oleh izin yang melekat pada akun. Menu, tombol, dan kolom yang tidak diizinkan tidak ditampilkan sama sekali.',
    tags: ['RBAC', 'Audit'],
  },
  {
    icon: 'bx bx-history',
    title: 'Audit & Notifikasi',
    desc: 'Perubahan penting tercatat di audit log, sementara pengajuan dan persetujuan sampai ke pengguna lewat notifikasi.',
    tags: ['Audit Log', 'Notifikasi'],
  },
]

/* ── Isi modal "Petunjuk Penggunaan" ─────────────────────────────────── */
const GUIDE = [
  {
    id: 'memulai',
    group: 'Memulai',
    title: 'Memulai',
    heading: 'Masuk dan siapkan data dasar',
    lead: 'Aplikasi ini dipakai dua peran. Admin mengelola data acuan, karyawan, dan payroll; Supervisor menangani kehadiran, jadwal, pengajuan, dan persetujuan harian. Urutan berikut adalah cara paling aman menyiapkan sistem dari nol.',
    steps: [
      { title: 'Masuk ke aplikasi', body: 'Buka halaman masuk, isi email dan password, lalu tekan Masuk. Akun Admin diarahkan ke dashboard Admin, akun Supervisor ke dashboard Supervisor.' },
      { title: 'Pahami menu sesuai peran', body: 'Menu di sidebar menyesuaikan izin akun. Kalau sebuah menu tidak muncul, berarti akun itu belum diberi izin ke modul tersebut.' },
      { title: 'Lengkapi Data Master', body: 'Isi Bagian, Pekerjaan, Kalender, Gaji & LTHR, Penggajian, dan Pengaturan Cuti. Modul lain mengambil acuan dari sini.' },
      { title: 'Perbarui Profil Perusahaan', body: 'Nama dan logo perusahaan dipakai di seluruh tampilan aplikasi, termasuk kop slip gaji.' },
      { title: 'Masukkan data karyawan', body: 'Pakai Import Karyawan untuk data awal dalam jumlah banyak, lalu lengkapi kontrak kerja dan komponen gaji tiap karyawan.' },
      { title: 'Susun jadwal kerja', body: 'Tentukan Pola & Jadwal Kerja dan Shift, kemudian buat jadwal periode berjalan lewat Buat Jadwal.' },
      { title: 'Jalankan penggajian', body: 'Setelah kehadiran periode itu lengkap, proses gaji di Payroll → Gaji Karyawan, lalu terbitkan Slip Gaji.' },
    ],
    note: {
      title: 'Urutan yang paling sering terlewat.',
      body: 'Kehadiran selalu diproses sebelum payroll. Kalau angka gaji terasa janggal, periksa dulu apakah log kehadiran periode tersebut sudah diimpor dan disinkronkan.',
    },
  },
  {
    id: 'master',
    group: 'Data Acuan',
    title: 'Data Master',
    heading: 'Fondasi yang dipakai semua modul',
    lead: 'Data master adalah daftar acuan. Rapikan bagian ini lebih dulu supaya halaman lain tidak menyimpan data kosong.',
    items: [
      { name: 'Bagian', desc: 'Struktur departemen; dipakai saat menempatkan karyawan dan menyusun laporan per bagian.' },
      { name: 'Pekerjaan', desc: 'Daftar jabatan beserta acuan gaji yang melekat pada jabatan tersebut.' },
      { name: 'Kalender', desc: 'Hari kerja dan hari libur; dipakai saat menghitung kehadiran dan lembur.' },
      { name: 'Gaji & LTHR', desc: 'Komponen dan rumus perhitungan gaji serta THR.' },
      { name: 'Penggajian', desc: 'Pengaturan periode serta komponen tunjangan dan potongan.' },
      { name: 'Pengaturan Cuti', desc: 'Jenis cuti, kuota, dan aturan pengajuannya.' },
      { name: 'Konstanta', desc: 'Daftar status dan kategori kepegawaian yang dipakai lintas halaman.' },
    ],
    steps: [
      { title: 'Buka grup menu Data Master', body: 'Semua item di atas berada dalam satu grup menu di sidebar.' },
      { title: 'Tambah data satu per satu', body: 'Tekan tombol Tambah, isi form, lalu simpan. Data yang sudah dipakai modul lain sebaiknya diubah, bukan dihapus.' },
      { title: 'Periksa pemakaian sebelum menghapus', body: 'Menghapus data acuan yang masih terhubung ke karyawan atau payroll membuat laporan menjadi tidak lengkap.' },
    ],
    note: {
      title: 'Waktu terbaik mengubah data master.',
      body: 'Lakukan di antara dua periode gaji. Komponen di Gaji & LTHR langsung memengaruhi hasil perhitungan periode berikutnya.',
    },
  },
  {
    id: 'perusahaan',
    group: 'Data Acuan',
    title: 'Perusahaan',
    heading: 'Identitas dan akses pengguna',
    lead: 'Identitas perusahaan muncul di seluruh aplikasi, sementara daftar Admin menentukan siapa saja yang boleh mengubah data.',
    items: [
      { name: 'Profil Perusahaan', desc: 'Nama, logo, dan data identitas perusahaan yang dipakai di aplikasi dan cetakan.' },
      { name: 'Admin', desc: 'Daftar akun pengelola beserta peran dan izinnya.' },
    ],
    steps: [
      { title: 'Lengkapi profil perusahaan', body: 'Unggah logo berformat persegi agar tampil rapi di topbar dan slip gaji.' },
      { title: 'Atur akun pengelola', body: 'Tambahkan akun Admin, lalu tentukan peran dan izinnya sesuai tanggung jawab masing-masing.' },
      { title: 'Tinjau ulang secara berkala', body: 'Cabut akses akun yang sudah tidak menangani pengelolaan data.' },
    ],
  },
  {
    id: 'karyawan',
    group: 'Karyawan',
    title: 'Data Karyawan',
    heading: 'Identitas, kontrak, dan komponen gaji',
    lead: 'Semua yang menyangkut orang ada di grup menu ini — dari identitas, kontrak, tanggungan, sampai berkas pendukung.',
    items: [
      { name: 'Karyawan', desc: 'Data induk: identitas, penempatan work base, dan status kepegawaian.' },
      { name: 'Import Karyawan', desc: 'Memasukkan data karyawan sekaligus banyak dari berkas Excel.' },
      { name: 'Grouping Karyawan', desc: 'Mengelompokkan karyawan untuk kebutuhan tampilan dan laporan.' },
      { name: 'Urutan Karyawan', desc: 'Mengatur urutan tampil karyawan pada daftar dan laporan.' },
      { name: 'Gaji Karyawan', desc: 'Komponen gaji per orang: pokok, tunjangan, dan potongan.' },
      { name: 'Kontrak Kerja', desc: 'Masa berlaku kontrak beserta riwayat perpanjangannya.' },
      { name: 'Kompensasi', desc: 'Nilai kompensasi yang melekat pada kontrak berjalan.' },
      { name: 'Riwayat Pekerjaan', desc: 'Jejak perpindahan jabatan, bagian, dan work base.' },
      { name: 'Keluarga & Tanggungan', desc: 'Data tanggungan; dipakai untuk perhitungan BPJS dan PPh 21.' },
      { name: 'Dokumen', desc: 'Berkas pendukung kepegawaian.' },
      { name: 'Resign & PHK', desc: 'Mencatat karyawan keluar beserta tanggal dan alasannya.' },
    ],
    steps: [
      { title: 'Impor data awal', body: 'Siapkan berkas Excel sesuai format template, lalu unggah lewat Import Karyawan.' },
      { title: 'Lengkapi per karyawan', body: 'Setelah data induk masuk, isi kontrak kerja, komponen gaji, dan tanggungan.' },
      { title: 'Catat karyawan keluar', body: 'Gunakan Resign & PHK agar perhitungan gaji periode terakhir dan laporan tetap konsisten.' },
    ],
    note: {
      title: 'Penempatan menentukan cakupan data.',
      body: 'Penempatan work base karyawan juga menentukan data mana yang boleh dilihat pengguna Supervisor. Pastikan penempatannya sudah benar sebelum periode berjalan diproses.',
    },
  },
  {
    id: 'jadwal',
    group: 'Operasional Harian',
    title: 'Jadwal Kerja',
    heading: 'Pola kerja, shift, dan jadwal periode',
    lead: 'Jadwal menjadi acuan saat menghitung keterlambatan, lembur, dan uang makan.',
    items: [
      { name: 'Jadwal Umum', desc: 'Jadwal kerja yang berlaku untuk seluruh karyawan.' },
      { name: 'Pola & Jadwal Kerja', desc: 'Pola kerja berulang beserta detail jam masuk dan pulang.' },
      { name: 'Shift', desc: 'Daftar shift dengan jam kerja dan toleransinya.' },
      { name: 'Buat Jadwal', desc: 'Membuat jadwal periode tertentu dari pola yang sudah ada.' },
    ],
    steps: [
      { title: 'Tentukan pola kerja', body: 'Buat pola yang menggambarkan rotasi harian, lalu simpan detail jamnya.' },
      { title: 'Siapkan shift', body: 'Isi daftar shift bila operasional memakai lebih dari satu jam kerja.' },
      { title: 'Buat jadwal periode', body: 'Jalankan Buat Jadwal untuk periode berjalan, lalu periksa hasilnya per karyawan.' },
    ],
    note: {
      title: 'Jadwal sebelum kehadiran.',
      body: 'Perhitungan keterlambatan dan lembur mengacu pada jadwal. Pastikan jadwal periode tersebut sudah dibuat sebelum log kehadiran diproses.',
    },
  },
  {
    id: 'kehadiran',
    group: 'Operasional Harian',
    title: 'Kehadiran',
    heading: 'Dari log mesin absen sampai lembur',
    lead: 'Modul ini mengubah log mentah dari mesin absen menjadi angka kehadiran dan lembur yang siap dipakai payroll.',
    items: [
      { name: 'Import Kehadiran', desc: 'Mengunggah berkas log dari mesin absen.' },
      { name: 'Manual Sync', desc: 'Memproses ulang rentang tanggal tertentu bila diperlukan.' },
      { name: 'Auto Sync Kehadiran', desc: 'Menyinkronkan log periode berjalan langsung ke data kehadiran.' },
      { name: 'Hitung Lembur', desc: 'Menghitung lembur dari kehadiran yang sudah tersinkron.' },
      { name: 'Resume Kehadiran', desc: 'Ringkasan kehadiran per karyawan dan per periode.' },
      { name: 'Consecutive Day', desc: 'Menandai hari kerja berurutan yang perlu perhatian.' },
    ],
    steps: [
      { title: 'Impor log kehadiran', body: 'Ambil berkas log dari mesin absen, lalu unggah lewat Import Kehadiran.' },
      { title: 'Sinkronkan', body: 'Jalankan Auto Sync Kehadiran untuk periode berjalan. Pakai Manual Sync kalau ada rentang tanggal yang perlu diproses ulang.' },
      { title: 'Hitung lembur', body: 'Buka Hitung Lembur setelah log periode itu lengkap.' },
      { title: 'Periksa hasilnya', body: 'Cek Resume Kehadiran per karyawan, dan pakai Consecutive Day untuk menandai hari kerja berurutan.' },
    ],
    note: {
      title: 'Kalau angka kehadiran tidak sesuai.',
      body: 'Periksa urutannya: log diimpor, lalu disinkronkan, baru lembur dihitung. Melewati salah satu langkah membuat perhitungan berikutnya ikut kosong.',
    },
  },
  {
    id: 'kasbon',
    group: 'Operasional Harian',
    title: 'Kasbon',
    heading: 'Daftar kasbon per periode',
    lead: 'Kasbon tidak diajukan di aplikasi ini. HR mencatat daftar karyawan yang punya kasbon per periode, lalu payroll mengambil potongannya.',
    items: [
      { name: 'Kasbon', desc: 'Daftar karyawan yang punya kasbon pada satu periode beserta nominal potongannya.' },
      { name: 'Ambil di payroll', desc: 'Nominal kasbon periode itu dibaca saat Simpan/Finalisasi di Gaji Karyawan.' },
      { name: 'Potongan di slip', desc: 'Kasbon tampil sebagai potongan pada slip gaji karyawan.' },
    ],
    steps: [
      { title: 'Pilih periode & buku', body: 'Buka menu Kasbon, pilih periode gaji dan work base yang bersangkutan.' },
      { title: 'Isi nominal', body: 'Ketik nominal kasbon karyawan yang bersangkutan; nol berarti tidak punya kasbon.' },
      { title: 'Ambil di payroll', body: 'Payroll memakai daftar itu saat Simpan/Finalisasi periode tersebut.' },
      { title: 'Periksa slip', body: 'Potongan kasbon ikut tampil di slip gaji dan rekap payroll.' },
    ],
  },
  {
    id: 'cuti',
    group: 'Operasional Harian',
    title: 'Cuti',
    heading: 'Saldo, pengajuan, dan rekap',
    lead: 'Saldo cuti dibentuk di awal periode, dipakai saat pengajuan disetujui, dan bisa dibatalkan bila rencana berubah.',
    items: [
      { name: 'Generate Cuti Tahunan', desc: 'Membentuk saldo cuti untuk periode berjalan.' },
      { name: 'Pengajuan Cuti', desc: 'Mencatat pengajuan cuti karyawan.' },
      { name: 'Pembatalan Cuti', desc: 'Membatalkan cuti yang sudah diajukan.' },
      { name: 'Saldo Cuti', desc: 'Sisa cuti tiap karyawan pada periode berjalan.' },
      { name: 'Rekap Cuti', desc: 'Rekapitulasi pemakaian cuti untuk pelaporan.' },
    ],
    steps: [
      { title: 'Bentuk saldo cuti', body: 'Jalankan Generate Cuti Tahunan di awal periode.' },
      { title: 'Proses pengajuan', body: 'Catat pengajuan lewat Pengajuan Cuti, lalu tinjau dampaknya ke jadwal.' },
      { title: 'Batalkan bila perlu', body: 'Gunakan Pembatalan Cuti supaya saldo dan jadwal kembali selaras.' },
      { title: 'Pantau sisa saldo', body: 'Periksa Saldo Cuti, dan pakai Rekap Cuti untuk kebutuhan laporan.' },
    ],
  },
  {
    id: 'payroll',
    group: 'Payroll',
    title: 'Payroll',
    heading: 'Dari perhitungan gaji sampai slip',
    lead: 'Payroll adalah langkah terakhir dalam satu periode. Pastikan kehadiran, kasbon, dan cuti periode tersebut sudah selesai diproses.',
    items: [
      { name: 'Gaji Karyawan', desc: 'Perhitungan gaji periode berjalan untuk seluruh karyawan.' },
      { name: 'Slip Gaji', desc: 'Menerbitkan slip gaji per karyawan, siap dicetak atau diunduh.' },
      { name: 'Perhitungan THR', desc: 'Perhitungan THR pada periode yang sesuai.' },
    ],
    steps: [
      { title: 'Pastikan kehadiran sudah final', body: 'Impor, sinkronkan, dan hitung lembur periode tersebut lebih dulu.' },
      { title: 'Periksa konfigurasi', body: 'Telusuri Data Master → Gaji & LTHR dan Penggajian bila ada komponen yang terasa janggal.' },
      { title: 'Proses gaji', body: 'Jalankan perhitungan di Payroll → Gaji Karyawan, lalu tinjau hasilnya per karyawan.' },
      { title: 'Terbitkan slip', body: 'Buka Slip Gaji untuk mencetak atau mengunduh dokumen.' },
    ],
    note: {
      title: 'Perubahan setelah payroll diproses.',
      body: 'Kalau ada koreksi kehadiran atau kasbon setelah gaji dihitung, proses ulang perhitungan periode tersebut supaya slip yang terbit sudah benar.',
    },
  },
  {
    id: 'bpjs',
    group: 'Payroll',
    title: 'BPJS & PPh 21',
    heading: 'Iuran dan pajak penghasilan',
    lead: 'Modul ini mencatat siapa yang terdaftar, berapa iuran yang menjadi beban karyawan maupun perusahaan, dan berapa pajak yang dipotong.',
    items: [
      { name: 'Keanggotaan', desc: 'Pendaftaran karyawan beserta nomor kepesertaan BPJS.' },
      { name: 'Iuran BPJS', desc: 'Perhitungan iuran per periode.' },
      { name: 'Konfigurasi BPJS', desc: 'Persentase dan batas upah yang dipakai saat menghitung iuran.' },
      { name: 'Pajak Karyawan', desc: 'Data pajak per karyawan, termasuk status dan tanggungan.' },
      { name: 'PPH 21 Bulanan', desc: 'Perhitungan pajak untuk periode bulanan.' },
      { name: 'PPh 21 Tahunan', desc: 'Rekapitulasi pajak dalam satu tahun berjalan.' },
    ],
    steps: [
      { title: 'Atur konfigurasi', body: 'Tentukan persentase, batas upah, dan tarif lebih dulu agar perhitungan konsisten.' },
      { title: 'Lengkapi keanggotaan dan data pajak', body: 'Pastikan nomor kepesertaan, status, dan tanggungan tiap karyawan sudah benar.' },
      { title: 'Jalankan perhitungan', body: 'Hitung iuran BPJS periode berjalan serta pajak bulanan, lalu telusuri hasilnya di laporan.' },
    ],
  },
  {
    id: 'laporan',
    group: 'Laporan & Pengaturan',
    title: 'Laporan',
    heading: 'Rekap yang siap diekspor',
    lead: 'Seluruh modul bermuara di sini. Pilih periode, tinjau angkanya, lalu ekspor untuk kebutuhan manajemen maupun audit.',
    items: [
      { name: 'Lembur & Uang Makan', desc: 'Rekap lembur beserta uang makan per periode.' },
      { name: 'Laporan Kehadiran', desc: 'Rekapitulasi kehadiran karyawan.' },
      { name: 'Laporan Payroll', desc: 'Rincian perhitungan gaji periode berjalan.' },
      { name: 'Laporan Pajak', desc: 'Rekap PPh 21 karyawan.' },
      { name: 'Laporan BPJS', desc: 'Rekap iuran BPJS per periode.' },
      { name: 'Rekap Gaji', desc: 'Ringkasan gaji untuk kebutuhan manajemen.' },
      { name: 'Rekap Kerja', desc: 'Ringkasan hari kerja karyawan.' },
      { name: 'Rekap PPH & Kompensasi', desc: 'Gabungan rekap pajak dan kompensasi.' },
    ],
    steps: [
      { title: 'Pilih periode', body: 'Tentukan rentang tanggal atau periode gaji yang ingin dilihat.' },
      { title: 'Tinjau angkanya', body: 'Bandingkan dengan periode sebelumnya untuk memastikan tidak ada selisih yang mencurigakan.' },
      { title: 'Ekspor', body: 'Unduh hasilnya untuk dilampirkan ke laporan manajemen atau pemeriksaan.' },
    ],
  },
  {
    id: 'pengaturan',
    group: 'Laporan & Pengaturan',
    title: 'Pengaturan',
    heading: 'Preferensi yang berlaku menyeluruh',
    lead: 'Menu Settings memuat preferensi aplikasi yang berlaku untuk semua pengguna, bukan hanya akun yang sedang masuk.',
    steps: [
      { title: 'Buka menu Settings', body: 'Menu ini hanya tampil untuk akun yang punya izin pengelolaan.' },
      { title: 'Ubah seperlunya', body: 'Setiap perubahan di sini berdampak ke seluruh pengguna, jadi ubah sesedikit mungkin.' },
      { title: 'Catat perubahannya', body: 'Perubahan penting sebaiknya dicatat karena ikut terekam di audit log.' },
    ],
    note: {
      title: 'Pengaturan per halaman.',
      body: 'Sebagian halaman menyimpan preferensi tampilannya sendiri — misalnya kolom yang ditampilkan dan jumlah baris per halaman.',
    },
  },
]

const activeGuideId = ref(GUIDE[0].id)

const activeGuide = computed(
  () => GUIDE.find((section) => section.id === activeGuideId.value) || GUIDE[0]
)

const guideNav = computed(() => {
  const groups = []
  GUIDE.forEach((section) => {
    let group = groups.find((item) => item.group === section.group)
    if (!group) {
      group = { group: section.group, sections: [] }
      groups.push(group)
    }
    group.sections.push(section)
  })
  return groups
})

const tocItems = computed(() => {
  const items = []
  if (activeGuide.value.steps?.length) items.push({ id: 'sec-langkah', label: 'Langkah' })
  if (activeGuide.value.items?.length) items.push({ id: 'sec-menu', label: 'Menu terkait' })
  if (activeGuide.value.note) items.push({ id: 'sec-catatan', label: 'Catatan' })
  return items
})

const contentEl = ref(null)
const helpBodyEl = ref(null)

function selectSection(id) {
  activeGuideId.value = id
  if (contentEl.value) contentEl.value.scrollTop = 0
}

function scrollToAnchor(id) {
  const target = document.getElementById(id)
  if (target) target.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
</script>

<template>
  <!--
    Landing page: topbar + hero + footer, seluruhnya pas satu layar penuh.
    Tidak ada layout dari app.js untuk route ini, jadi root-nya yang menyediakan
    tinggi layar (min-h-screen) dan pembagian flex-nya.
  -->
  <div class="min-h-screen flex flex-col bg-(--bg-main) text-(--text-main) selection:bg-(--primary) selection:text-white">
    <header class="shrink-0 border-b border-(--border-soft) bg-(--bg-card)">
      <div class="max-w-6xl mx-auto px-4 h-14 flex items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <BrandLogo size="md" glow />
          <div class="flex flex-col min-w-0 leading-none">
            <span class="text-sm font-extrabold tracking-tight text-(--text-main) truncate">{{ company.name }}</span>
            <span class="hidden sm:block text-xs font-medium text-(--text-muted) truncate mt-1">HRIS Enterprise</span>
          </div>
        </div>

        <nav class="hidden lg:flex items-center gap-1">
          <BaseButton variant="ghost" size="md" @click="openHelp('fitur')">Fitur</BaseButton>
          <BaseButton variant="ghost" size="md" @click="openHelp('petunjuk')">Petunjuk Penggunaan</BaseButton>
        </nav>

        <div class="flex items-center gap-2 shrink-0">
          <BaseButton
            variant="secondary"
            size="md"
            :title="isDark ? 'Mode terang' : 'Mode gelap'"
            :aria-label="isDark ? 'Ganti ke mode terang' : 'Ganti ke mode gelap'"
            @click="toggle"
          >
            <i :class="isDark ? 'bx bx-sun' : 'bx bx-moon'" class="text-lg"></i>
          </BaseButton>
          <RouterLink to="/login" class="ui-btn ui-btn-md ui-btn-primary">
            Masuk Dashboard
            <i class="bx bx-right-arrow-alt text-lg"></i>
          </RouterLink>
        </div>
      </div>
    </header>

    <main class="flex-1 flex items-center">
      <div class="w-full max-w-6xl mx-auto px-4 py-6 grid lg:grid-cols-[1.05fr_0.95fr] gap-6 items-center">
        <!-- Kiri -->
        <div class="space-y-4">
          <span class="inline-flex items-center gap-2 h-7 px-3 rounded-full bg-(--primary)/10 border border-(--primary)/15 text-xs font-semibold text-(--primary)">
            <span class="w-2 h-2 rounded-full bg-(--primary)"></span>
            Kehadiran • Payroll • Kasbon • Cuti
          </span>

          <h1 class="text-4xl lg:text-5xl font-extrabold tracking-tight leading-[1.05] text-(--text-main)">
            Kelola SDM<br />
            <span class="text-(--primary)">lebih tertib,</span><br />
            gaji lebih akurat.
          </h1>

          <p class="text-sm leading-6 text-(--text-muted) max-w-xl">
            Sistem kepegawaian dan penggajian untuk
            <b class="font-semibold text-(--text-main)">{{ company.name }}</b> — absensi, jadwal shift, kasbon,
            cuti, dan payroll dalam satu alur yang rapi serta siap diaudit.
          </p>

          <div class="flex flex-wrap gap-3">
            <RouterLink to="/login" class="ui-btn ui-btn-hero ui-btn-primary">
              Masuk ke Dashboard
              <i class="bx bx-right-arrow-alt text-xl"></i>
            </RouterLink>
            <BaseButton variant="secondary" size="hero" @click="openHelp('fitur')">
              <i class="bx bx-grid-alt text-lg"></i>
              Lihat fitur
            </BaseButton>
          </div>

          <div class="grid grid-cols-3 gap-3 max-w-xl">
            <div class="ui-card">
              <p class="text-xs font-semibold uppercase tracking-widest text-(--text-soft)">Modul</p>
              <p class="text-xl font-extrabold tracking-tight text-(--text-main)">12</p>
              <p class="text-xs text-(--text-muted)">satu alur kerja</p>
            </div>
            <div class="ui-card">
              <p class="text-xs font-semibold uppercase tracking-widest text-(--text-soft)">Peran</p>
              <p class="text-xl font-extrabold tracking-tight text-(--text-main)">Admin</p>
              <p class="text-xs text-(--text-muted)">dan Supervisor</p>
            </div>
            <div class="ui-card">
              <p class="text-xs font-semibold uppercase tracking-widest text-(--text-soft)">Keluaran</p>
              <p class="text-xl font-extrabold tracking-tight text-(--text-main)">Slip</p>
              <p class="text-xs text-(--text-muted)">siap cetak &amp; ekspor</p>
            </div>
          </div>
        </div>

        <!-- Kanan: mockup aplikasi -->
        <div class="relative hidden lg:block">
          <div class="absolute -inset-6 bg-(--primary-glow) blur-[60px] rounded-md pointer-events-none"></div>

          <div class="relative ui-card ui-card-flush shadow-2xl">
            <div class="h-10 flex items-center justify-between px-3 border-b border-(--border-soft) bg-(--bg-elevated)">
              <div class="flex items-center gap-2">
                <span class="w-2.5 h-2.5 rounded-full bg-(--danger)"></span>
                <span class="w-2.5 h-2.5 rounded-full bg-(--warning)"></span>
                <span class="w-2.5 h-2.5 rounded-full bg-(--success)"></span>
              </div>
              <span class="text-xs text-(--text-soft)">admin • payroll • periode berjalan</span>
              <span class="flex items-center gap-2 text-xs text-(--text-muted)">
                <span class="w-2 h-2 rounded-full bg-(--success)"></span> Tersinkron
              </span>
            </div>

            <div class="grid grid-cols-[130px_1fr] min-h-[360px]">
              <!-- sidebar mock -->
              <div class="border-r border-(--border-soft) p-3 space-y-3">
                <div class="h-5 bg-(--bg-elevated) rounded-md w-20"></div>
                <div class="space-y-1">
                  <div class="h-8 rounded-md bg-(--primary) text-white flex items-center px-3 text-xs font-semibold">
                    <i class="bx bx-grid-alt mr-2"></i> Dashboard
                  </div>
                  <div class="h-8 rounded-md flex items-center px-3 text-xs font-medium text-(--text-muted)">
                    <i class="bx bx-calendar-check mr-2"></i> Kehadiran
                  </div>
                  <div class="h-8 rounded-md flex items-center px-3 text-xs font-medium text-(--text-muted)">
                    <i class="bx bx-time-five mr-2"></i> Jadwal
                  </div>
                  <div class="h-8 rounded-md flex items-center px-3 text-xs font-medium text-(--text-muted)">
                    <i class="bx bx-calculator mr-2"></i> Payroll
                  </div>
                  <div class="h-8 rounded-md flex items-center px-3 text-xs font-medium text-(--text-muted)">
                    <i class="bx bx-credit-card mr-2"></i> Kasbon
                  </div>
                  <div class="h-8 rounded-md flex items-center px-3 text-xs font-medium text-(--text-muted)">
                    <i class="bx bx-bar-chart-alt-2 mr-2"></i> Laporan
                  </div>
                </div>
                <div class="rounded-md bg-(--primary)/10 border border-(--primary)/15 p-3">
                  <p class="text-xs font-bold text-(--primary)">Penutupan payroll</p>
                  <p class="text-xs leading-4 text-(--text-muted) mt-1">Konfirmasi lembur &amp; potongan kasbon.</p>
                  <div class="mt-2 h-1.5 bg-(--bg-card) border border-(--border-soft) rounded-full overflow-hidden">
                    <div class="h-full w-[72%] bg-(--primary) rounded-full"></div>
                  </div>
                </div>
              </div>

              <!-- isi mock -->
              <div class="p-3 space-y-3 bg-(--bg-elevated)">
                <div class="grid grid-cols-3 gap-3">
                  <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
                    <p class="text-xs font-semibold uppercase tracking-widest text-(--text-soft)">Gaji Kotor</p>
                    <p class="text-sm font-extrabold text-(--text-main) mt-1">Rp 842,4 jt</p>
                    <p class="text-xs font-medium text-(--success)">Naik 4,2%</p>
                  </div>
                  <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-3">
                    <p class="text-xs font-semibold uppercase tracking-widest text-(--text-soft)">Kasbon</p>
                    <p class="text-sm font-extrabold text-(--text-main) mt-1">Rp 38,2 jt</p>
                    <p class="text-xs font-medium text-(--warning)">42 karyawan</p>
                  </div>
                  <div class="bg-(--primary) rounded-md p-3 text-white">
                    <p class="text-xs font-semibold uppercase tracking-widest text-white/70">Siap Transfer</p>
                    <p class="text-sm font-extrabold mt-1">Rp 804,2 jt</p>
                    <p class="text-xs text-white/80">1 klik ekspor</p>
                  </div>
                </div>

                <div class="bg-(--bg-card) border border-(--border-soft) rounded-md overflow-hidden">
                  <div class="h-9 flex items-center justify-between px-3 border-b border-(--border-soft)">
                    <span class="text-xs font-semibold text-(--text-main)">Rekap Payroll</span>
                    <span class="h-6 px-2 inline-flex items-center rounded-md bg-(--bg-elevated) border border-(--border-soft) text-xs font-medium text-(--text-muted)">
                      Ekspor Excel <i class="bx bx-chevron-down ml-1"></i>
                    </span>
                  </div>
                  <div class="divide-y divide-(--border-soft)">
                    <div class="grid grid-cols-[1fr_60px_60px_70px] gap-2 px-3 h-8 items-center text-xs font-medium text-(--text-soft) bg-(--bg-elevated)">
                      <span>Nama</span><span class="text-right">Hadir</span><span class="text-right">Lembur</span><span class="text-right">Status</span>
                    </div>
                    <div class="grid grid-cols-[1fr_60px_60px_70px] gap-2 px-3 h-9 items-center text-xs">
                      <span class="font-medium text-(--text-main) flex items-center gap-2">
                        <span class="w-6 h-6 rounded-md bg-(--bg-elevated) border border-(--border-soft) grid place-items-center text-xs font-bold">AS</span>Ahmad S.
                      </span>
                      <span class="text-right text-(--text-muted)">22/22</span>
                      <span class="text-right text-(--text-muted)">6j</span>
                      <span class="text-right"><Badge variant="success">OK</Badge></span>
                    </div>
                    <div class="grid grid-cols-[1fr_60px_60px_70px] gap-2 px-3 h-9 items-center text-xs">
                      <span class="font-medium text-(--text-main) flex items-center gap-2">
                        <span class="w-6 h-6 rounded-md bg-(--bg-elevated) border border-(--border-soft) grid place-items-center text-xs font-bold">DL</span>Dewi L.
                      </span>
                      <span class="text-right text-(--text-muted)">21/22</span>
                      <span class="text-right text-(--text-muted)">2j</span>
                      <span class="text-right"><Badge variant="warning">Tinjau</Badge></span>
                    </div>
                    <div class="grid grid-cols-[1fr_60px_60px_70px] gap-2 px-3 h-9 items-center text-xs">
                      <span class="font-medium text-(--text-main) flex items-center gap-2">
                        <span class="w-6 h-6 rounded-md bg-(--bg-elevated) border border-(--border-soft) grid place-items-center text-xs font-bold">BR</span>Budi R.
                      </span>
                      <span class="text-right text-(--text-muted)">22/22</span>
                      <span class="text-right text-(--text-muted)">9j</span>
                      <span class="text-right"><Badge variant="success">OK</Badge></span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="absolute -bottom-4 -left-4 hidden xl:flex items-center gap-3 ui-card shadow-xl">
            <span class="w-9 h-9 rounded-md bg-(--success)/10 border border-(--success)/15 grid place-items-center text-(--success)">
              <i class="bx bx-check text-xl"></i>
            </span>
            <div>
              <p class="text-xs font-bold text-(--text-main)">Kehadiran tersinkron</p>
              <p class="text-xs text-(--text-muted)">Log periode ini sudah masuk</p>
            </div>
          </div>
        </div>
      </div>
    </main>

    <footer class="shrink-0 border-t border-(--border-soft) bg-(--bg-card)">
      <div class="max-w-6xl mx-auto px-4 py-3 flex flex-col md:flex-row items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <BrandLogo size="sm" />
          <p class="text-xs text-(--text-muted) truncate">
            &copy; {{ new Date().getFullYear() }} {{ company.name }}. Seluruh hak cipta dilindungi.
          </p>
        </div>

        <nav class="flex flex-wrap items-center justify-center gap-1">
          <BaseButton variant="ghost" size="sm" @click="openHelp('fitur')">Fitur</BaseButton>
          <BaseButton variant="ghost" size="sm" @click="openHelp('petunjuk')">Petunjuk Penggunaan</BaseButton>
          <BaseButton variant="ghost" size="sm" @click="showPrivacy = true">Kebijakan Privasi</BaseButton>
          <BaseButton variant="ghost" size="sm" @click="showTerms = true">Syarat &amp; Ketentuan</BaseButton>
        </nav>
      </div>
    </footer>

    <!-- ══ MODAL LAYAR PENUH: Fitur / Petunjuk Penggunaan ══════════════ -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-200 ease-out"
        enter-from-class="opacity-0"
        enter-to-class="opacity-100"
        leave-active-class="transition duration-150 ease-in"
        leave-from-class="opacity-100"
        leave-to-class="opacity-0"
      >
        <div
          v-if="helpMode"
          class="fixed inset-0 z-50 flex flex-col bg-(--bg-main) text-(--text-main)"
          role="dialog"
          aria-modal="true"
          :aria-label="helpTitle"
        >
          <!-- Topbar modal -->
          <header class="shrink-0 border-b border-(--border-soft) bg-(--bg-card)">
            <div class="px-4 h-14 flex items-center justify-between gap-3">
              <div class="flex items-center gap-3 min-w-0">
                <span class="w-9 h-9 rounded-md bg-(--primary)/10 border border-(--primary)/15 grid place-items-center text-(--primary) shrink-0">
                  <i :class="helpMode === 'fitur' ? 'bx bx-grid-alt' : 'bx bx-book-open'" class="text-lg"></i>
                </span>
                <div class="min-w-0">
                  <p class="text-xs font-semibold uppercase tracking-widest text-(--text-muted)">Panduan</p>
                  <h2 class="text-sm font-bold text-(--text-main) truncate">{{ helpTitle }}</h2>
                </div>
              </div>

              <div class="flex items-center gap-2 shrink-0">
                <BaseButton
                  v-if="helpMode === 'fitur'"
                  variant="secondary"
                  size="md"
                  @click="openHelp('petunjuk')"
                >
                  <i class="bx bx-book-open"></i>
                  Petunjuk Penggunaan
                </BaseButton>
                <BaseButton
                  v-else
                  variant="secondary"
                  size="md"
                  @click="openHelp('fitur')"
                >
                  <i class="bx bx-grid-alt"></i>
                  Lihat Fitur
                </BaseButton>
                <button type="button" class="ui-row-action" title="Tutup" @click="closeHelp">
                  <i class="bx bx-x text-xl"></i>
                </button>
              </div>
            </div>
          </header>

          <!-- ── Isi: Fitur ─────────────────────────────────────────── -->
          <div v-if="helpMode === 'fitur'" ref="helpBodyEl" class="flex-1 overflow-y-auto">
            <div class="max-w-6xl mx-auto px-4 py-6 space-y-4">
              <div class="space-y-2">
                <h1 class="text-2xl font-extrabold tracking-tight text-(--text-main)">
                  Yang bisa dikerjakan di dalam aplikasi
                </h1>
                <p class="text-sm leading-6 text-(--text-muted) max-w-3xl">
                  Seluruh modul di bawah ini berjalan dalam satu alur — data yang diisi di satu halaman langsung
                  dipakai halaman berikutnya, dari absensi sampai slip gaji.
                </p>
              </div>

              <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <div v-for="feature in FEATURES" :key="feature.title" class="ui-card space-y-3">
                  <span class="w-9 h-9 rounded-md bg-(--primary)/10 border border-(--primary)/15 grid place-items-center text-(--primary)">
                    <i :class="feature.icon" class="text-lg"></i>
                  </span>
                  <div class="space-y-1">
                    <h3 class="text-sm font-bold text-(--text-main)">{{ feature.title }}</h3>
                    <p class="text-sm leading-6 text-(--text-muted)">{{ feature.desc }}</p>
                  </div>
                  <div class="flex flex-wrap gap-2">
                    <Badge v-for="tag in feature.tags" :key="tag" variant="neutral">{{ tag }}</Badge>
                  </div>
                </div>
              </div>

              <div class="ui-card flex flex-col md:flex-row md:items-center justify-between gap-4">
                <div class="space-y-1">
                  <h2 class="text-sm font-bold text-(--text-main)">Baru pertama kali memakai?</h2>
                  <p class="text-sm leading-6 text-(--text-muted) max-w-2xl">
                    Petunjuk penggunaan memuat urutan langkahnya — dari menyiapkan data acuan sampai menerbitkan
                    slip gaji.
                  </p>
                </div>
                <div class="flex flex-wrap gap-3 shrink-0">
                  <BaseButton variant="secondary" size="md" @click="openHelp('petunjuk')">
                    <i class="bx bx-book-open"></i>
                    Buka petunjuk
                  </BaseButton>
                  <RouterLink to="/login" class="ui-btn ui-btn-md ui-btn-primary">
                    Masuk Dashboard
                    <i class="bx bx-right-arrow-alt text-lg"></i>
                  </RouterLink>
                </div>
              </div>
            </div>
          </div>

          <!-- ── Isi: Petunjuk Penggunaan (tata letak dokumentasi) ──── -->
          <div v-else class="flex-1 min-h-0 flex">
            <!-- Sidebar kiri -->
            <aside class="hidden md:block w-60 shrink-0 border-r border-(--border-soft) bg-(--bg-card) overflow-y-auto">
              <nav class="p-4 space-y-4">
                <div v-for="group in guideNav" :key="group.group" class="space-y-2">
                  <p class="text-xs font-semibold uppercase tracking-widest text-(--text-muted)">{{ group.group }}</p>
                  <ul class="space-y-1">
                    <li v-for="section in group.sections" :key="section.id">
                      <button
                        type="button"
                        class="w-full h-9 px-3 rounded-md flex items-center text-sm text-left transition-colors"
                        :class="
                          section.id === activeGuideId
                            ? 'bg-(--primary)/10 text-(--primary) font-semibold'
                            : 'text-(--text-muted) hover:bg-(--bg-elevated) hover:text-(--text-main)'
                        "
                        @click="selectSection(section.id)"
                      >
                        {{ section.title }}
                      </button>
                    </li>
                  </ul>
                </div>
              </nav>
            </aside>

            <!-- Isi dokumen (div, bukan main — landmark main sudah dipakai hero) -->
            <div ref="contentEl" class="flex-1 overflow-y-auto">
              <!-- Navigasi bagian untuk layar kecil (sidebar disembunyikan) -->
              <div class="md:hidden border-b border-(--border-soft) bg-(--bg-card) px-4 py-2 flex gap-2 overflow-x-auto">
                <button
                  v-for="section in GUIDE"
                  :key="section.id"
                  type="button"
                  class="ui-btn ui-btn-sm shrink-0"
                  :class="section.id === activeGuideId ? 'ui-btn-primary' : 'ui-btn-secondary'"
                  @click="selectSection(section.id)"
                >
                  {{ section.title }}
                </button>
              </div>

              <article class="max-w-3xl mx-auto px-4 py-6 space-y-4">
                <!-- Breadcrumb bernomor, seperti dokumentasi -->
                <nav class="flex flex-wrap items-center gap-2 text-xs text-(--text-muted)">
                  <span>1. Panduan Penggunaan</span>
                  <i class="bx bx-chevron-right"></i>
                  <span>2. {{ activeGuide.group }}</span>
                  <i class="bx bx-chevron-right"></i>
                  <span class="font-semibold text-(--text-main)">{{ activeGuide.title }}</span>
                </nav>

                <header class="space-y-2">
                  <h1 class="text-3xl font-extrabold tracking-tight text-(--text-main)">{{ activeGuide.title }}</h1>
                  <p class="text-sm leading-6 text-(--text-muted)">{{ activeGuide.lead }}</p>
                </header>

                <section class="space-y-4">
                  <h2 class="text-xl font-bold text-(--text-main) border-b border-(--border-soft) pb-2">
                    {{ activeGuide.group }}
                  </h2>
                  <h3 class="text-base font-semibold text-(--text-main)">{{ activeGuide.heading }}</h3>

                  <ol v-if="activeGuide.steps?.length" id="sec-langkah" class="space-y-4">
                    <li v-for="(step, index) in activeGuide.steps" :key="step.title" class="flex gap-4">
                      <span class="text-xs font-bold text-(--primary) pt-1 w-6 shrink-0">
                        {{ String(index + 1).padStart(2, '0') }}
                      </span>
                      <div class="min-w-0 space-y-1">
                        <h4 class="text-sm font-semibold text-(--text-main)">{{ step.title }}</h4>
                        <p class="text-sm leading-6 text-(--text-muted)">{{ step.body }}</p>
                      </div>
                    </li>
                  </ol>
                </section>

                <section v-if="activeGuide.items?.length" id="sec-menu" class="space-y-4">
                  <h3 class="text-base font-semibold text-(--text-main)">Menu terkait</h3>
                  <dl class="ui-card ui-card-flush divide-y divide-(--border-soft)">
                    <div v-for="item in activeGuide.items" :key="item.name" class="px-4 py-3 space-y-1">
                      <dt class="text-sm font-semibold text-(--text-main)">{{ item.name }}</dt>
                      <dd class="text-sm leading-6 text-(--text-muted)">{{ item.desc }}</dd>
                    </div>
                  </dl>
                </section>

                <section v-if="activeGuide.note" id="sec-catatan" class="ui-card">
                  <p class="text-sm leading-6 text-(--text-muted)">
                    <b class="font-semibold text-(--text-main)">{{ activeGuide.note.title }}</b>
                    {{ activeGuide.note.body }}
                  </p>
                </section>

                <!-- Navigasi antar bagian di bawah artikel -->
                <nav class="flex items-center justify-between gap-4 border-t border-(--border-soft) pt-4">
                  <BaseButton
                    v-if="GUIDE.findIndex((s) => s.id === activeGuideId) > 0"
                    variant="secondary"
                    size="md"
                    @click="selectSection(GUIDE[GUIDE.findIndex((s) => s.id === activeGuideId) - 1].id)"
                  >
                    <i class="bx bx-left-arrow-alt"></i>
                    {{ GUIDE[GUIDE.findIndex((s) => s.id === activeGuideId) - 1].title }}
                  </BaseButton>
                  <span v-else></span>

                  <BaseButton
                    v-if="GUIDE.findIndex((s) => s.id === activeGuideId) < GUIDE.length - 1"
                    variant="secondary"
                    size="md"
                    class="ml-auto"
                    @click="selectSection(GUIDE[GUIDE.findIndex((s) => s.id === activeGuideId) + 1].id)"
                  >
                    {{ GUIDE[GUIDE.findIndex((s) => s.id === activeGuideId) + 1].title }}
                    <i class="bx bx-right-arrow-alt"></i>
                  </BaseButton>
                </nav>
              </article>
            </div>

            <!-- Daftar isi kanan -->
            <aside class="hidden xl:block w-56 shrink-0 border-l border-(--border-soft) overflow-y-auto">
              <div class="p-4 space-y-3">
                <p class="text-xs font-semibold uppercase tracking-widest text-(--text-muted)">Di halaman ini</p>
                <ul class="space-y-2">
                  <li v-for="item in tocItems" :key="item.id">
                    <button
                      type="button"
                      class="text-sm text-left text-(--text-muted) hover:text-(--primary) transition-colors"
                      @click="scrollToAnchor(item.id)"
                    >
                      {{ item.label }}
                    </button>
                  </li>
                </ul>
              </div>
            </aside>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- ══ MODAL LEGAL ═════════════════════════════════════════════════ -->
    <BaseModal :show="showPrivacy" title="Kebijakan Privasi" size="lg" @close="showPrivacy = false">
      <div class="space-y-4 text-sm leading-6 text-(--text-muted)">
        <p>
          Kami di {{ company.name }} sangat menghargai privasi data Anda. Kebijakan ini menjelaskan bagaimana kami
          mengumpulkan, menggunakan, dan melindungi informasi pribadi Anda.
        </p>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">1. Pengumpulan Data</h3>
          <p>
            Kami mengumpulkan data yang diperlukan untuk operasional payroll, termasuk namun tidak terbatas pada nama,
            jabatan, gaji, dan data kehadiran.
          </p>
        </div>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">2. Penggunaan Data</h3>
          <p>
            Data digunakan semata-mata untuk perhitungan gaji, pelaporan pajak, dan manajemen sumber daya manusia di
            lingkungan internal perusahaan.
          </p>
        </div>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">3. Keamanan</h3>
          <p>Kami menggunakan standar enkripsi terkini untuk memastikan data Anda aman dari akses yang tidak sah.</p>
        </div>
      </div>
    </BaseModal>

    <BaseModal :show="showTerms" title="Syarat & Ketentuan Penggunaan" size="lg" @close="showTerms = false">
      <div class="space-y-4 text-sm leading-6 text-(--text-muted)">
        <p>
          Selamat datang di sistem {{ company.name }}. Dengan menggunakan aplikasi ini, Anda setuju untuk mematuhi
          syarat berikut:
        </p>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">1. Hak Akses</h3>
          <p>Akses ke sistem ini hanya diberikan kepada karyawan resmi perusahaan.</p>
        </div>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">2. Tanggung Jawab Akun</h3>
          <p>
            Anda bertanggung jawab penuh untuk menjaga kerahasiaan password dan aktivitas yang terjadi melalui akun
            Anda.
          </p>
        </div>
        <div class="space-y-2">
          <h3 class="font-semibold text-(--text-main)">3. Penyalahgunaan</h3>
          <p>
            Setiap bentuk manipulasi data kehadiran atau gaji akan dikenakan sanksi sesuai dengan peraturan perusahaan
            yang berlaku.
          </p>
        </div>
      </div>
    </BaseModal>
  </div>
</template>
