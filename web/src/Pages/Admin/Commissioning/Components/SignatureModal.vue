<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import BaseModal from '@/Components/BaseModal.vue'
import BaseButton from '@/Components/BaseButton.vue'
import SignatureCanvas from './SignatureCanvas.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  sessionId: { type: [Number, String], required: true },
  party: { type: String, default: 'dev' },
  signerName: { type: String, default: '' },
})
const emit = defineEmits(['close', 'signed'])

const api = useApi()
const notification = useNotification()
const tab = ref('draw')
const drawn = ref('')
const file = ref(null)
const preview = ref('')
const name = ref('')
const agreed = ref(false)
const saving = ref(false)

const partyLabel = computed(() => props.party === 'dev' ? 'Dev' : 'HR')
const canSubmit = computed(() => agreed.value && name.value.trim() && (tab.value === 'draw' ? Boolean(drawn.value) : Boolean(file.value)))

watch(() => props.show, (open) => {
  if (!open) return
  tab.value = 'draw'
  drawn.value = ''
  file.value = null
  preview.value = ''
  name.value = props.signerName || ''
  agreed.value = false
})

watch(file, (value) => {
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = value ? URL.createObjectURL(value) : ''
})

onBeforeUnmount(() => {
  if (preview.value) URL.revokeObjectURL(preview.value)
})

function onFile(event) {
  const selected = event.target.files?.[0] || null
  if (selected && selected.size > 2 * 1024 * 1024) {
    notification.warning('Ukuran gambar tanda tangan maksimal 2 MB.')
    event.target.value = ''
    file.value = null
    return
  }
  file.value = selected
}

function dataUrlToBlob(dataUrl) {
  const [meta, base64] = dataUrl.split(',')
  const mime = meta.match(/data:([^;]+)/)?.[1] || 'image/png'
  const binary = atob(base64)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i)
  return new Blob([bytes], { type: mime })
}

async function submit() {
  if (!canSubmit.value) {
    notification.warning('Lengkapi nama, gambar tanda tangan, dan pernyataan.')
    return
  }
  saving.value = true
  try {
    const form = new FormData()
    form.append('party', props.party)
    form.append('method', tab.value)
    form.append('signer_name', name.value.trim())
    if (tab.value === 'draw') {
      form.append('image', dataUrlToBlob(drawn.value), 'signature.png')
    } else {
      form.append('image', file.value, file.value.name)
    }
    await api.post(`/api/v1/commissioning/sessions/${props.sessionId}/sign`, form)
    notification.success(`Tanda tangan ${partyLabel.value} tersimpan.`)
    emit('signed')
    emit('close')
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan tanda tangan.')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" :title="`Tanda Tangan ${partyLabel}`" @close="emit('close')">
    <div class="space-y-4">
      <div class="flex gap-2">
        <button
          type="button"
          class="px-3 py-2 text-sm rounded-lg border"
          :class="tab === 'draw' ? 'border-(--primary) text-(--primary) bg-(--primary)/5' : 'border-(--border-soft) text-(--text-muted)'"
          @click="tab = 'draw'"
        >Gambar</button>
        <button
          type="button"
          class="px-3 py-2 text-sm rounded-lg border"
          :class="tab === 'upload' ? 'border-(--primary) text-(--primary) bg-(--primary)/5' : 'border-(--border-soft) text-(--text-muted)'"
          @click="tab = 'upload'"
        >Upload</button>
      </div>

      <div v-if="tab === 'draw'">
        <SignatureCanvas v-model="drawn" :height="220" />
      </div>
      <div v-else class="space-y-2">
        <input type="file" accept="image/png,image/jpeg" class="ui-input w-full" @change="onFile" />
        <img v-if="preview" :src="preview" alt="Preview tanda tangan" class="max-h-40 rounded-lg border border-(--border-soft) bg-white p-2" />
        <p class="text-xs text-(--text-muted)">PNG/JPEG, maksimal 2 MB.</p>
      </div>

      <div>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Nama Penandatangan</label>
        <input v-model="name" type="text" class="ui-input w-full" placeholder="Nama lengkap" />
      </div>
      <label class="flex items-start gap-2 text-sm text-(--text-main)">
        <input v-model="agreed" type="checkbox" class="ui-checkbox mt-0.5" />
        <span>Saya menyatakan pemeriksaan pada kolom {{ partyLabel }} ini benar dan dapat dipertanggungjawabkan.</span>
      </label>
    </div>
    <template #footer>
      <BaseButton variant="secondary" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="saving" :disabled="!canSubmit" @click="submit">Tanda Tangan</BaseButton>
    </template>
  </BaseModal>
</template>
