<script setup>
/**
 * Tab UM-OV — satu baris per group pada label terpilih.
 *
 * `template` menentukan uang makan/lembur yang dihitung untuk group.
 * `tidak_dihitung` berarti group dilewati. Baris tidak dibuat saat tab
 * dibuka (kalau dibuat, tab langsung tampak dirty); baris baru ditulis pada
 * perubahan pertama lewat `upsertRow`.
 */
import { computed } from 'vue'
import SearchableMultiSelect from '@/Components/SearchableMultiSelect.vue'
import { UM_OV_DAYS, UM_OV_TEMPLATE_LABELS, UM_OV_TEMPLATES } from '../composables/settingsDefaults.js'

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

const excludedIds = computed({
  get: () => props.draft.excluded_employee_ids || [],
  set: (value) => {
    props.draft.excluded_employee_ids = value
  },
})

const excludedWeekendMealIds = computed({
  get: () => props.draft.excluded_weekend_meal_employee_ids || [],
  set: (value) => {
    props.draft.excluded_weekend_meal_employee_ids = value
  },
})

const DAY_LABELS = {
  workday: 'WORKDAY',
  saturday: 'SABTU',
  sunday_holiday: 'MINGGU/LIBUR',
}

const labelOptions = computed(() => {
  const labels = [...props.groupLabels]
  const current = props.draft.source_group_label || ''
  if (current && !labels.includes(current)) labels.unshift(current)
  return labels
})

const groups = computed(() =>
  props.groupMasters
    .filter((master) => master.group_label === props.draft.source_group_label)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

function rowFor(code) {
  const rows = props.draft.by_label?.[props.draft.source_group_label] || []
  return rows.find((row) => row.code === code) || {
    code,
    template: 'tidak_dihitung',
    days: { workday: true, saturday: true, sunday_holiday: true },
  }
}

function upsertRow(code, patch) {
  if (props.disabled) return
  const label = props.draft.source_group_label
  if (!Array.isArray(props.draft.by_label[label])) props.draft.by_label[label] = []
  const rows = props.draft.by_label[label]
  let row = rows.find((item) => item.code === code)
  if (!row) {
    row = { code, template: 'tidak_dihitung', days: { workday: true, saturday: true, sunday_holiday: true } }
    rows.push(row)
  }
  Object.assign(row, patch)
}

function setDay(code, day, checked) {
  const row = rowFor(code)
  upsertRow(code, { days: { ...row.days, [day]: checked } })
}
</script>

<template>
  <div class="space-y-4">
    <div class="ui-field">
      <label class="ui-label" for="hl-umov-label">Label sumber group</label>
      <select
        id="hl-umov-label"
        v-model="draft.source_group_label"
        class="ui-select"
        :disabled="disabled"
      >
        <option v-for="label in labelOptions" :key="label" :value="label">{{ label }}</option>
      </select>
      <p class="ui-help">
        <strong>Template</strong> menentukan uang makan/lembur yang dihitung untuk group.
        Pilih <strong>Tidak dihitung</strong> untuk melewati group tanpa uang makan maupun lembur.
      </p>
    </div>

    <div class="overflow-x-auto rounded-md border border-(--border-soft)">
      <table class="w-full text-xs">
        <thead class="bg-(--bg-elevated)">
          <tr>
            <th class="px-2 py-2 text-left text-(--text-muted)">Group Name</th>
            <th class="px-2 py-2 text-left text-(--text-muted)">Template</th>
            <th v-for="day in UM_OV_DAYS" :key="day" class="px-2 py-2 text-center text-(--text-muted)">
              {{ DAY_LABELS[day] }}
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-(--border-soft)">
          <tr v-if="groups.length === 0">
            <td colspan="5" class="px-2 py-4 text-center text-(--text-muted)">
              Tidak ada group pada label ini.
            </td>
          </tr>
          <tr v-for="group in groups" :key="group.id">
            <td class="px-2 py-1.5">
              <div class="font-medium text-(--text-main)">{{ group.code }}</div>
              <div class="text-[10px] text-(--text-muted)">{{ group.name }}</div>
            </td>
            <td class="px-2 py-1.5">
              <select
                class="ui-select"
                :value="rowFor(group.code).template"
                :disabled="disabled"
                @change="upsertRow(group.code, { template: $event.target.value })"
              >
                <option v-for="template in UM_OV_TEMPLATES" :key="template" :value="template">
                  {{ UM_OV_TEMPLATE_LABELS[template] }}
                </option>
              </select>
            </td>
            <td v-for="day in UM_OV_DAYS" :key="day" class="px-2 py-1.5 text-center">
              <input
                type="checkbox"
                class="ui-checkbox"
                :checked="rowFor(group.code).days[day]"
                :disabled="disabled"
                @change="setDay(group.code, day, $event.target.checked)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <p class="ui-help">
      Pilihan disimpan per label; mengganti label tidak menghapus pilihan label lain.
    </p>

    <div class="space-y-1 border-t border-(--border-soft) pt-3">
      <label class="ui-label">Karyawan dikecualikan — tidak dapat UM &amp; uang lembur</label>
      <SearchableMultiSelect
        v-model="excludedIds"
        :options="employeeOptions"
        placeholder="Cari nama atau kode…"
        :disabled="disabled"
      />
      <div v-if="loading" class="text-xs text-(--text-muted)">Memuat daftar karyawan…</div>
      <div v-else-if="error" class="rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)">
        {{ error }}
      </div>
      <p v-else class="ui-help">
        Karyawan terpilih tidak mendapat uang makan maupun uang lembur; nilai lembur/LM-nya
        dinolkan saat Hitung Lembur dan Hitung Uang Makan &amp; Lembur.
      </p>
    </div>

    <div class="space-y-1 border-t border-(--border-soft) pt-3">
      <label class="ui-label">Karyawan dikecualikan — uang makan Sabtu &amp; Minggu/Libur</label>
      <SearchableMultiSelect
        v-model="excludedWeekendMealIds"
        :options="employeeOptions"
        placeholder="Cari nama atau kode…"
        :disabled="disabled"
      />
      <div v-if="loading" class="text-xs text-(--text-muted)">Memuat daftar karyawan…</div>
      <div v-else-if="error" class="rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)">
        {{ error }}
      </div>
      <p v-else class="ui-help">
        Karyawan terpilih tidak mendapat uang makan pada hari Sabtu dan Minggu/libur.
        Uang makan hari kerja dan uang lembur tetap dihitung.
      </p>
    </div>
  </div>
</template>
