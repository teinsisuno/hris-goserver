<script setup>
/**
 * Ganti nama bagian atau pekerjaan langsung dari papan.
 *
 * Satu komponen untuk keduanya karena bedanya hanya kata di judul — memisahkannya
 * jadi dua modal yang isinya sama persis tidak memberi apa pun.
 */
import { ref, watch } from 'vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import TextInput from '../../../../../Components/TextInput.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  // 'department' = bagian, 'position' = pekerjaan.
  type: { type: String, default: 'department' },
  item: { type: Object, default: null },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'submit'])

const name = ref('')
const error = ref('')

const label = () => (props.type === 'department' ? 'Nama bagian' : 'Nama pekerjaan')

// Isian diisi ulang tiap kali modal dibuka, supaya sisa ketikan sebelumnya tidak
// tertinggal di nama entitas yang berbeda.
watch(
  () => [props.show, props.item],
  () => {
    if (!props.show) return

    name.value = props.item?.name ?? ''
    error.value = ''
  },
  { immediate: true },
)

function submit() {
  const value = name.value.trim()

  if (value === '') {
    error.value = `${label()} tidak boleh kosong.`

    return
  }

  if (value === props.item?.name) {
    emit('close')

    return
  }

  emit('submit', value)
}
</script>

<template>
  <BaseModal
    :show="show"
    :title="type === 'department' ? 'Ganti Nama Bagian' : 'Ganti Nama Pekerjaan'"
    size="sm"
    :closeable="!loading"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <TextInput
        v-model="name"
        :label="label()"
        :error="error"
        :disabled="loading"
        required
      />
    </form>

    <template #footer>
      <BaseButton variant="secondary" :disabled="loading" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="loading" @click="submit">Simpan</BaseButton>
    </template>
  </BaseModal>
</template>
