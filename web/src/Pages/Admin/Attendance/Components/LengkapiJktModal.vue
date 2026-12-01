<template>
  <BaseModal :show="show" title="Lengkapi JKT" size="sm" :closeable="!isProcessing" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="errorMessage" class="p-3 rounded-md text-sm font-medium
        bg-(--danger)/10 border border-(--danger)/30 text-(--danger)">
        {{ errorMessage }}
      </div>

      <p class="text-sm text-(--text-muted)">
        Mengisi check-in/check-out karyawan group Jakarta dari jadwal shift.
        Hanya hari kerja &amp; Sabtu tanpa cuti/izin/sakit dan bukan holiday.
        Minggu, holiday, hari off, dan baris terkunci dilewati.
      </p>

      <div class="grid grid-cols-2 gap-4">
        <div class="ui-field">
          <label class="ui-label">Dari Tanggal</label>
          <input v-model="startDate" type="date" :min="periodStart" :max="maxEnd"
            class="ui-input" :disabled="isProcessing" />
        </div>
        <div class="ui-field">
          <label class="ui-label">Sampai Tanggal</label>
          <input v-model="endDate" type="date" :min="periodStart" :max="maxEnd"
            class="ui-input" :disabled="isProcessing" />
        </div>
      </div>

      <p v-if="rangeError" class="ui-error">{{ rangeError }}</p>
    </div>

    <template #footer>
      <div class="flex gap-3 w-full">
        <BaseButton variant="secondary" :disabled="isProcessing" @click="emit('close')">Batal</BaseButton>
        <span class="flex-1"></span>
        <BaseButton variant="primary" :loading="isProcessing" :disabled="!!rangeError" @click="process">
          Proses
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'

const props = defineProps({
  show: { type: Boolean, default: false },
  periodId: { type: [String, Number], default: '' },
  workBaseId: { type: [String, Number, null], default: null },
  periodStart: { type: String, default: '' },
  periodEnd: { type: String, default: '' },
  today: { type: String, default: '' },
})
const emit = defineEmits(['close', 'processed'])
const { post } = useApi()

const startDate = ref('')
const endDate = ref('')
const isProcessing = ref(false)
const errorMessage = ref('')

const maxEnd = computed(() => (props.today && props.periodEnd
  ? (props.periodEnd < props.today ? props.periodEnd : props.today)
  : props.periodEnd))

const rangeError = computed(() => {
  if (!startDate.value || !endDate.value) return 'Isi tanggal mulai dan tanggal selesai.'
  if (startDate.value > endDate.value) return 'Tanggal mulai harus sebelum atau sama dengan tanggal selesai.'
  if (props.periodStart && startDate.value < props.periodStart) return 'Tanggal mulai berada di luar periode.'
  if (maxEnd.value && endDate.value > maxEnd.value) return 'Tanggal selesai melewati batas periode/hari ini.'
  return ''
})

function reset() {
  startDate.value = props.periodStart || ''
  endDate.value = maxEnd.value || ''
  errorMessage.value = ''
}

watch(() => props.show, (open) => { if (open) reset() })

async function process() {
  if (rangeError.value) return
  isProcessing.value = true
  errorMessage.value = ''
  try {
    const res = await post('/api/v1/attendance/prepare/lengkapi-jkt', {
      period_id: props.periodId,
      work_base_id: props.workBaseId,
      start_date: startDate.value,
      end_date: endDate.value,
    })
    if (res.success === false) {
      errorMessage.value = res.message || 'Sebagian baris gagal dilengkapi.'
      return
    }
    emit('processed', { message: res.message, stats: res.stats })
    emit('close')
  } catch (e) {
    errorMessage.value = e.message || 'Gagal memproses Lengkapi JKT.'
  } finally {
    isProcessing.value = false
  }
}
</script>
