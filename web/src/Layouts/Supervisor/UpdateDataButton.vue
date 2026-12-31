<script setup>
import { ref } from 'vue'
import { api } from '../../composables/useApi'

const open = ref(false)
const periods = ref([])
const periodId = ref('')
const loading = ref(false)
const message = ref('')
const result = ref(null)

async function show() {
  open.value = true
  message.value = ''
  result.value = null
  try {
    const res = await api('/api/v1/supervisor/update-data/periods')
    periods.value = res?.data || []
    if (!periodId.value && periods.value.length) periodId.value = String(periods.value[0].id)
  } catch (e) {
    message.value = e?.message || 'Gagal memuat periode.'
  }
}

async function pull() {
  if (!periodId.value) return
  loading.value = true
  message.value = ''
  result.value = null
  try {
    const wbId = localStorage.getItem('hris:supervisor:work_base_id')
    const res = await api('/api/v1/supervisor/update-data', {
      method: 'POST',
      body: JSON.stringify({
        work_base_id: Number(wbId),
        pay_period_id: Number(periodId.value),
      }),
    })
    result.value = res?.data || null
    message.value = 'Update Data selesai.'
  } catch (e) {
    message.value = e?.message || 'Update Data gagal.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <button
    @click="show"
    class="h-9 px-3 rounded-md bg-(--primary) text-white text-xs font-medium hover:brightness-110 transition"
  >
    <i class="bx bx-refresh mr-1"></i>Update Data
  </button>
  <div v-if="open" class="fixed inset-0 z-50 bg-black/40 flex items-center justify-center p-4" @click.self="open = false">
    <div class="w-full max-w-md rounded-lg bg-(--bg-card) border border-(--border-soft) p-4 space-y-3">
      <div class="text-sm font-semibold text-(--text-main)">Update Data</div>
      <div class="text-xs text-(--text-muted)">Tarik data Core ke snapshot Supervisor untuk work base aktif dan periode terpilih.</div>
      <select v-model="periodId" class="w-full h-9 rounded-md border border-(--border-soft) bg-(--bg-elevated) px-2 text-sm">
        <option v-for="p in periods" :key="p.id" :value="String(p.id)">{{ p.name }}</option>
      </select>
      <div v-if="message" class="text-xs text-(--text-muted)">{{ message }}</div>
      <div v-if="result" class="text-xs text-(--text-main)">
        Baru: {{ result.inserted }}, diperbarui: {{ result.updated }}, dilewati: {{ result.skipped }}
      </div>
      <div class="flex justify-end gap-2 pt-2">
        <button @click="open = false" class="h-9 px-3 rounded-md border border-(--border-soft) text-sm">Tutup</button>
        <button @click="pull" :disabled="loading || !periodId" class="h-9 px-3 rounded-md bg-(--primary) text-white text-sm disabled:opacity-50">
          {{ loading ? 'Memproses...' : 'Tarik Data' }}
        </button>
      </div>
    </div>
  </div>
</template>
