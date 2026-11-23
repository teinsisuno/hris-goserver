<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../composables/useApi'
import { useDate } from '../composables/useDate'
import { useNotificationStore } from '../Stores/notification'
import Dropdown from './Dropdown.vue'

defineProps({
  // Tujuan tautan "Lihat semua"; dikosongkan bila dashboard tidak punya halaman notifikasi.
  allRoute: { type: [String, Object], default: null },
})

const { get, post } = useApi()
const { relative: relativeTime } = useDate()
const notificationStore = useNotificationStore()

const loading = ref(false)
const items = ref([])

const unreadCount = computed(() => notificationStore.unreadCount)
const badgeText = computed(() => (unreadCount.value > 9 ? '9+' : String(unreadCount.value)))

async function fetchNotifications() {
  loading.value = true
  try {
    const response = await get('/api/notifications')
    const payload = response?.data ?? {}
    items.value = payload.notifications?.data ?? []
    notificationStore.setUnreadCount(payload.unread_count ?? 0)
  } catch {
    // Permintaan gagal: biarkan daftar terakhir tetap tampil.
  } finally {
    loading.value = false
  }
}

async function markAsRead(item) {
  if (item.read_at) return

  try {
    await post(`/api/notifications/${item.id}/mark-read`)
    item.read_at = new Date().toISOString()
    notificationStore.setUnreadCount(unreadCount.value - 1)
  } catch {
    // Gagal menandai: badge mengikuti data server pada pembukaan berikutnya.
  }
}

async function markAllAsRead() {
  if (unreadCount.value === 0) return

  try {
    await post('/api/notifications/mark-all-read')
    const readAt = new Date().toISOString()
    items.value = items.value.map((item) => ({ ...item, read_at: item.read_at ?? readAt }))
    notificationStore.setUnreadCount(0)
  } catch {
    // sama seperti markAsRead
  }
}

onMounted(fetchNotifications)
</script>

<template>
  <Dropdown position="right" width="w-80" :closeOnClickOutside="true" @open="fetchNotifications">
    <template #trigger="{ toggle }">
      <button
        type="button"
        @click.stop="toggle"
        class="relative w-10 h-10 rounded-md bg-(--bg-elevated) text-(--text-muted) hover:text-(--primary) flex items-center justify-center transition-colors"
        title="Notifikasi"
      >
        <i class="bx bx-bell text-xl"></i>
        <span
          v-if="unreadCount > 0"
          class="absolute -top-1 -right-1 min-w-4 h-4 px-1 rounded-full bg-(--danger) text-white text-[10px] font-semibold leading-4 text-center"
        >
          {{ badgeText }}
        </span>
      </button>
    </template>

    <template #content="{ close }">
      <div @click.stop>
        <div class="px-4 py-3 border-b border-(--border-soft) flex items-center justify-between gap-2">
          <span class="text-sm font-medium text-(--text-main)">Notifikasi</span>
          <button
            v-if="unreadCount > 0"
            type="button"
            class="text-xs text-(--primary) hover:underline"
            @click="markAllAsRead"
          >
            Tandai semua dibaca
          </button>
        </div>

        <div class="max-h-96 overflow-y-auto">
          <div v-if="loading && items.length === 0" class="px-4 py-6 text-center text-xs text-(--text-muted)">
            Memuat notifikasi…
          </div>
          <div v-else-if="items.length === 0" class="px-4 py-6 text-center text-xs text-(--text-muted)">
            Tidak ada notifikasi baru
          </div>
          <button
            v-for="item in items"
            :key="item.id"
            type="button"
            class="w-full text-left px-4 py-3 border-b border-(--border-soft) last:border-b-0 hover:bg-(--bg-elevated) transition-colors flex items-start gap-3"
            @click="markAsRead(item)"
          >
            <span
              class="mt-1.5 w-2 h-2 rounded-full flex-shrink-0"
              :class="item.read_at ? 'bg-(--border-strong)' : 'bg-(--primary)'"
            ></span>
            <span class="flex-1 min-w-0">
              <span class="block text-sm text-(--text-main) truncate">
                {{ item.data?.title || 'Pemberitahuan baru' }}
              </span>
              <span class="block text-xs text-(--text-muted) mt-0.5 line-clamp-2">
                {{ item.data?.message || '' }}
              </span>
              <span class="block text-[11px] text-(--text-soft) mt-1">
                {{ relativeTime(item.created_at) }}
              </span>
            </span>
          </button>
        </div>

        <div v-if="allRoute && items.length > 0" class="border-t border-(--border-soft)">
          <router-link
            :to="allRoute"
            class="block px-4 py-2 text-center text-xs font-medium text-(--primary) hover:bg-(--bg-elevated) transition-colors"
            @click.stop="close"
          >
            Lihat semua notifikasi
          </router-link>
        </div>
      </div>
    </template>
  </Dropdown>
</template>
