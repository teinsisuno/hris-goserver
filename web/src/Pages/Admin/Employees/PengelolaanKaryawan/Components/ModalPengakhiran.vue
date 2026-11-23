<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import TextInput from '../../../../../Components/TextInput.vue'

/**
 * Satu modal untuk **lima** aksi pengakhiran: Resign, PHK, Pensiun, Habis
 * Kontrak, Meninggal.
 *
 * Jenisnya sudah ditentukan tombol yang diklik, jadi tidak ada dropdown jenis di
 * sini — yang tersisa hanya data pengakhirannya. Label jenisnya dibaca dari
 * `konstanta`, bukan peta label di kode, supaya menambah jenis baru tidak
 * menyentuh berkas ini.
 *
 * Alurnya **tanpa antrean persetujuan**: begitu disimpan, periode kerja karyawan
 * langsung ditutup pada tanggal efektif dan statusnya menjadi nonaktif. Karena
 * itu modalnya memperingatkan lebih dulu.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employee: { type: Object, default: null },
  terminationType: { type: String, default: '' },
})

const emit = defineEmits(['close', 'success'])

const { get, post } = useApi()
const notification = useNotificationStore()

const typeOptions = ref([])
const submitting = ref(false)
const errors = ref({})

const form = ref(emptyForm())

function emptyForm() {
  const hariIni = new Date()
  const besok = new Date()
  besok.setDate(besok.getDate() + 1)

  return {
    termination_date: hariIni.toISOString().slice(0, 10),
    effective_date: besok.toISOString().slice(0, 10),
    reason: '',
    settlement_amount: '',
    settlement_notes: '',
    clearance_asset: false,
    clearance_finance: false,
    clearance_it: false,
    clearance_notes: '',
    is_eligible_for_rehire: false,
  }
}

const typeLabel = computed(
  () => typeOptions.value.find((option) => option.value === props.terminationType)?.label
    ?? props.terminationType,
)

const title = computed(() => (typeLabel.value ? `Pengakhiran: ${typeLabel.value}` : 'Pengakhiran Kerja'))

/** `1.500.000` — hanya untuk tampilan; yang dikirim tetap angka. */
const formattedSettlement = computed({
  get: () => (form.value.settlement_amount === '' ? '' : new Intl.NumberFormat('id-ID').format(form.value.settlement_amount)),
  set: (value) => {
    const digits = String(value).replace(/\D/g, '')
    form.value.settlement_amount = digits ? Number(digits) : ''
  },
})

// Tanggal efektif tidak boleh mendahului tanggal keputusan. Dijaga di sini karena
// `TextInput` tidak meneruskan atribut `min` ke elemen input-nya; backend tetap
// memvalidasinya lewat `after_or_equal:termination_date`.
watch(() => form.value.termination_date, (value) => {
  if (value && form.value.effective_date && form.value.effective_date < value) {
    form.value.effective_date = value
  }
})

watch(() => props.show, async (open) => {
  if (!open) return

  form.value = emptyForm()
  errors.value = {}

  try {
    const res = await get('/api/v1/konstanta/options?grup=termination_type')
    typeOptions.value = res.data || []
  } catch {
    // Label jatuh ke kode mentah; tidak menghalangi pengisian form.
    typeOptions.value = []
  }
})

async function submit() {
  errors.value = {}

  if (!form.value.reason.trim()) {
    errors.value = { reason: ['Alasan pengakhiran harus diisi.'] }
    return
  }

  submitting.value = true

  try {
    const res = await post(`/api/v1/employees/${props.employee.id}/terminations`, {
      termination_type: props.terminationType,
      termination_date: form.value.termination_date,
      effective_date: form.value.effective_date,
      reason: form.value.reason,
      settlement_amount: form.value.settlement_amount === '' ? null : form.value.settlement_amount,
      settlement_notes: form.value.settlement_notes || null,
      clearance_asset: form.value.clearance_asset,
      clearance_finance: form.value.clearance_finance,
      clearance_it: form.value.clearance_it,
      clearance_notes: form.value.clearance_notes || null,
      is_eligible_for_rehire: form.value.is_eligible_for_rehire,
    })

    notification.success(res.message || 'Pengakhiran karyawan berhasil dicatat.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.data?.errors) {
      errors.value = e.response.data.errors
    } else {
      notification.error(e.message || 'Gagal menyimpan pengakhiran.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" :title="title" size="lg" :closeable="!submitting" @close="emit('close')">
    <div v-if="employee" class="space-y-4">
      <div class="p-3 rounded-md bg-(--danger)/10 border border-(--danger)/20">
        <p class="text-sm text-(--text-main) font-medium">
          <i class="bx bx-error-circle mr-1"></i>
          {{ employee.name }}<span v-if="employee.employee_code"> · {{ employee.employee_code }}</span>
        </p>
        <p class="text-xs text-(--text-muted) mt-1">
          Periode kerjanya ditutup pada tanggal efektif dan statusnya menjadi nonaktif. Riwayat
          kerja, kontrak, dan dokumennya tetap tersimpan.
        </p>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <TextInput
          v-model="form.termination_date"
          type="date"
          label="Tanggal Keputusan"
          :error="errors.termination_date?.[0]"
          required
        />

        <TextInput
          v-model="form.effective_date"
          type="date"
          label="Tanggal Efektif (hari kerja terakhir)"
          :error="errors.effective_date?.[0]"
          required
        />
      </div>

      <div class="ui-field">
        <label class="ui-label">Alasan</label>
        <textarea
          v-model="form.reason"
          rows="3"
          class="ui-textarea"
          placeholder="Jelaskan alasan pengakhiran…"
        ></textarea>
        <p v-if="errors.reason" class="ui-error">{{ errors.reason[0] }}</p>
      </div>

      <div class="p-3 border border-(--border-soft) rounded-md space-y-4">
        <h3 class="text-sm font-semibold text-(--text-main)">Uang Pisah / Settlement</h3>

        <div class="ui-field">
          <label class="ui-label">Jumlah</label>
          <div class="relative">
            <span class="absolute left-3 top-1/2 -translate-y-1/2 text-(--text-muted)">Rp</span>
            <input
              v-model="formattedSettlement"
              type="text"
              inputmode="numeric"
              class="ui-input ui-input-icon"
              placeholder="0"
            >
          </div>
          <p v-if="errors.settlement_amount" class="ui-error">{{ errors.settlement_amount[0] }}</p>
        </div>

        <div class="ui-field">
          <label class="ui-label">Keterangan</label>
          <textarea
            v-model="form.settlement_notes"
            rows="2"
            class="ui-textarea"
            placeholder="Dasar perhitungan uang pisah (opsional)"
          ></textarea>
          <p v-if="errors.settlement_notes" class="ui-error">{{ errors.settlement_notes[0] }}</p>
        </div>
      </div>

      <div class="p-3 border border-(--border-soft) rounded-md space-y-3">
        <h3 class="text-sm font-semibold text-(--text-main)">Exit Clearance</h3>

        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="form.clearance_asset" type="checkbox" class="ui-checkbox">
          <span class="text-sm text-(--text-main)">Pengembalian aset perusahaan (laptop, ID card, dll)</span>
        </label>

        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="form.clearance_finance" type="checkbox" class="ui-checkbox">
          <span class="text-sm text-(--text-main)">Keuangan bersih (kasbon, pinjaman)</span>
        </label>

        <label class="flex items-center gap-2 cursor-pointer">
          <input v-model="form.clearance_it" type="checkbox" class="ui-checkbox">
          <span class="text-sm text-(--text-main)">Akun IT dinonaktifkan (email, akses sistem)</span>
        </label>

        <div class="ui-field">
          <label class="ui-label">Catatan Clearance</label>
          <textarea
            v-model="form.clearance_notes"
            rows="2"
            class="ui-textarea"
            placeholder="Catatan tambahan (opsional)"
          ></textarea>
        </div>
      </div>

      <label class="flex items-center gap-2 cursor-pointer">
        <input v-model="form.is_eligible_for_rehire" type="checkbox" class="ui-checkbox">
        <span class="text-sm text-(--text-main)">Boleh dipekerjakan kembali di masa depan</span>
      </label>

      <p v-if="errors.employee" class="ui-error">{{ errors.employee[0] }}</p>
      <p v-if="errors.termination_type" class="ui-error">{{ errors.termination_type[0] }}</p>
      <p v-if="errors.effective_date && !errors.termination_date" class="ui-error">
        {{ errors.effective_date[0] }}
      </p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="danger" :loading="submitting" @click="submit">
        Catat Pengakhiran
      </BaseButton>
    </template>
  </BaseModal>
</template>
