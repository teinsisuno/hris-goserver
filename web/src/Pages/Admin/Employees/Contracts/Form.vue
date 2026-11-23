<script setup>
import { ref, reactive, computed, watch, onMounted } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import BaseButton from '../../../../Components/BaseButton.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import Badge from '../../../../Components/Badge.vue'

/**
 * Form tambah/ubah satu kontrak, dipakai di dalam modal **Kelola**.
 *
 * Jenis kontrak dimiliki riwayat kerja (keputusan pemilik produk 5 Okt 2026):
 *
 * - **Kontrak pertama** karyawan ini — HR memilih jenisnya, dan pilihannya ditulis
 *   balik ke riwayat kerja berjalan supaya riwayat kerja tetap jadi pemiliknya.
 * - **Perpanjangan** — jenisnya terkunci, diwarisi dari riwayat kerja. Memindahkan
 *   jenis (mis. HL → kontrak) adalah pergerakan karyawan, tempatnya di Pengelolaan
 *   Karyawan (dokumen 18), bukan di sini.
 * - **Ubah** — jenis tidak pernah bisa diubah dari halaman ini.
 */
const props = defineProps({
  contract: { type: Object, default: null },
  employee: { type: Object, required: true },
  /**
   * Apakah karyawan ini **pernah** punya kontrak, termasuk yang sudah ditutup.
   *
   * Sejak pengangkatan menutup kontrak lama (`is_latest` = false, 29 Okt 2026),
   * `employee.latest_contract` bisa NULL meski riwayat kontraknya ada. Tanpa
   * penanda ini form akan menawarkan pilihan jenis seolah ini kontrak pertama,
   * padahal server tetap memperlakukannya sebagai perpanjangan.
   */
  hasContractHistory: { type: Boolean, default: false },
})

const emit = defineEmits(['success', 'cancel'])

const { get, post, put } = useApi()
const notification = useNotificationStore()

const loading = ref(false)
const errors = ref({})
const contractTypes = ref([])
const contractStatuses = ref([])

const form = reactive({
  contract_number: '',
  contract_type: 'pkwt',
  start_date: '',
  end_date: '',
  status: 'draft',
  notes: '',
})

const isEdit = computed(() => !!props.contract)

/**
 * Perpanjangan = karyawan ini sudah pernah punya kontrak sebelum baris yang
 * sedang diubah. Kontrak terakhir yang sudah ditutup pengangkatan tidak lagi
 * `is_latest`, jadi riwayatnya dibaca lewat `hasContractHistory`.
 */
const isExtension = computed(
  () => !isEdit.value && (!!props.employee?.latest_contract || props.hasContractHistory),
)

/** Jenis yang diwarisi dari riwayat kerja untuk perpanjangan. */
const inheritedType = computed(() => props.employee?.contract_type ?? null)

const inheritedLabel = computed(() => {
  const found = contractTypes.value.find((option) => option.value === inheritedType.value)
  return found?.label ?? inheritedType.value ?? '—'
})

function resetForm() {
  errors.value = {}

  if (props.contract) {
    form.contract_number = props.contract.contract_number || ''
    form.contract_type = props.contract.contract_type || 'pkwt'
    form.start_date = props.contract.start_date || ''
    form.end_date = props.contract.end_date || ''
    form.status = props.contract.status || 'draft'
    form.notes = props.contract.notes || ''
    return
  }

  // Nomor kontrak diisi contoh yang bisa disunting HR sebelum disimpan.
  const date = new Date()
  const prefix = `CTR-${date.getFullYear()}${String(date.getMonth() + 1).padStart(2, '0')}`
  const rand = Math.random().toString(36).substring(2, 6).toUpperCase()

  form.contract_number = `${prefix}-${rand}`
  form.contract_type = inheritedType.value || contractTypes.value[0]?.value || 'pkwt'
  form.start_date = ''
  form.end_date = ''
  form.status = 'draft'
  form.notes = ''
}

async function loadOptions() {
  const [types, statuses] = await Promise.all([
    get('/api/v1/konstanta/options?grup=contract_type'),
    get('/api/v1/konstanta/options?grup=contract_status'),
  ])

  contractTypes.value = types.data || []
  contractStatuses.value = statuses.data || []
}

watch(() => [props.contract, props.employee], resetForm, { deep: true })

onMounted(async () => {
  try {
    await loadOptions()
  } catch {
    notification.addNotification('Gagal memuat pilihan jenis kontrak.', 'error')
  }
  resetForm()
})

async function submitForm() {
  loading.value = true
  errors.value = {}

  const payload = {
    contract_number: form.contract_number,
    start_date: form.start_date,
    end_date: form.end_date || null,
    status: form.status,
    notes: form.notes,
  }

  // Jenis hanya dikirim saat kontrak pertama — perpanjangan & perubahan diabaikan
  // backend, jadi tidak perlu ikut dikirim.
  if (!isExtension.value && !isEdit.value) {
    payload.contract_type = form.contract_type
  }

  try {
    if (isEdit.value) {
      await put(`/api/v1/employees/${props.employee.id}/contracts/${props.contract.id}`, payload)
      notification.addNotification('Kontrak berhasil diperbarui.', 'success')
    } else {
      await post(`/api/v1/employees/${props.employee.id}/contracts`, payload)
      notification.addNotification('Kontrak berhasil ditambahkan.', 'success')
    }

    emit('success')
  } catch (e) {
    if (e.response?.data?.errors) {
      errors.value = e.response.data.errors
    } else {
      notification.addNotification(e.response?.data?.message || 'Gagal menyimpan kontrak.', 'error')
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <form class="space-y-4" @submit.prevent="submitForm">
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <TextInput
        v-model="form.contract_number"
        label="Nomor Kontrak"
        placeholder="Cth: CTR-202605-0001"
        :error="errors.contract_number?.[0]"
        required
      />

      <!-- Perpanjangan: jenis dikunci, hanya ditampilkan sebagai bacaan. -->
      <div v-if="isExtension || isEdit" class="ui-field">
        <label class="ui-label">Tipe Kontrak</label>
        <div class="ui-input flex items-center justify-between gap-2 opacity-90">
          <Badge variant="neutral">{{ inheritedLabel }}</Badge>
          <span class="text-xs text-(--text-soft)">dari riwayat kerja</span>
        </div>
        <p class="ui-help">
          Jenis kontrak dimiliki riwayat kerja. Untuk memindahkannya (mis. Harian Lepas → Kontrak),
          pakai halaman Pengelolaan Karyawan.
        </p>
        <!-- Galat jenis tetap ditampilkan meski bidangnya terkunci: server menolak
             perpanjangan bila riwayat kerja terbaru belum punya jenis sama sekali. -->
        <p v-if="errors.contract_type?.[0]" class="ui-error">{{ errors.contract_type[0] }}</p>
      </div>

      <SelectInput
        v-else
        v-model="form.contract_type"
        label="Tipe Kontrak"
        :options="contractTypes"
        :error="errors.contract_type?.[0]"
        required
      />
    </div>

    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <TextInput
        v-model="form.start_date"
        type="date"
        label="Tanggal Mulai"
        :error="errors.start_date?.[0]"
        required
      />

      <TextInput
        v-model="form.end_date"
        type="date"
        label="Tanggal Berakhir"
        :error="errors.end_date?.[0]"
      />
    </div>

    <SelectInput
      v-model="form.status"
      label="Status Kontrak"
      :options="contractStatuses"
      :error="errors.status?.[0]"
    />

    <div class="ui-field">
      <label class="ui-label">Catatan</label>
      <textarea
        v-model="form.notes"
        rows="3"
        class="ui-textarea"
        placeholder="Catatan tambahan (opsional)"
      ></textarea>
      <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
    </div>

    <div class="flex items-center justify-end gap-3 pt-4 border-t border-(--border-soft)">
      <BaseButton type="button" variant="secondary" @click="emit('cancel')">Batal</BaseButton>
      <BaseButton type="submit" variant="primary" :loading="loading">
        <template #icon-left><i class="bx bx-save"></i></template>
        Simpan Kontrak
      </BaseButton>
    </div>
  </form>
</template>
