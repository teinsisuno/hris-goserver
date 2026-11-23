<script setup>
import { computed } from 'vue'
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'

/**
 * Editor parameter komponen — bentuknya berubah mengikuti `template`.
 *
 * Yang diatur di sini adalah **di mana nilainya tinggal**, karena itulah yang
 * membedakan keempat template: `nominal` di katalog, `konektor` di salah satu
 * slot `employee_salaries`, `persentase`/`hitungan` dihitung.
 *
 * Tingkatan (`KABAG`/`KASHIFT`/`ALL IN`/`TEKNISI`) masih daftar tetap di editor.
 * Menambah tingkatan baru cukup menambah satu baris di `TINGKATAN` — tidak perlu
 * migrasi, tetapi juga belum bisa dilakukan HR sendiri.
 */
const props = defineProps({
  template: { type: String, default: 'nominal' },
  konfigurasi: { type: Object, default: () => ({}) },
  components: { type: Array, default: () => [] },
  selfId: { type: [Number, String, null], default: null },
})

const emit = defineEmits(['update:konfigurasi'])

const TINGKATAN = ['KABAG', 'KASHIFT', 'ALL IN', 'TEKNISI']

/**
 * Delapan slot nilai yang tersedia di `employee_salaries`.
 *
 * Daftar ini harus sejalan dengan `SalaryComponent::KONEKTOR_SLOTS` di backend —
 * jumlahnya delapan karena itulah jumlah kolom nilainya, dan satu slot hanya
 * boleh dipakai satu komponen. Slot yang sudah terpakai ditampilkan terkunci
 * supaya HR tidak memilihnya lalu ditolak server tanpa penjelasan.
 */
const KONEKTOR_SLOTS = [
  { value: 'gaji_pokok', label: 'Gaji Pokok' },
  { value: 'tunjangan', label: 'Tunjangan' },
  { value: 'tunjangan_masa_kerja', label: 'Tunjangan Masa Kerja' },
  { value: 'tunjangan_lain', label: 'Tunjangan Lain' },
  { value: 'premi', label: 'Premi' },
  { value: 'insentif', label: 'Insentif' },
  { value: 'extra_1', label: 'Slot Cadangan 1' },
  { value: 'extra_2', label: 'Slot Cadangan 2' },
]

const CHILDREN = [
  { value: 'tangga_tarif', label: 'Tangga tarif — ambang jam → nominal' },
  { value: 'tarif_per_jam', label: 'Tarif per jam — tarif harian ÷ pembagi × jam' },
  { value: 'upah_per_jam', label: 'Upah per jam — komponen gaji ÷ pembagi × jam' },
  { value: 'tarif_per_hari', label: 'Tarif per hari — tarif × jumlah hari' },
  { value: 'masa_kerja_bertingkat', label: 'Masa kerja bertingkat — tahun → nominal' },
]

const HARI = [
  { value: 'weekday', label: 'Hari kerja' },
  { value: 'sabtu', label: 'Sabtu' },
  { value: 'minggu', label: 'Minggu / libur' },
]

const child = computed(() => props.konfigurasi?.child || 'tangga_tarif')

/** Komponen yang boleh jadi dasar persentase: sesama `nominal`, bukan dirinya. */
const dasarOptions = computed(() =>
  props.components
    .filter((item) => item.template === 'nominal' && item.id !== props.selfId)
    .map((item) => ({ id: item.id, label: `${item.code} — ${item.name}` }))
)

const upahPerJamOptions = computed(() =>
  props.components
    .filter((item) => item.template === 'nominal')
    .map((item) => ({ value: item.id, label: `${item.code} — ${item.name}` }))
)

// ── Konektor ────────────────────────────────────────────────────────────
const slotTerpilih = computed(() => props.konfigurasi?.kolom || '')

/** Komponen yang sudah ada: slotnya menempel permanen. */
const slotTerkunci = computed(() => {
  if (!props.selfId) return false

  const self = props.components.find((item) => item.id === props.selfId)

  return self?.template === 'konektor' && Boolean(self?.konfigurasi?.kolom)
})

/** Slot yang sudah dipakai komponen lain — kunci dan sebutkan pemiliknya. */
const slotOptions = computed(() =>
  KONEKTOR_SLOTS.map((slot) => {
    const owner = props.components.find(
      (item) => item.id !== props.selfId && item.template === 'konektor' && item.konfigurasi?.kolom === slot.value
    )

    return {
      ...slot,
      disabled: Boolean(owner),
      label: owner ? `${slot.label} — dipakai ${owner.name}` : slot.label,
    }
  })
)

function patch(partial) {
  emit('update:konfigurasi', { ...props.konfigurasi, ...partial })
}

// ── Persentase ──────────────────────────────────────────────────────────
const dasar = computed(() => props.konfigurasi?.dasar || [])

function toggleDasar(id, checked) {
  const next = checked ? [...dasar.value, id] : dasar.value.filter((item) => item !== id)
  patch({ dasar: next })
}

// ── Hitungan: tangga tarif ──────────────────────────────────────────────
function tanggaFor(tingkat) {
  return props.konfigurasi?.tingkatan?.[tingkat] ?? []
}

function setTangga(tingkat, rows) {
  patch({ tingkatan: { ...(props.konfigurasi?.tingkatan || {}), [tingkat]: rows } })
}

function addTanggaRow(tingkat) {
  setTangga(tingkat, [...tanggaFor(tingkat), { hari: 'weekday', min_jam: 0, nominal: 0 }])
}

function updateTanggaRow(tingkat, index, key, value) {
  const rows = tanggaFor(tingkat).map((row, i) => (i === index ? { ...row, [key]: value } : row))
  setTangga(tingkat, rows)
}

function removeTanggaRow(tingkat, index) {
  setTangga(tingkat, tanggaFor(tingkat).filter((_, i) => i !== index))
}

// ── Hitungan: tarif per jam / per hari ──────────────────────────────────
function tingkatValue(tingkat, key, fallback = 0) {
  return props.konfigurasi?.tingkatan?.[tingkat]?.[key] ?? fallback
}

function setTingkatValue(tingkat, key, value) {
  const current = props.konfigurasi?.tingkatan?.[tingkat] ?? {}
  patch({ tingkatan: { ...(props.konfigurasi?.tingkatan || {}), [tingkat]: { ...current, [key]: value } } })
}

// ── Hitungan: masa kerja bertingkat ─────────────────────────────────────
const tingkatMasaKerja = computed(() => props.konfigurasi?.tingkat ?? [])

function setMasaKerja(rows) {
  patch({ tingkat: rows })
}

function addMasaKerjaRow() {
  setMasaKerja([...tingkatMasaKerja.value, { min_tahun: 0, nominal: 0 }])
}

function updateMasaKerjaRow(index, key, value) {
  setMasaKerja(tingkatMasaKerja.value.map((row, i) => (i === index ? { ...row, [key]: value } : row)))
}

function removeMasaKerjaRow(index) {
  setMasaKerja(tingkatMasaKerja.value.filter((_, i) => i !== index))
}
</script>

<template>
  <div class="space-y-3 rounded-md border border-(--border-soft) p-3 bg-(--bg-elevated)">
    <!-- Nominal -->
    <template v-if="template === 'nominal'">
      <p class="text-sm text-(--text-muted)">
        Tidak ada parameter. HR mengisi nominal tiap karyawan per periode di halaman
        <strong class="text-(--text-main)">Pengelolaan Gaji</strong>.
      </p>
    </template>

    <!-- Persentase -->
    <template v-else-if="template === 'persentase'">
      <div class="grid grid-cols-2 gap-3">
        <TextInput
          :model-value="konfigurasi?.persen ?? ''"
          type="number"
          label="Persen (%)"
          placeholder="10"
          @update:model-value="patch({ persen: Number($event) })"
        />
        <div class="ui-field">
          <label class="ui-label">Pembulatan</label>
          <p class="text-sm text-(--text-main) py-2">ceil ke Rp100 ke atas</p>
          <p class="ui-help">Hasil dibulatkan ke atas ke kelipatan 100.</p>
        </div>
      </div>

      <div class="ui-field">
        <label class="ui-label ui-label-required">Dasar hitung (boleh lebih dari satu)</label>
        <div class="flex flex-wrap gap-3">
          <label
            v-for="item in dasarOptions"
            :key="item.id"
            class="flex items-center gap-2 text-sm text-(--text-main)"
          >
            <input
              type="checkbox"
              class="ui-checkbox"
              :checked="dasar.includes(item.id)"
              @change="toggleDasar(item.id, $event.target.checked)"
            />
            {{ item.label }}
          </label>
        </div>
        <p class="ui-help">
          Hanya komponen bertemplate <em>nominal</em> yang bisa jadi dasar — agar tidak ada
          lingkaran hitung (A dari B, B dari A).
        </p>
      </div>
    </template>

    <!-- Hitungan -->
    <template v-else-if="template === 'hitungan'">
      <SelectInput
        :model-value="child"
        label="Child perhitungan"
        :options="CHILDREN"
        @update:model-value="patch({ child: $event, tingkatan: {}, tingkat: [] })"
      />

      <!-- Tangga tarif -->
      <template v-if="child === 'tangga_tarif'">
        <p class="ui-help">
          Satu baris per jenis hari. Ambang jam menentukan kapan nominalnya berlaku —
          baris dengan ambang terbesar yang terpenuhi yang dipakai.
        </p>

        <div v-for="tingkat in TINGKATAN" :key="tingkat" class="space-y-2">
          <div class="flex items-center justify-between">
            <h4 class="text-sm font-semibold text-(--text-main)">{{ tingkat }}</h4>
            <BaseButton variant="ghost" size="sm" @click="addTanggaRow(tingkat)">
              <template #icon-left><i class="bx bx-plus text-base"></i></template>
              Baris
            </BaseButton>
          </div>

          <div class="overflow-x-auto">
            <table class="ui-table">
              <thead>
                <tr>
                  <th>Jenis hari</th>
                  <th class="ui-table-num">Ambang jam</th>
                  <th class="ui-table-num">Nominal</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(row, index) in tanggaFor(tingkat)" :key="index">
                  <td>
                    <select
                      class="ui-select"
                      :value="row.hari"
                      @change="updateTanggaRow(tingkat, index, 'hari', $event.target.value)"
                    >
                      <option v-for="hari in HARI" :key="hari.value" :value="hari.value">
                        {{ hari.label }}
                      </option>
                    </select>
                  </td>
                  <td>
                    <input
                      class="ui-input"
                      type="number"
                      step="0.5"
                      :value="row.min_jam"
                      @input="updateTanggaRow(tingkat, index, 'min_jam', Number($event.target.value))"
                    />
                  </td>
                  <td>
                    <input
                      class="ui-input"
                      type="number"
                      :value="row.nominal"
                      @input="updateTanggaRow(tingkat, index, 'nominal', Number($event.target.value))"
                    />
                  </td>
                  <td class="text-right">
                    <button
                      class="ui-row-action ui-row-action-danger"
                      title="Hapus baris"
                      @click="removeTanggaRow(tingkat, index)"
                    >
                      <i class="bx bx-trash text-lg"></i>
                    </button>
                  </td>
                </tr>
                <tr v-if="!tanggaFor(tingkat).length">
                  <td colspan="4" class="text-center text-(--text-muted)">
                    Belum ada baris untuk tingkatan ini.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>

      <!-- Tarif per jam -->
      <template v-else-if="child === 'tarif_per_jam'">
        <p class="ui-help">Upah per jam = tarif harian ÷ pembagi. Nominal = upah per jam × jumlah jam.</p>
        <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
          <div v-for="tingkat in TINGKATAN" :key="tingkat" class="space-y-2">
            <h4 class="text-sm font-semibold text-(--text-main)">{{ tingkat }}</h4>
            <TextInput
              :model-value="tingkatValue(tingkat, 'tarif_harian', '')"
              type="number"
              label="Tarif harian"
              @update:model-value="setTingkatValue(tingkat, 'tarif_harian', Number($event))"
            />
            <TextInput
              :model-value="tingkatValue(tingkat, 'pembagi', 7)"
              type="number"
              label="Pembagi"
              @update:model-value="setTingkatValue(tingkat, 'pembagi', Number($event))"
            />
          </div>
        </div>
      </template>

      <!-- Upah per jam -->
      <template v-else-if="child === 'upah_per_jam'">
        <div class="grid grid-cols-2 gap-3">
          <SelectInput
            :model-value="konfigurasi?.salary_component_id ?? ''"
            label="Komponen dasar"
            :options="upahPerJamOptions"
            @update:model-value="patch({ salary_component_id: Number($event) })"
          />
          <TextInput
            :model-value="konfigurasi?.pembagi ?? 173"
            type="number"
            label="Pembagi"
            helper="173 = jam kerja rata-rata sebulan."
            @update:model-value="patch({ pembagi: Number($event) })"
          />
        </div>
      </template>

      <!-- Tarif per hari -->
      <template v-else-if="child === 'tarif_per_hari'">
        <p class="ui-help">Nominal = tarif × jumlah hari hadir.</p>
        <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
          <TextInput
            v-for="tingkat in TINGKATAN"
            :key="tingkat"
            :model-value="tingkatValue(tingkat, 'nominal', '')"
            type="number"
            :label="tingkat"
            @update:model-value="setTingkatValue(tingkat, 'nominal', Number($event))"
          />
        </div>
      </template>

      <!-- Masa kerja bertingkat -->
      <template v-else-if="child === 'masa_kerja_bertingkat'">
        <p class="ui-help">
          Nominal ditentukan oleh masa kerja, dihitung dari tanggal acuan masa kerja karyawan.
        </p>
        <div class="flex justify-end">
          <BaseButton variant="ghost" size="sm" @click="addMasaKerjaRow">
            <template #icon-left><i class="bx bx-plus text-base"></i></template>
            Tingkat
          </BaseButton>
        </div>
        <div class="overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th class="ui-table-num">Minimal masa kerja (tahun)</th>
                <th class="ui-table-num">Nominal</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, index) in tingkatMasaKerja" :key="index">
                <td>
                  <input
                    class="ui-input"
                    type="number"
                    step="0.5"
                    :value="row.min_tahun"
                    @input="updateMasaKerjaRow(index, 'min_tahun', Number($event.target.value))"
                  />
                </td>
                <td>
                  <input
                    class="ui-input"
                    type="number"
                    :value="row.nominal"
                    @input="updateMasaKerjaRow(index, 'nominal', Number($event.target.value))"
                  />
                </td>
                <td class="text-right">
                  <button class="ui-row-action ui-row-action-danger" @click="removeMasaKerjaRow(index)">
                    <i class="bx bx-trash text-lg"></i>
                  </button>
                </td>
              </tr>
              <tr v-if="!tingkatMasaKerja.length">
                <td colspan="3" class="text-center text-(--text-muted)">Belum ada tingkatan.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </template>

    <!-- Konektor -->
    <template v-else-if="template === 'konektor'">
      <div class="ui-field">
        <label class="ui-label ui-label-required">Slot nilai</label>

        <SelectInput
          v-if="slotTerkunci"
          :model-value="slotTerpilih"
          :options="KONEKTOR_SLOTS"
          disabled
        />
        <SelectInput
          v-else
          :model-value="slotTerpilih"
          :options="slotOptions"
          placeholder="Pilih slot…"
          @update:model-value="patch({ kolom: $event })"
        />

        <p class="ui-help">
          <template v-if="slotTerkunci">
            Slot komponen ini <strong>tidak bisa dipindah</strong> — angka yang sudah tersimpan
            menempel di kolomnya. Yang boleh diganti adalah nama komponen di atas.
          </template>
          <template v-else>
            Nilai komponen ini disimpan di salah satu dari delapan slot yang tersedia. Satu slot
            hanya untuk satu komponen, selamanya — jadi slotnya dipilih sekali dan tidak bisa
            dipindah lagi. Slot cadangan dipakai kalau komponennya bukan salah satu komponen inti.
          </template>
        </p>
      </div>
    </template>
  </div>
</template>
