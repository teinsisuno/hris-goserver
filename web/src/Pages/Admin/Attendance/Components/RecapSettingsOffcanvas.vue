<script setup>
/**
 * Pengaturan tab group untuk Resume Kehadiran. Disimpan di config
 * attendance_configs page `recap` (terpisah dari tab Auto Sync). Sumber kode
 * tetap master group karyawan; penyaring membaca snapshot group periode.
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '../../../../Components/Offcanvas.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'

const PAGE = 'recap'
const MANAGED_KEYS = ['display_group_label', 'display_tabs']

const props = defineProps({
  show: { type: Boolean, default: false },
})
const emit = defineEmits(['close', 'saved'])

const { get, put } = useApi()
const auth = useAuth()
const canEdit = computed(() => auth.canUpdate('attendance_configs'))

const isLoading = ref(false)
const isSaving = ref(false)
const loadError = ref('')
const saveMsg = ref(null)

const groupLabels = ref([])
const groupMasters = ref([])
const displayGroupLabel = ref('MANAJEMEN GAJI')
const displayTabs = ref([])
const activeDisplayTab = ref(null)
const newTabName = ref('')
const passthrough = ref({})

const labelCodes = computed(() =>
  groupMasters.value
    .filter((m) => m.group_label === displayGroupLabel.value)
    .sort((a, b) => String(a.code).localeCompare(String(b.code))),
)

const activeDisplayTabObj = computed(() =>
  displayTabs.value.find((t) => t.id === activeDisplayTab.value) || null,
)

async function fetchSettings() {
  isLoading.value = true
  loadError.value = ''
  saveMsg.value = null
  try {
    const [cfgRes, grpRes] = await Promise.all([
      get(`/api/v1/attendance/configs/${PAGE}`),
      get('/api/v1/attendance/manual-sync/groups').catch(() => null),
    ])
    const cfg = cfgRes.data?.config || cfgRes.config || {}

    displayGroupLabel.value = cfg.display_group_label || 'MANAJEMEN GAJI'
    displayTabs.value = Array.isArray(cfg.display_tabs)
      ? cfg.display_tabs.map((t) => ({
          id: String(t.id),
          name: String(t.name || ''),
          codes: [...new Set((t.codes || []).map(String))],
        }))
      : []
    if (!displayTabs.value.some((t) => t.id === activeDisplayTab.value)) {
      activeDisplayTab.value = displayTabs.value[0]?.id ?? null
    }
    passthrough.value = Object.fromEntries(
      Object.entries(cfg).filter(([k]) => !MANAGED_KEYS.includes(k)),
    )

    groupLabels.value = grpRes?.labels || []
    groupMasters.value = grpRes?.masters || []
    if (!groupLabels.value.includes(displayGroupLabel.value) && groupLabels.value.length > 0) {
      displayGroupLabel.value = groupLabels.value.includes('MANAJEMEN GAJI')
        ? 'MANAJEMEN GAJI'
        : groupLabels.value[0]
    }
  } catch (e) {
    loadError.value = e.message || 'Gagal memuat pengaturan.'
  } finally {
    isLoading.value = false
  }
}

function addDisplayTab() {
  const name = newTabName.value.trim()
  if (!name) return
  const id = `view-${Date.now().toString(36)}`
  displayTabs.value.push({ id, name, codes: [] })
  activeDisplayTab.value = id
  newTabName.value = ''
}

function removeDisplayTab(id) {
  displayTabs.value = displayTabs.value.filter((t) => t.id !== id)
  if (activeDisplayTab.value === id) {
    activeDisplayTab.value = displayTabs.value[0]?.id ?? null
  }
}

function attachCode(code) {
  const tab = activeDisplayTabObj.value
  if (!tab || tab.codes.includes(code)) return
  tab.codes.push(code)
}

function detachCode(code) {
  const tab = activeDisplayTabObj.value
  if (!tab) return
  tab.codes = tab.codes.filter((c) => c !== code)
}

async function saveSettings() {
  if (!canEdit.value || isSaving.value) return
  isSaving.value = true
  saveMsg.value = null
  try {
    const payload = {
      ...passthrough.value,
      display_group_label: displayGroupLabel.value,
      display_tabs: displayTabs.value.map((t) => ({
        id: String(t.id),
        name: String(t.name || '').slice(0, 100),
        codes: [...new Set(t.codes || [])],
      })),
    }
    const res = await put(`/api/v1/attendance/configs/${PAGE}`, { config: payload })
    saveMsg.value = { success: true, message: res.message || 'Pengaturan tersimpan.' }
    emit('saved', payload)
  } catch (e) {
    saveMsg.value = { success: false, message: e.message || 'Gagal menyimpan pengaturan.' }
  } finally {
    isSaving.value = false
  }
}

watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) fetchSettings()
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Tab Group"
    subtitle="Tab penyaring group di tabel Resume Kehadiran"
    size="md"
    @close="emit('close')"
  >
    <div v-if="isLoading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat pengaturan…</p>
    </div>

    <div v-else-if="loadError" class="ui-empty">
      <i class="bx bx-error-circle"></i>
      <p>{{ loadError }}</p>
      <BaseButton variant="secondary" size="sm" @click="fetchSettings">Coba lagi</BaseButton>
    </div>

    <template v-else>
      <div v-if="saveMsg" class="p-3 rounded-md text-sm font-medium"
        :class="saveMsg.success
          ? 'bg-(--success)/10 text-(--success)'
          : 'bg-(--danger)/10 text-(--danger)'">
        {{ saveMsg.message }}
      </div>

      <p class="text-xs text-(--text-muted) mt-3">
        Tab di bawah ini tampil di atas tabel Resume Kehadiran dan menyaring karyawan
        berdasarkan snapshot group periode. Pilih label group sebagai sumber kode, buat tab,
        lalu klik kode untuk menempelkannya ke tab yang aktif.
      </p>

      <div class="ui-field mt-3">
        <label class="ui-label" for="recap-group-label">Group karyawan (sumber kode)</label>
        <select id="recap-group-label" v-model="displayGroupLabel" class="ui-select" :disabled="!canEdit">
          <option v-for="label in groupLabels" :key="label" :value="label">{{ label }}</option>
        </select>
      </div>

      <div class="rounded-md border border-(--border-soft) p-3 space-y-2 mt-3">
        <p class="text-sm font-medium text-(--text-main)">
          Kode {{ displayGroupLabel }}
          <span class="text-xs font-normal text-(--text-muted)">— klik untuk ditempel ke tab aktif</span>
        </p>
        <div v-if="labelCodes.length === 0" class="text-xs text-(--text-muted) italic">
          Tidak ada kode pada label ini.
        </div>
        <div class="flex flex-wrap gap-1.5">
          <button v-for="m in labelCodes" :key="m.id" type="button"
            class="px-2 py-1 text-xs rounded-md border border-(--border-soft) hover:border-(--primary) hover:bg-(--primary)/5 transition disabled:opacity-40"
            :disabled="!canEdit || !activeDisplayTabObj || activeDisplayTabObj.codes.includes(m.code)"
            :title="m.name" @click="attachCode(m.code)">
            + {{ m.code }}
          </button>
        </div>
      </div>

      <div class="rounded-md border border-(--border-soft) p-3 space-y-2 mt-3">
        <p class="text-sm font-medium text-(--text-main)">Tab tampilan</p>
        <div class="flex items-center gap-2">
          <input v-model="newTabName" type="text" placeholder="cth: Karyawan Jakarta" maxlength="100"
            class="ui-input flex-1" :disabled="!canEdit" @keyup.enter="addDisplayTab" />
          <BaseButton variant="secondary" size="sm" :disabled="!canEdit || !newTabName.trim()" @click="addDisplayTab">
            Tambah
          </BaseButton>
        </div>
        <div v-if="displayTabs.length === 0" class="text-xs text-(--text-muted) italic">
          Belum ada tab — tabel tampil tanpa penyaring group.
        </div>
        <div class="flex flex-wrap gap-1.5">
          <div v-for="t in displayTabs" :key="t.id"
            class="flex items-center gap-1 pl-2 pr-1 py-1 text-xs rounded-md border transition cursor-pointer"
            :class="t.id === activeDisplayTab
              ? 'border-(--primary) bg-(--primary)/10 text-(--primary) font-medium'
              : 'border-(--border-soft) text-(--text-muted)'"
            @click="activeDisplayTab = t.id">
            <input v-model="t.name" type="text" maxlength="100" :disabled="!canEdit"
              class="bg-transparent outline-none w-28 text-xs" @click.stop />
            <span class="text-(--text-soft)">({{ t.codes.length }})</span>
            <button type="button" :disabled="!canEdit" title="Hapus tab"
              class="hover:text-(--danger) disabled:opacity-40" @click.stop="removeDisplayTab(t.id)">
              <i class="bx bx-x"></i>
            </button>
          </div>
        </div>
      </div>

      <div v-if="activeDisplayTabObj" class="rounded-md border border-(--border-soft) p-3 space-y-2 mt-3">
        <p class="text-sm font-medium text-(--text-main)">
          Isi tab “{{ activeDisplayTabObj.name }}”
        </p>
        <div v-if="activeDisplayTabObj.codes.length === 0" class="text-xs text-(--text-muted) italic">
          Belum ada kode — klik kode di atas untuk menempel.
        </div>
        <div class="flex flex-wrap gap-1.5">
          <span v-for="code in activeDisplayTabObj.codes" :key="code"
            class="inline-flex items-center gap-1 px-2 py-1 text-xs rounded-md bg-(--primary)/10 text-(--primary) font-medium">
            {{ code }}
            <button type="button" :disabled="!canEdit" title="Lepas kode"
              class="hover:text-(--danger) disabled:opacity-40" @click="detachCode(code)">
              <i class="bx bx-x"></i>
            </button>
          </span>
        </div>
      </div>

      <p v-if="!canEdit" class="text-xs text-(--text-muted) italic mt-3">
        Butuh izin <span class="font-medium">manage attendance configs</span> untuk mengubah pengaturan.
      </p>
    </template>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="isSaving" :disabled="!canEdit || isLoading" @click="saveSettings">
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
