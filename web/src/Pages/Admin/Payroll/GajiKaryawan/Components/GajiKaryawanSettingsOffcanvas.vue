<script setup>
/**
 * Pengaturan Gaji Karyawan — panel samping (offcanvas) berisi editor section
 * tabel: daftar section (dinamis) + penempatan Group Karyawan ke section.
 *
 * Bentuknya mengikuti Pengaturan Manual Sync / Grouping: panel penuh dari kanan,
 * halaman di belakangnya tetap terlihat, dan simpan dilakukan dari footer panel.
 * Ditaruh di halaman Pengelolaan Gaji karena di sinilah section-nya dipakai —
 * pemegang `manage payroll configs` mengurusnya tanpa pindah halaman.
 *
 * Config yang disimpan tetap satu: `payroll_configs.gaji_karyawan`. Halaman ini
 * hanya mengubah `sections` + `section_labels`; kunci lain (bila ada) dibiarkan
 * utuh lewat penggabungan objek.
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '@/Components/Offcanvas.vue'
import BaseButton from '@/Components/BaseButton.vue'
import GajiKaryawanSettings from '@/Components/ReportPage/settings/GajiKaryawanSettings.vue'
import { useApi } from '@/composables/useApi'
import { useNotificationStore } from '@/Stores/notification'
import { usePermissionStore } from '@/Stores/permission'

const props = defineProps({
  show: { type: Boolean, default: false },
  config: { type: Object, default: () => ({}) },
  groupOptions: { type: Array, default: () => [] },
  updatedBy: { type: String, default: '' },
  updatedAt: { type: String, default: '' },
})

const emit = defineEmits(['close', 'saved'])

const { put } = useApi()
const notification = useNotificationStore()
const permission = usePermissionStore()

const canEdit = computed(() => permission.can('manage payroll configs'))

const draft = ref({})
const isSaving = ref(false)

function cloneConfig(config) {
  return JSON.parse(JSON.stringify(config ?? {}))
}

// Setiap dibuka, draf dimulai dari config yang tersimpan — perubahan yang
// belum disimpan tidak menumpuk dari sesi sebelumnya.
watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) draft.value = cloneConfig(props.config)
  },
)

function onUpdate(patch) {
  draft.value = { ...draft.value, ...patch }
}

async function save() {
  if (!canEdit.value || isSaving.value) return

  isSaving.value = true
  try {
    const res = await put('/api/v1/payroll/configs/gaji_karyawan', { config: draft.value })
    emit('saved', res.config ?? draft.value)
    notification.success(res.message || 'Pengaturan berhasil disimpan.')
    emit('close')
  } catch (error) {
    console.error('Error saving payroll config', error)
    notification.error(error.message || 'Gagal menyimpan pengaturan.')
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Gaji Karyawan"
    subtitle="Section tabel & penempatan grup"
    size="lg"
    @close="emit('close')"
  >
    <GajiKaryawanSettings
      :config="draft"
      :group-options="groupOptions"
      @update:config="onUpdate"
    />

    <p class="ui-help">
      <template v-if="updatedBy">
        Terakhir diubah: {{ updatedAt }} oleh {{ updatedBy }}.
      </template>
      <template v-else>
        Menggunakan pengaturan bawaan.
      </template>
    </p>

    <p v-if="!canEdit" class="text-xs italic text-(--text-muted)">
      Butuh izin <span class="font-medium">manage payroll configs</span> untuk mengubah pengaturan.
    </p>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isSaving" :disabled="!canEdit" @click="save">
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
