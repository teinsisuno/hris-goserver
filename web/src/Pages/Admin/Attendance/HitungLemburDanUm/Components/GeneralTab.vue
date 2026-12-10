<script setup>
/**
 * Tab General — toleransi terlambat, batas lembur per jenis hari, dan
 * insentif manual per group.
 *
 * Checkbox tercentang = group TIDAK mengambil insentif dari `employee_salary`
 * (manual); tidak tercentang = mengambil dari `employee_salary`.
 *
 * Komponen ini memutasi `draft` yang diberikan (objek reaktif milik offcanvas)
 * supaya perubahan antar-tab tetap hidup sampai Simpan.
 */
import { computed } from 'vue'
import SearchableMultiSelect from '@/Components/SearchableMultiSelect.vue'

const props = defineProps({
  draft: { type: Object, required: true },
  groupLabels: { type: Array, default: () => [] },
  groupMasters: { type: Array, default: () => [] },
  employees: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
})

const employeeOptions = computed(() =>
  props.employees.map((employee) => ({
    value: employee.id,
    label: `${employee.employee_code} · ${employee.name}`,
  })),
)

const exemptIds = computed({
  get: () => props.draft.sunday_holiday_exempt_employee_ids || [],
  set: (value) => {
    props.draft.sunday_holiday_exempt_employee_ids = value
  },
})

// Label tersimpan tetap bisa dipilih walau sudah tidak ada di master group,
// supaya config lama tidak diam-diam berubah saat disimpan.
const labelOptions = computed(() => {
  const labels = [...props.groupLabels]
  const current = props.draft.incentive_group_label || ''
  if (current && !labels.includes(current)) labels.unshift(current)
  return labels
})

const groups = computed(() =>
  props.groupMasters.filter((group) => group.group_label === props.draft.incentive_group_label),
)

const incentiveCodes = computed({
  get: () => props.draft.incentive_by_label?.[props.draft.incentive_group_label] || [],
  set: (value) => {
    props.draft.incentive_by_label[props.draft.incentive_group_label] = value
  },
})
</script>

<template>
  <div class="space-y-4">
    <div class="rounded-md border border-(--border-soft) p-3 space-y-3">
      <p class="text-sm font-semibold text-(--text-main)">Toleransi &amp; batas lembur</p>

      <div class="ui-field">
        <label class="ui-label" for="hl-general-late">Toleransi terlambat (menit)</label>
        <input
          id="hl-general-late"
          v-model.number="draft.late_tolerance_minutes"
          type="number"
          min="0"
          step="1"
          inputmode="numeric"
          class="ui-input"
          :disabled="disabled"
        />
        <p class="ui-help">Isi 0 berarti memakai toleransi tiap shift. Nilai &gt; 0 menimpa toleransi semua shift.</p>
      </div>

      <div class="ui-field">
        <label class="ui-label" for="hl-general-rounding">Toleransi pembulatan (menit)</label>
        <input
          id="hl-general-rounding"
          v-model.number="draft.rounding_tolerance_minutes"
          type="number"
          min="0"
          max="29"
          step="1"
          inputmode="numeric"
          class="ui-input"
          :disabled="disabled"
        />
        <p class="ui-help">
          Hasil lembur dibulatkan ke kelipatan 30 menit. Sisa T menit sebelum
          kelipatan berikutnya dibulatkan ke atas. Isi 0 untuk memakai aturan
          pembulatan halaman Engine, lalu Calculator Configs.
        </p>
      </div>

      <div class="grid grid-cols-3 gap-3">
        <div class="ui-field">
          <label class="ui-label" for="hl-max-workday">Maks lembur — Workday (menit)</label>
          <input
            id="hl-max-workday"
            v-model.number="draft.max_overtime_minutes.workday"
            type="number"
            min="0"
            step="30"
            inputmode="numeric"
            class="ui-input"
            :disabled="disabled"
          />
        </div>
        <div class="ui-field">
          <label class="ui-label" for="hl-max-saturday">Maks lembur — Sabtu (menit)</label>
          <input
            id="hl-max-saturday"
            v-model.number="draft.max_overtime_minutes.saturday"
            type="number"
            min="0"
            step="30"
            inputmode="numeric"
            class="ui-input"
            :disabled="disabled"
          />
        </div>
        <div class="ui-field">
          <label class="ui-label" for="hl-max-sunday">Maks lembur — Minggu/Libur (menit)</label>
          <input
            id="hl-max-sunday"
            v-model.number="draft.max_overtime_minutes.sunday_holiday"
            type="number"
            min="0"
            step="30"
            inputmode="numeric"
            class="ui-input"
            :disabled="disabled"
          />
        </div>
      </div>
      <p class="ui-help">0 atau kosong = tanpa batas. Satuan menit, wajib kelipatan 30.</p>

      <div class="space-y-1 border-t border-(--border-soft) pt-3">
        <label class="ui-label">Karyawan dikecualikan — Maks lembur Minggu/Libur</label>
        <SearchableMultiSelect
          v-model="exemptIds"
          :options="employeeOptions"
          placeholder="Cari nama atau kode…"
          :disabled="disabled"
        />
        <div v-if="loading" class="text-xs text-(--text-muted)">Memuat daftar karyawan…</div>
        <div v-else-if="error" class="rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)">
          {{ error }}
        </div>
        <p v-else class="ui-help">
          Karyawan terpilih tidak dikenai batas Maks lembur Minggu/Libur. Batas Workday dan Sabtu tetap berlaku.
        </p>
      </div>
    </div>

    <div class="rounded-md border border-(--border-soft) p-3 space-y-3">
      <p class="text-sm font-semibold text-(--text-main)">Insentif manual per group</p>

      <div class="ui-field">
        <label class="ui-label" for="hl-incentive-label">Label sumber group</label>
        <select
          id="hl-incentive-label"
          v-model="draft.incentive_group_label"
          class="ui-select"
          :disabled="disabled"
        >
          <option v-for="label in labelOptions" :key="label" :value="label">{{ label }}</option>
        </select>
        <p class="ui-help">
          Checkbox tercentang berarti group <strong>tidak</strong> mengambil insentif dari gaji karyawan
          (diisi manual). Tidak tercentang berarti mengambil dari <code>employee_salary</code>.
        </p>
      </div>

      <div v-if="groups.length === 0" class="text-xs italic text-(--text-muted)">
        Tidak ada group pada label ini.
      </div>
      <div v-else class="space-y-1">
        <label
          v-for="group in groups"
          :key="group.id"
          class="flex cursor-pointer items-center gap-2 text-sm text-(--text-main)"
        >
          <input
            v-model="incentiveCodes"
            type="checkbox"
            :value="group.code"
            class="ui-checkbox"
            :disabled="disabled"
          />
          <span>
            {{ group.code }}
            <span class="text-(--text-muted)">· {{ group.name }}</span>
          </span>
        </label>
      </div>

      <p class="ui-help">
        Pilihan disimpan per label; mengganti label tidak menghapus centang label lain.
      </p>
    </div>

    <p class="text-xs text-(--text-muted)">
      <i class="bx bx-info-circle mr-1"></i>
      Perubahan tersimpan, tetapi baru memengaruhi hasil hitung setelah engine diperbarui.
    </p>
  </div>
</template>
