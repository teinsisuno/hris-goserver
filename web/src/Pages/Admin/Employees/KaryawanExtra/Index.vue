<script setup>
// Karyawan Extra (EXTRA EMP) dipindah dari tab Settings ke menu Employee.
// Isi pengelolaan tetap memakai komponen yang sama.
import ExtraEmployeesSettings from '../../Settings/Partials/ExtraEmployeesSettings.vue'
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Karyawan Extra</h1>
        <p class="ui-page-sub">
          Data karyawan extra yang dihitung sebagai baris tambahan pada payroll.
        </p>
      </div>
    </div>
    <ExtraEmployeesSettings />
  </div>
</template>
