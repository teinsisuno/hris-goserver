<script setup>
import { computed, ref, watch } from 'vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'

/**
 * Modal **kelompok kompensasi** — dipakai untuk membuat dan mengubah kelompok.
 *
 * Isinya: nama kelompok, tanggal bayar, dan daftar karyawan anggota. Daftar
 * anggota bisa diubah dari sini — buang lewat tombol ×, tambah lewat pemilih di
 * bawah daftar. Yang boleh ditambahkan hanya kontrak yang **belum berkelompok**
 * (atau memang sudah anggota kelompok ini).
 *
 * Komponen ini tidak memanggil API: ia hanya menyiapkan payload lalu
 * memancarkan `save`, supaya halaman induk yang menentukan create/update.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  mode: { type: String, default: 'create' }, // 'create' | 'edit'
  group: { type: Object, default: null },
  contracts: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'save'])

const name = ref('')
const paymentDate = ref('')
const memberIds = ref([])
const addId = ref('')
const error = ref('')

const isEdit = computed(() => props.mode === 'edit')

const members = computed(() =>
  memberIds.value
    .map((id) => props.contracts.find((contract) => contract.id === id))
    .filter(Boolean)
)

const availableOptions = computed(() =>
  props.contracts
    .filter((contract) => {
      if (memberIds.value.includes(contract.id)) return false
      // Kontrak yang sudah dibayar hanya boleh tetap di kelompok asalnya.
      return ! contract.is_compensation_paid || contract.comp_group === props.group?.name
    })
    .map((contract) => ({
      value: String(contract.id),
      label: `${contract.employee?.name ?? '-'} · ${contract.employee?.employee_code ?? '-'} · ${formatDate(contract.end_date)}`,
    }))
)

watch(
  () => props.show,
  (show) => {
    if (show) init()
  },
  { immediate: true }
)

function init() {
  name.value = props.group?.name ?? ''
  paymentDate.value = props.group?.payment_date ?? today()
  memberIds.value = [...(props.group?.contract_ids ?? [])]
  addId.value = ''
  error.value = ''
}

function today() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function removeMember(id) {
  memberIds.value = memberIds.value.filter((memberId) => memberId !== id)
}

function addMember() {
  const id = Number(addId.value)
  if (! id || memberIds.value.includes(id)) return

  memberIds.value = [...memberIds.value, id]
  addId.value = ''
}

function submit() {
  error.value = ''

  if (! name.value.trim()) {
    error.value = 'Nama kelompok wajib diisi.'
    return
  }

  if (! paymentDate.value) {
    error.value = 'Tanggal bayar wajib diisi.'
    return
  }

  if (memberIds.value.length === 0) {
    error.value = 'Kelompok harus punya minimal satu karyawan.'
    return
  }

  emit('save', {
    name: name.value.trim(),
    payment_date: paymentDate.value,
    contract_ids: memberIds.value,
  })
}

const formatDate = (date) => {
  if (! date) return '-'
  return new Date(date).toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

const formatCurrency = (value) => 'Rp ' + Number(value || 0).toLocaleString('id-ID')
</script>

<template>
  <BaseModal
    :show="show"
    :title="isEdit ? 'Ubah Kelompok Kompensasi' : 'Buat Kelompok Kompensasi'"
    size="lg"
    :closeable="! saving"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <TextInput
        v-model="name"
        label="Nama Kelompok"
        placeholder="cth: Kompensasi Oktober 2026"
        required
        :disabled="saving"
      />

      <TextInput
        v-model="paymentDate"
        type="date"
        label="Tanggal Bayar"
        required
        :disabled="saving"
      />

      <div>
        <div class="flex items-center justify-between mb-2">
          <label class="ui-label">Karyawan ({{ members.length }})</label>
          <span class="text-xs text-(--text-muted)">
            Total {{ formatCurrency(members.reduce((sum, item) => sum + Number(item.nominal || 0), 0)) }}
          </span>
        </div>

        <div v-if="members.length === 0"
          class="rounded-md border border-dashed border-(--border-soft) px-3 py-6 text-center text-sm text-(--text-muted)">
          Belum ada karyawan di kelompok ini.
        </div>

        <div v-else class="max-h-56 overflow-y-auto rounded-md border border-(--border-soft) divide-y divide-(--border-soft)">
          <div
            v-for="item in members"
            :key="item.id"
            class="flex items-center gap-3 px-3 py-2 hover:bg-(--bg-elevated)/50 transition-colors"
          >
            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-(--text-main) truncate">{{ item.employee?.name }}</p>
              <p class="text-xs text-(--text-muted) truncate">
                {{ item.employee?.employee_code }} · akhir kontrak {{ formatDate(item.end_date) }}
              </p>
            </div>
            <span class="text-sm font-semibold text-(--text-main) whitespace-nowrap">{{ formatCurrency(item.nominal) }}</span>
            <button
              type="button"
              class="ui-row-action ui-row-action-danger shrink-0"
              title="Keluarkan dari kelompok"
              :disabled="saving"
              @click="removeMember(item.id)"
            >
              <i class="bx bx-x text-lg"></i>
            </button>
          </div>
        </div>
      </div>

      <div class="flex items-end gap-2">
        <div class="flex-1">
          <SelectInput
            v-model="addId"
            label="Tambah karyawan"
            :options="availableOptions"
            placeholder="Pilih karyawan yang belum berkelompok"
            :disabled="saving || availableOptions.length === 0"
          />
        </div>
        <BaseButton
          variant="secondary"
          :disabled="saving || ! addId"
          @click="addMember"
        >
          <template #icon-left><i class="bx bx-plus"></i></template>
          Tambah
        </BaseButton>
      </div>

      <p v-if="availableOptions.length === 0" class="ui-help">
        Semua kontrak di periode ini sudah masuk kelompok.
      </p>

      <p v-if="error" class="ui-error">{{ error }}</p>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="saving" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="saving" @click="submit">
        <template #icon-left><i class="bx bx-check-double"></i></template>
        Simpan
      </BaseButton>
    </template>
  </BaseModal>
</template>
