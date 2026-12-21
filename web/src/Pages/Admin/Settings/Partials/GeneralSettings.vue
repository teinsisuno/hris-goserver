<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import { IconPencil } from '../../../../Components/Icons/index.js'
import { useNotification } from '../../../../composables/useNotification'
import { useApi } from '../../../../composables/useApi'
import { usePermission } from '../../../../composables/usePermission'
import { SIDEBAR_MENU_GROUPS } from '../../../../utils/sidebarMenuOptions'
import { useSidebarMenuStore } from '../../../../Stores/sidebarMenu'

const notification = useNotification()
const api = useApi()
const permission = usePermission()
const sidebarMenu = useSidebarMenuStore()
const canUpdate = computed(() => permission.canUpdate('settings'))
const isEditing = ref(false)

const generalSettings = reactive({
  timezone: 'Asia/Jakarta',
  date_format: 'DD/MM/YYYY',
  language: 'id',
  currency: 'IDR',
})

const form = reactive({
  timezone: '',
  date_format: '',
  language: '',
  currency: '',
  sidebar_hidden_menus: [],
})

async function fetchSettings() {
  try {
    const response = await api.get('/api/v1/settings/general')
    if (response.data) {
      Object.assign(generalSettings, response.data)
    }
  } catch (error) {
    notification.error('Gagal mengambil pengaturan umum')
  }
}

onMounted(() => {
  fetchSettings()
  sidebarMenu.load()
})

async function toggleEdit() {
  if (!canUpdate.value) return
  if (isEditing.value) {
    isEditing.value = false
  } else {
    isEditing.value = true
    Object.assign(form, generalSettings)
    await sidebarMenu.load()
    form.sidebar_hidden_menus = [...sidebarMenu.hiddenRoutes]
  }
}

function toggleRoute(route) {
  const idx = form.sidebar_hidden_menus.indexOf(route)
  if (idx >= 0) {
    form.sidebar_hidden_menus.splice(idx, 1)
  } else {
    form.sidebar_hidden_menus.push(route)
  }
}

async function save() {
  if (!canUpdate.value) return
  try {
    const payload = {
      timezone: form.timezone,
      date_format: form.date_format,
      language: form.language,
      currency: form.currency,
    }
    // Bila daftar submenu gagal dimuat, jangan kirim field ini agar
    // konfigurasi tersimpan tidak tertimpa daftar kosong.
    if (sidebarMenu.loaded) {
      payload.sidebar_hidden_menus = form.sidebar_hidden_menus
    }
    await api.post('/api/v1/settings/general', payload)
    Object.assign(generalSettings, form)
    if (sidebarMenu.loaded) {
      sidebarMenu.setHiddenRoutes(form.sidebar_hidden_menus)
    }
    isEditing.value = false
    notification.success('Pengaturan umum berhasil disimpan')
  } catch (error) {
    notification.error('Gagal menyimpan pengaturan umum')
  }
}
</script>

<template>
  <div class="space-y-6">
    <div>
      <h2 class="text-lg font-medium text-(--text-main)">Pengaturan Umum</h2>
      <p class="text-sm text-(--text-muted)">Atur zona waktu, format tanggal, bahasa, dan mata uang dasar sistem.</p>
    </div>

    <BaseCard>
      <template #actions>
        <BaseButton variant="secondary" size="sm" :disabled="!canUpdate" @click="toggleEdit">
          <template #icon-left>
            <IconPencil class="w-4 h-4" />
          </template>
          {{ isEditing ? 'Batal' : 'Edit' }}
        </BaseButton>
      </template>

      <div v-if="!isEditing" class="grid grid-cols-2 md:grid-cols-4 gap-4">
        <div>
          <span class="text-xs text-(--text-muted)">Zona Waktu</span>
          <p class="text-sm text-(--text-main) font-medium">{{ generalSettings.timezone }}</p>
        </div>
        <div>
          <span class="text-xs text-(--text-muted)">Format Tanggal</span>
          <p class="text-sm text-(--text-main) font-medium">{{ generalSettings.date_format }}</p>
        </div>
        <div>
          <span class="text-xs text-(--text-muted)">Bahasa</span>
          <p class="text-sm text-(--text-main) font-medium">{{ generalSettings.language === 'id' ? 'Bahasa Indonesia' : 'English' }}</p>
        </div>
        <div>
          <span class="text-xs text-(--text-muted)">Mata Uang Default</span>
          <p class="text-sm text-(--text-main) font-medium">{{ generalSettings.currency }}</p>
        </div>
      </div>

      <div v-else class="space-y-4">
        <div class="grid grid-cols-2 gap-4">
          <SelectInput
            v-model="form.timezone"
            label="Zona Waktu"
            :options="[
              { value: 'Asia/Jakarta', label: 'Asia/Jakarta (WIB)' },
              { value: 'Asia/Makassar', label: 'Asia/Makassar (WITA)' },
              { value: 'Asia/Jayapura', label: 'Asia/Jayapura (WIT)' },
            ]"
          />
          <SelectInput
            v-model="form.date_format"
            label="Format Tanggal"
            :options="[
              { value: 'DD/MM/YYYY', label: 'DD/MM/YYYY' },
              { value: 'MM/DD/YYYY', label: 'MM/DD/YYYY' },
              { value: 'YYYY-MM-DD', label: 'YYYY-MM-DD' },
            ]"
          />
        </div>
        <div class="grid grid-cols-2 gap-4">
          <SelectInput
            v-model="form.language"
            label="Bahasa"
            :options="[
              { value: 'id', label: 'Bahasa Indonesia' },
              { value: 'en', label: 'English' },
            ]"
          />
          <SelectInput
            v-model="form.currency"
            label="Mata Uang Default"
            :options="[
              { value: 'IDR', label: 'IDR (Rupiah)' },
              { value: 'USD', label: 'USD (Dollar)' },
            ]"
          />
        </div>
        <div class="pt-2">
          <BaseButton variant="primary" size="sm" :disabled="!canUpdate" @click="save" icon="bx bx-save">Simpan Perubahan</BaseButton>
        </div>
      </div>
    </BaseCard>

    <BaseCard>
      <template #actions>
        <BaseButton variant="secondary" size="sm" :disabled="!canUpdate" @click="toggleEdit">
          <template #icon-left>
            <IconPencil class="w-4 h-4" />
          </template>
          {{ isEditing ? 'Batal' : 'Edit' }}
        </BaseButton>
      </template>

      <div class="mb-4">
        <h3 class="text-sm font-medium text-(--text-main)">Menu Sidebar</h3>
        <p class="text-xs text-(--text-muted) mt-0.5">
          Pilih submenu menu Data Karyawan dan Kehadiran yang ditampilkan di sidebar admin.
          Submenu yang disembunyikan tetap dapat diakses lewat URL.
        </p>
      </div>

      <div v-if="sidebarMenu.failed && !sidebarMenu.loaded" class="mb-4 rounded-lg bg-(--bg-elevated) px-3 py-2 text-xs text-(--text-muted)">
        Gagal memuat pengaturan menu sidebar. Perubahan menu tidak dapat dilakukan sekarang;
        pengaturan tersimpan tidak akan ditimpa.
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
        <div v-for="group in SIDEBAR_MENU_GROUPS" :key="group.key">
          <p class="text-xs font-semibold uppercase tracking-wide text-(--text-muted) mb-2">{{ group.title }}</p>
          <div class="space-y-2">
            <template v-if="isEditing">
              <label
                v-for="item in group.items"
                :key="item.route"
                class="flex items-center gap-2"
                :class="sidebarMenu.loaded ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed'"
              >
                <input
                  type="checkbox"
                  :checked="!form.sidebar_hidden_menus.includes(item.route)"
                  :disabled="!sidebarMenu.loaded"
                  @change="toggleRoute(item.route)"
                  class="mt-0.5 rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)"
                />
                <span class="text-sm text-(--text-main)">{{ item.title }}</span>
              </label>
            </template>
            <template v-else>
              <div v-for="item in group.items" :key="item.route" class="flex items-center justify-between gap-2">
                <span
                  class="text-sm"
                  :class="sidebarMenu.hiddenRoutes.includes(item.route) ? 'text-(--text-muted) line-through' : 'text-(--text-main)'"
                >{{ item.title }}</span>
                <span v-if="sidebarMenu.hiddenRoutes.includes(item.route)" class="text-xs text-(--text-muted) shrink-0">Disembunyikan</span>
              </div>
            </template>
          </div>
        </div>
      </div>

      <div v-if="isEditing" class="pt-4">
        <BaseButton variant="primary" size="sm" :disabled="!canUpdate" @click="save" icon="bx bx-save">Simpan Perubahan</BaseButton>
      </div>
    </BaseCard>
  </div>
</template>
