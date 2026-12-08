<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import BaseModal from '@/Components/BaseModal.vue'
import BaseButton from '@/Components/BaseButton.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  sessionId: { type: [Number, String], required: true },
  item: { type: Object, default: null },
  finding: { type: Object, default: null },
  canDev: { type: Boolean, default: false },
  canHr: { type: Boolean, default: false },
  canManage: { type: Boolean, default: false },
})
const emit = defineEmits(['close', 'saved'])

const api = useApi()
const notification = useNotification()
const saving = ref(false)
const form = ref({
  priority: 'P2',
  symptom: '',
  expectation: '',
  pic: '',
  target_date: '',
  notes: '',
})

const isEdit = computed(() => Boolean(props.finding?.id))
const status = computed(() => props.finding?.status || 'open')

watch(() => props.show, (open) => {
  if (!open) return
  form.value = {
    priority: props.finding?.priority || 'P2',
    symptom: props.finding?.symptom || '',
    expectation: props.finding?.expectation || '',
    pic: props.finding?.pic || '',
    target_date: props.finding?.target_date ? String(props.finding.target_date).slice(0, 10) : '',
    notes: props.finding?.notes || '',
  }
}, { immediate: true })

function payload(extra = {}) {
  return {
    priority: form.value.priority,
    symptom: form.value.symptom,
    expectation: form.value.expectation,
    pic: form.value.pic,
    target_date: form.value.target_date || '',
    notes: form.value.notes,
    ...extra,
  }
}

async function create() {
  if (!form.value.symptom.trim()) {
    notification.warning('Gejala wajib diisi.')
    return
  }
  saving.value = true
  try {
    await api.post(`/api/v1/commissioning/sessions/${props.sessionId}/items/${props.item.id}/findings`, payload())
    notification.success('Temuan ditambahkan.')
    emit('saved')
    emit('close')
  } catch (error) {
    notification.error(error.message || 'Gagal menambah temuan.')
  } finally {
    saving.value = false
  }
}

async function update(extra = {}) {
  if (!props.finding?.id) return
  saving.value = true
  try {
    await api.put(`/api/v1/commissioning/sessions/${props.sessionId}/findings/${props.finding.id}`, payload(extra))
    notification.success('Temuan diperbarui.')
    emit('saved')
    emit('close')
  } catch (error) {
    notification.error(error.message || 'Gagal memperbarui temuan.')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" :title="isEdit ? `Temuan ${finding.code}` : 'Tambah Temuan'" @close="emit('close')">
    <div class="space-y-3">
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-1">Prioritas</label>
          <select v-model="form.priority" class="ui-select w-full">
            <option value="P0">P0</option>
            <option value="P1">P1</option>
            <option value="P2">P2</option>
          </select>
        </div>
        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-1">PIC</label>
          <input v-model="form.pic" type="text" class="ui-input w-full" placeholder="Nama PIC" />
        </div>
        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-1">Target</label>
          <input v-model="form.target_date" type="date" class="ui-input w-full" />
        </div>
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Gejala</label>
        <textarea v-model="form.symptom" rows="2" class="ui-textarea w-full" placeholder="Apa yang terjadi?" />
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Harapan</label>
        <textarea v-model="form.expectation" rows="2" class="ui-textarea w-full" placeholder="Seharusnya bagaimana?" />
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Catatan</label>
        <textarea v-model="form.notes" rows="2" class="ui-textarea w-full" />
      </div>
      <div v-if="isEdit" class="flex flex-wrap items-center gap-2 text-xs">
        <span class="text-(--text-muted)">Status:</span>
        <span class="font-semibold">{{ status }}</span>
      </div>
    </div>
    <template #footer>
      <BaseButton variant="secondary" @click="emit('close')">Batal</BaseButton>
      <BaseButton v-if="!isEdit" variant="primary" :loading="saving" @click="create">Simpan Temuan</BaseButton>
      <template v-else>
        <BaseButton variant="secondary" :loading="saving" @click="update()">Simpan Perubahan</BaseButton>
        <BaseButton v-if="status === 'open' && canDev" variant="primary" :loading="saving" @click="update({ status: 'fixed' })">Tandai Fixed</BaseButton>
        <BaseButton v-if="status === 'fixed' && canHr" variant="success" :loading="saving" @click="update({ status: 'verified' })">Verifikasi</BaseButton>
        <BaseButton v-if="status === 'fixed' && canHr" variant="warning" :loading="saving" @click="update({ status: 'open' })">Kembali Open</BaseButton>
        <BaseButton v-if="canManage && status !== 'verified'" variant="danger" :loading="saving" @click="update({ status: 'cancelled' })">Batalkan</BaseButton>
      </template>
    </template>
  </BaseModal>
</template>
