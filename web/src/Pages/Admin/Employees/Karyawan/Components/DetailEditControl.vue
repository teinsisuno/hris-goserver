<script setup>
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'

/**
 * Kontrol untuk satu baris sunting-di-tempat.
 *
 * `model` adalah objek form utuh (bukan satu nilai), karena dua tipe baris
 * mengurus lebih dari satu kunci: `place_date` (tempat + tanggal lahir) dan
 * `npwp` (nomor + centang memiliki NPWP).
 */
const props = defineProps({
  row: { type: Object, required: true },
  model: { type: Object, required: true },
  errors: { type: Object, default: () => ({}) },
})

const err = (key) => props.errors[key] ?? ''
</script>

<template>
  <div class="space-y-2">
    <template v-if="row.type === 'text' || row.type === 'email'">
      <TextInput v-model="model[row.key]" :type="row.type" :error="err(row.key)" />
    </template>

    <template v-else-if="row.type === 'textarea'">
      <textarea
        v-model="model[row.key]"
        rows="3"
        class="ui-textarea"
        :class="{ 'ui-textarea-error': err(row.key) }"
      ></textarea>
      <p v-if="err(row.key)" class="ui-error">{{ err(row.key) }}</p>
    </template>

    <template v-else-if="row.type === 'select'">
      <SelectInput
        v-model="model[row.key]"
        :options="row.options"
        placeholder="Pilih…"
        :error="err(row.key)"
      />
    </template>

    <template v-else-if="row.type === 'place_date'">
      <TextInput v-model="model.place_of_birth" placeholder="Tempat lahir" :error="err('place_of_birth')" />
      <TextInput v-model="model.date_of_birth" type="date" :error="err('date_of_birth')" />
    </template>

    <template v-else-if="row.type === 'npwp'">
      <TextInput v-model="model.npwp" placeholder="Nomor NPWP" :error="err('npwp')" />
      <label class="flex items-center gap-2 text-sm text-(--text-main)">
        <input v-model="model.has_npwp" type="checkbox" class="ui-checkbox" />
        Karyawan memiliki NPWP
      </label>
    </template>
  </div>
</template>
