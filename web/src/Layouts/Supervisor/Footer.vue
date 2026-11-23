<script setup>
import { useCompanyStore } from '../../Stores/company'

const company = useCompanyStore()
</script>

<template>
  <!-- Satu baris tipis: di layar 1366 × 768 setiap 8px tinggi berarti. -->
  <footer class="border-t border-(--border-soft) bg-(--bg-sidebar) py-2 px-3 z-10">
    <div class="flex flex-wrap justify-between items-center gap-x-4 gap-y-1 text-xs text-(--text-soft)">
      <p>&copy; 2024 - {{ new Date().getFullYear() }} {{ company.name }}. All rights reserved.</p>
      <div class="flex gap-4">
        <a href="#" class="hover:text-(--primary) transition-colors">{{ company.name }}</a>
        <a href="#" class="hover:text-(--primary) transition-colors">support@uranop.com</a>
      </div>
    </div>
  </footer>
</template>
