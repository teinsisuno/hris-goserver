<template>
  <div class="space-y-6">
    <!-- 1. Aturan perhitungan per Group Karyawan -->
    <div>
      <h4 class="text-sm font-semibold text-(--text-main) mb-1">Aturan Perhitungan per Group Karyawan</h4>
      <p class="text-xs text-(--text-muted) mb-3">
        Menentukan rumus yang dipakai saat <strong>Update Data</strong> dan saat laporan membaca angkanya.
        Grup yang tidak diatur memakai <strong>Uang Makan — All In</strong> (sama dengan fallback lama).
      </p>

      <div class="overflow-x-auto rounded-md border border-(--border-soft)">
        <table class="ui-table text-sm">
          <thead>
            <tr>
              <th>Group Karyawan</th>
              <th>Kode</th>
              <th class="w-72">Aturan</th>
              <th class="text-center w-24">Jenis</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in groups" :key="group.code">
              <td class="font-medium">{{ group.name }}</td>
              <td class="text-(--text-muted)">{{ group.code }}</td>
              <td>
                <select class="ui-select w-full" :value="rulesOf[group.code]" @change="setRule(group.code, $event.target.value)">
                  <option v-for="(label, key) in ruleOptions" :key="key" :value="key">{{ label }}</option>
                </select>
              </td>
              <td class="text-center">
                <span class="ui-badge" :class="isUangMakan(rulesOf[group.code]) ? 'ui-badge-info' : 'ui-badge-warning'">
                  {{ isUangMakan(rulesOf[group.code]) ? 'Uang Makan' : 'Lembur' }}
                </span>
              </td>
            </tr>
            <tr v-if="groups.length === 0">
              <td colspan="4" class="text-center text-(--text-muted) italic py-4">
                Belum ada Group Karyawan berlabel MANAJEMEN GAJI di buku ini.
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <hr class="border-(--border-soft)" />

    <!-- 2. Rate teknisi — hanya dipakai grup dengan aturan Teknisi -->
    <div>
      <h4 class="text-sm font-semibold text-(--text-main) mb-1">Rate Uang Makan — Teknisi</h4>
      <p class="text-xs text-(--text-muted) mb-3">
        Hanya dipakai grup dengan aturan <strong>Uang Makan — Teknisi</strong>.
      </p>

      <div class="grid grid-cols-3 gap-3 max-w-lg">
        <div class="ui-field">
          <label class="ui-label">Weekday</label>
          <input v-model.number="technician.weekday" type="number" min="0" class="ui-input text-right" @input="emitTechnician" />
        </div>
        <div class="ui-field">
          <label class="ui-label">Sabtu</label>
          <input v-model.number="technician.saturday" type="number" min="0" class="ui-input text-right" @input="emitTechnician" />
        </div>
        <div class="ui-field">
          <label class="ui-label">Hari Libur</label>
          <input v-model.number="technician.holiday" type="number" min="0" class="ui-input text-right" @input="emitTechnician" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, reactive, watch } from 'vue'

/**
 * Pengaturan laporan Lembur & Uang Makan.
 *
 * Yang disimpan di sini hanya yang **lintas periode**: aturan per Group Karyawan
 * dan rate teknisi. Pengecualian karyawan & rate posisi diisi saat menekan
 * **Update Data**, karena keduanya milik satu kali hitung, bukan konfigurasi tetap.
 */
const props = defineProps({
  config: { type: Object, default: () => ({}) },
  extraData: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['update:config'])

const ruleOptions = computed(() => props.extraData.rules || {
  jkt: 'Uang Makan — Jakarta',
  allin: 'Uang Makan — All In',
  tkn: 'Uang Makan — Teknisi',
  printing: 'Lembur — Produksi',
  spc: 'Lembur — Spesifik',
  spr: 'Lembur — Sopir (hanya Minggu/libur)',
})

const groups = computed(() => props.extraData.groupOptions || [])

const defaults = {
  JAKARTA: 'jkt',
  'ALL IN': 'allin',
  'AUTO SPV': 'allin',
  PRODUKSI: 'printing',
  SECURITY: 'printing',
  DRIVER: 'spr',
}

const rulesOf = reactive({ ...defaults, ...(props.config.group_rules || {}) })

const technician = reactive({
  weekday: 15000,
  saturday: 100000,
  holiday: 200000,
  ...(props.config.technician_rules || {}),
})

watch(() => props.config.group_rules, (value) => {
  Object.assign(rulesOf, defaults, value || {})
})

const UANG_MAKAN = ['jkt', 'allin', 'tkn', 'spc']

function isUangMakan(rule) {
  return UANG_MAKAN.includes(rule)
}

function setRule(code, rule) {
  rulesOf[code] = rule
  emit('update:config', { group_rules: { ...rulesOf } })
}

function emitTechnician() {
  emit('update:config', {
    technician_rules: {
      weekday: Number(technician.weekday) || 0,
      saturday: Number(technician.saturday) || 0,
      holiday: Number(technician.holiday) || 0,
    },
  })
}
</script>
