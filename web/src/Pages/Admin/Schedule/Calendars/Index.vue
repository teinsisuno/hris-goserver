<template>
  <div>
    <!-- Header -->
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-xl font-semibold text-(--text-main)">Kalender Kerja</h1>
        <p class="text-sm text-(--text-muted) mt-1">Kelola kalender kerja dan hari libur perusahaan</p>
      </div>
      <BaseButton :disabled="!canCreateCalendar" variant="primary" @click="!canCreateCalendar ? null : openForm(null)">
        <template #icon-left>
          <IconPlus class="w-4 h-4" />
        </template>
        Tambah Kalender
      </BaseButton>
    </div>

    <!-- Search & Filter -->
    <div class="bg-(--bg-card) border border-(--border-soft) rounded-md p-4 mb-6">
      <div class="flex flex-col sm:flex-row gap-4">
        <div class="flex-1 relative">
          <input
            type="text"
            placeholder="Cari kalender..."
            v-model="searchValue"
            class="w-full h-10 pl-3 pr-4 rounded-md bg-(--bg-card) border border-(--border-strong) text-sm text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
          />
        </div>
        <div>
          <select
            v-model="yearFilter"
            class="h-10 px-3 rounded-md bg-(--bg-card) border border-(--border-strong) text-sm text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
          >
            <option value="">Semua Tahun</option>
            <option v-for="y in availableYears" :key="y" :value="y">{{ y }}</option>
          </select>
        </div>
      </div>
    </div>

    <!-- Calendars Grid -->
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6" v-if="filteredCalendars.length > 0">
      <div
        v-for="cal in filteredCalendars"
        :key="cal.id"
        class="bg-(--bg-card) border border-(--border-soft) rounded-md p-5 flex flex-col justify-between hover:shadow-md transition-shadow group relative"
      >
        <!-- Card actions on hover -->
        <div v-if="canManage" class="absolute top-4 right-4 flex gap-1 opacity-0 group-hover:opacity-100 transition-opacity">
          <button
            :disabled="!canUpdateCalendar"
            @click="!canUpdateCalendar ? null : openForm(cal)"
            class="p-1 text-(--text-muted) hover:text-(--primary) hover:bg-(--primary)/10 rounded transition-colors disabled:opacity-40"
            title="Edit"
          >
            <IconPencil class="w-4 h-4" />
          </button>
          <button
            :disabled="!canDeleteCalendar"
            @click="!canDeleteCalendar ? null : (confirmDelete = cal)"
            class="p-1 text-(--text-muted) hover:text-red-500 hover:bg-red-50 rounded transition-colors disabled:opacity-40"
            title="Hapus"
          >
            <IconTrash class="w-4 h-4" />
          </button>
        </div>

        <div>
          <h3 class="font-bold text-(--text-main) text-base pr-12">{{ cal.name }}</h3>
          <span class="inline-block mt-1 text-xs font-mono text-(--text-muted) bg-(--bg-elevated) px-2 py-0.5 rounded-md">
            Tahun {{ cal.year }}
          </span>

          <div class="mt-4 space-y-2 text-xs text-(--text-muted)">
            <div class="flex items-center gap-2">
              <span>🏢 Semua Cabang</span>
            </div>
            <div class="flex items-center gap-2">
              <span>📅 {{ cal.weekend_days?.length || 0 }} Hari Libur Mingguan</span>
            </div>
            <div class="flex items-center gap-2">
              <span>🎉 {{ cal.holidays?.length || 0 }} Hari Libur Terdaftar</span>
            </div>
          </div>
        </div>

        <div class="mt-6 pt-4 border-t border-(--border-soft) flex justify-between items-center">
          <router-link
            :to="{ name: 'schedule.calendars.show', params: { id: cal.id } }"
            class="text-sm font-semibold text-(--primary) hover:text-(--primary-hover) inline-flex items-center gap-1"
          >
            Lihat Detail &rarr;
          </router-link>
        </div>
      </div>
    </div>

    <!-- Empty state -->
    <div v-else class="text-center py-16 bg-(--bg-card) border border-(--border-soft) rounded-md">
      <p class="text-(--text-muted)">Belum ada kalender yang sesuai filter</p>
    </div>

    <!-- Calendar Form Modal -->
    <BaseModal :show="!!formVisible" :title="editingItem?.id ? 'Edit Kalender' : 'Tambah Kalender'" size="md" @close="formVisible = null">
      <div class="space-y-4">
        <TextInput v-model="form.name" label="Nama Kalender" placeholder="Contoh: Kalender Kerja Utama 2026" />
        <!-- Input angka langsung, bukan `TextInput`: `v-model.number` tidak bekerja pada komponen
             itu (`TextInput.vue` mengabaikan `modelModifiers`), sehingga tahun tersimpan sebagai
             teks dan filter tahun — yang membandingkan secara ketat — gagal mencocokkan. -->
        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-1">Tahun</label>
          <input
            v-model.number="form.year"
            type="number"
            min="2000"
            max="2100"
            placeholder="2026"
            class="w-full h-10 px-3 rounded-md bg-(--bg-card) border border-(--border-strong) text-sm text-(--text-main) focus:ring-2 focus:ring-(--primary-glow)"
          />
          <p class="text-[11px] text-(--text-muted) mt-1">Satu tahun hanya boleh punya satu kalender.</p>
        </div>

        <div>
          <label class="block text-sm font-medium text-(--text-main) mb-2">Hari Libur Mingguan (Weekend)</label>
          <div class="grid grid-cols-2 gap-2">
            <label v-for="d in days" :key="d.value" class="flex items-center gap-2 p-2 rounded-md border border-(--border-soft) cursor-pointer hover:bg-(--bg-elevated)/45 transition-colors">
              <input
                type="checkbox"
                :value="d.value"
                v-model="form.weekend_days"
                class="rounded border-(--border-strong) text-(--primary) focus:ring-(--primary-glow)"
              />
              <span class="text-sm text-(--text-main)">{{ d.label }}</span>
            </label>
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="formVisible = null">Batal</BaseButton>
        <BaseButton variant="primary" @click="saveCalendar">Simpan</BaseButton>
      </template>
    </BaseModal>

    <!-- Confirm delete -->
    <ConfirmDialog
      :show="!!confirmDelete"
      title="Hapus Kalender"
      :message="`Apakah Anda yakin ingin menghapus kalender '${confirmDelete?.name}'? Hari libur di dalamnya (${confirmDelete?.holidays?.length || 0}) tidak ikut terhapus.`"
      confirm-text="Hapus"
      variant="danger"
      @confirm="deleteCalendar"
      @cancel="confirmDelete = null"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useScheduleStore } from '../../../../Stores/schedule'
import { usePermissionStore } from '../../../../Stores/permission'
import { useNotificationStore } from '../../../../Stores/notification'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import TextInput from '../../../../Components/TextInput.vue'
import ConfirmDialog from '../../../../Components/ConfirmDialog.vue'
import { IconPlus, IconPencil, IconTrash } from '../../../../Components/Icons/index.js'

const store = useScheduleStore()
const permission = usePermissionStore()
const router = useRouter()
const notificationStore = useNotificationStore()

const canCreateCalendar = computed(() => permission.canCreate('calendars'))
const canUpdateCalendar = computed(() => permission.canUpdate('calendars'))
const canDeleteCalendar = computed(() => permission.canDelete('calendars'))
const canManage = computed(() => canCreateCalendar.value || canUpdateCalendar.value || canDeleteCalendar.value)

onMounted(() => {
  store.fetchCalendars()
})

const searchValue = ref('')
const yearFilter = ref('')

const days = [
  { value: 0, label: 'Minggu' },
  { value: 1, label: 'Senin' },
  { value: 2, label: 'Selasa' },
  { value: 3, label: 'Rabu' },
  { value: 4, label: 'Kamis' },
  { value: 5, label: 'Jumat' },
  { value: 6, label: 'Sabtu' },
]

const availableYears = computed(() => {
  const years = new Set()
  store.calendars.forEach(c => years.add(c.year))
  return Array.from(years).sort((a, b) => b - a)
})

const filteredCalendars = computed(() => {
  return store.calendars.filter(cal => {
    const matchesSearch = cal.name.toLowerCase().includes(searchValue.value.toLowerCase())
    const matchesYear = !yearFilter.value || cal.year === parseInt(yearFilter.value)
    return matchesSearch && matchesYear
  })
})

const formVisible = ref(null)
const editingItem = ref(null)
const confirmDelete = ref(null)

const form = reactive({
  name: '',
  year: new Date().getFullYear(),
  weekend_days: [0, 6],
})

function openForm(item) {
  editingItem.value = item
  if (item) {
    form.name = item.name
    form.year = item.year
    // Kalender lama belum punya `weekend_days` (kolomnya baru ditambahkan). `[0]` dipakai
    // sebagai gantinya supaya yang tampil sama persis dengan perilaku sebelum kolom itu ada.
    form.weekend_days = item.weekend_days ?? [0]
  } else {
    form.name = ''
    form.year = new Date().getFullYear()
    form.weekend_days = [0, 6]
  }
  formVisible.value = {}
}

async function saveCalendar() {
  try {
    await store.saveCalendar(
      {
        name: form.name,
        year: form.year,
        weekend_days: [...form.weekend_days],
      },
      editingItem.value?.id ?? null,
    )

    notificationStore.addNotification(
      editingItem.value?.id ? 'Kalender berhasil diperbarui' : 'Kalender berhasil ditambahkan',
      'success',
    )
    formVisible.value = null
    editingItem.value = null
  } catch (error) {
    notificationStore.addNotification(error.message || 'Gagal menyimpan kalender', 'error')
  }
}

async function deleteCalendar() {
  if (!confirmDelete.value) return

  try {
    await store.deleteCalendar(confirmDelete.value.id)
    notificationStore.addNotification('Kalender berhasil dihapus', 'success')
    confirmDelete.value = null
  } catch (error) {
    notificationStore.addNotification(error.message || 'Gagal menghapus kalender', 'error')
  }
}
</script>
