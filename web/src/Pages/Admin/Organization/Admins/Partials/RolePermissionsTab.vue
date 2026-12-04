<template>
  <div class="space-y-4">
    <div class="flex items-center justify-between">
      <div>
        <h2 class="text-lg font-semibold text-(--text-main)">Assign Permission to Role</h2>
        <p class="text-sm text-(--text-muted)">
          Pilih role, lalu atur hak akses V/C/U/D per resource. Pengaturan user di tab Users menggantikan default role.
        </p>
      </div>
      <BaseButton variant="secondary" @click="fetchRoles()">
        <template #icon-left>
          <i class="bx bx-refresh text-lg" :class="{ 'animate-spin': loading }"></i>
        </template>
        Refresh
      </BaseButton>
    </div>

    <div v-if="!auth.isSuperadmin" class="p-4 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-sm text-(--text-muted)">
      Hanya superadmin yang dapat mengatur permission role.
    </div>

    <div v-else-if="loading" class="p-6 flex justify-center">
      <span class="loading loading-spinner text-(--primary)"></span>
    </div>

    <DataTable v-else :headers="headers" :items="roles" empty-text="Belum ada role">
      <template #item.scopes_count="{ value }">
        <Badge variant="primary">{{ value || 0 }} resource</Badge>
      </template>
      <template #item.aksi="{ item }">
        <BaseButton variant="primary" class="!py-1 !px-2 !text-xs" @click="openMatrix(item)">
          <template #icon-left>
            <i class="bx bx-key text-sm"></i>
          </template>
          Atur Permission
        </BaseButton>
      </template>
    </DataTable>

    <PermissionMatrixModal
      :show="matrixOpen"
      mode="role"
      :target="matrixRole"
      @close="matrixOpen = false"
      @saved="fetchRoles()"
    />
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useAuthStore } from '../../../../../Stores/auth'
import { useNotificationStore } from '../../../../../Stores/notification'

import BaseButton from '../../../../../Components/BaseButton.vue'
import Badge from '../../../../../Components/Badge.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import PermissionMatrixModal from '../../../../../Components/PermissionMatrixModal.vue'

const { get } = useApi()
const auth = useAuthStore()
const notificationStore = useNotificationStore()

const loading = ref(true)
const roles = ref([])
const matrixOpen = ref(false)
const matrixRole = ref(null)

const headers = [
  { key: 'name', label: 'Role' },
  { key: 'guard_name', label: 'Guard' },
  { key: 'scopes_count', label: 'Hak Akses', align: 'center' },
  { key: 'aksi', label: 'Aksi', sortable: false, align: 'right' },
]

async function fetchRoles() {
  loading.value = true
  try {
    const response = await get('/api/roles?all=1')
    roles.value = response.data || []
  } catch {
    notificationStore.addNotification('Gagal mengambil data role', 'error')
  } finally {
    loading.value = false
  }
}

function openMatrix(role) {
  matrixRole.value = { id: role.id, name: role.name }
  matrixOpen.value = true
}

onMounted(fetchRoles)
</script>
