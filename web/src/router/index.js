import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../Stores/auth'

const Index = () => import('../Pages/Index.vue')
const Login = () => import('../Pages/Auth/Login.vue')

const AdminDashboard = () => import('../Pages/Admin/Dashboard.vue')
const CompanyProfile = () => import('../Pages/Admin/Company/Profile.vue')
const AdminsIndex = () => import('../Pages/Admin/Organization/Admins/Index.vue')
const DepartmentsIndex = () => import('../Pages/Admin/Organization/Departments/Index.vue')
const PositionsIndex = () => import('../Pages/Admin/Organization/Positions/Index.vue')
const SalaryGradesIndex = () => import('../Pages/Admin/Organization/SalaryGrades/Index.vue')
const WorkBasesIndex = () => import('../Pages/Admin/Organization/WorkBases/Index.vue')
const EmployeesIndex = () => import('../Pages/Admin/Employees/Karyawan/Index.vue')
const EmployeeTitipanIndex = () => import('../Pages/Admin/Employees/KaryawanTitipan/Index.vue')
const EmployeeExtraIndex = () => import('../Pages/Admin/Employees/KaryawanExtra/Index.vue')
const EmployeeGroupingIndex = () => import('../Pages/Admin/Employees/Grouping/Index.vue')
const WorkingGroupIndex = () => import('../Pages/Admin/Employees/KelompokKerja/Index.vue')
const EmployeeOrderingIndex = () => import('../Pages/Admin/Employees/Ordering/Index.vue')
const EmployeeImport = () => import('../Pages/Admin/Employees/Import.vue')
const EmployeeContractsIndex = () => import('../Pages/Admin/Employees/Contracts/Index.vue')
const EmployeeManagementIndex = () => import('../Pages/Admin/Employees/PengelolaanKaryawan/Index.vue')
const EmployeeContractsImport = () => import('../Pages/Admin/Employees/Contracts/Import.vue')
const EmployeeShow = () => import('../Pages/Admin/Employees/Karyawan/Show.vue')
const EmployeeCreate = () => import('../Pages/Admin/Employees/Karyawan/Create.vue')
const EmployeeEdit = () => import('../Pages/Admin/Employees/Karyawan/Edit.vue')
const SalariesIndex = () => import('../Pages/Admin/Employees/Salaries/Index.vue')
const SalaryComponentsIndex = () => import('../Pages/Admin/Employees/SalaryComponents/Index.vue')
const PositionHistoriesIndex = () => import('../Pages/Admin/Employees/PositionHistories/Index.vue')
const FamiliesIndex = () => import('../Pages/Admin/Employees/Families/Index.vue')
const DocumentsIndex = () => import('../Pages/Admin/Employees/Documents/Index.vue')
const TerminationsIndex = () => import('../Pages/Admin/Employees/Terminations/Index.vue')
const AttendanceRecap = () => import('../Pages/Admin/Attendance/Recap/Index.vue')
const LogImport = () => import('../Pages/Admin/Attendance/LogImport.vue')
const RosterIndex = () => import('../Pages/Admin/Schedule/Roster/Index.vue')
const SyncKehadiran = () => import('../Pages/Admin/Attendance/SyncKehadiran.vue')
const AttendanceAudit = () => import('../Pages/Admin/Attendance/Audit/Index.vue')
const ManualSync = () => import('../Pages/Admin/Attendance/ManualSync.vue')
const OvertimeIndex = () => import('../Pages/Admin/Attendance/Overtime/Index.vue')
const OvertimeCalculationIndex = () => import('../Pages/Admin/Attendance/OvertimeCalculation/Index.vue')
const OvertimeCalculationDetail = () => import('../Pages/Admin/Attendance/OvertimeCalculation/Detail.vue')
const HitungLemburDanUmIndex = () => import('../Pages/Admin/Attendance/HitungLemburDanUm/Index.vue')
const HitungLemburDanUmDetail = () => import('../Pages/Admin/Attendance/HitungLemburDanUm/Detail.vue')
const ConsecutiveIndex = () => import('../Pages/Admin/Attendance/Consecutive/Index.vue')
const LeaveSettings = () => import('../Pages/Admin/Leave/Settings.vue')
// New separate leave pages
const LeaveGenerate = () => import('../Pages/Admin/Leave/Generate.vue')
const LeaveRequests = () => import('../Pages/Admin/Leave/Requests.vue')
const LeaveCancellations = () => import('../Pages/Admin/Leave/Cancellations.vue')
const LeaveBalances = () => import('../Pages/Admin/Leave/Balances.vue')
const LeaveRecap = () => import('../Pages/Admin/Leave/Recap.vue')
const LeaveCalendar = () => import('../Pages/Admin/Leave/Calendar.vue')
const LeaveLedger = () => import('../Pages/Admin/Leave/Ledger.vue')
const PayrollPeriodsIndex = () => import('../Pages/Admin/Payroll/Periods/Index.vue')
const PayrollPeriodsCrud = () => import('../Pages/Admin/Payroll/Periods/Crud.vue')
const PayrollPeriodDetail = () => import('../Pages/Admin/Payroll/Periods/Detail.vue')
const PayrollGajiKaryawan = () => import('../Pages/Admin/Payroll/GajiKaryawan/Index.vue')
const SalaryRecordsIndex = () => import('../Pages/Admin/Employees/GajiKaryawan/Index.vue')
const SalaryRecordsDetail = () => import('../Pages/Admin/Employees/GajiKaryawan/Detail.vue')
const SalaryRecordsImport = () => import('../Pages/Admin/Employees/GajiKaryawan/Import.vue')
const PayrollConfigsIndex = () => import('../Pages/Admin/Payroll/Configs/Index.vue')
const PayrollSlipIndex = () => import('../Pages/Admin/Payroll/Slip/Index.vue')
const PayrollThr = () => import('../Pages/Admin/Payroll/Thr.vue')
const BpjsKeanggotaanIndex = () => import('../Pages/Admin/Payroll/Bpjs/Keanggotaan/Index.vue')
const BpjsIuranIndex = () => import('../Pages/Admin/Payroll/Bpjs/Iuran/Index.vue')
const BpjsKonfigurasiIndex = () => import('../Pages/Admin/Payroll/Bpjs/Konfigurasi/Index.vue')
const WorkPatternsIndex = () => import('../Pages/Admin/Schedule/WorkPatterns/Index.vue')
const WorkPatternAssignments = () => import('../Pages/Admin/Schedule/WorkPatterns/Assignments.vue')
const WorkPatternGroups = () => import('../Pages/Admin/Schedule/WorkPatterns/Groups.vue')
const WorkPatternsDetails = () => import('../Pages/Admin/Schedule/WorkPatterns/Details.vue')
const ShiftsIndex = () => import('../Pages/Admin/Schedule/Shifts/Index.vue')
const CalendarsIndex = () => import('../Pages/Admin/Schedule/Calendars/Index.vue')
const CalendarsShow = () => import('../Pages/Admin/Schedule/Calendars/Show.vue')
const ScheduleRoster = () => import('../Pages/Admin/Schedule/Roster/Index.vue')
const RosterGenerate = () => import('../Pages/Admin/Schedule/Roster/Generate.vue')
const RosterImport = () => import('../Pages/Admin/Schedule/Roster/Import.vue')
const StatistikIndex = () => import('../Pages/Admin/Statistik/Index.vue')
const ReportsIndex = () => import('../Pages/Admin/Reports/Index.vue')
// Kasbon — satu halaman: daftar karyawan yang punya kasbon per periode.
// Model pengajuan/persetujuan/pelunasan sudah dibuang (21 Nov 2026).
const KasbonIndex = () => import('../Pages/Admin/Kasbon/Index.vue')
const UangMakanReport = () => import('../Pages/Admin/Reports/UangMakan/Index.vue')
const LaporanLemburIndex = () => import('../Pages/Admin/Reports/Lembur/Index.vue')
const LaporanLemburUangMakan = () => import('../Pages/Admin/Reports/LemburUangMakan/Index.vue')
const LaporanKehadiranIndex = () => import('../Pages/Admin/Reports/Kehadiran/Index.vue')
const LaporanPayrollIndex = () => import('../Pages/Admin/Reports/Payroll/Index.vue')
const LaporanBpjsIndex = () => import('../Pages/Admin/Reports/Bpjs/Index.vue')
const RekapUangMakanIndex = () => import('../Pages/Admin/Reports/RekapUangMakan/Index.vue')
const RekapGajiIndex = () => import('../Pages/Admin/Reports/RekapGaji/Index.vue')
const RekapKerjaIndex = () => import('../Pages/Admin/Reports/RekapKerja/Index.vue')
const LaporanCutiIndex = () => import('../Pages/Admin/Reports/Cuti/Index.vue')
const RekapPphKompensasiIndex = () => import('../Pages/Admin/Reports/RekapPphKompensasi/Index.vue')
const KonstantaIndex = () => import('../Pages/Admin/Master/Konstanta/Index.vue')
const KonstantaSistemIndex = () => import('../Pages/Admin/Master/KonstantaSistem/Index.vue')
const SettingsIndex = () => import('../Pages/Admin/Settings/Index.vue')
const FileManagerIndex = () => import('../Pages/Admin/FileManager/Index.vue')
const NotificationsIndex = () => import('../Pages/Admin/Notifications/Index.vue')
const PphPajakKaryawanIndex = () => import('../Pages/Admin/Pph/PajakKaryawan/Index.vue')
const PphLaporanTahunanIndex = () => import('../Pages/Admin/Pph/LaporanTahunan/Index.vue')
const PphKonfigurasiIndex = () => import('../Pages/Admin/Pph/Konfigurasi/Index.vue')
const NonEmployeeDataIndex = () => import('../Pages/Admin/NonEmployee/Data/Index.vue')
const NonEmployeePphIndex = () => import('../Pages/Admin/NonEmployee/Pph/Index.vue')
const NonEmployeeLaporanIndex = () => import('../Pages/Admin/NonEmployee/Laporan/Index.vue')

const SupervisorDashboard = () => import('../Pages/Supervisor/Dashboard.vue')
const SupervisorAttendance = () => import('../Pages/Supervisor/Attendance/Index.vue')
const SupervisorAttendanceImport = () => import('../Pages/Supervisor/Attendance/Import.vue')
const SupervisorAttendanceAutologShow = () => import('../Pages/Supervisor/Attendance/Autolog/Show.vue')
const SupervisorAttendanceSync = () => import('../Pages/Supervisor/Attendance/SyncKehadiran.vue')
const SupervisorAttendanceOvertime = () => import('../Pages/Supervisor/Attendance/Overtime/Index.vue')
const SupervisorAttendanceRecap = () => import('../Pages/Supervisor/Attendance/Recap.vue')
const SupervisorAttendanceSnapshot = () => import('../Pages/Supervisor/Attendance/Snapshot.vue')
const SupervisorRoster = () => import('../Pages/Supervisor/Attendance/Roster/Index.vue')
const SupervisorPayroll = () => import('../Pages/Supervisor/Payroll/Index.vue')
const SupervisorPayrollSlip = () => import('../Pages/Supervisor/Payroll/Slip.vue')
const SupervisorLeaveGenerate = () => import('../Pages/Supervisor/Leave/Generate.vue')
const SupervisorLeaveRequests = () => import('../Pages/Supervisor/Leave/Requests.vue')
const SupervisorLeaveCancellations = () => import('../Pages/Supervisor/Leave/Cancellations.vue')
const SupervisorLeaveBalances = () => import('../Pages/Supervisor/Leave/Balances.vue')
const SupervisorLeaveRecap = () => import('../Pages/Supervisor/Leave/Recap.vue')
const SupervisorEmployee = () => import('../Pages/Supervisor/Employee/Index.vue')
const SupervisorReports = () => import('../Pages/Supervisor/Reports/Index.vue')
const SupervisorThr = () => import('../Pages/Supervisor/Payroll/Thr.vue')
const SupervisorScheduleWorkPatterns = () => import('../Pages/Supervisor/Schedule/WorkPatterns/Index.vue')
const SupervisorScheduleWorkPatternsDetails = () => import('../Pages/Supervisor/Schedule/WorkPatterns/Details.vue')
const SupervisorScheduleShifts = () => import('../Pages/Supervisor/Schedule/Shifts/Index.vue')
const SupervisorScheduleRosterIndex = () => import('../Pages/Supervisor/Schedule/Roster/Index.vue')
const SupervisorScheduleRosterGenerate = () => import('../Pages/Supervisor/Schedule/Roster/Generate.vue')
const SupervisorScheduleRosterImport = () => import('../Pages/Supervisor/Schedule/Roster/Import.vue')

const routes = [
  {
    path: '/login',
    name: 'login',
    component: Login,
    meta: { guest: true },
  },

  {
    path: '/',
    name: 'landing',
    component: Index,
    meta: { guest: true },
  },

  {
    path: '/admin',
    component: () => import('../Layouts/RootLayout.vue'),
    children: [
      {
        path: '',
        component: () => import('../Layouts/Admin/AdminLayout.vue'),
        meta: { requiresAuth: true, requiresAdmin: true },
        children: [
          { path: '', name: 'admin.dashboard', component: AdminDashboard, meta: { title: 'Dashboard' } },
      { path: 'organization/company-profile', name: 'company-profile', component: CompanyProfile, meta: { title: 'Profil Perusahaan' } },
      { path: 'user-management', name: 'user-management', component: AdminsIndex, meta: { title: 'User Management' } },
      // Path lama tetap hidup sebagai redirect; sunset 30 Juni 2027.
      { path: 'organization/admins', redirect: '/admin/user-management' },
      { path: 'organization/departments', name: 'departments', component: DepartmentsIndex, meta: { title: 'Departemen' } },
      { path: 'organization/positions', name: 'positions', component: PositionsIndex, meta: { title: 'Jabatan' } },
      { path: 'organization/salary-grades', name: 'salary-grades', component: SalaryGradesIndex, meta: { title: 'Grade Gaji' } },
      { path: 'organization/work-bases', name: 'work-bases', component: WorkBasesIndex, meta: { title: 'Work Base & Lokasi' } },
      // Konstanta — pengelompokan keluarga kode eksternal shift. Halaman ini
      // bukan CRUD seluruh tabel `konstanta`; grup lain masih dikelola seeder.
      { path: 'master/konstanta', name: 'master.konstanta', component: KonstantaIndex, meta: { title: 'Konstanta' } },
      { path: 'master/konstanta-sistem', name: 'master.konstanta-sistem', component: KonstantaSistemIndex, meta: { title: 'Konstanta Sistem' } },
      // Path lama tetap hidup sebagai redirect supaya tautan/bookmark lama tidak mati.
      { path: 'employees', redirect: '/admin/employees/daftar-karyawan' },
      { path: 'employees/daftar-karyawan', name: 'employees', component: EmployeesIndex, meta: { title: 'Daftar Karyawan' } },
      { path: 'employees/pengelolaan-karyawan', name: 'employees.pengelolaan', component: EmployeeManagementIndex, meta: { title: 'Pengelolaan Karyawan' } },
      // `pageKey` eksplisit: halaman Import Karyawan memakai pengaturan halaman
      // (`page_settings`) untuk pemetaan kolomnya, dan kunci itu **dibaca juga oleh
      // server** (`EmployeeImportColumns::PAGE_KEY`). Kalau kuncinya disimpulkan
      // dari nama route, mengganti nama route akan membuat panel dan server
      // menunjuk baris pengaturan yang berbeda — peta yang disimpan HR seolah hilang.
      // `pageSettingButtonInPage`: pemicu panelnya ditaruh di toolbar halaman
      // (sebelah "Unduh Template"), bukan sebagai gerigi di topbar.
      { path: 'employees/import', name: 'employees.import', component: EmployeeImport, meta: { title: 'Import Karyawan', pageKey: 'admin.employees.import', pageSettingButtonInPage: true } },
      { path: 'employees/contracts', name: 'employees.contracts', component: EmployeeContractsIndex, meta: { title: 'Kontrak Kerja' } },
      { path: 'employees/contracts/import', name: 'employees.contracts.import', component: EmployeeContractsImport, meta: { title: 'Import Kontrak' } },
      { path: 'employees/karyawan-titipan', name: 'employees.karyawan-titipan', component: EmployeeTitipanIndex, meta: { title: 'Karyawan Titipan', resource: 'karyawan_titipan' } },
      { path: 'employees/karyawan-extra', name: 'employees.karyawan-extra', component: EmployeeExtraIndex, meta: { title: 'Karyawan Extra', resource: 'karyawan_extra' } },
      { path: 'employees/kompensasi', name: 'employees.kompensasi', component: () => import('../Pages/Admin/Employees/Kompensasi/Index.vue'), meta: { title: 'Kompensasi Kontrak' } },
      { path: 'employees/grouping', name: 'employees.grouping', component: EmployeeGroupingIndex, meta: { title: 'Grouping Karyawan' } },
      { path: 'employees/kelompok-kerja', name: 'employees.working-groups', component: WorkingGroupIndex, meta: { title: 'Kelompok Kerja' } },
      { path: 'employees/ordering', name: 'employees.ordering', component: EmployeeOrderingIndex, meta: { title: 'Urutan Karyawan' } },
      { path: 'employees/create', name: 'employees.create', component: EmployeeCreate, meta: { title: 'Tambah Karyawan' } },
      { path: 'employees/:id', name: 'employees.show', component: EmployeeShow, meta: { title: 'Detail Karyawan' } },
      { path: 'employees/:id/edit', name: 'employees.edit', component: EmployeeEdit, meta: { title: 'Edit Karyawan' } },
      { path: 'employees/salaries', name: 'employees.salaries', component: SalariesIndex, meta: { title: 'Pengelolaan Gaji' } },
      // Katalog komponen gaji — tujuan tombol [Komponen Gaji] di halaman
      // Pengelolaan Gaji. Didaftarkan sesudah rute induknya agar tidak ada
      // rute bertanda `:id` yang menelannya.
      { path: 'employees/salaries/komponen', name: 'employees.salaries.components', component: SalaryComponentsIndex, meta: { title: 'Komponen Gaji' } },
      // Gaji Karyawan — tempat angkanya ditulis, pasangan halaman Pengelolaan
      // Gaji yang hanya mengatur hak. Segmen statis selalu menang atas
      // `employees/:id` di Vue Router, jadi urutannya tidak menjadi masalah.
      { path: 'employees/gaji-karyawan', name: 'employees.gaji-karyawan', component: SalaryRecordsIndex, meta: { title: 'Gaji Karyawan' } },
      { path: 'employees/gaji-karyawan/import', name: 'employees.gaji-karyawan.import', component: SalaryRecordsImport, meta: { title: 'Import Gaji' } },
      { path: 'employees/gaji-karyawan/:id', name: 'employees.gaji-karyawan.show', component: SalaryRecordsDetail, meta: { title: 'Detail Gaji Karyawan' } },
      { path: 'employees/position-histories', name: 'employees.position-histories', component: PositionHistoriesIndex, meta: { title: 'Riwayat Pekerjaan' } },
      { path: 'employees/families', name: 'employees.families', component: FamiliesIndex, meta: { title: 'Keluarga & Tanggungan' } },
      { path: 'employees/documents', name: 'employees.documents', component: DocumentsIndex, meta: { title: 'Dokumen' } },
      { path: 'employees/terminations', name: 'employees.terminations', component: TerminationsIndex, meta: { title: 'Resign & PHK' } },
      { path: 'attendance/recap', name: 'attendance.recap', component: AttendanceRecap, meta: { title: 'Resume Kehadiran' } },
      { path: 'attendance/import', name: 'attendance.import', component: LogImport, meta: { title: 'Import Log' } },
      { path: 'attendance/cek-log', name: 'attendance.cek-log', component: () => import('../Pages/Admin/Attendance/CekLog.vue'), meta: { title: 'Cek Log Kehadiran' } },
      { path: 'attendance/raw-finger', name: 'attendance.raw-finger', component: () => import('../Pages/Admin/Attendance/RawFinger/Index.vue'), meta: { title: 'Preview Raw Finger' } },
      { path: 'attendance/deteksi', name: 'attendance.deteksi', component: () => import('../Pages/Admin/Attendance/Deteksi/Index.vue'), meta: { title: 'Deteksi Kehadiran' } },
      { path: 'attendance/roster', name: 'attendance.roster', component: RosterIndex, meta: { title: 'Roster' } },
      { path: 'attendance/sync', name: 'attendance.sync', component: SyncKehadiran, meta: { title: 'Sync Kehadiran' } },
      { path: 'attendance/audit', name: 'attendance.audit', component: AttendanceAudit, meta: { title: 'Hasil Audit Kehadiran' } },
      { path: 'attendance/manual-sync', name: 'attendance.manual-sync', component: ManualSync, meta: { title: 'Manual Sync' } },
      { path: 'attendance/overtime', name: 'attendance.overtime', component: OvertimeIndex, meta: { title: 'Lembur' } },
      { path: 'attendance/overtime-calculation', name: 'attendance.overtime-calculation', component: OvertimeCalculationIndex, meta: { title: 'Perhitungan Lembur' } },
      { path: 'attendance/overtime-calculation/:id', name: 'attendance.overtime-calculation.detail', component: OvertimeCalculationDetail, meta: { title: 'Detail Perhitungan Lembur' } },
      { path: 'attendance/hitung-lembur-dan-um', name: 'attendance.hitung-lembur-dan-um', component: HitungLemburDanUmIndex, meta: { title: 'Hitung Lembur dan UM' } },
      { path: 'attendance/hitung-lembur-dan-um/:id', name: 'attendance.hitung-lembur-dan-um.detail', component: HitungLemburDanUmDetail, meta: { title: 'Detail Hitung Lembur dan UM' } },
      { path: 'attendance/consecutive', name: 'attendance.consecutive', component: ConsecutiveIndex, meta: { title: 'Consecutive Day' } },
      { path: 'leave/settings', name: 'leave.settings', component: LeaveSettings, meta: { title: 'Pengaturan Cuti' } },
      // New separate leave pages
      { path: 'leave/generate', name: 'leave.generate', component: LeaveGenerate, meta: { title: 'Generate Cuti Tahunan' } },
      { path: 'leave/requests', name: 'leave.requests', component: LeaveRequests, meta: { title: 'Pengajuan Cuti' } },
      { path: 'leave/cancellations', name: 'leave.cancellations', component: LeaveCancellations, meta: { title: 'Pembatalan Cuti' } },
      { path: 'leave/balances', name: 'leave.balances', component: LeaveBalances, meta: { title: 'Saldo Cuti' } },
      { path: 'leave/recap', name: 'leave.recap', component: LeaveRecap, meta: { title: 'Rekap Cuti' } },
      { path: 'leave/calendar', name: 'leave.calendar', component: LeaveCalendar, meta: { title: 'Kalender Cuti' } },
      { path: 'leave/ledger', name: 'leave.ledger', component: LeaveLedger, meta: { title: 'Riwayat Mutasi Cuti' } },
      { path: 'kasbon', name: 'kasbon.index', component: KasbonIndex, meta: { title: 'Kasbon' } },
      // Tautan/bookmark lama diarahkan ke halaman Kasbon per periode.
      { path: 'kasbon/requests', redirect: '/admin/kasbon' },
      { path: 'kasbon/approvals', redirect: '/admin/kasbon' },
      { path: 'kasbon/repayments', redirect: '/admin/kasbon' },
      { path: 'kasbon/history', redirect: '/admin/kasbon' },
      { path: 'payroll/periods', name: 'payroll.periods', component: PayrollPeriodsIndex, meta: { title: 'Gaji Karyawan (Legacy)' } },
      { path: 'payroll/periods/crud', name: 'payroll.periods.crud', component: PayrollPeriodsCrud, meta: { title: 'Penggajian' } },
      { path: 'payroll/gaji-karyawan', name: 'payroll.gaji-karyawan', component: PayrollGajiKaryawan, meta: { title: 'Gaji Karyawan' } },
      { path: 'payroll/periods/:id', name: 'payroll.periods.detail', component: PayrollPeriodDetail, meta: { title: 'Detail Periode' } },
      { path: 'payroll/slip', name: 'payroll.slip', component: PayrollSlipIndex, meta: { title: 'Slip Gaji' } },
      { path: 'payroll/thr', name: 'payroll.thr', component: PayrollThr, meta: { title: 'THR' } },
      { path: 'payroll/configs', name: 'payroll.configs', component: PayrollConfigsIndex, meta: { title: 'Konfigurasi Payroll' } },
      { path: 'payroll/bpjs/keanggotaan', name: 'payroll.bpjs.keanggotaan', component: BpjsKeanggotaanIndex, meta: { title: 'Keanggotaan BPJS' } },
      { path: 'payroll/bpjs/iuran', name: 'payroll.bpjs.iuran', component: BpjsIuranIndex, meta: { title: 'Iuran BPJS' } },
      { path: 'payroll/bpjs/konfigurasi', name: 'payroll.bpjs.konfigurasi', component: BpjsKonfigurasiIndex, meta: { title: 'Konfigurasi BPJS' } },
      // Modul PPh 21 — tiga halaman tetap (16 Nov 2026). Route lama dibiarkan
      // sebagai redirect supaya tautan/bookmark yang beredar tidak mati.
      { path: 'pph', redirect: '/admin/pph/pajak-karyawan' },
      { path: 'pph/ter', redirect: '/admin/pph/konfigurasi' },
      { path: 'pph/tahunan', redirect: '/admin/pph/konfigurasi' },
      { path: 'pph/employees', redirect: '/admin/pph/pajak-karyawan' },
      { path: 'pph/bulanan', redirect: '/admin/pph/pajak-karyawan' },
      { path: 'pph/pajak-karyawan', name: 'pph.pajak-karyawan', component: PphPajakKaryawanIndex, meta: { title: 'Pajak Karyawan' } },
      { path: 'pph/laporan-tahunan', name: 'pph.laporan-tahunan', component: PphLaporanTahunanIndex, meta: { title: 'Laporan Pajak Tahunan' } },
      { path: 'pph/konfigurasi', name: 'pph.konfigurasi', component: PphKonfigurasiIndex, meta: { title: 'Konfigurasi Pajak Karyawan' } },
      // Modul Non Karyawan — berdiri sendiri; PPh 21 hanya menarik datanya.
      { path: 'non-employee', name: 'non-employee.data', component: NonEmployeeDataIndex, meta: { title: 'Data Non Karyawan' } },
      { path: 'non-employee/pph', name: 'non-employee.pph', component: NonEmployeePphIndex, meta: { title: 'PPh Non Karyawan' } },
      { path: 'non-employee/laporan', name: 'non-employee.laporan', component: NonEmployeeLaporanIndex, meta: { title: 'Laporan PPh Non Karyawan' } },
      { path: 'schedule/work-patterns', name: 'schedule.work-patterns', component: WorkPatternsIndex, meta: { title: 'Pola Kerja' } },
      { path: 'schedule/work-patterns/:id/details', name: 'schedule.work-patterns.details', component: WorkPatternsDetails, meta: { title: 'Detail Pola Kerja' } },
      { path: 'schedule/shifts', name: 'schedule.shifts', component: ShiftsIndex, meta: { title: 'Shift' } },
      { path: 'schedule/calendars', name: 'schedule.calendars', component: CalendarsIndex, meta: { title: 'Kalender' } },
      { path: 'schedule/calendars/:id', name: 'schedule.calendars.show', component: CalendarsShow, meta: { title: 'Detail Kalender' } },
      { path: 'schedule/roster', name: 'schedule.roster', component: ScheduleRoster, meta: { title: 'Roster' } },
      { path: 'schedule/roster/generate', name: 'schedule.roster.generate', component: RosterGenerate, meta: { title: 'Generate Roster' } },
      { path: 'schedule/roster/import', name: 'schedule.roster.import', component: RosterImport, meta: { title: 'Import Roster' } },
      // Papan kanban karyawan per pola kerja — dibuka dari tombol "Kelola WP" di halaman Roster.
      { path: 'schedule/pengelolaan-pola-kerja', name: 'schedule.work-pattern-assignments', component: WorkPatternAssignments, meta: { title: 'Pengelolaan Pola Kerja' } },
      // Group Pola Kerja — grup sistem modul Jadwal, dibuka dari halaman Pola Kerja.
      { path: 'schedule/group-pola-kerja', name: 'schedule.work-pattern-groups', component: WorkPatternGroups, meta: { title: 'Group Pola Kerja' } },
      { path: 'statistik', name: 'statistik', component: StatistikIndex, meta: { title: 'Statistik' } },
      { path: 'reports', name: 'reports', component: ReportsIndex, meta: { title: 'Laporan' } },
      { path: 'reports/uang-makan', name: 'reports.uang-makan', component: UangMakanReport, meta: { title: 'Laporan Uang Makan' } },
      { path: 'reports/lembur', name: 'reports.lembur', component: LaporanLemburIndex, meta: { title: 'Laporan Lembur' } },
      { path: 'reports/lembur-uang-makan', name: 'reports.lembur-uang-makan', component: LaporanLemburUangMakan, meta: { title: 'Laporan Lembur & Uang Makan' } },
      { path: 'reports/kehadiran', name: 'reports.kehadiran', component: LaporanKehadiranIndex, meta: { title: 'Laporan Kehadiran' } },
      { path: 'reports/payroll', name: 'reports.payroll', component: LaporanPayrollIndex, meta: { title: 'Laporan Payroll' } },
      { path: 'reports/bpjs', name: 'reports.bpjs', component: LaporanBpjsIndex, meta: { title: 'Laporan BPJS' } },
      // Laporan PPh pindah ke menu PPh 21 (satu tempat, satu perilaku).
      { path: 'reports/pph', redirect: '/admin/pph/laporan-tahunan' },
      { path: 'reports/rekap-uang-makan', name: 'reports.rekap-uang-makan', component: RekapUangMakanIndex, meta: { title: 'Rekap Uang Makan' } },
      { path: 'reports/rekap-gaji', name: 'reports.rekap-gaji', component: RekapGajiIndex, meta: { title: 'Rekap Gaji' } },
      { path: 'reports/rekap-kerja', name: 'reports.rekap-kerja', component: RekapKerjaIndex, meta: { title: 'Rekap Kerja' } },
      { path: 'reports/rekap-pph-kompensasi', name: 'reports.rekap-pph-kompensasi', component: RekapPphKompensasiIndex, meta: { title: 'Rekap PPH & Kompensasi' } },
      { path: 'reports/karyawan-titipan', redirect: '/admin/employees/karyawan-titipan' },
      { path: 'reports/cuti', name: 'reports.cuti', component: LaporanCutiIndex, meta: { title: 'Laporan Cuti' } },
      { path: 'settings', name: 'settings', component: SettingsIndex, meta: { title: 'Pengaturan' } },
      { path: 'file-manager', name: 'file-manager', component: FileManagerIndex, meta: { title: 'File Manager' } },
      { path: 'notifications', name: 'notifications', component: NotificationsIndex, meta: { title: 'Notifikasi' } },
    ],
  },
    ],
  },

  {
    path: '/supervisor',
    component: () => import('../Layouts/Supervisor/SupervisorLayout.vue'),
    meta: { requiresAuth: true, requiresSupervisor: true },
    children: [
      { path: '', name: 'supervisor.dashboard', component: SupervisorDashboard, meta: { title: 'Dashboard' } },
      { path: 'attendance', name: 'supervisor.attendance', component: SupervisorAttendance, meta: { title: 'Data Absensi' } },
      { path: 'attendance/autolog/:id', name: 'supervisor.attendance.autolog', component: SupervisorAttendanceAutologShow, meta: { title: 'Detail Autolog Absensi' } },
      { path: 'attendance/import', name: 'supervisor.attendance.import', component: SupervisorAttendanceImport, meta: { title: 'Import Kehadiran' } },
      { path: 'attendance/sync', name: 'supervisor.attendance.sync', component: SupervisorAttendanceSync, meta: { title: 'Sync Kehadiran' } },
      { path: 'attendance/overtime', name: 'supervisor.attendance.overtime', component: SupervisorAttendanceOvertime, meta: { title: 'Lembur Staf' } },
      { path: 'attendance/recap', name: 'supervisor.attendance.recap', component: SupervisorAttendanceRecap, meta: { title: 'Rekap Absensi' } },
      { path: 'attendance/snapshot', name: 'supervisor.attendance.snapshot', component: SupervisorAttendanceSnapshot, meta: { title: 'Snapshot Absensi' } },
      { path: 'attendance/roster', name: 'supervisor.attendance.roster', component: SupervisorRoster, meta: { title: 'Roster Autolog', requiresSuperadmin: true } },
      { path: 'payroll', name: 'supervisor.payroll', component: SupervisorPayroll, meta: { title: 'Gaji Karyawan' } },
      { path: 'payroll/slip', name: 'supervisor.payroll.slip', component: SupervisorPayrollSlip, meta: { title: 'Slip Gaji' } },
      { path: 'payroll/thr', name: 'supervisor.payroll.thr', component: SupervisorThr, meta: { title: 'Perhitungan THR' } },
      { path: 'leave/generate', name: 'supervisor.leave.generate', component: SupervisorLeaveGenerate, meta: { title: 'Generate Cuti Tahunan' } },
      { path: 'leave/requests', name: 'supervisor.leave.requests', component: SupervisorLeaveRequests, meta: { title: 'Pengajuan Cuti' } },
      { path: 'leave/cancellations', name: 'supervisor.leave.cancellations', component: SupervisorLeaveCancellations, meta: { title: 'Pembatalan Cuti' } },
      { path: 'leave/balances', name: 'supervisor.leave.balances', component: SupervisorLeaveBalances, meta: { title: 'Saldo Cuti' } },
      { path: 'leave/recap', name: 'supervisor.leave.recap', component: SupervisorLeaveRecap, meta: { title: 'Rekap Cuti' } },
      { path: 'master', name: 'supervisor.master', component: () => import('../Pages/Supervisor/Master/Index.vue'), meta: { title: 'Data Master' } },
      { path: 'master/bpjs', name: 'supervisor.master.bpjs', component: () => import('../Pages/Supervisor/Master/BpjsConfig/Index.vue'), meta: { title: 'Konfigurasi BPJS' } },
      { path: 'master/pph', name: 'supervisor.master.pph', component: () => import('../Pages/Supervisor/Master/PphConfig/Index.vue'), meta: { title: 'Konfigurasi PPh' } },
      { path: 'master/thr', name: 'supervisor.master.thr', component: () => import('../Pages/Supervisor/Master/ThrConfig/Index.vue'), meta: { title: 'Konfigurasi THR' } },
      { path: 'master/scan-detection', name: 'supervisor.master.scan-detection', component: () => import('../Pages/Supervisor/Master/ScanDetection/Index.vue'), meta: { title: 'Aturan Jam Kerja & Denda' } },
      { path: 'master/departments', name: 'supervisor.master.departments', component: () => import('../Pages/Supervisor/Master/Departments/Index.vue'), meta: { title: 'Departemen' } },
      { path: 'master/positions', name: 'supervisor.master.positions', component: () => import('../Pages/Supervisor/Master/Positions/Index.vue'), meta: { title: 'Jabatan' } },
      { path: 'master/leave-settings', name: 'supervisor.master.leave-settings', component: () => import('../Pages/Supervisor/Master/LeaveSettings/Index.vue'), meta: { title: 'Pengaturan Cuti' } },
      
      // Employee Data
      { path: 'employee-data', name: 'supervisor.employee', component: SupervisorEmployee, meta: { title: 'Data Karyawan Hub' } },
      
      { path: 'employee-data/karyawan', name: 'supervisor.employee.karyawan', component: () => import('../Pages/Supervisor/Employee/Karyawan/Index.vue'), meta: { title: 'Karyawan' } },
      { path: 'employee-data/karyawan/create', name: 'supervisor.employee.karyawan.create', component: () => import('../Pages/Supervisor/Employee/Karyawan/Create.vue'), meta: { title: 'Tambah Karyawan' } },
      { path: 'employee-data/karyawan/:id', name: 'supervisor.employee.karyawan.show', component: () => import('../Pages/Supervisor/Employee/Karyawan/Show.vue'), meta: { title: 'Detail Karyawan' } },
      { path: 'employee-data/karyawan/:id/edit', name: 'supervisor.employee.karyawan.edit', component: () => import('../Pages/Supervisor/Employee/Karyawan/Edit.vue'), meta: { title: 'Edit Karyawan' } },

      { path: 'employee-data/kontrak-kerja', name: 'supervisor.employee.contracts', component: () => import('../Pages/Supervisor/Employee/Contracts/Index.vue'), meta: { title: 'Kontrak Kerja' } },
      { path: 'employee-data/kontrak-kerja/import', name: 'supervisor.employee.contracts.import', component: () => import('../Pages/Supervisor/Employee/Contracts/Import.vue'), meta: { title: 'Import Kontrak' } },


      { path: 'employee-data/kompensasi', name: 'supervisor.employee.compensation', component: () => import('../Pages/Supervisor/Employee/Kompensasi/Index.vue'), meta: { title: 'Kompensasi' } },

      { path: 'employee-data/bpjs-karyawan', name: 'supervisor.employee.bpjs', component: () => import('../Pages/Supervisor/Employee/Bpjs/Index.vue'), meta: { title: 'BPJS Karyawan' } },

      { path: 'employee-data/pph-karyawan', name: 'supervisor.employee.pph', component: () => import('../Pages/Supervisor/Employee/Pph/Employees.vue'), meta: { title: 'PPh Karyawan' } },

      { path: 'employee-data/karyawan-group', name: 'supervisor.employee.karyawan-group', component: () => import('../Pages/Supervisor/Employee/KaryawanGroup/Index.vue'), meta: { title: 'Karyawan Group' } },

      { path: 'reports', name: 'supervisor.reports', component: SupervisorReports, meta: { title: 'Laporan' } },

      { path: 'schedule/work-patterns', name: 'supervisor.schedule.work-patterns', component: SupervisorScheduleWorkPatterns, meta: { title: 'Pola Kerja' } },
      { path: 'schedule/work-patterns/:id/details', name: 'supervisor.schedule.work-patterns.details', component: SupervisorScheduleWorkPatternsDetails, meta: { title: 'Detail Pola Kerja' } },
      { path: 'schedule/shifts', name: 'supervisor.schedule.shifts', component: SupervisorScheduleShifts, meta: { title: 'Shift' } },
      { path: 'schedule/roster', name: 'supervisor.schedule.roster', component: SupervisorScheduleRosterIndex, meta: { title: 'Roster' } },
      { path: 'schedule/roster/generate', name: 'supervisor.schedule.roster.generate', component: SupervisorScheduleRosterGenerate, meta: { title: 'Generate Roster' } },
      { path: 'schedule/roster/import', name: 'supervisor.schedule.roster.import', component: SupervisorScheduleRosterImport, meta: { title: 'Import Roster' } },
    ],
  },

  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

// ── Titik izin halaman (dokumen 03 §4.8, §5 langkah 2) ──────────────────────
// Satu tabel: nama route → permission yang dibutuhkan. Tidak ada nama role di
// sini — penentu akses hanya permission, dan penetapannya dari halaman Admin.
// `php artisan permission:sync` memindai tabel ini untuk mengisi katalog.
const ROUTE_PERMISSIONS = {
  'admin.dashboard': { permission: 'view admin dashboard', resource: 'admin.dashboard' },
  'company-profile': { permission: 'manage company profile', resource: 'company_profile' },
  'user-management': { permission: 'manage admins', resource: 'admins' },
  'departments': { permission: 'view departments', resource: 'departments' },
  'positions': { permission: 'view positions', resource: 'positions' },
  'salary-grades': { permission: 'view salary_grades', resource: 'salary_grades' },
  'work-bases': { permission: 'view work bases', resource: 'work_bases' },
  'employees': { permission: 'view employees' },
  // Halaman tempat periode kerja dipecah & ditutup — izinnya terpisah dari
  // sekadar melihat data karyawan (dokumen 03 §5).
  'employees.pengelolaan': { permission: 'view employee movements' },
  'employees.import': { permission: 'import employees' },
  'employees.contracts': { permission: 'view employee contracts' },
  'employees.contracts.import': { permission: 'import employee contracts' },
  'employees.kompensasi': { permission: 'view compensations' },
  'employees.grouping': { permission: 'manage employee grouping' },
  'employees.working-groups': { permission: 'manage employee grouping' },
  'employees.ordering': { permission: 'manage employee grouping' },
  'employees.create': { permission: 'create employees' },
  'employees.show': { permission: 'view employees' },
  'employees.edit': { permission: 'edit employees' },
  'employees.salaries': { permission: 'view employee salaries' },
  // Katalog komponen memakai permission yang sudah ada — mengelola komponen
  // adalah mengelola konfigurasi payroll, bukan data gaji seseorang.
  'employees.salaries.components': { permission: 'manage payroll configs' },
  // Nilai gaji memakai permission yang sama dengan grid haknya: keduanya data
  // gaji karyawan. Impor punya permission sendiri karena ia menulis massal.
  'employees.gaji-karyawan': { permission: 'view employee salaries' },
  'employees.gaji-karyawan.show': { permission: 'view employee salaries' },
  'employees.gaji-karyawan.import': { permission: 'import employee salaries' },
  'employees.position-histories': { permission: 'view employee data' },
  'employees.families': { permission: 'view employee data' },
  'employees.documents': { permission: 'view employee data' },
  'employees.terminations': { permission: 'terminate employees' },
  'attendance.recap': { permission: 'view attendances' },
  'attendance.import': { permission: 'import attendances' },
  'attendance.cek-log': { permission: 'view attendance logs' },
  'attendance.raw-finger': { permission: 'view attendance logs' },
  'attendance.deteksi': { permission: 'view attendance logs' },
  'attendance.roster': { permission: 'view rosters' },
  'attendance.sync': { permission: 'sync attendances' },
  'attendance.audit': { permission: 'edit attendances' },
  'attendance.manual-sync': { permission: 'sync attendances' },
  'attendance.overtime': { permission: 'manage overtime' },
  'attendance.overtime-calculation': { permission: 'calculate overtime' },
  'attendance.overtime-calculation.detail': { permission: 'calculate overtime' },
  'attendance.hitung-lembur-dan-um': { permission: 'calculate overtime' },
  'attendance.hitung-lembur-dan-um.detail': { permission: 'calculate overtime' },
  'attendance.consecutive': { permission: 'manage consecutive days' },
  'leave.settings': { permission: 'manage leave settings' },
  'leave.generate': { permission: 'generate leave quota' },
  'leave.requests': { permission: 'view leave' },
  'leave.cancellations': { permission: 'cancel leave' },
  'leave.balances': { permission: 'view leave' },
  'leave.recap': { permission: 'view leave' },
  'leave.calendar': { permission: 'view leave' },
  'leave.ledger': { permission: 'view leave' },
  'kasbon.index': { permission: 'view kasbon' },
  'payroll.periods': { permission: 'view payroll' },
  'payroll.periods.crud': { permission: 'manage payroll periods' },
  'payroll.gaji-karyawan': { permission: 'view payroll' },
  'payroll.periods.detail': { permission: 'view payroll' },
  'payroll.slip': { permission: 'print payslip' },
  'payroll.thr': { permission: 'view thr' },
  'payroll.configs': { permission: 'manage payroll configs' },
  'payroll.bpjs.keanggotaan': { permission: 'view employee bpjs' },
  'payroll.bpjs.iuran': { permission: 'view bpjs' },
  'payroll.bpjs.konfigurasi': { permission: 'manage bpjs configs' },
  'pph.pajak-karyawan': { permission: 'view pph' },
  'pph.laporan-tahunan': { permission: 'view pph' },
  'pph.konfigurasi': { permission: 'view pph' },
  'non-employee.data': { permission: 'view non employees' },
  'non-employee.pph': { permission: 'view non employees' },
  'non-employee.laporan': { permission: 'view non employees' },
  'schedule.work-patterns': { permission: 'view work patterns' },
  'schedule.work-patterns.details': { permission: 'view work patterns' },
  'schedule.shifts': { permission: 'view shifts' },
  'schedule.calendars': { permission: 'view calendars' },
  'schedule.calendars.show': { permission: 'view calendars' },
  'schedule.roster': { permission: 'view rosters' },
  'schedule.roster.generate': { permission: 'generate rosters' },
  'schedule.roster.import': { permission: 'import rosters' },
  'schedule.work-pattern-assignments': { permission: 'view rosters' },
  'schedule.work-pattern-groups': { permission: 'view rosters' },
  'statistik': { permission: 'view reports' },
  'reports': { permission: 'view reports' },
  'reports.uang-makan': { permission: 'view reports' },
  'reports.lembur': { permission: 'view reports' },
  'reports.lembur-uang-makan': { permission: 'view reports' },
  'reports.kehadiran': { permission: 'view reports' },
  'reports.payroll': { permission: 'view payroll reports' },
  'reports.bpjs': { permission: 'view payroll reports' },
  'reports.rekap-uang-makan': { permission: 'view reports' },
  'reports.rekap-gaji': { permission: 'view payroll reports' },
  'reports.rekap-kerja': { permission: 'view reports' },
  'reports.rekap-pph-kompensasi': { permission: 'view payroll reports' },
  'reports.karyawan-titipan': { permission: 'view karyawan titipan' },
  'reports.cuti': { permission: 'view leave' },
  'master.konstanta': { permission: 'view konstanta', resource: 'konstanta' },
  'master.konstanta-sistem': { permission: 'view konstanta', resource: 'konstanta' },
  'settings': { permission: 'manage page settings', resource: 'settings' },
  'file-manager': { permission: 'manage file manager' },

  'supervisor.dashboard': { permission: 'view supervisor dashboard', resource: 'supervisor.dashboard' },
  'supervisor.attendance': { permission: 'view supervisor attendance' },
  'supervisor.attendance.autolog': { permission: 'view supervisor attendance' },
  'supervisor.attendance.import': { permission: 'import supervisor attendance' },
  'supervisor.attendance.sync': { permission: 'sync supervisor attendance' },
  'supervisor.attendance.overtime': { permission: 'view supervisor overtime' },
  'supervisor.attendance.recap': { permission: 'view supervisor attendance recap' },
  'supervisor.attendance.snapshot': { permission: 'view supervisor snapshot' },
  'supervisor.attendance.roster': { permission: 'manage roster autolog' },
  'supervisor.payroll': { permission: 'view supervisor payroll' },
  'supervisor.payroll.slip': { permission: 'view supervisor payslips' },
  'supervisor.payroll.thr': { permission: 'view supervisor thr' },
  'supervisor.leave.generate': { permission: 'generate leave quota' },
  'supervisor.leave.requests': { permission: 'view leave' },
  'supervisor.leave.cancellations': { permission: 'cancel leave' },
  'supervisor.leave.balances': { permission: 'view leave' },
  'supervisor.leave.recap': { permission: 'view leave' },
  'supervisor.master': { permission: 'manage supervisor data' },
  'supervisor.master.bpjs': { permission: 'manage supervisor bpjs configs' },
  'supervisor.master.pph': { permission: 'manage supervisor pph configs' },
  'supervisor.master.thr': { permission: 'manage supervisor thr configs' },
  'supervisor.master.scan-detection': { permission: 'manage supervisor scan detection' },
  'supervisor.master.departments': { permission: 'view supervisor departments' },
  'supervisor.master.positions': { permission: 'view supervisor positions' },
  'supervisor.master.leave-settings': { permission: 'manage supervisor leave settings' },
  'supervisor.employee': { permission: 'view supervisor employees' },
  'supervisor.employee.karyawan': { permission: 'view supervisor employees' },
  'supervisor.employee.karyawan.create': { permission: 'create supervisor employees' },
  'supervisor.employee.karyawan.show': { permission: 'view supervisor employees' },
  'supervisor.employee.karyawan.edit': { permission: 'edit supervisor employees' },
  'supervisor.employee.contracts': { permission: 'view supervisor contracts' },
  'supervisor.employee.contracts.import': { permission: 'import supervisor contracts' },
  'supervisor.employee.compensation': { permission: 'view supervisor compensations' },
  'supervisor.employee.bpjs': { permission: 'view supervisor bpjs' },
  'supervisor.employee.pph': { permission: 'view supervisor pph' },
  'supervisor.employee.karyawan-group': { permission: 'manage supervisor employee grouping' },
  'supervisor.reports': { permission: 'view supervisor reports' },
  'supervisor.schedule.work-patterns': { permission: 'manage supervisor work schedules' },
  'supervisor.schedule.work-patterns.details': { permission: 'manage supervisor work schedules' },
  'supervisor.schedule.shifts': { permission: 'manage supervisor shifts' },
  'supervisor.schedule.roster': { permission: 'manage roster autolog' },
  'supervisor.schedule.roster.generate': { permission: 'manage roster autolog' },
  'supervisor.schedule.roster.import': { permission: 'manage roster autolog' },
}

// Perbedaan per role cukup dinyatakan lewat permission yang dimiliki; guard
// router membaca `to.meta.permission` (dokumen 03 §4.8).
function applyRoutePermissions(items) {
  for (const item of items) {
    const entry = item.name ? ROUTE_PERMISSIONS[item.name] : null
    if (entry) {
      item.meta = { ...(item.meta || {}), ...entry }
    }
    if (item.children) applyRoutePermissions(item.children)
  }
}

applyRoutePermissions(routes)

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior() {
    return { top: 0 }
  },
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()

  if (auth.isAuthenticated && !auth.user) {
    await auth.fetchUser()
  }

  if (to.meta.guest && auth.isAuthenticated) {
    return auth.homePath
  }

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return '/login'
  }

  // Sudah login tapi belum diberi akses dashboard apa pun (dokumen 02 §4.4):
  // jangan lempar ke halaman yang lalu menolaknya lagi.
  if (to.meta.requiresAuth && auth.isAuthenticated && !auth.homeDashboard) {
    return { path: '/login', query: { nodashboard: '1' } }
  }

  if (to.meta.requiresAdmin && auth.isAuthenticated && !auth.canAccessAdmin) {
    return auth.homePath
  }

  if (to.meta.requiresSupervisor && auth.isAuthenticated && !auth.canAccessSupervisor) {
    return auth.homePath
  }

  if (to.meta.requiresSuperadmin && auth.isAuthenticated && !auth.can('manage admins')) {
    return auth.homePath
  }

  // Scope V/C/U/D per resource (M1+). Halaman tanpa `meta.resource` memakai
  // permission string lama agar route lain tidak berubah.
  if (to.meta.resource && auth.isAuthenticated && !auth.canView(to.meta.resource)) {
    return auth.homePath
  }

  // Izin per halaman lama. Dilewati bila route sudah memakai `meta.resource`.
  if (!to.meta.resource && to.meta.permission && auth.isAuthenticated && !auth.can(to.meta.permission)) {
    return auth.homePath
  }

  return true
})

export default router
