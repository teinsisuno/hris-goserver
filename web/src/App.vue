<script setup>
import { onMounted } from 'vue'
import { useTheme } from './composables/useTheme'
import { useCompanyStore } from './Stores/company'

// Tema dipasang sedini mungkin. Nilainya sudah dibaca `useTheme` dari preferensi
// tersimpan, jadi tidak ada lagi langkah `init()` terpisah yang harus dipanggil
// urut setelahnya — urutan itulah yang dulu membuat pilihan gelap hilang.
useTheme()

const companyStore = useCompanyStore()

onMounted(() => {
  companyStore.fetchCompany()
})
</script>

<template>
  <router-view />
</template>
