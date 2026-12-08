<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import BaseModal from '@/Components/BaseModal.vue'
import BaseButton from '@/Components/BaseButton.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  templates: { type: Array, default: () => [] },
})
const emit = defineEmits(['close', 'created'])

const api = useApi()
const notification = useNotification()
const saving = ref(false)
const form = ref({ template_id: '', title: '', app_version: '', notes: '' })

const selectedTemplate = computed(() => props.templates.find((item) => Number(item.id) === Number(form.value.template_id)))

watch(() => props.show, (open) => {
  if (!open) return
  form.value = {
    template_id: props.templates[0]?.id ?? '',
    title: '',
    app_version: '',
    notes: '',
  }
}, { immediate: true })

async function submit() {
  if (!form.value.template_id) {
    notification.warning('Pilih template commissioning.')
    return
  }
  saving.value = true
  try {
    const response = await api.post('/api/v1/commissioning/sessions', {
      template_id: Number(form.value.template_id),
      title: form.value.title.trim(),
      app_version: form.value.app_version.trim(),
      notes: form.value.notes,
    })
    notification.success('Sesi commissioning dibuat.')
    emit('created', response?.data?.session ?? null)
  } catch (error) {
    notification.error(error.message || 'Gagal membuat sesi commissioning.')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" title="Buat Sesi Commissioning" @close="emit('close')">
    <div class="space-y-4">
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Template</label>
        <select v-model="form.template_id" class="ui-select w-full">
          <option value="" disabled>Pilih template</option>
          <option v-for="template in templates" :key="template.id" :value="template.id">
            {{ template.title }} — {{ template.code }} v{{ template.version }}
          </option>
        </select>
        <p v-if="selectedTemplate" class="text-xs text-(--text-muted) mt-1">
          {{ selectedTemplate.source_doc }}
        </p>
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Judul Sesi</label>
        <input v-model="form.title" type="text" class="ui-input w-full" placeholder="Mis. Commissioning Core - Cabang Jakarta" />
        <p class="text-xs text-(--text-muted) mt-1">Kosongkan untuk memakai judul template.</p>
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Versi Aplikasi</label>
        <input v-model="form.app_version" type="text" class="ui-input w-full" placeholder="Mis. Core v1.0 / commit abc123" />
      </div>
      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Catatan</label>
        <textarea v-model="form.notes" rows="3" class="ui-textarea w-full" placeholder="Catatan sesi (opsional)" />
      </div>
    </div>
    <template #footer>
      <BaseButton variant="secondary" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="saving" @click="submit">Buat Sesi</BaseButton>
    </template>
  </BaseModal>
</template>
