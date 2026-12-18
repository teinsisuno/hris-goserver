<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useAuth } from '../composables/useAuth'
import { useUpdateStore } from '../Stores/update'
import BaseModal from './BaseModal.vue'
import BaseButton from './BaseButton.vue'

const auth = useAuth()
const update = useUpdateStore()
const showModal = ref(false)

const status = computed(() => update.status || {})
const visible = computed(() => auth.isSuperadmin && update.enabled && update.hasUpdate)
const downloading = computed(() => update.phase === 'downloading' || update.phase === 'checking')

onMounted(() => {
  if (auth.isSuperadmin) update.startPolling()
})

onBeforeUnmount(() => {
  update.stopPolling()
})

function openModal() {
  update.error = ''
  showModal.value = true
}

function closeModal() {
  if (update.applying || update.reloading) return
  showModal.value = false
}

function retryCheck() {
  update.checkNow()
}

function applyNow() {
  update.applyUpdate()
}
</script>

<template>
  <template v-if="visible">
    <button
      v-if="update.ready"
      type="button"
      class="h-9 px-3 rounded-md bg-(--warning) text-white hover:opacity-90 flex items-center gap-1.5 text-xs font-medium transition-opacity"
      :title="`Update v${status.latest_version || status.ready_version} siap dipasang`"
      @click="openModal"
    >
      <i class="bx bx-download text-base"></i>
      <span class="hidden md:inline">Update ke v{{ status.latest_version || status.ready_version }}</span>
    </button>
    <button
      v-else
      type="button"
      class="h-9 px-3 rounded-md bg-(--bg-elevated) text-(--text-muted) hover:text-(--primary) flex items-center gap-1.5 text-xs font-medium transition-colors"
      :title="`Update v${status.latest_version}`"
      @click="openModal"
    >
      <i class="bx bx-refresh text-base" :class="{ 'animate-spin': downloading }"></i>
      <span class="hidden md:inline">
        <template v-if="downloading">Mengunduh update {{ update.progressPercent }}%</template>
        <template v-else-if="update.phase === 'error'">Update v{{ status.latest_version }} gagal</template>
        <template v-else>Update v{{ status.latest_version }}</template>
      </span>
    </button>
  </template>

  <BaseModal :show="showModal" title="Update Aplikasi" size="md" @close="closeModal">
    <div class="space-y-3 text-sm">
      <div class="grid grid-cols-2 gap-2">
        <div class="rounded-md bg-(--bg-elevated) p-3">
          <div class="text-xs text-(--text-muted)">Versi terpasang</div>
          <div class="font-semibold text-(--text-main)">v{{ status.current_version }}</div>
        </div>
        <div class="rounded-md bg-(--bg-elevated) p-3">
          <div class="text-xs text-(--text-muted)">Versi terbaru</div>
          <div class="font-semibold text-(--text-main)">v{{ status.latest_version }}</div>
        </div>
      </div>

      <div v-if="downloading">
        <div class="text-xs text-(--text-muted) mb-1">
          {{ update.phase === 'checking' ? 'Memeriksa update...' : `Mengunduh paket update... ${update.progressPercent}%` }}
        </div>
        <div class="h-2 rounded bg-(--bg-elevated) overflow-hidden">
          <div class="h-full bg-(--primary) transition-all" :style="{ width: `${update.progressPercent}%` }"></div>
        </div>
      </div>

      <div v-if="update.phase === 'error' && status.error" class="rounded-md bg-(--bg-elevated) p-3 text-(--danger)">
        {{ status.error }}
      </div>
      <div v-if="update.error" class="rounded-md bg-(--bg-elevated) p-3 text-(--danger)">
        {{ update.error }}
      </div>

      <div v-if="status.release_notes">
        <div class="text-xs font-medium text-(--text-muted) mb-1">Catatan rilis</div>
        <pre class="whitespace-pre-wrap font-sans text-sm bg-(--bg-elevated) rounded-md p-3 max-h-48 overflow-y-auto text-(--text-main)">{{ status.release_notes }}</pre>
      </div>

      <div v-if="status.sql_files && status.sql_files.length" class="rounded-md border border-(--warning) p-3">
        <div class="font-medium flex items-center gap-1 text-(--text-main)">
          <i class="bx bx-error text-(--warning) text-lg"></i>
          Perlu langkah database manual
        </div>
        <p class="text-xs mt-1 text-(--text-muted)">
          Rilis ini membawa file SQL: <code>{{ status.sql_files.join(', ') }}</code>.
          Terapkan file tersebut ke database setelah update (lihat docs/sistem-update.md).
        </p>
      </div>

      <p v-if="update.ready" class="text-xs text-(--text-muted)">
        Paket update sudah terunduh dan terverifikasi. Klik tombol di bawah — server akan restart
        sebentar dan halaman dimuat ulang otomatis.
      </p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="update.applying || update.reloading" @click="closeModal">
        Tutup
      </BaseButton>
      <BaseButton
        v-if="update.ready"
        variant="primary"
        :loading="update.applying || update.reloading"
        @click="applyNow"
      >
        {{ update.reloading ? 'Menunggu server hidup...' : `Update Sekarang ke v${status.latest_version}` }}
      </BaseButton>
      <BaseButton v-else variant="primary" :loading="update.busy" @click="retryCheck">
        Periksa Lagi
      </BaseButton>
    </template>
  </BaseModal>
</template>
