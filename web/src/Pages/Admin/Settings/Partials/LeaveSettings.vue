<template>
  <div class="space-y-6">
    <BaseCard>
      <template #title>Pengaturan Modul Cuti</template>

      <div v-if="loading" class="py-10 text-center text-(--text-muted)">
        <i class="bx bx-loader-alt bx-spin text-2xl"></i>
      </div>

      <div v-else class="space-y-5">
        <p class="text-xs text-(--text-muted)">
          Seluruh pengaturan di bawah ini <strong>dibaca</strong> oleh modul Cuti saat memeriksa
          pengajuan dan menghitung hari. Aturan yang tidak ditegakkan sudah dihapus dari halaman ini
          supaya tidak ada kolom yang tampak diatur padahal tidak berpengaruh.
        </p>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-x-8 gap-y-4">
          <div v-for="item in items" :key="item.key" class="space-y-1">
            <!-- Boolean -->
            <label v-if="item.type === 'bool'" class="flex items-start gap-2 cursor-pointer">
              <input
                type="checkbox"
                v-model="form[item.key]"
                class="mt-0.5 rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)"
              />
              <span>
                <span class="text-sm text-(--text-main)">{{ item.label }}</span>
                <span v-if="item.hint" class="block text-xs text-(--text-muted)">{{ item.hint }}</span>
              </span>
            </label>

            <!-- Angka -->
            <div v-else-if="item.type === 'int'">
              <label class="block text-sm text-(--text-main) mb-1">{{ item.label }}</label>
              <input
                type="number"
                v-model.number="form[item.key]"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
              />
              <p v-if="item.hint" class="text-xs text-(--text-muted) mt-1">{{ item.hint }}</p>
            </div>

            <!-- Urutan sumber hari kerja -->
            <div v-else-if="item.key === 'working_day_source_priority'">
              <label class="block text-sm text-(--text-main) mb-1">{{ item.label }}</label>
              <div class="flex flex-wrap gap-2">
                <button
                  v-for="src in sourceOptions"
                  :key="src.value"
                  type="button"
                  @click="toggleSource(src.value)"
                  class="px-2.5 py-1 text-xs rounded-full border transition-all"
                  :class="form[item.key].includes(src.value)
                    ? 'bg-(--primary) text-white border-transparent'
                    : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft)'"
                >
                  {{ form[item.key].indexOf(src.value) + 1 > 0 ? (form[item.key].indexOf(src.value) + 1) + '. ' : '' }}{{ src.label }}
                </button>
              </div>
              <p class="text-xs text-(--text-muted) mt-1">{{ item.hint }}</p>
            </div>

            <!-- Teks biasa -->
            <div v-else>
              <label class="block text-sm text-(--text-main) mb-1">{{ item.label }}</label>
              <input
                v-model="form[item.key]"
                class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
              />
              <p v-if="item.hint" class="text-xs text-(--text-muted) mt-1">{{ item.hint }}</p>
            </div>
          </div>
        </div>

        <div class="flex items-center justify-between pt-4 border-t border-(--border-soft)">
          <p class="text-xs text-(--text-muted)">
            Perubahan berlaku untuk seluruh perhitungan cuti berikutnya.
          </p>
          <BaseButton
            variant="primary"
            @click="save"
            :loading="saving"
            :disabled="auth.isReadOnly"
          >
            <template #icon-left><i class="bx bx-save text-base"></i></template>
            Simpan Pengaturan
          </BaseButton>
        </div>
      </div>
    </BaseCard>

    <BaseCard>
      <template #title>Aturan per Jenis Cuti</template>
      <p class="text-xs text-(--text-muted) mb-3">
        Plafon, tenggang, kelayakan, lampiran, dan cara hitung hari diatur per jenis cuti di
        <strong>Pengelolaan Cuti › Pengaturan Cuti</strong>. Kuota, carry forward, dan encashment
        diatur per kebijakan di halaman yang sama.
      </p>
    </BaseCard>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import { useApi } from '../../../../composables/useApi'
import { useAuth } from '../../../../composables/useAuth'
import { useNotification } from '../../../../composables/useNotification'

const api = useApi()
const auth = useAuth()
const notify = useNotification()

const items = ref([])
const form = reactive({})
const loading = ref(false)
const saving = ref(false)

const sourceOptions = [
  { value: 'roster', label: 'Roster' },
  { value: 'work_pattern', label: 'Pola Kerja' },
  { value: 'calendar', label: 'Kalender & Libur' },
]

async function load() {
  loading.value = true
  try {
    const res = await api.get('/api/v1/leave/module-settings')
    items.value = res.data || []
    items.value.forEach((item) => {
      form[item.key] = item.type === 'json' && !Array.isArray(item.value)
        ? []
        : item.value
    })
  } catch (err) {
    notify.error(err.message || 'Gagal memuat pengaturan cuti.')
  } finally {
    loading.value = false
  }
}

/** Klik menambah/menghapus dari urutan; urutannya sendiri = urutan klik. */
function toggleSource(value) {
  const list = form.working_day_source_priority || []

  if (list.includes(value)) {
    form.working_day_source_priority = list.filter((v) => v !== value)
    return
  }

  form.working_day_source_priority = [...list, value]
}

async function save() {
  saving.value = true
  try {
    const res = await api.put('/api/v1/leave/module-settings', { settings: { ...form } })
    notify.success(res.message || 'Pengaturan cuti disimpan.')
    await load()
  } catch (err) {
    notify.error(err.message || 'Gagal menyimpan pengaturan cuti.')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
