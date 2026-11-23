<script setup>
import { computed, ref, watch } from 'vue'
import { useNotification } from '../../../../../composables/useNotification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import TextInput from '../../../../../Components/TextInput.vue'

/**
 * Modal **Export Hak Komponen** — dipanggil dari tab Hak Komponen di halaman
 * Pengelolaan Gaji.
 *
 * Isinya hanya karyawan yang menjadi anggota Karyawan Periode dan punya minimal
 * satu baris hak pada periode itu. Nominalnya memakai resolver yang sama dengan
 * tab Karyawan Periode, jadi angkanya identik dengan yang terlihat di layar.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  periods: { type: Array, default: () => [] },
  defaultPeriodId: { type: [Number, String, null], default: null },
  workBaseId: { type: [Number, String, null], default: null },
  workBaseLabel: { type: String, default: '' },
  defaultSearch: { type: String, default: '' },
})

const emit = defineEmits(['close'])

const notification = useNotification()

const periodId = ref(null)
const search = ref('')
const downloading = ref(false)
const error = ref('')

const periodOptions = computed(() =>
  props.periods.map((period) => ({ value: period.id, label: period.name }))
)

const canDownload = computed(() => Boolean(props.workBaseId && periodId.value))

watch(
  () => props.show,
  (open) => {
    if (!open) return

    periodId.value = props.defaultPeriodId ?? props.periods[0]?.id ?? null
    search.value = props.defaultSearch ?? ''
    error.value = ''
  }
)

async function download() {
  if (!canDownload.value || downloading.value) return

  downloading.value = true
  error.value = ''

  try {
    const token = localStorage.getItem('token')
    const params = new URLSearchParams({
      pay_period_id: String(periodId.value),
      work_base_id: String(props.workBaseId),
    })

    if (search.value.trim()) params.set('search', search.value.trim())

    const res = await fetch(`/api/v1/employees/salary-grid/export?${params.toString()}`, {
      headers: { Authorization: `Bearer ${token}` },
    })

    if (!res.ok) {
      const body = await res.json().catch(() => ({}))
      error.value = body.message || 'Gagal mengunduh berkas hak komponen.'
      return
    }

    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url

    const disposition = res.headers.get('Content-Disposition') || ''
    link.download =
      disposition.match(/filename="?([^"]+)"?/)?.[1] || 'hak-komponen.xlsx'

    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)

    notification.success('Berkas hak komponen diunduh.')
    emit('close')
  } catch (e) {
    error.value = e.message || 'Gagal mengunduh berkas hak komponen.'
  } finally {
    downloading.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" title="Export Hak Komponen" size="md" @close="emit('close')">
    <div class="space-y-4">
      <p class="text-sm text-(--text-muted)">
        Berkas berisi karyawan yang menjadi anggota <strong>Karyawan Periode</strong> dan
        punya minimal satu hak komponen. Nominal memakai perhitungan yang sama dengan tab
        Karyawan Periode.
      </p>

      <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) px-3 py-2">
        <p class="text-xs text-(--text-muted)">Work base</p>
        <p class="text-sm font-medium text-(--text-main)">
          {{ workBaseLabel || '—' }}
        </p>
      </div>

      <SelectInput
        v-model="periodId"
        label="Periode"
        :options="periodOptions"
        :disabled="!periods.length || downloading"
      />

      <TextInput
        v-model="search"
        label="Pencarian (opsional)"
        placeholder="Nama, kode, atau NIP"
        :disabled="downloading"
      />

      <p v-if="error" class="text-sm text-(--danger)">{{ error }}</p>

      <p v-if="!periods.length" class="text-sm text-(--text-muted)">
        Belum ada periode gaji yang bisa dipilih. Buat periodenya lebih dulu di
        pengaturan Payroll.
      </p>
    </div>

    <template #footer>
      <BaseButton variant="ghost" :disabled="downloading" @click="emit('close')">
        Batal
      </BaseButton>
      <BaseButton
        variant="primary"
        :loading="downloading"
        :disabled="!canDownload"
        @click="download"
      >
        Unduh Excel
      </BaseButton>
    </template>
  </BaseModal>
</template>
