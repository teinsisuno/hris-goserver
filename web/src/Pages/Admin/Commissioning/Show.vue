<script setup>
import { useRouter } from 'vue-router'
import BaseButton from '@/Components/BaseButton.vue'

const router = useRouter()
</script>

<template>
  <div class="space-y-4">
    <BaseButton variant="secondary" @click="router.push('/admin/commissioning')">
      <template #icon-left><i class="bx bx-arrow-back text-lg"></i></template>
      Kembali
    </BaseButton>
    <p class="text-(--text-muted)">Halaman detail commissioning sedang disiapkan.</p>
  </div>
</template>
