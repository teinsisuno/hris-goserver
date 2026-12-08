<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { usePermissionStore } from '@/Stores/permission'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import Badge from '@/Components/Badge.vue'
import SessionCreateModal from './Components/SessionCreateModal.vue'

const router = useRouter()
const notification = useNotification()
const permission = usePermissionStore()

const sessions = ref([])
const templates = ref([])
const loading = ref(false)
const showCreate = ref(false)
const query = ref('')
const status = ref('')
const meta = ref({ current_page: 1, last_page: 1, per_page: 15, total: 0 })

const canCreate = computed(() => permission.canCreate('commissioning'))

const statusVariant = (value) => {
  if (value === 'completed') return 'success'
  if (value === 'partially_signed') return 'warning'
  if (value === 'ready_to_sign') return 'info'
  if (value === 'cancelled') return 'danger'
  return 'primary'
}

const statusLabel = (value) => ({
  in_progress: 'Berjalan',
  ready_to_sign: 'Siap Ditandatangani',
  partially_signed: 'Sebagian Ditandatangani',
  completed: 'Selesai',
  cancelled: 'Dibatalkan',
}[value] || value)

async function fetchSessions(page = 1) {
  loading.value = true
  try {
    const params = new URLSearchParams({ page: String(page), per_page: String(meta.value.per_page) })
    if (query.value.trim()) params.set('q', query.value.trim())
    if (status.value) params.set('status', status.value)
    const response = await api(`/api/v1/commissioning/sessions?${params.toString()}`)
    sessions.value = response.data ?? []
    meta.value = response.meta ?? meta.value
  } catch (error) {
    notification.error(error.message || 'Gagal memuat sesi commissioning.')
  } finally {
    loading.value = false
  }
}

async function fetchTemplates() {
  try {
    const response = await api('/api/v1/commissioning/templates')
    templates.value = response.data ?? []
  } catch (error) {
    notification.error(error.message || 'Gagal memuat template commissioning.')
  }
}

async function download(path) {
  const token = localStorage.getItem('token')
  const response = await fetch(path, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
  if (!response.ok) throw new Error('Gagal mengunduh berkas.')
  const blob = await response.blob()
  const disposition = response.headers.get('content-disposition') || ''
  const match = disposition.match(/filename="?([^"]+)"?/)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = match?.[1] || 'commissioning'
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function exportSession(session, format) {
  try {
    await download(`/api/v1/commissioning/sessions/${session.id}/export.${format}`)
  } catch (error) {
    notification.error(error.message || 'Gagal export commissioning.')
  }
}

function openSession(session) {
  router.push(`/admin/commissioning/${session.id}`)
}

function onCreated(session) {
  showCreate.value = false
  if (session?.id) router.push(`/admin/commissioning/${session.id}`)
  else fetchSessions()
}

onMounted(async () => {
  await Promise.all([fetchTemplates(), fetchSessions()])
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
      <div class="flex items-center gap-4">
        <div class="w-12 h-12 rounded-xl bg-(--primary)/10 flex items-center justify-center text-(--primary) shadow-sm">
          <i class="bx bx-check-shield text-2xl"></i>
        </div>
        <div>
          <h1 class="text-2xl font-bold text-(--text-main)">Commissioning & Serah Terima</h1>
          <p class="text-sm text-(--text-muted) mt-1">Checklist fungsional Core, pemeriksaan Dev dan HR, tanda tangan, dan export.</p>
        </div>
      </div>
      <BaseButton v-if="canCreate" variant="primary" class="shadow-lg shadow-(--primary-glow)" @click="showCreate = true">
        <template #icon-left><i class="bx bx-plus text-lg"></i></template>
        Buat Sesi
      </BaseButton>
    </div>

    <BaseCard padding="p-0" class="overflow-hidden border-(--border-soft) shadow-sm">
      <div class="p-5 border-b border-(--border-soft) bg-(--bg-card) flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div class="flex flex-col sm:flex-row gap-2 w-full sm:w-auto">
          <div class="relative w-full sm:w-72">
            <div class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
              <i class="bx bx-search text-lg"></i>
            </div>
            <input
              v-model="query"
              type="text"
              placeholder="Cari judul sesi..."
              class="w-full pl-10 pr-4 py-2.5 text-sm rounded-lg border border-(--border-strong) bg-(--bg-elevated) text-(--text-main) placeholder:text-(--text-soft) focus:outline-none focus:ring-2 focus:ring-(--primary-glow) focus:border-(--primary)"
              @keyup.enter="fetchSessions()"
            />
          </div>
          <select v-model="status" class="ui-select w-full sm:w-52" @change="fetchSessions()">
            <option value="">Semua status</option>
            <option value="in_progress">Berjalan</option>
            <option value="ready_to_sign">Siap Ditandatangani</option>
            <option value="partially_signed">Sebagian Ditandatangani</option>
            <option value="completed">Selesai</option>
            <option value="cancelled">Dibatalkan</option>
          </select>
        </div>
        <BaseButton variant="secondary" @click="fetchSessions()">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Refresh
        </BaseButton>
      </div>

      <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
        <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
        <p class="text-(--text-muted)">Memuat sesi commissioning...</p>
      </div>

      <div v-else-if="sessions.length === 0" class="p-12 text-center text-(--text-muted)">
        Belum ada sesi commissioning.
      </div>

      <div v-else class="overflow-x-auto">
        <table class="w-full text-sm">
          <thead class="bg-(--bg-elevated) text-(--text-muted)">
            <tr>
              <th class="text-left px-4 py-3 font-semibold">Judul</th>
              <th class="text-left px-4 py-3 font-semibold">Template</th>
              <th class="text-left px-4 py-3 font-semibold">Status</th>
              <th class="text-left px-4 py-3 font-semibold">Dev</th>
              <th class="text-left px-4 py-3 font-semibold">HR</th>
              <th class="text-left px-4 py-3 font-semibold">P0/P1</th>
              <th class="text-left px-4 py-3 font-semibold">Dibuat</th>
              <th class="text-right px-4 py-3 font-semibold">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-(--border-soft)">
            <tr v-for="session in sessions" :key="session.id" class="hover:bg-(--bg-elevated)/60">
              <td class="px-4 py-3">
                <button class="text-left font-medium text-(--text-main) hover:text-(--primary)" @click="openSession(session)">
                  {{ session.title }}
                </button>
                <div class="text-xs text-(--text-muted)">{{ session.app_version || '-' }}</div>
              </td>
              <td class="px-4 py-3 text-(--text-muted)">{{ session.template_code }} v{{ session.template_version }}</td>
              <td class="px-4 py-3"><Badge :variant="statusVariant(session.status)">{{ statusLabel(session.status) }}</Badge></td>
              <td class="px-4 py-3 text-(--text-muted)">{{ session.progress.dev_done }}/{{ session.progress.dev_total }}</td>
              <td class="px-4 py-3 text-(--text-muted)">{{ session.progress.hr_done }}/{{ session.progress.hr_total }}</td>
              <td class="px-4 py-3">
                <span :class="(session.progress.p0_active + session.progress.p1_active) > 0 ? 'text-(--danger) font-semibold' : 'text-(--text-muted)'">
                  {{ session.progress.p0_active }}/{{ session.progress.p1_active }}
                </span>
              </td>
              <td class="px-4 py-3 text-(--text-muted)">{{ (session.created_at || '').slice(0, 10) }}</td>
              <td class="px-4 py-3 text-right whitespace-nowrap">
                <button class="text-(--primary) hover:underline text-xs mr-3" @click="openSession(session)">Buka</button>
                <button class="text-(--text-muted) hover:underline text-xs mr-3" @click="exportSession(session, 'xlsx')">Excel</button>
                <button class="text-(--text-muted) hover:underline text-xs" @click="exportSession(session, 'pdf')">PDF</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="meta.last_page > 1" class="px-4 py-3 border-t border-(--border-soft) flex items-center justify-between text-sm">
        <span class="text-(--text-muted)">Halaman {{ meta.current_page }} dari {{ meta.last_page }}</span>
        <div class="flex gap-2">
          <BaseButton variant="secondary" size="sm" :disabled="meta.current_page <= 1" @click="fetchSessions(meta.current_page - 1)">Sebelumnya</BaseButton>
          <BaseButton variant="secondary" size="sm" :disabled="meta.current_page >= meta.last_page" @click="fetchSessions(meta.current_page + 1)">Berikutnya</BaseButton>
        </div>
      </div>
    </BaseCard>

    <SessionCreateModal
      :show="showCreate"
      :templates="templates"
      @close="showCreate = false"
      @created="onCreated"
    />
  </div>
</template>
