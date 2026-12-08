<template>
  <BaseButton v-if="canEdit" variant="secondary" @click="open">
    <template #icon-left><i class="bx bx-cog text-lg"></i></template>
    Pengaturan Section
  </BaseButton>

  <BaseModal :show="show" title="Pengaturan Section Laporan" size="lg" @close="close">
    <div v-if="loading" class="py-10 text-center text-sm text-(--text-muted)">
      <i class="bx bx-loader-alt bx-spin text-2xl"></i>
      <p class="mt-2">Memuat pengaturan…</p>
    </div>

    <div v-else class="space-y-4">
      <p class="ui-help">
        Section membagi tabel {{ reportLabel }} menjadi beberapa blok. HR membuat nama
        section, lalu menempatkan grup karyawan ke section yang sesuai. Grup yang belum
        ditempatkan tetap tampil di laporan pada blok “Belum ditempatkan”.
      </p>

      <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
        <div class="flex items-center justify-between">
          <p class="text-sm font-medium text-(--text-main)">Daftar Section</p>
          <span class="text-xs text-(--text-muted)">{{ sections.length }} section</span>
        </div>

        <div v-for="(section, index) in sections" :key="section.key" class="flex items-center gap-2">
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
          <span class="w-16 shrink-0 text-right text-xs text-(--text-muted)">{{ section.groups.length }} grup</span>
          <button
            type="button"
            class="ui-row-action ui-row-action-danger"
            title="Hapus section"
            :disabled="sections.length <= 1"
            @click="removeSection(index)"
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
            Tambah Section
          </BaseButton>
        </div>
        <p class="ui-help">
          Kode section dibuat otomatis (A, B, C, …). Section boleh dibuat tanpa grup
          terlebih dahulu, lalu grup ditempatkan di bawah.
        </p>
      </div>

      <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
        <p class="text-sm font-medium text-(--text-main)">Penempatan Grup Karyawan</p>
        <p class="ui-help">Satu grup hanya boleh berada di satu section.</p>

        <div v-if="groupOptions.length === 0" class="text-xs italic text-(--text-muted)">
          Belum ada grup karyawan pada label payroll aktif.
        </div>

        <div v-else class="max-h-72 overflow-y-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th>Grup</th>
                <th class="w-56">Section</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="group in groupOptions" :key="group.code">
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

      <p v-if="error" class="rounded-md bg-red-50 px-3 py-2 text-sm text-red-700">{{ error }}</p>
    </div>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-3">
        <span v-if="lastUpdated" class="text-xs text-(--text-muted)">
          Terakhir diubah: {{ lastUpdated }}<template v-if="lastUpdatedBy"> oleh {{ lastUpdatedBy }}</template>
        </span>
        <span v-else class="text-xs text-(--text-muted)">Belum ada pengaturan tersimpan.</span>
        <div class="flex gap-2">
          <BaseButton variant="ghost" @click="close">Batal</BaseButton>
          <BaseButton variant="primary" :loading="saving" @click="save">Simpan</BaseButton>
        </div>
      </div>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import BaseModal from '@/Components/BaseModal.vue'
import { useApi } from '@/composables/useApi'
import { usePermission } from '@/composables/usePermission'

const props = defineProps({
  reportType: { type: String, required: true },
  reportLabel: { type: String, default: 'Laporan' },
})

const emit = defineEmits(['saved'])
const { get, put } = useApi()
const { canUpdate } = usePermission()
const canEdit = computed(() => canUpdate('report_configs'))

const show = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const sections = ref([])
const groupOptions = ref([])
const newSectionName = ref('')
const lastUpdated = ref('')
const lastUpdatedBy = ref('')

function nextKey() {
  const used = new Set(sections.value.map((section) => section.key))
  for (let i = 0; i < 26; i += 1) {
    const key = String.fromCharCode(65 + i)
    if (!used.has(key)) return key
  }
  return `S${sections.value.length + 1}`
}

function open() {
  show.value = true
  load()
}

function close() {
  show.value = false
  error.value = ''
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await get(`/api/v1/reports/configs/${props.reportType}`)
    const data = res.data || res
    groupOptions.value = data.group_options || []
    const loaded = (data.sections || []).map((section) => ({
      key: section.key,
      label: section.label || section.key,
      groups: [...(section.groups || [])],
    }))
    // With no saved config the report falls back to one section per group.
    // Show that same layout here so opening and saving without edits keeps
    // the current grouping instead of collapsing everything.
    sections.value = loaded.length > 0 ? loaded : fallbackSections()
    lastUpdated.value = data.updated_at || ''
    lastUpdatedBy.value = data.updated_by || ''
  } catch (e) {
    error.value = 'Gagal memuat pengaturan section.'
  } finally {
    loading.value = false
  }
}

function sectionLetter(index) {
  return String.fromCharCode(65 + (index % 26))
}

function fallbackSections() {
  if (groupOptions.value.length === 0) {
    return [{ key: 'A', label: 'A. SEMUA KARYAWAN', groups: [] }]
  }
  return groupOptions.value.map((group, index) => {
    const key = sectionLetter(index)
    return {
      key,
      label: `${key}. ${group.name || group.code}`,
      groups: [group.code],
    }
  })
}

function addSection() {
  const name = newSectionName.value.trim()
  if (!name) return
  const key = nextKey()
  sections.value.push({
    key,
    label: /^[A-Za-z]\./.test(name) ? name : `${key}. ${name}`,
    groups: [],
  })
  newSectionName.value = ''
}

function removeSection(index) {
  if (sections.value.length <= 1) return
  const section = sections.value[index]
  if (section.groups.length > 0) {
    const ok = window.confirm(
      `Hapus section "${section.label}"? ${section.groups.length} grup di dalamnya menjadi belum ditempatkan.`,
    )
    if (!ok) return
  }
  sections.value.splice(index, 1)
}

function sectionKeyOf(code) {
  return sections.value.find((section) => section.groups.includes(code))?.key || ''
}

function assignGroup(code, key) {
  for (const section of sections.value) {
    section.groups = section.groups.filter((item) => item !== code)
  }
  if (key) {
    const target = sections.value.find((section) => section.key === key)
    if (target) target.groups.push(code)
  }
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    const payload = {
      sections: sections.value.map((section) => ({
        key: section.key,
        label: section.label.trim() || section.key,
        groups: section.groups,
      })),
    }
    const res = await put(`/api/v1/reports/configs/${props.reportType}`, payload)
    lastUpdated.value = res.updated_at || new Date().toLocaleString('id-ID')
    lastUpdatedBy.value = res.updated_by || ''
    emit('saved', res)
    show.value = false
  } catch (e) {
    error.value = e?.message || 'Gagal menyimpan pengaturan section. Periksa kembali nama dan penempatan grup.'
  } finally {
    saving.value = false
  }
}
</script>
