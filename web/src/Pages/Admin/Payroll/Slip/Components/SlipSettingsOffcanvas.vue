<script setup>
/**
 * Pengaturan Slip Gaji — panel samping (offcanvas) untuk memilih template
 * cetak slip. Dua pilihan saling eksklusif: Template KRJ (tampilan standar)
 * dan Template Maja (tambahan INSENTIF, POT BANK, dan POT PREMI).
 *
 * Disimpan di `payroll_configs` dengan config_type `payslip_template`:
 * `{ "template": "krj" | "maja" }`.
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '@/Components/Offcanvas.vue'
import BaseButton from '@/Components/BaseButton.vue'
import { useApi } from '@/composables/useApi'
import { useNotificationStore } from '@/Stores/notification'
import { usePermissionStore } from '@/Stores/permission'

const props = defineProps({
  show: { type: Boolean, default: false },
  template: { type: String, default: 'krj' },
  updatedBy: { type: String, default: '' },
  updatedAt: { type: String, default: '' },
})

const emit = defineEmits(['close', 'saved'])

const { put } = useApi()
const notification = useNotificationStore()
const permission = usePermissionStore()

const canEdit = computed(() => permission.canUpdate('payroll_configs'))

const selected = ref('krj')
const isSaving = ref(false)

// Setiap dibuka, pilihan dimulai dari template yang tersimpan.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) selected.value = props.template === 'maja' ? 'maja' : 'krj'
  },
)

async function save() {
  if (!canEdit.value || isSaving.value) return

  isSaving.value = true
  try {
    const res = await put('/api/v1/payroll/configs/payslip_template', {
      config: { template: selected.value },
    })
    emit('saved', res.config ?? { template: selected.value })
    notification.success(res.message || 'Pengaturan slip gaji berhasil disimpan.')
    emit('close')
  } catch (error) {
    console.error('Error saving payslip template', error)
    notification.error(error.message || 'Gagal menyimpan pengaturan.')
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Slip Gaji"
    subtitle="Template cetak slip"
    size="md"
    @close="emit('close')"
  >
    <div class="space-y-2">
      <p class="text-sm text-(--text-muted)">
        Pilih template yang dipakai saat mencetak slip gaji.
      </p>

      <label
        class="flex items-start gap-3 p-3 rounded-md border cursor-pointer select-none transition-colors"
        :class="selected === 'krj'
          ? 'border-(--primary) bg-(--primary)/5'
          : 'border-(--border-soft) bg-(--bg-card) hover:border-(--primary)/40'"
      >
        <input
          type="checkbox"
          :checked="selected === 'krj'"
          class="mt-0.5 w-4 h-4 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
          @click.prevent="selected = 'krj'"
        />
        <div>
          <div class="text-sm font-semibold text-(--text-main)">Template KRJ</div>
          <div class="text-xs text-(--text-muted) mt-0.5">
            Template slip gaji yang digunakan saat ini.
          </div>
        </div>
      </label>

      <label
        class="flex items-start gap-3 p-3 rounded-md border cursor-pointer select-none transition-colors"
        :class="selected === 'maja'
          ? 'border-(--primary) bg-(--primary)/5'
          : 'border-(--border-soft) bg-(--bg-card) hover:border-(--primary)/40'"
      >
        <input
          type="checkbox"
          :checked="selected === 'maja'"
          class="mt-0.5 w-4 h-4 rounded border-(--border-strong) text-(--primary) focus:ring-(--primary)"
          @click.prevent="selected = 'maja'"
        />
        <div>
          <div class="text-sm font-semibold text-(--text-main)">Template Maja</div>
          <div class="text-xs text-(--text-muted) mt-0.5">
            Menampilkan INSENTIF di bawah tunjangan serta POT BANK dan POT PREMI di bawah kasbon.
          </div>
        </div>
      </label>
    </div>

    <p class="ui-help">
      <template v-if="updatedBy">
        Terakhir diubah: {{ updatedAt }} oleh {{ updatedBy }}.
      </template>
      <template v-else>
        Menggunakan pengaturan bawaan (Template KRJ).
      </template>
    </p>

    <p v-if="!canEdit" class="text-xs italic text-(--text-muted)">
      Butuh izin ubah <span class="font-medium">Konfigurasi Payroll</span> untuk mengubah pengaturan.
    </p>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isSaving" :disabled="!canEdit" @click="save">
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
