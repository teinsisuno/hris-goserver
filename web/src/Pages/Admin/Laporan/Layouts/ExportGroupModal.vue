<template>
  <BaseModal :show="show" title="Export Grup Laporan" size="lg" @close="$emit('close')">
    <div v-if="loading" class="py-8 text-center text-sm text-(--text-muted)">
      <i class="bx bx-loader-alt bx-spin text-2xl"></i>
      <p class="mt-2">Memuat pilihan export…</p>
    </div>

    <div v-else class="space-y-4">
      <div class="flex flex-wrap items-end gap-3 rounded-md border border-(--border-soft) p-3">
        <div class="ui-field">
          <label class="ui-label" for="export-group-period">Periode export</label>
          <select id="export-group-period" v-model="selectedPeriodId" class="ui-select w-72" @change="loadOptions">
            <option v-if="periods.length === 0" value="">Belum ada periode</option>
            <option v-for="period in periods" :key="period.id" :value="String(period.id)">
              {{ period.name }}
            </option>
          </select>
        </div>
        <span class="pb-2 text-xs text-(--text-muted)">
          Semua laporan dalam file ini diambil untuk periode terpilih.
        </span>
      </div>

      <p class="ui-help">
        Semua laporan dikemas menjadi satu file Excel, satu sheet per laporan. Pilihan di bawah
        diambil dari data periode &amp; work base terpilih.
      </p>

      <div
        v-for="filter in filters"
        :key="filter.key"
        class="rounded-md border border-(--border-soft) p-3 space-y-2"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <p class="text-sm font-semibold text-(--text-main)">{{ filter.title }}</p>
            <p class="ui-help">{{ filter.hint }}</p>
          </div>
          <label
            v-if="filter.items.length > 0"
            class="flex cursor-pointer select-none items-center gap-2 text-xs font-medium text-(--text-muted)"
          >
            <input
              type="checkbox"
              class="ui-checkbox"
              :checked="allSelected(filter)"
              @change="toggleAll(filter, $event)"
            />
            Pilih semua
          </label>
        </div>

        <p v-if="filter.items.length === 0" class="text-xs italic text-(--text-muted)">
          Tidak ada pilihan pada periode ini.
        </p>

        <div v-else class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <label
            v-for="item in filter.items"
            :key="filter.key + '-' + item.value"
            class="flex cursor-pointer select-none items-start gap-2 text-sm"
          >
            <input
              type="checkbox"
              class="ui-checkbox mt-0.5"
              :value="item.value"
              :checked="(selection[filter.key] || []).includes(item.value)"
              @change="toggleItem(filter.key, item.value, $event)"
            />
            <span>
              <span class="font-medium text-(--text-main)">{{ item.label }}</span>
              <span v-if="item.sub" class="ml-1 text-xs text-(--text-muted)">{{ item.sub }}</span>
            </span>
          </label>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex w-full items-center justify-end gap-2">
        <BaseButton variant="ghost" @click="$emit('close')">Batal</BaseButton>
        <BaseButton variant="primary" :loading="exporting" :disabled="loading" @click="exportGrup">
          <template #icon-left><i class="bx bx-download text-base"></i></template>
          Export
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import BaseModal from '@/Components/BaseModal.vue'
import BaseButton from '@/Components/BaseButton.vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'

const props = defineProps({
  show: { type: Boolean, default: false },
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  periods: { type: Array, default: () => [] },
})

const emit = defineEmits(['close'])
const { get } = useApi()
const notify = useNotification()

const loading = ref(false)
const exporting = ref(false)
const filters = ref([])
const selection = reactive({})
const selectedPeriodId = ref('')

function allSelected(filter) {
  const selected = selection[filter.key] || []
  return filter.items.length > 0 && selected.length === filter.items.length
}

function toggleAll(filter, event) {
  selection[filter.key] = event.target.checked ? filter.items.map((item) => item.value) : []
}

function toggleItem(key, value, event) {
  const list = selection[key] || []
  if (event.target.checked) {
    if (!list.includes(value)) selection[key] = [...list, value]
  } else {
    selection[key] = list.filter((item) => item !== value)
  }
}

async function loadOptions() {
  filters.value = []
  for (const key of Object.keys(selection)) delete selection[key]
  if (!props.workBaseId || !selectedPeriodId.value) return
  loading.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', selectedPeriodId.value)
    const res = await get(`/api/v1/laporan/export-group/options?${params.toString()}`)
    filters.value = res.filters || []
    for (const filter of filters.value) {
      selection[filter.key] = (filter.items || []).map((item) => item.value)
    }
  } catch (error) {
    console.error('Gagal memuat pilihan export grup', error)
    notify.error(error?.message || 'Gagal memuat pilihan export grup.')
  } finally {
    loading.value = false
  }
}

watch(
  () => props.show,
  (isOpen) => {
    if (!isOpen) return
    selectedPeriodId.value = String(props.periodId || props.periods?.[0]?.id || '')
    loadOptions()
  },
)

async function exportGrup() {
  if (!props.workBaseId || !selectedPeriodId.value) {
    notify.warning('Pilih work base dan periode terlebih dahulu.')
    return
  }
  exporting.value = true
  try {
    const params = new URLSearchParams()
    params.append('work_base_id', props.workBaseId)
    params.append('period_id', selectedPeriodId.value)
    for (const filter of filters.value) {
      const selected = selection[filter.key] || []
      if (selected.length === 0) {
        // Penanda bahwa filter ada tapi kosong (lewati bagian tersebut).
        params.append(filter.key + '[]', '')
      } else {
        for (const value of selected) params.append(filter.key + '[]', value)
      }
    }
    const token = localStorage.getItem('token')
    const res = await fetch(`/api/v1/laporan/export-group?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })
    if (!res.ok) {
      let message = 'Gagal export grup laporan.'
      try {
        const body = await res.json()
        if (body?.message) message = body.message
      } catch {}
      throw new Error(message)
    }
    const blob = await res.blob()
    const downloadUrl = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = downloadUrl
    link.setAttribute('download', 'GAJI_KUS.xlsx')
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    URL.revokeObjectURL(downloadUrl)
    notify.success('File export grup berhasil diunduh.')
    emit('close')
  } catch (error) {
    notify.error(error?.message || 'Gagal export grup laporan.')
  } finally {
    exporting.value = false
  }
}
</script>
