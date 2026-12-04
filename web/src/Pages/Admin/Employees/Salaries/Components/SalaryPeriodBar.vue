<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotification } from '../../../../../composables/useNotification'
import { usePermissionStore } from '../../../../../Stores/permission'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'

/**
 * Pemilih periode + tindakan **Siapkan Hak Periode**.
 *
 * Baris hak sengaja **tidak** lahir otomatis dari GET: kalau setiap karyawan
 * aktif otomatis mendapat baris untuk semua komponen, arti "tidak ada baris =
 * tidak berhak" hilang, dan gridnya jadi tidak bisa dipercaya.
 *
 * Sejak keputusan S15 (`docs/00-fondasi.md` §13.1), tombol ini **bukan** lagi
 * penentu siapa yang digaji: siapa ditandai HR di halaman Group Karyawan, dan
 * penandaan itu sekaligus menyemai haknya. Tombol di sini jadi **penyemai/pemulih**
 * — menambal anggota daftar yang belum punya baris hak (daftar lama, hasil impor),
 * dan cakupannya per **work base** yang sedang dipegang.
 *
 * Sejak nilai gaji pindah ke halaman Gaji Karyawan, yang disalin di sini
 * **hanya haknya** — tidak ada angka yang ikut berpindah.
 */
const props = defineProps({
  periods: { type: Array, default: () => [] },
  modelValue: { type: [Number, String, null], default: null },
  workBaseId: { type: [Number, String, null], default: null },
  terisi: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'prepared'])

const api = useApi()
const notification = useNotification()
const permission = usePermissionStore()

const showPreview = ref(false)
const preview = ref(null)
const previewing = ref(false)
const preparing = ref(false)

const periodOptions = computed(() =>
  props.periods.map((period) => ({ value: period.id, label: period.name }))
)

const activePeriod = computed(() =>
  props.periods.find((period) => period.id === props.modelValue) || null
)

const canEdit = computed(() => permission.canUpdate('employee_salaries'))

function selectPeriod(value) {
  emit('update:modelValue', value)
}

async function openPreview() {
  if (!props.modelValue) return

  previewing.value = true
  showPreview.value = true
  preview.value = null

  try {
    preview.value = await api.post('/api/v1/employees/salary-grid/prepare-preview', {
      pay_period_id: props.modelValue,
      work_base_id: props.workBaseId,
    })
  } catch (error) {
    notification.error(error.message || 'Gagal menghitung pratinjau.')
    showPreview.value = false
  } finally {
    previewing.value = false
  }
}

async function runPrepare() {
  if (!props.modelValue) return

  preparing.value = true

  try {
    const result = await api.post('/api/v1/employees/salary-grid/prepare', {
      pay_period_id: props.modelValue,
      work_base_id: props.workBaseId,
    })

    notification.success(result.message || 'Periode disiapkan.')
    showPreview.value = false
    emit('prepared')
  } catch (error) {
    notification.error(error.message || 'Gagal menyiapkan periode.')
  } finally {
    preparing.value = false
  }
}

// Pratinjau basi begitu periode berganti.
watch(() => props.modelValue, () => {
  preview.value = null
})
</script>

<template>
  <BaseCard padding="p-3">
    <div class="flex flex-wrap items-end gap-3">
      <div class="w-56">
        <SelectInput
          :model-value="modelValue"
          label="Periode"
          :options="periodOptions"
          :disabled="loading || !periods.length"
          @update:model-value="selectPeriod"
        />
      </div>

      <div v-if="canEdit" class="pb-0.5">
        <BaseButton variant="primary" :disabled="!modelValue || loading" @click="openPreview">
          <template #icon-left><i class="bx bx-play-circle text-lg"></i></template>
          Siapkan Hak Periode
        </BaseButton>
      </div>

      <div class="flex-1 min-w-[200px] pb-1">
        <p v-if="terisi" class="text-xs text-(--text-muted)">
          Periode sudah disiapkan — centang di bawah menyala berarti karyawan berhak atas komponen itu.
        </p>
        <p v-else class="text-xs text-(--text-warning)">
          Periode ini belum disiapkan. Selama belum, semua centang kosong dan artinya
          <strong>belum ada penetapan</strong> — bukan “tidak berhak”.
        </p>
      </div>
    </div>

    <BaseModal
      :show="showPreview"
      title="Siapkan Hak Periode"
      size="lg"
      @close="showPreview = false"
    >
      <div v-if="previewing" class="ui-empty">
        <div class="ui-spinner"></div>
        <p>Menghitung pratinjau…</p>
      </div>

      <div v-else-if="preview" class="space-y-4">
        <p class="text-sm text-(--text-muted)">
          Periode <strong class="text-(--text-main)">{{ preview.period?.name }}</strong>.
          Hak disalin dari
          <strong class="text-(--text-main)">{{ preview.previous_period?.name ?? 'periode sebelumnya (tidak ada)' }}</strong>.
          Karyawan yang belum punya periode sebelumnya hanya mendapat komponen bertanda default.
        </p>

        <div class="grid grid-cols-3 gap-4">
          <div>
            <p class="text-xs text-(--text-muted)">Karyawan di daftar periode</p>
            <p class="text-lg font-semibold text-(--text-main)">{{ preview.ringkasan?.karyawan_aktif ?? 0 }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Baris akan dibuat</p>
            <p class="text-lg font-semibold text-(--text-primary)">{{ preview.ringkasan?.baris_akan_dibuat ?? 0 }}</p>
          </div>
          <div>
            <p class="text-xs text-(--text-muted)">Sudah ada (dilewati)</p>
            <p class="text-lg font-semibold text-(--text-muted)">{{ preview.ringkasan?.baris_sudah_ada ?? 0 }}</p>
          </div>
        </div>

        <p class="text-xs text-(--text-muted)">
          Baris yang sudah ada tidak disentuh, jadi menekan tombol ini dua kali tidak menggandakan apa pun.
        </p>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="showPreview = false">Batal</BaseButton>
        <BaseButton
          variant="primary"
          :loading="preparing"
          :disabled="previewing"
          @click="runPrepare"
        >
          Jalankan
        </BaseButton>
      </template>
    </BaseModal>
  </BaseCard>
</template>
