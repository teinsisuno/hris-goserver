<script setup>
/**
 * Tab Group — tab tampilan tabel buatan HR.
 *
 * Satu label punya daftar tab sendiri di `draft.by_label[label]`. Mengganti
 * label hanya mengganti daftar yang sedang disunting; tab label lain tetap
 * utuh di draft yang sama. Tab ini HANYA menyaring tabel, tidak membatasi
 * tombol Hitung.
 */
import { computed, ref, watch } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'

const props = defineProps({
  draft: { type: Object, required: true },
  groupLabels: { type: Array, default: () => [] },
  groupMasters: { type: Array, default: () => [] },
  disabled: { type: Boolean, default: false },
})

const newTabName = ref('')
const activeTab = ref(null)

// Label tersimpan tetap tampil walau sudah tidak ada di master group.
const labelOptions = computed(() => {
  const labels = [...props.groupLabels]
  const current = props.draft.source_group_label || ''
  if (current && !labels.includes(current)) labels.unshift(current)
  return labels
})

const tabs = computed({
  get: () => props.draft.by_label?.[props.draft.source_group_label] || [],
  set: (value) => {
    props.draft.by_label[props.draft.source_group_label] = value
  },
})

const labelCodes = computed(() =>
  props.groupMasters
    .filter((master) => master.group_label === props.draft.source_group_label)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

const activeTabObj = computed(() => tabs.value.find((tab) => tab.id === activeTab.value) || null)

// Ganti label = ganti daftar; jangan biarkan tab aktif menunjuk label lain.
watch(
  () => props.draft.source_group_label,
  () => {
    activeTab.value = tabs.value[0]?.id ?? null
  },
  { immediate: true },
)

function addTab() {
  if (props.disabled) return
  const name = newTabName.value.trim()
  if (!name) return
  const id = `view-${Date.now().toString(36)}`
  tabs.value = [...tabs.value, { id, name: name.slice(0, 100), codes: [] }]
  activeTab.value = id
  newTabName.value = ''
}

function removeTab(id) {
  if (props.disabled) return
  tabs.value = tabs.value.filter((tab) => tab.id !== id)
  if (activeTab.value === id) activeTab.value = tabs.value[0]?.id ?? null
}

function attachCode(code) {
  if (props.disabled) return
  const tab = activeTabObj.value
  if (!tab || tab.codes.includes(code)) return
  tab.codes.push(code)
}

function detachCode(code) {
  if (props.disabled) return
  const tab = activeTabObj.value
  if (!tab) return
  tab.codes = tab.codes.filter((value) => value !== code)
}
</script>

<template>
  <div class="space-y-4">
    <p class="text-xs text-(--text-muted)">
      Tab di bawah ini tampil di atas tabel dan hanya menyaring baris yang tampil.
      Pilih label group sebagai sumber kode, buat tab, lalu klik kode untuk
      menempelkannya ke tab aktif.
    </p>

    <div class="ui-field">
      <label class="ui-label" for="hl-group-label">Group karyawan (sumber kode)</label>
      <select
        id="hl-group-label"
        v-model="draft.source_group_label"
        class="ui-select"
        :disabled="disabled"
      >
        <option v-for="label in labelOptions" :key="label" :value="label">{{ label }}</option>
      </select>
    </div>

    <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <p class="text-sm font-medium text-(--text-main)">
        Kode {{ draft.source_group_label }}
        <span class="text-xs font-normal text-(--text-muted)">— klik untuk ditempel ke tab aktif</span>
      </p>
      <div v-if="labelCodes.length === 0" class="text-xs italic text-(--text-muted)">
        Tidak ada kode pada label ini.
      </div>
      <div class="flex flex-wrap gap-1.5">
        <button
          v-for="master in labelCodes"
          :key="master.id"
          type="button"
          class="rounded-md border border-(--border-soft) px-2 py-1 text-xs transition hover:border-(--primary) hover:bg-(--primary)/5 disabled:opacity-40"
          :disabled="disabled || !activeTabObj || activeTabObj.codes.includes(master.code)"
          :title="master.name"
          @click="attachCode(master.code)"
        >
          + {{ master.code }}
        </button>
      </div>
    </div>

    <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <p class="text-sm font-medium text-(--text-main)">Tab tampilan</p>
      <div class="flex items-center gap-2">
        <input
          v-model="newTabName"
          type="text"
          placeholder="cth: Karyawan Jakarta"
          maxlength="100"
          class="ui-input flex-1"
          :disabled="disabled"
          @keyup.enter="addTab"
        />
        <BaseButton variant="secondary" size="sm" :disabled="disabled || !newTabName.trim()" @click="addTab">
          Tambah
        </BaseButton>
      </div>

      <div v-if="tabs.length === 0" class="text-xs italic text-(--text-muted)">
        Belum ada tab — tabel tampil tanpa penyaring group.
      </div>
      <div class="flex flex-wrap gap-1.5">
        <div
          v-for="tab in tabs"
          :key="tab.id"
          class="flex cursor-pointer items-center gap-1 rounded-md border py-1 pl-2 pr-1 text-xs transition"
          :class="tab.id === activeTab
            ? 'border-(--primary) bg-(--primary)/10 font-medium text-(--primary)'
            : 'border-(--border-soft) text-(--text-muted)'"
          @click="activeTab = tab.id"
        >
          <input
            v-model="tab.name"
            type="text"
            maxlength="100"
            :disabled="disabled"
            class="w-28 bg-transparent text-xs outline-none"
            @click.stop
          />
          <span class="text-(--text-soft)">({{ tab.codes.length }})</span>
          <button
            type="button"
            :disabled="disabled"
            title="Hapus tab"
            class="hover:text-(--danger) disabled:opacity-40"
            @click.stop="removeTab(tab.id)"
          >
            <i class="bx bx-x"></i>
          </button>
        </div>
      </div>
    </div>

    <div v-if="activeTabObj" class="rounded-md border border-(--border-soft) p-3 space-y-2">
      <p class="text-sm font-medium text-(--text-main)">Isi tab “{{ activeTabObj.name }}”</p>
      <div v-if="activeTabObj.codes.length === 0" class="text-xs italic text-(--text-muted)">
        Belum ada kode — klik kode di atas untuk menempel.
      </div>
      <div class="flex flex-wrap gap-1.5">
        <span
          v-for="code in activeTabObj.codes"
          :key="code"
          class="inline-flex items-center gap-1 rounded-md bg-(--primary)/10 px-2 py-1 text-xs font-medium text-(--primary)"
        >
          {{ code }}
          <button
            type="button"
            :disabled="disabled"
            title="Lepas kode"
            class="hover:text-(--danger) disabled:opacity-40"
            @click="detachCode(code)"
          >
            <i class="bx bx-x"></i>
          </button>
        </span>
      </div>
    </div>
  </div>
</template>
