<script setup>
/**
 * Tab Kalkulasi OV — baris pola kerja, kolom keluarga shift P/S/ML.
 *
 * Kunci record adalah KODE pola kerja, bukan tipe pola. Sel yang belum
 * diubah tampil `rule_2` tetapi tidak ditulis ke draft (supaya tab tidak
 * dirty palsu); semua pola yang tampil dilengkapi saat Simpan lewat
 * `prepareForSave`.
 */
import { computed } from 'vue'
import { RULE_OPTIONS, SHIFT_FAMILIES } from '../composables/settingsDefaults.js'

const props = defineProps({
  draft: { type: Object, required: true },
  patterns: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
})

const rows = computed(() => props.patterns)

function patternType(pattern) {
  return pattern.work_pattern_type?.label
    || pattern.work_pattern_type?.name
    || pattern.employee_type
    || '—'
}

function ruleFor(code, family) {
  return props.draft.rules?.[code]?.[family] || 'rule_2'
}

function setRule(code, family, value) {
  if (props.disabled) return
  if (!props.draft.rules) props.draft.rules = {}
  props.draft.rules[code] = { ...(props.draft.rules[code] || {}), [family]: value }
}
</script>

<template>
  <div class="space-y-4">
    <p class="text-xs text-(--text-muted)">
      Pilih rule per keluarga shift untuk tiap pola kerja. Tidak ada pemetaan
      hardcode; <code>rule_2</code> hanya nilai awal. <code>rule_1</code>/<code>rule_2</code>
      untuk mekanisme biasa, <code>rule_shift</code> untuk satpam shift, dan
      <code>rule_logshift</code> untuk satpam longshift.
    </p>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat pola kerja…</p>
    </div>

    <div v-else-if="error" class="ui-empty">
      <i class="bx bx-error-circle"></i>
      <p>{{ error }}</p>
    </div>

    <div v-else-if="rows.length === 0" class="ui-empty">
      <i class="bx bx-time-five"></i>
      <p>Belum ada pola kerja aktif.</p>
    </div>

    <div v-else class="overflow-x-auto rounded-md border border-(--border-soft)">
      <table class="w-full text-xs">
        <thead class="bg-(--bg-elevated)">
          <tr>
            <th class="px-2 py-2 text-left text-(--text-muted)">Pola kerja</th>
            <th v-for="family in SHIFT_FAMILIES" :key="family" class="px-2 py-2 text-center text-(--text-muted)">
              {{ family }}
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-(--border-soft)">
          <tr v-for="pattern in rows" :key="pattern.id">
            <td class="px-2 py-1.5">
              <div class="font-medium text-(--text-main)">{{ pattern.code }} · {{ pattern.name }}</div>
              <div class="text-[10px] text-(--text-muted)">{{ patternType(pattern) }}</div>
            </td>
            <td v-for="family in SHIFT_FAMILIES" :key="family" class="px-2 py-1.5">
              <select
                class="ui-select"
                :value="ruleFor(pattern.code, family)"
                :disabled="disabled"
                @change="setRule(pattern.code, family, $event.target.value)"
              >
                <option v-for="rule in RULE_OPTIONS" :key="rule" :value="rule">{{ rule }}</option>
              </select>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <p class="ui-help">
      Saat disimpan, semua pola yang tampil ditulis lengkap; pola lain yang sudah
      tersimpan dipertahankan.
    </p>
  </div>
</template>
