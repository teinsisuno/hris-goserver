<script setup>
/**
 * Editor section tabel Gaji Karyawan.
 *
 * Isinya dua hal, keduanya menentukan pembagian tabel di halaman Pengelolaan
 * Gaji (dan laporan yang memakai pembagian yang sama):
 *
 *   1. **Section** — daftar section tabel. Jumlahnya dinamis; HR menambah,
 *      menamai, dan menghapus section di sini. Kode section (A, B, C, …) dibuat
 *      otomatis karena dipakai laporan & ekspor sebagai identitas.
 *   2. **Penempatan grup** — tiap Group Karyawan (master label payroll aktif)
 *      ditempatkan ke satu section. Satu grup hanya boleh di satu section.
 *
 * Komponen ini tidak menyimpan sendiri: setiap perubahan mengirim config baru
 * lewat `update:config`, dan pemanggil yang menyimpan (offcanvas di halaman
 * Pengelolaan Gaji, modal di halaman Laporan/Supervisor).
 *
 * Penempatan section adalah **daftar keikutsertaan payroll**: grup yang belum
 * ditempatkan tidak ikut payroll (lihat `groupByPayrollSections`). Menambah atau
 * mengurangi grup di payroll cukup dengan memindahkan pilihannya di sini — tidak
 * ada daftar kedua dan tidak ada kode grup yang ditanam di kode program.
 */
import { computed, ref, watch } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import { nextPayrollSectionKey, normalizePayrollSections } from '@/composables/usePayrollSections'

const props = defineProps({
  config: { type: Object, default: () => ({}) },
  // Daftar grup dari server (master label payroll aktif). Bila tidak dikirim,
  // komponen memakai kode yang sudah tersimpan — jangan hardcode kode legacy,
  // sebab menyimpan ulang bisa menimpa konfigurasi dengan kode yang salah.
  groupOptions: { type: Array, default: () => [] },
})

const emit = defineEmits(['update:config'])

const sections = ref(normalizePayrollSections(props.config))
const newSectionName = ref('')

// Sinkron pemanggil → lokal. Nilainya sama dengan yang barusan dikirim, jadi
// kotak isian tidak berubah isi; ini hanya jalur saat config dimuat ulang.
watch(
  () => props.config,
  (config) => {
    sections.value = normalizePayrollSections(config)
  },
  { deep: true },
)

function commit() {
  const sectionsMap = {}
  const labels = {}

  for (const section of sections.value) {
    sectionsMap[section.key] = [...section.codes]
    labels[section.key] = section.label.trim() || section.key
  }

  emit('update:config', {
    sections: sectionsMap,
    section_labels: labels,
    lm_groups: [...lmGroups.value],
    lm_count_groups: [...lmCountGroups.value],
    lembur_count_groups: [...lemburCountGroups.value],
  })
}

// ── Kelola section ──

function addSection() {
  const name = newSectionName.value.trim()
  if (!name) return

  const key = nextPayrollSectionKey(sections.value)
  // Nama yang sudah berbentuk "C. …" dipakai apa adanya; nama polos diberi kode.
  const label = /^[A-Za-z]\./.test(name) ? name : `${key}. ${name}`

  sections.value.push({ key, label, codes: [] })
  newSectionName.value = ''
  commit()
}

function removeSection(section) {
  if (sections.value.length <= 1) return

  if (section.codes.length > 0) {
    const ok = confirm(
      `Hapus section "${section.label}"? ${section.codes.length} grup di dalamnya menjadi belum ditempatkan dan tidak ikut payroll sampai ditempatkan lagi.`,
    )
    if (!ok) return
  }

  sections.value = sections.value.filter((item) => item.key !== section.key)
  commit()
}

// ── Penempatan grup ──

const groupRows = computed(() => {
  const rows = (props.groupOptions || []).map((option) => ({
    code: String(option.code),
    name: String(option.name || option.code),
  }))
  const known = new Set(rows.map((row) => row.code))

  // Kode yang tersimpan tapi tidak ada (lagi) di master — tetap tampil supaya
  // HR bisa melepasnya, bukan jadi kode hantu yang tak bisa diubah.
  for (const section of sections.value) {
    for (const code of section.codes) {
      if (known.has(code)) continue
      rows.push({ code, name: 'Tidak ada di master grup' })
      known.add(code)
    }
  }

  return rows
})

function sectionKeyOf(code) {
  return sections.value.find((section) => section.codes.includes(code))?.key ?? ''
}

function assignGroup(code, key) {
  for (const section of sections.value) {
    section.codes = section.codes.filter((item) => item !== code)
  }

  if (key) {
    sections.value.find((section) => section.key === key)?.codes.push(code)
  }

  commit()
}

// ── Tampilan LM / LM COUNT / LEMBUR COUNT ──
// Bila konfigurasi belum punya kunci ini, pakai perilaku lama: ALL IN tidak
// menampilkan ketiganya, DRIVER tidak menampilkan lembur_count.
const lmGroups = ref([])
const lmCountGroups = ref([])
const lemburCountGroups = ref([])

function codesFromConfig(value) {
  return Array.isArray(value) ? value.map(String) : null
}

function syncVisibility(config) {
  const cfg = config || {}
  const lm = codesFromConfig(cfg.lm_groups)
  const lmCount = codesFromConfig(cfg.lm_count_groups)
  const lemburCount = codesFromConfig(cfg.lembur_count_groups)
  const all = groupRows.value.map((row) => row.code)
  const legacy = {
    lm: all.filter((code) => code !== 'ALL IN'),
    lmCount: all.filter((code) => code !== 'ALL IN'),
    lemburCount: all.filter((code) => code !== 'ALL IN' && code !== 'DRIVER'),
  }
  lmGroups.value = lm ?? legacy.lm
  lmCountGroups.value = lmCount ?? legacy.lmCount
  lemburCountGroups.value = lemburCount ?? legacy.lemburCount
}

watch(
  () => [props.config, props.groupOptions],
  () => syncVisibility(props.config),
  { deep: true, immediate: true },
)

function toggleVisibility(field, code, checked) {
  const target = field === 'lm' ? lmGroups : field === 'lm_count' ? lmCountGroups : lemburCountGroups
  const next = new Set(target.value)
  if (checked) next.add(code)
  else next.delete(code)
  target.value = [...next]
  commit()
}
</script>

<template>
  <div class="space-y-4">
    <p class="ui-help">
      Section membagi tabel Gaji Karyawan menjadi beberapa blok. Pembagian ini juga dipakai
      Laporan Payroll dan halaman Supervisor, jadi cukup diatur sekali di sini.
    </p>

    <!-- ── Daftar section ─────────────────────────────── -->
    <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <div class="flex items-center justify-between">
        <p class="text-sm font-medium text-(--text-main)">Section tabel</p>
        <span class="text-xs text-(--text-muted)">{{ sections.length }} section</span>
      </div>

      <div v-for="section in sections" :key="section.key" class="flex items-center gap-2">
        <span class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-(--primary)/10 text-xs font-bold text-(--primary)">
          {{ section.key }}
        </span>
        <input
          v-model="section.label"
          type="text"
          maxlength="60"
          class="ui-input flex-1"
          :aria-label="`Nama section ${section.key}`"
          @change="commit"
        />
        <span class="w-14 shrink-0 text-right text-xs text-(--text-muted)">{{ section.codes.length }} grup</span>
        <button
          type="button"
          class="ui-row-action ui-row-action-danger"
          title="Hapus section"
          :disabled="sections.length <= 1"
          @click="removeSection(section)"
        >
          <i class="bx bx-trash text-lg"></i>
        </button>
      </div>

      <div class="flex items-center gap-2 pt-1">
        <input
          v-model="newSectionName"
          type="text"
          maxlength="60"
          class="ui-input flex-1"
          placeholder="Nama section baru, cth: KARYAWAN HARIAN"
          @keyup.enter="addSection"
        />
        <BaseButton variant="secondary" size="sm" :disabled="!newSectionName.trim()" @click="addSection">
          Tambah section
        </BaseButton>
      </div>
      <p class="ui-help">
        Kode section dibuat otomatis (A, B, C, …). Hanya grup yang ditempatkan di
        salah satu section yang ikut payroll; grup “belum ditempatkan” tidak
        dihitung dan tidak muncul di tabel maupun berkas transfer.
      </p>
    </div>

    <!-- ── Tampilan LM / Lembur ──────────────────────── -->
    <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <p class="text-sm font-medium text-(--text-main)">Tampilan LM, LM Count &amp; Lembur Count</p>
      <p class="ui-help">
        Centang grup karyawan yang nilai LM, LM Count, atau Lembur Count-nya ingin
        ditampilkan di tabel payroll. Grup yang tidak dicentang ditulis 0 pada kolom tersebut.
      </p>

      <div v-if="groupRows.length === 0" class="text-xs italic text-(--text-muted)">
        Belum ada grup karyawan pada label payroll aktif.
      </div>

      <div v-else class="overflow-x-auto">
        <table class="ui-table">
          <thead>
            <tr>
              <th>Grup</th>
              <th class="w-20 text-center">LM</th>
              <th class="w-24 text-center">LM COUNT</th>
              <th class="w-28 text-center">LEMBUR COUNT</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in groupRows" :key="group.code">
              <td>
                <span class="font-medium text-(--text-main)">{{ group.code }}</span>
                <span v-if="group.name && group.name !== group.code" class="ml-1 text-xs text-(--text-muted)">
                  {{ group.name }}
                </span>
              </td>
              <td class="text-center">
                <input
                  type="checkbox"
                  :checked="lmGroups.includes(group.code)"
                  :aria-label="`Tampilkan LM untuk grup ${group.code}`"
                  @change="toggleVisibility('lm', group.code, $event.target.checked)"
                />
              </td>
              <td class="text-center">
                <input
                  type="checkbox"
                  :checked="lmCountGroups.includes(group.code)"
                  :aria-label="`Tampilkan LM COUNT untuk grup ${group.code}`"
                  @change="toggleVisibility('lm_count', group.code, $event.target.checked)"
                />
              </td>
              <td class="text-center">
                <input
                  type="checkbox"
                  :checked="lemburCountGroups.includes(group.code)"
                  :aria-label="`Tampilkan LEMBUR COUNT untuk grup ${group.code}`"
                  @change="toggleVisibility('lembur_count', group.code, $event.target.checked)"
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- ── Penempatan grup ────────────────────────────── -->
    <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <p class="text-sm font-medium text-(--text-main)">Penempatan grup karyawan</p>
      <p class="ui-help">
        Satu grup hanya masuk satu section. Karyawan dicocokkan lewat Group Karyawan
        (master label payroll aktif).
      </p>

      <div v-if="groupRows.length === 0" class="text-xs italic text-(--text-muted)">
        Belum ada grup karyawan pada label payroll aktif.
      </div>

      <div v-else class="overflow-x-auto">
        <table class="ui-table">
          <thead>
            <tr>
              <th>Grup</th>
              <th class="w-48">Section</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="group in groupRows" :key="group.code">
              <td>
                <span class="font-medium text-(--text-main)">{{ group.code }}</span>
                <span v-if="group.name && group.name !== group.code" class="ml-1 text-xs text-(--text-muted)">
                  {{ group.name }}
                </span>
              </td>
              <td>
                <select
                  class="ui-select"
                  :value="sectionKeyOf(group.code)"
                  :aria-label="`Section untuk grup ${group.code}`"
                  @change="assignGroup(group.code, $event.target.value)"
                >
                  <option value="">— belum ditempatkan —</option>
                  <option v-for="section in sections" :key="section.key" :value="section.key">
                    {{ section.label || section.key }}
                  </option>
                </select>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
