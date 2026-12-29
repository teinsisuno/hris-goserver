<template>
  <Offcanvas :show="show" :title="title" :subtitle="subtitle" size="lg" @close="$emit('close')">
    <div class="space-y-4">
      <p v-if="draft.length" class="ui-help">
        Atur nama section tabel tiap halaman laporan dan Group Karyawan yang masuk ke
        masing-masing section. Satu grup hanya boleh berada di satu section.
      </p>

      <div
        v-for="page in draft"
        :key="page.key"
        class="rounded-md border border-(--border-soft) p-3 space-y-4"
      >
        <div class="flex items-center justify-between gap-2">
          <p class="text-sm font-semibold text-(--text-main)">{{ page.label }}</p>
          <span class="shrink-0 text-xs text-(--text-muted)">{{ page.sections.length }} section</span>
        </div>

        <!-- Daftar section -->
        <div class="space-y-2">
          <p class="text-xs font-medium text-(--text-muted)">Section tabel</p>

          <p v-if="page.sections.length === 0" class="text-xs italic text-(--text-muted)">
            Belum ada section. Tambahkan minimal satu section.
          </p>

          <div v-for="section in page.sections" :key="section.key" class="flex items-center gap-2">
            <span class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-(--primary)/10 text-xs font-bold text-(--primary)">
              {{ section.key }}
            </span>
            <input
              v-model="section.label"
              type="text"
              maxlength="60"
              class="ui-input flex-1"
              :aria-label="`Nama section ${section.key}`"
            />
            <span class="w-14 shrink-0 text-right text-xs text-(--text-muted)">{{ section.groups.length }} grup</span>
            <button
              type="button"
              class="ui-row-action ui-row-action-danger"
              title="Hapus section"
              :disabled="page.sections.length <= 1"
              @click="removeSection(page, section)"
            >
              <i class="bx bx-trash text-lg"></i>
            </button>
          </div>

          <div class="flex items-center gap-2 pt-1">
            <input
              v-model="newSectionName[page.key]"
              type="text"
              maxlength="60"
              class="ui-input flex-1"
              placeholder="Nama section baru, cth: KARYAWAN HARIAN"
              @keyup.enter="addSection(page)"
            />
            <BaseButton
              variant="secondary"
              size="sm"
              :disabled="!(newSectionName[page.key] || '').trim()"
              @click="addSection(page)"
            >
              Tambah section
            </BaseButton>
          </div>
          <p class="ui-help">
            Kode section dibuat otomatis (A, B, C, …). Nama polos otomatis diberi kode di depannya.
          </p>
        </div>

        <!-- Penempatan Group Karyawan -->
        <div class="space-y-2">
          <p class="text-xs font-medium text-(--text-muted)">Penempatan Group Karyawan</p>

          <div v-if="groupRows.length === 0" class="text-xs italic text-(--text-muted)">
            Belum ada Group Karyawan pada label payroll aktif.
          </div>

          <div v-else class="max-h-64 overflow-auto">
            <table class="ui-table">
              <thead>
                <tr>
                  <th>Grup</th>
                  <th class="w-56">Section</th>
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
                      :value="sectionKeyOf(page, group.code)"
                      :aria-label="`Section untuk grup ${group.code} pada ${page.label}`"
                      @change="assignGroup(page, group.code, $event.target.value)"
                    >
                      <option value="">— belum ditempatkan —</option>
                      <option v-for="section in page.sections" :key="section.key" :value="section.key">
                        {{ section.label || section.key }}
                      </option>
                    </select>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Karyawan extra: pilih section (mis. Laporan Gaji) -->
        <div v-if="page.extraSection !== undefined" class="space-y-2 border-t border-(--border-soft) pt-3">
          <p class="text-xs font-medium text-(--text-muted)">Karyawan Extra</p>
          <label class="flex flex-wrap items-center gap-2 text-sm">
            <span class="text-(--text-main)">Tampilkan karyawan extra di section</span>
            <select v-model="page.extraSection" class="ui-select min-w-56 flex-1">
              <option value="">— otomatis (section dengan grup ALL IN) —</option>
              <option v-for="section in page.sections" :key="section.key" :value="section.key">
                {{ section.label || section.key }}
              </option>
            </select>
          </label>
          <p class="ui-help">
            Karyawan extra (data Extra EMP) ditampilkan pada section yang dipilih di Laporan Gaji.
          </p>
        </div>

        <!-- Karyawan extra: kelompok posisi/pekerjaan (Resume Gaji) -->
        <div v-if="page.extraPosition !== undefined" class="space-y-2 border-t border-(--border-soft) pt-3">
          <p class="text-xs font-medium text-(--text-muted)">Karyawan Extra</p>
          <label class="block text-sm">
            <span class="text-(--text-main)">Masuk ke kelompok posisi/pekerjaan</span>
            <input
              v-model="page.extraPosition"
              type="text"
              maxlength="80"
              class="ui-input mt-1"
              placeholder="UMUM 2"
              :list="`extra-position-options-${page.key}`"
            />
            <datalist :id="`extra-position-options-${page.key}`">
              <option v-for="position in page.positionOptions || []" :key="position" :value="position"></option>
            </datalist>
          </label>
          <p class="ui-help">
            Baris karyawan extra di Resume Gaji digabung ke kelompok posisi/pekerjaan ini.
          </p>
        </div>
      </div>

      <!-- Pemilih Group Karyawan tambahan per halaman (mis. D. UANG MAKAN) -->
      <div
        v-for="picker in pickerDraft"
        :key="picker.key"
        class="rounded-md border border-(--border-soft) p-3 space-y-2"
      >
        <p class="text-sm font-semibold text-(--text-main)">{{ picker.title }}</p>
        <p class="ui-help">{{ picker.hint || 'Centang Group Karyawan yang ditampilkan pada tabel ini.' }}</p>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <label
            v-for="group in pickerOptions(picker)"
            :key="picker.key + '-g-' + group.code"
            class="flex cursor-pointer select-none items-center gap-2 text-sm"
          >
            <input type="checkbox" class="ui-checkbox" :value="group.code" v-model="picker.groups" />
            <span class="font-medium text-(--text-main)">{{ group.code }}</span>
            <span class="text-xs text-(--text-muted)">{{ group.name }}</span>
            <span v-if="group.label" class="ml-auto text-[10px] uppercase text-(--text-soft)">{{ group.label }}</span>
          </label>
        </div>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="$emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" @click="save">Simpan</BaseButton>
    </template>
  </Offcanvas>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import Offcanvas from '@/Components/Offcanvas.vue'
import BaseButton from '@/Components/BaseButton.vue'

const props = defineProps({
  show: { type: Boolean, default: false },
  title: { type: String, default: 'Pengaturan Section' },
  subtitle: { type: String, default: 'Section tabel & penempatan grup' },
  pages: { type: Array, default: () => [] },
  // [{ code, name }] — Group Karyawan dari master label payroll aktif.
  groupOptions: { type: Array, default: () => [] },
  // [{ key, title, groups: [] }] — pemilih grup tambahan per halaman.
  groupPickers: { type: Array, default: () => [] },
})

const emit = defineEmits(['close', 'save'])

const draft = ref([])
const pickerDraft = ref([])
const newSectionName = reactive({})

function clonePages(pages) {
  return (pages || []).map((page) => {
    const cloned = {
      key: page.key,
      label: page.label,
      sections: (page.sections || []).map((section) => ({
        key: section.key,
        label: section.label || section.key,
        groups: [...(section.groups || [])],
      })),
    }
    if (page.extraSection !== undefined) cloned.extraSection = page.extraSection || ''
    if (page.extraPosition !== undefined) cloned.extraPosition = page.extraPosition || ''
    if (page.positionOptions !== undefined) cloned.positionOptions = [...(page.positionOptions || [])]
    return cloned
  })
}

function clonePickers(pickers) {
  return (pickers || []).map((picker) => ({
    key: picker.key,
    configKey: picker.configKey,
    title: picker.title,
    hint: picker.hint || '',
    options: [...(picker.options || [])],
    groups: [...(picker.groups || [])],
  }))
}

function pickerOptions(picker) {
  if (Array.isArray(picker.options) && picker.options.length > 0) return picker.options
  return props.groupOptions || []
}

watch(
  () => [props.show, props.pages, props.groupPickers],
  () => {
    if (!props.show) return
    draft.value = clonePages(props.pages)
    pickerDraft.value = clonePickers(props.groupPickers)
    for (const page of draft.value) {
      if (!(page.key in newSectionName)) newSectionName[page.key] = ''
      newSectionName[page.key] = ''
    }
  },
  { immediate: true, deep: true },
)

// ── Section ──

function nextKey(sections) {
  const used = new Set(sections.map((section) => section.key))
  for (let i = 0; i < 26; i += 1) {
    const key = String.fromCharCode(65 + i)
    if (!used.has(key)) return key
  }
  return `S${sections.length + 1}`
}

function addSection(page) {
  const name = String(newSectionName[page.key] || '').trim()
  if (!name) return
  const key = nextKey(page.sections)
  const label = /^[A-Za-z]\./.test(name) ? name : `${key}. ${name}`
  page.sections.push({ key, label, groups: [] })
  newSectionName[page.key] = ''
}

function removeSection(page, section) {
  if (page.sections.length <= 1) return
  if (section.groups.length > 0) {
    const ok = window.confirm(
      `Hapus section "${section.label}"? ${section.groups.length} grup di dalamnya menjadi belum ditempatkan.`,
    )
    if (!ok) return
  }
  page.sections = page.sections.filter((item) => item.key !== section.key)
  if (page.extraSection === section.key) page.extraSection = ''
}

// ── Penempatan grup ──

const groupRows = computed(() => {
  const rows = (props.groupOptions || []).map((option) => ({
    code: String(option.code),
    name: String(option.name || option.code),
  }))
  const known = new Set(rows.map((row) => row.code))

  // Kode yang tersimpan tapi tidak ada di master tetap tampil agar bisa dilepas.
  for (const page of draft.value) {
    for (const section of page.sections) {
      for (const code of section.groups) {
        if (known.has(code)) continue
        rows.push({ code, name: 'Tidak ada di master grup' })
        known.add(code)
      }
    }
  }
  return rows
})

function sectionKeyOf(page, code) {
  return page.sections.find((section) => section.groups.includes(code))?.key || ''
}

function assignGroup(page, code, key) {
  for (const section of page.sections) {
    section.groups = section.groups.filter((item) => item !== code)
  }
  if (key) {
    const target = page.sections.find((section) => section.key === key)
    if (target) target.groups.push(code)
  }
}

function save() {
  emit('save', clonePages(draft.value), clonePickers(pickerDraft.value))
}
</script>
