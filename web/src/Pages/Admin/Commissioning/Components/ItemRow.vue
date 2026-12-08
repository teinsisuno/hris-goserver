<script setup>
import { computed } from 'vue'
import Badge from '@/Components/Badge.vue'

const props = defineProps({
  item: { type: Object, required: true },
  findings: { type: Array, default: () => [] },
  canDev: { type: Boolean, default: false },
  canHr: { type: Boolean, default: false },
  canEditFindings: { type: Boolean, default: false },
  readonly: { type: Boolean, default: false },
})
const emit = defineEmits(['update-dev', 'update-hr', 'add-finding', 'edit-finding', 'note-dev', 'note-hr'])

const options = [
  { value: 'pending', label: 'Belum' },
  { value: 'pass', label: 'Lulus' },
  { value: 'fail', label: 'Gagal' },
  { value: 'na', label: 'N/A' },
]

const activeFindings = computed(() => props.findings.filter((f) => f.status !== 'verified' && f.status !== 'cancelled'))
const failWithoutFinding = computed(() =>
  (props.item.dev_status === 'fail' || props.item.hr_status === 'fail') && activeFindings.value.length === 0,
)
const naWithoutNote = computed(() =>
  (props.item.dev_status === 'na' && !String(props.item.dev_note || '').trim())
  || (props.item.hr_status === 'na' && !String(props.item.hr_note || '').trim()),
)

function dt(value) {
  if (!value) return ''
  return String(value).replace('T', ' ').slice(0, 16)
}
</script>

<template>
  <div class="px-4 py-3 border-b border-(--border-soft) last:border-b-0">
    <div class="flex flex-col lg:flex-row lg:items-start gap-3">
      <div class="flex-1 min-w-0">
        <div class="flex items-start gap-2">
          <span class="text-sm text-(--text-main)">{{ item.process_text }}</span>
          <Badge v-if="item.is_backfill" variant="info">Backfill</Badge>
        </div>
        <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-(--text-muted)">
          <span v-if="item.dev_checked_at">Dev: {{ dt(item.dev_checked_at) }}</span>
          <span v-if="item.hr_checked_at">HR: {{ dt(item.hr_checked_at) }}</span>
          <span v-if="activeFindings.length" class="text-(--danger)">
            {{ activeFindings.length }} temuan aktif
          </span>
          <Badge v-if="item.priority" :variant="item.priority === 'P0' ? 'danger' : item.priority === 'P1' ? 'warning' : 'neutral'">
            {{ item.priority }}
          </Badge>
        </div>
        <p v-if="failWithoutFinding" class="mt-1 text-xs text-(--danger)">
          Status gagal wajib memiliki minimal satu temuan aktif.
        </p>
        <p v-if="naWithoutNote" class="mt-1 text-xs text-(--warning)">
          Status N/A wajib memiliki catatan alasan.
        </p>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 lg:w-[520px]">
        <div class="rounded-lg border border-(--border-soft) p-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-(--text-muted)">DEV</span>
            <button
              class="text-xs text-(--primary) disabled:opacity-40"
              :disabled="!canDev || readonly"
              @click="emit('note-dev')"
            >Catatan</button>
          </div>
          <select
            :value="item.dev_status"
            class="ui-select w-full mt-1 text-sm"
            :disabled="!canDev || readonly"
            @change="emit('update-dev', $event.target.value)"
          >
            <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <p v-if="item.dev_note" class="mt-1 text-xs text-(--text-muted) line-clamp-2">{{ item.dev_note }}</p>
        </div>

        <div class="rounded-lg border border-(--border-soft) p-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-(--text-muted)">HR</span>
            <button
              class="text-xs text-(--primary) disabled:opacity-40"
              :disabled="!canHr || readonly"
              @click="emit('note-hr')"
            >Catatan</button>
          </div>
          <select
            :value="item.hr_status"
            class="ui-select w-full mt-1 text-sm"
            :disabled="!canHr || readonly"
            @change="emit('update-hr', $event.target.value)"
          >
            <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <p v-if="item.hr_note" class="mt-1 text-xs text-(--text-muted) line-clamp-2">{{ item.hr_note }}</p>
        </div>
      </div>

      <div v-if="canEditFindings" class="lg:w-40 flex lg:flex-col gap-2 lg:items-end">
        <button class="text-xs text-(--primary) hover:underline disabled:opacity-40" :disabled="readonly" @click="emit('add-finding')">
          + Temuan
        </button>
        <button
          v-if="activeFindings.length"
          class="text-xs text-(--text-muted) hover:underline"
          @click="emit('edit-finding', activeFindings[0])"
        >
          Kelola temuan
        </button>
      </div>
    </div>
  </div>
</template>
