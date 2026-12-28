<script setup>
/**
 * Pengaturan Kompensasi — daftar pasangan tahun + nominal gaji pokok yang
 * dipakai kontrak yang end_date-nya mulai 1 Januari tahun tersebut. Bila
 * nominal tahun itu belum diatur, kompensasi memakai snapshot gaji pokok
 * periode/work base atau gaji pokok tahun berjalan.
 */
import { computed, ref, watch } from 'vue'
import Offcanvas from '../../../../../Components/Offcanvas.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import { useApi } from '../../../../../composables/useApi'
import { usePermissionStore } from '../../../../../Stores/permission'
import { useNotificationStore } from '../../../../../Stores/notification'

const ENDPOINT = '/api/v1/employees/compensation/settings'

const props = defineProps({
  show: { type: Boolean, default: false },
})
const emit = defineEmits(['close', 'saved'])

const { get, put } = useApi()
const permission = usePermissionStore()
const notification = useNotificationStore()
const canEdit = computed(() => permission.canUpdate('employee_compensations'))

const isLoading = ref(false)
const isSaving = ref(false)
const loadError = ref('')
const formError = ref('')
const entries = ref([])
const newYear = ref('')
const newNominal = ref('')

function applyResponse(data) {
  const list = Array.isArray(data?.salary_by_year) ? data.salary_by_year : []
  entries.value = list.map((item) => ({
    year: Number(item.year),
    nominal: Number(item.nominal),
  }))
}

async function fetchSettings() {
  isLoading.value = true
  loadError.value = ''
  formError.value = ''
  try {
    const res = await get(ENDPOINT)
    applyResponse(res.data ?? {})
  } catch (e) {
    loadError.value = e.message || 'Gagal memuat pengaturan.'
  } finally {
    isLoading.value = false
  }
}

function addEntry() {
  formError.value = ''
  if (!canEdit.value) return
  const year = Number(newYear.value)
  const nominal = Number(newNominal.value)
  if (newYear.value === '' || !Number.isInteger(year) || year < 2000 || year > 2100) {
    formError.value = 'Tahun harus bilangan bulat 2000–2100.'
    return
  }
  if (newNominal.value === '' || Number.isNaN(nominal) || nominal < 0) {
    formError.value = 'Nominal gaji pokok harus angka 0 atau lebih.'
    return
  }
  if (entries.value.some((entry) => Number(entry.year) === year)) {
    formError.value = `Tahun ${year} sudah ada.`
    return
  }
  entries.value.push({ year, nominal })
  newYear.value = ''
  newNominal.value = ''
}

function removeEntry(index) {
  entries.value.splice(index, 1)
}

function validateEntries() {
  const seen = new Set()
  for (const entry of entries.value) {
    const year = Number(entry.year)
    const nominal = Number(entry.nominal)
    if (!Number.isInteger(year) || year < 2000 || year > 2100) {
      return 'Tahun harus bilangan bulat 2000–2100.'
    }
    if (Number.isNaN(nominal) || nominal < 0) {
      return 'Nominal gaji pokok harus angka 0 atau lebih.'
    }
    if (seen.has(year)) return `Tahun ${year} muncul lebih dari sekali.`
    seen.add(year)
  }
  return ''
}

async function saveSettings() {
  if (!canEdit.value || isSaving.value) return
  formError.value = validateEntries()
  if (formError.value) return
  isSaving.value = true
  formError.value = ''
  try {
    const res = await put(ENDPOINT, {
      salary_by_year: entries.value.map((entry) => ({
        year: Number(entry.year),
        nominal: Number(entry.nominal),
      })),
    })
    notification.addNotification(res.message || 'Pengaturan kompensasi disimpan.', 'success')
    emit('saved', res.data ?? {})
    emit('close')
  } catch (e) {
    formError.value = e.message || 'Gagal menyimpan pengaturan.'
  } finally {
    isSaving.value = false
  }
}

watch(
  () => props.show,
  (isOpen) => {
    if (isOpen) {
      newYear.value = ''
      newNominal.value = ''
      fetchSettings()
    }
  },
)
</script>

<template>
  <Offcanvas
    :show="show"
    title="Pengaturan Kompensasi"
    subtitle="Gaji pokok baru per tahun untuk kontrak yang berakhir mulai 1 Januari"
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
      <p class="text-xs text-(--text-muted)">
        Kontrak yang tanggal berakhirnya (end_date) mulai 1 Januari tahun tersebut memakai
        nominal gaji pokok tahun itu — misalnya kontrak dengan end_date 1 Januari 2027 atau
        setelahnya memakai nominal 2027. Bila tahun tersebut belum diatur, dipakai snapshot
        gaji pokok periode/work base atau gaji pokok tahun berjalan.
      </p>

      <div
        v-if="formError"
        class="p-3 rounded-md text-sm font-medium bg-(--danger)/10 text-(--danger)"
      >
        {{ formError }}
      </div>

      <div class="rounded-md border border-(--border-soft) p-3 space-y-2">
        <p class="text-sm font-medium text-(--text-main)">Nominal gaji pokok per tahun</p>

        <div v-if="entries.length === 0" class="text-xs text-(--text-muted) italic">
          Belum ada pengaturan tahun.
        </div>

        <div v-for="(entry, index) in entries" :key="index" class="flex items-center gap-2">
          <input
            v-model.number="entry.year"
            type="number"
            min="2000"
            max="2100"
            class="ui-input w-28"
            :disabled="!canEdit"
            title="Tahun"
          />
          <input
            v-model.number="entry.nominal"
            type="number"
            min="0"
            step="1000"
            class="ui-input flex-1"
            :disabled="!canEdit"
            title="Nominal gaji pokok"
          />
          <button
            type="button"
            class="ui-row-action ui-row-action-danger"
            title="Hapus tahun"
            :disabled="!canEdit"
            @click="removeEntry(index)"
          >
            <i class="bx bx-trash text-lg"></i>
          </button>
        </div>

        <div class="flex items-center gap-2 pt-1 border-t border-(--border-soft)">
          <input
            v-model="newYear"
            type="number"
            min="2000"
            max="2100"
            placeholder="Tahun"
            class="ui-input w-28"
            :disabled="!canEdit"
            @keyup.enter="addEntry"
          />
          <input
            v-model="newNominal"
            type="number"
            min="0"
            step="1000"
            placeholder="Nominal gaji pokok"
            class="ui-input flex-1"
            :disabled="!canEdit"
            @keyup.enter="addEntry"
          />
          <BaseButton
            variant="secondary"
            size="sm"
            :disabled="!canEdit || !newYear || newNominal === ''"
            @click="addEntry"
          >
            Tambah
          </BaseButton>
        </div>
      </div>

      <p v-if="!canEdit" class="text-xs text-(--text-muted) italic">
        Butuh izin update employee compensations untuk mengubah pengaturan.
      </p>
    </template>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton
        variant="primary"
        :loading="isSaving"
        :disabled="!canEdit || isLoading"
        @click="saveSettings"
      >
        Simpan
      </BaseButton>
    </template>
  </Offcanvas>
</template>
