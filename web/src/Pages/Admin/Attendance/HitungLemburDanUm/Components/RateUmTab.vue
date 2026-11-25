<script setup>
/**
 * Tab Rate UM — nominal per bucket dan per jenis hari, plus pemilih karyawan
 * KABAG/KASHIFT. Karyawan di luar dua bucket itu otomatis ALLIN.
 */
import { RATE_DAYS, RATE_ROWS, TECHNICIAN_RATE_KEYS } from '../composables/settingsDefaults.js'

const props = defineProps({
  draft: { type: Object, required: true },
  employees: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
})

const DAY_LABELS = {
  weekday: 'Weekday',
  sabtu_dua: 'Sabtu 2',
  sabtu_full: 'Sabtu penuh',
  minggu_half: 'Minggu ½',
  minggu_full: 'Minggu penuh',
}

const TECHNICIAN_LABELS = {
  work_day: 'Work day',
  sabtu: 'Sabtu',
  minggu: 'Minggu/libur',
}

const BUCKETS = ['KABAG', 'KASHIFT']
</script>

<template>
  <div class="space-y-4">
    <div class="overflow-x-auto rounded-md border border-(--border-soft)">
      <table class="w-full text-xs">
        <thead class="bg-(--bg-elevated)">
          <tr>
            <th class="px-2 py-2 text-left text-(--text-muted)">Bucket</th>
            <th v-for="day in RATE_DAYS" :key="day" class="px-2 py-2 text-right text-(--text-muted)">
              {{ DAY_LABELS[day] }}
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-(--border-soft)">
          <tr v-for="row in RATE_ROWS" :key="row">
            <td class="px-2 py-1.5 font-medium text-(--text-main)">{{ row }}</td>
            <td v-for="day in RATE_DAYS" :key="day" class="px-2 py-1.5">
              <input
                v-model.number="draft.rates[row][day]"
                type="number"
                min="0"
                step="1"
                class="ui-input text-right"
                :disabled="disabled"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <p class="text-xs text-(--text-muted)">
      Karyawan yang tidak dipilih di KABAG/KASHIFT memakai bucket <strong>ALLIN</strong>.
    </p>

    <div class="space-y-2">
      <h4 class="text-xs font-semibold text-(--text-main)">Rate Teknisi</h4>
      <div class="overflow-x-auto rounded-md border border-(--border-soft)">
        <table class="w-full text-xs">
          <thead class="bg-(--bg-elevated)">
            <tr>
              <th class="px-2 py-2 text-left text-(--text-muted)">Nominal</th>
              <th
                v-for="key in TECHNICIAN_RATE_KEYS"
                :key="key"
                class="px-2 py-2 text-right text-(--text-muted)"
              >
                {{ TECHNICIAN_LABELS[key] }}
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-(--border-soft)">
            <tr>
              <td class="px-2 py-1.5 font-medium text-(--text-main)">Rate teknisi</td>
              <td v-for="key in TECHNICIAN_RATE_KEYS" :key="key" class="px-2 py-1.5">
                <input
                  v-model.number="draft.technician_rates[key]"
                  type="number"
                  min="0"
                  step="1"
                  class="ui-input text-right"
                  :disabled="disabled"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="text-xs text-(--text-muted)">
        Dipakai template <strong>Uang Makan Teknisi</strong> dan
        <strong>Uang Lembur Spesifik</strong>.
      </p>
    </div>

    <div v-if="loading" class="text-xs text-(--text-muted)">Memuat daftar karyawan…</div>
    <div v-else-if="error" class="rounded-md bg-(--accent-soft) p-2 text-xs text-(--accent)">
      {{ error }} Nominal di atas tetap dapat diubah.
    </div>

    <div v-else class="grid gap-4 sm:grid-cols-2">
      <div v-for="bucket in BUCKETS" :key="bucket" class="space-y-1">
        <label class="block text-xs font-medium text-(--text-main)">
          {{ bucket }}
          <span class="text-(--text-muted)">· {{ (draft.bucket_members[bucket] || []).length }} karyawan</span>
        </label>
        <select
          v-model="draft.bucket_members[bucket]"
          multiple
          size="5"
          class="w-full rounded-md border border-(--border-soft) bg-(--bg-card) p-1 text-xs text-(--text-main)"
          :disabled="disabled"
        >
          <option v-for="employee in employees" :key="employee.id" :value="employee.id">
            {{ employee.employee_code }} · {{ employee.name }}
          </option>
        </select>
      </div>
    </div>
  </div>
</template>
