<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../../composables/useApi'

const OPTION_KEY = 'hris:supervisor:work_base_id'
const items = ref([])
const activeId = ref('')

onMounted(async () => {
  try {
    const res = await api('/api/organization/work-bases?active_only=1')
    items.value = (res?.data || []).filter((w) => w.is_active !== false)
    const saved = localStorage.getItem(OPTION_KEY)
    if (saved && items.value.some((w) => String(w.id) === String(saved))) {
      activeId.value = String(saved)
    } else if (items.value.length) {
      activeId.value = String(items.value[0].id)
      localStorage.setItem(OPTION_KEY, activeId.value)
    }
  } catch {
    items.value = []
  }
})

function onChange() {
  localStorage.setItem(OPTION_KEY, activeId.value)
  window.location.reload()
}
</script>

<template>
  <select
    v-if="items.length"
    v-model="activeId"
    @change="onChange"
    class="h-9 rounded-md bg-(--bg-elevated) border border-(--border-soft) px-2 text-xs text-(--text-main) max-w-44"
    title="Work base aktif"
  >
    <option v-for="w in items" :key="w.id" :value="String(w.id)">
      {{ w.code }} — {{ w.name }}
    </option>
  </select>
</template>
