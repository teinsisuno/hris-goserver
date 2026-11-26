<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../composables/useApi'
import BaseModal from '../../../../Components/BaseModal.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  sessionId: { type: Number, default: null },
})
const emit = defineEmits(['close'])

const { get } = useApi()
const data = ref(null)
const loading = ref(false)

const components = computed(() => {
  const ev = data.value?.evidence ?? {}
  return [
    ['IN match', ev.in_match],
    ['OUT match', ev.out_match],
    ['Durasi', ev.duration],
    ['Perilaku', ev.behavior],
    ['Urutan', ev.sequence],
    ['Kualitas data', ev.data_quality],
  ].filter(([, value]) => typeof value === 'number')
})

function percent(value) {
  return `${Math.round((value ?? 0) * 100)}%`
}

async function load(id) {
  if (!id) return
  loading.value = true
  try {
    const response = await get(`/api/v1/attendance/detect/sessions/${id}`)
    data.value = response?.data ?? null
  } catch {
    data.value = null
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.sessionId],
  ([show, id]) => {
    if (show && id) load(id)
    if (!show) data.value = null
  }
)
</script>

<template>
  <BaseModal :show="show" title="Detail Sesi Deteksi" size="lg" @close="emit('close')">
    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat detail…</p>
    </div>
    <div v-else-if="!data" class="ui-empty">
      <i class="bx bx-info-circle"></i>
      <p>Detail sesi tidak tersedia.</p>
    </div>
    <div v-else class="space-y-4">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-sm font-semibold text-(--text-main)">{{ data.employee_code }}</span>
        <span class="text-sm text-(--text-muted)">{{ data.work_date }}</span>
        <span class="ui-badge">{{ data.status }}</span>
        <span class="ui-badge">{{ data.type }}</span>
        <span class="ui-badge">{{ percent(data.confidence) }}</span>
        <span v-if="data.needs_audit" class="ui-badge ui-badge-warning">perlu audit</span>
      </div>

      <div class="grid grid-cols-2 gap-3 text-sm">
        <div><span class="text-(--text-muted)">IN</span> · {{ data.in_datetime || '—' }}</div>
        <div><span class="text-(--text-muted)">OUT</span> · {{ data.out_datetime || '—' }}</div>
      </div>

      <div v-if="data.audit_codes?.length" class="flex flex-wrap gap-2">
        <span v-for="code in data.audit_codes" :key="code" class="ui-badge ui-badge-warning">{{ code }}</span>
      </div>

      <div>
        <p class="text-xs font-semibold text-(--text-muted) mb-2">Bukti skor</p>
        <div v-for="[label, value] in components" :key="label" class="mb-2">
          <div class="flex justify-between text-xs">
            <span>{{ label }}</span>
            <span class="tabular-nums">{{ percent(value) }}</span>
          </div>
          <div class="h-1.5 rounded bg-(--bg-elevated) overflow-hidden">
            <div class="h-full bg-(--accent)" :style="{ width: percent(value) }"></div>
          </div>
        </div>
      </div>

      <div>
        <p class="text-xs font-semibold text-(--text-muted) mb-2">Tap mentah</p>
        <div v-if="data.in_logs?.length" class="divide-y divide-(--border-soft)">
          <div v-for="log in data.in_logs" :key="log.id" class="flex items-center justify-between py-1 text-sm">
            <span class="tabular-nums">{{ log.scan_datetime }}</span>
            <span class="text-xs text-(--text-muted)">
              {{ log.machine_name || '—' }}<span v-if="log.verify_type"> · {{ log.verify_type }}</span>
            </span>
          </div>
        </div>
        <p v-else class="text-sm text-(--text-muted)">Tidak ada tap tercatat.</p>
      </div>
    </div>
  </BaseModal>
</template>
