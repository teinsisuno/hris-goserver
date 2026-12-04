<template>
  <div class="space-y-4">
    <div class="flex items-center justify-between">
      <div>
        <h2 class="text-lg font-semibold text-(--text-main)">Daftar Permissions</h2>
        <p class="text-sm text-(--text-muted)">
          Katalog permission read-only. Hak akses diatur lewat matriks V/C/U/D per role atau per user.
        </p>
      </div>
    </div>

    <div class="flex gap-4">
      <div class="relative w-64">
        <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
          <IconSearch class="w-4 h-4" />
        </div>
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Cari permission..."
          @keyup.enter="fetchPermissions()"
          class="w-full pl-10 pr-3 py-2 text-sm rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) placeholder:text-(--text-soft) focus:outline-none focus:ring-2 focus:ring-(--primary)/25 focus:border-(--primary) transition-colors"
        />
      </div>
      <BaseButton variant="secondary" @click="fetchPermissions()">Cari</BaseButton>
    </div>

    <div v-if="loading" class="p-6 flex justify-center">
      <span class="loading loading-spinner text-(--primary)"></span>
    </div>

    <DataTable v-else :headers="headers" :items="permissions" />

    <div v-if="totalPages > 1" class="pt-4">
      <Pagination :current-page="currentPage" :total-pages="totalPages" @page-change="fetchPermissions" />
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'

import BaseButton from '../../../../../Components/BaseButton.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import Pagination from '../../../../../Components/Table/Pagination.vue'
import { IconSearch } from '../../../../../Components/Icons/index.js'

const { get } = useApi()
const notificationStore = useNotificationStore()

const searchQuery = ref('')
const loading = ref(true)
const permissions = ref([])
const currentPage = ref(1)
const totalPages = ref(1)

const headers = [
  { key: 'name', label: 'Nama Permission' },
  { key: 'guard_name', label: 'Guard' },
]

const fetchPermissions = async (page = 1) => {
  loading.value = true
  try {
    const response = await get(`/api/permissions?page=${page}&search=${searchQuery.value}`)
    permissions.value = response.data
    currentPage.value = response.current_page || 1
    totalPages.value = response.last_page || 1
  } catch {
    notificationStore.addNotification('Gagal mengambil data permission', 'error')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchPermissions()
})
</script>
