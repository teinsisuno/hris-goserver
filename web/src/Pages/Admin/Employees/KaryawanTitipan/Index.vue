<script setup>
// Karyawan Titipan dipindah dari menu Reports ke menu Employee.
// Halaman ini tetap memuat absensi/roster sendiri dan tidak masuk payroll.
import KaryawanTitipanReport from '../../Reports/KaryawanTitipan/Index.vue'
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Karyawan Titipan</h1>
        <p class="ui-page-sub">
          Karyawan dari unit lain yang gajinya dititipkan di cabang ini. Tidak masuk payroll;
          kehadiran dikelola lewat roster sendiri.
        </p>
      </div>
    </div>
    <KaryawanTitipanReport />
  </div>
</template>
