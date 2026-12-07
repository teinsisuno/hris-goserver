<script setup>
import { computed, onMounted, ref } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermission } from '../../../../composables/usePermission'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'

/**
 * **Konfigurasi Pajak Karyawan** — satu halaman, empat tabel tarif.
 *
 * Tab menyunting **versi aktif**. Hitungan PPh memilih versi berdasarkan
 * tanggal akhir periode, sehingga versi lama tetap dipakai untuk periode lama.
 * Menerbitkan versi dengan tanggal yang sama berarti **menimpa** versi
 * tersebut; tanggal baru membuat versi baru, menutup versi sebelumnya, dan
 * menyalin seluruh tabel tarifnya.
 */
const api = useApi()
const notification = useNotification()
const { canCreate, canUpdate } = usePermission()

const loading = ref(false)
const saving = ref(false)
const publishing = ref(false)
const showPublish = ref(false)
const activeTab = ref('umum')
const config = ref(null)
const ptkp = ref([])
const ter = ref([])
const progressive = ref([])
const versions = ref([])

const publishForm = ref({ effective_date: '', description: '' })

const canManage = computed(() => canUpdate('pph_configs'))
const canPublish = computed(() => canCreate('pph_configs') || canUpdate('pph_configs'))
const categories = ['A', 'B', 'C']

const tabs = [
  { key: 'umum', label: 'Konfigurasi Umum', icon: 'bx bx-slider' },
  { key: 'ptkp', label: 'Tarif PTKP', icon: 'bx bx-list-ul' },
  { key: 'ter', label: 'TER Bulanan', icon: 'bx bx-table' },
  { key: 'progresif', label: 'Progresif Tahunan', icon: 'bx bx-bar-chart-alt-2' },
  { key: 'versi', label: 'Riwayat Versi', icon: 'bx bx-history' },
]

function apply(payload) {
  config.value = payload.config
  ptkp.value = payload.ptkp || []
  ter.value = payload.ter || []
  progressive.value = payload.progressive || []
  versions.value = payload.versions || []
}

async function load() {
  loading.value = true

  try {
    apply(await api.get('/api/v1/pph/config'))
  } catch (error) {
    notification.error(error.message || 'Gagal memuat konfigurasi PPh.')
  } finally {
    loading.value = false
  }
}

async function saveGeneral() {
  if (!config.value) return

  saving.value = true

  try {
    const response = await api.put('/api/v1/pph/config/general', {
      calculation_method: config.value.calculation_method,
      pph_method: config.value.pph_method,
      non_npwp_penalty: config.value.non_npwp_penalty,
      non_npwp_multiplier: config.value.non_npwp_multiplier,
      nik_as_npwp: config.value.nik_as_npwp,
      is_dtp: config.value.is_dtp,
      description: config.value.description,
    })

    notification.success(response.message)
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan konfigurasi umum.')
  } finally {
    saving.value = false
  }
}

async function savePtkp() {
  saving.value = true

  try {
    const response = await api.put('/api/v1/pph/config/ptkp', {
      rates: ptkp.value.map((rate) => ({ id: rate.id, value: rate.value })),
    })

    notification.success(response.message)
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan tarif PTKP.')
  } finally {
    saving.value = false
  }
}

async function saveTer() {
  saving.value = true

  try {
    const response = await api.put('/api/v1/pph/config/ter', {
      rates: ter.value.map((rate) => ({
        id: rate.id,
        min_income: rate.min_income,
        max_income: rate.max_income === '' ? null : rate.max_income,
        rate: rate.rate,
      })),
    })

    notification.success(response.message)
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan tarif TER.')
  } finally {
    saving.value = false
  }
}

async function saveProgressive() {
  saving.value = true

  try {
    const response = await api.put('/api/v1/pph/config/progressive', {
      rates: progressive.value.map((rate) => ({
        id: rate.id,
        min_income: rate.min_income,
        max_income: rate.max_income === '' ? null : rate.max_income,
        rate: rate.rate,
      })),
    })

    notification.success(response.message)
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menyimpan tarif progresif.')
  } finally {
    saving.value = false
  }
}

function openPublish() {
  const today = new Date().toISOString().slice(0, 10)

  publishForm.value = {
    effective_date: config.value?.effective_date || today,
    description: config.value?.description ?? '',
  }
  showPublish.value = true
}

async function publish() {
  publishing.value = true

  try {
    const response = await api.post('/api/v1/pph/config/publish', {
      effective_date: publishForm.value.effective_date,
      description: publishForm.value.description,
    })

    notification.success(response.message)
    apply(response.payload)
    showPublish.value = false
    activeTab.value = 'versi'
  } catch (error) {
    notification.error(error.message || 'Gagal menerbitkan versi.')
  } finally {
    publishing.value = false
  }
}

function saveCurrent() {
  if (activeTab.value === 'umum') return saveGeneral()
  if (activeTab.value === 'ptkp') return savePtkp()
  if (activeTab.value === 'ter') return saveTer()
  if (activeTab.value === 'progresif') return saveProgressive()
}

const saveLabel = computed(() => {
  if (activeTab.value === 'umum') return 'Simpan Konfigurasi'
  if (activeTab.value === 'ptkp') return 'Simpan PTKP'
  if (activeTab.value === 'ter') return 'Simpan TER'
  if (activeTab.value === 'progresif') return 'Simpan Progresif'

  return null
})

onMounted(load)
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Konfigurasi Pajak Karyawan</h1>
        <p class="ui-page-sub">
          Metode, PTKP, TER bulanan, dan tarif progresif tahunan
          <template v-if="config"> · versi {{ config.version }} berlaku {{ config.effective_date }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton :disabled="!canPublish" variant="outline" @click="openPublish">
          <template #icon-left><i class="bx bx-git-branch text-lg"></i></template>
          Terbitkan Versi Baru
        </BaseButton>

        <BaseButton
          v-if="saveLabel"
          variant="primary"
          :disabled="!canManage || saving || !config"
          @click="saveCurrent"
        >
          {{ saving ? 'Menyimpan…' : saveLabel }}
        </BaseButton>
      </div>
    </div>

    <div v-if="loading" class="ui-card text-center py-12 text-(--text-muted)">Memuat konfigurasi…</div>

    <BaseCard v-else-if="!config" class="text-center py-12">
      <i class="bx bx-error-circle text-3xl block mb-2 text-(--warning)"></i>
      <p class="text-(--text-main) font-medium">Konfigurasi PPh belum ada.</p>
      <p class="text-sm text-(--text-muted) mt-1">
        Terbitkan versi pertama, lalu lengkapi tabel PTKP, TER PP 58/2023, dan
        progresif UU HPP pada versi tersebut.
      </p>
    </BaseCard>

    <template v-else>
      <fieldset :disabled="!canManage" class="contents">
      <div class="grid grid-cols-1 gap-2 md:grid-cols-4">
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Versi aktif</div>
          <div class="text-xl font-semibold text-(--text-main)">{{ config.version }}</div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Berlaku mulai</div>
          <div class="text-xl font-semibold text-(--text-main)">{{ config.effective_date }}</div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">Metode</div>
          <div class="text-base font-semibold text-(--text-main)">
            {{ config.calculation_method === 'ter' ? 'TER bulanan' : 'Progresif' }}
          </div>
        </div>
        <div class="ui-card">
          <div class="text-xs text-(--text-muted)">DTP</div>
          <Badge :variant="config.is_dtp ? 'success' : 'neutral'">
            {{ config.is_dtp ? 'Aktif — tidak dipotong' : 'Tidak aktif' }}
          </Badge>
        </div>
      </div>

      <PageTabs v-model="activeTab" :tabs="tabs" />

      <BaseCard v-if="activeTab === 'umum'">
        <div class="grid max-w-2xl gap-4 md:grid-cols-2">
          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">Metode perhitungan</label>
            <select v-model="config.calculation_method" class="ui-input w-full">
              <option value="ter">Tarif Efektif Rata-rata (TER)</option>
              <option value="progressive">Tarif Progresif (Pasal 17)</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">Metode PPh</label>
            <select v-model="config.pph_method" class="ui-input w-full">
              <option value="gross">Gross — ditanggung karyawan</option>
              <option value="gross_up">Gross Up — ditanggung perusahaan</option>
              <option value="net">Net — ditanggung perusahaan tanpa tunjangan</option>
            </select>
          </div>

          <label class="flex items-start gap-2 text-sm md:col-span-2">
            <input v-model="config.non_npwp_penalty" type="checkbox" class="mt-0.5 rounded border-(--border-soft)" />
            <span>
              <span class="font-medium text-(--text-main)">Penalti Non-NPWP</span>
              <span class="block text-xs text-(--text-muted)">
                PPh 21 dikalikan faktor di bawah bila karyawan tidak punya NPWP.
              </span>
            </span>
          </label>

          <div v-if="config.non_npwp_penalty">
            <label class="block text-xs font-medium text-(--text-muted) mb-1">Faktor pengali Non-NPWP</label>
            <input v-model.number="config.non_npwp_multiplier" type="number" step="0.01" min="1" class="ui-input w-full" />
          </div>

          <label class="flex items-start gap-2 text-sm md:col-span-2">
            <input v-model="config.nik_as_npwp" type="checkbox" class="mt-0.5 rounded border-(--border-soft)" />
            <span>
              <span class="font-medium text-(--text-main)">NIK = NPWP</span>
              <span class="block text-xs text-(--text-muted)">
                Seluruh karyawan dianggap terdaftar wajib pajak (PP 55/2022), sehingga penalti
                Non-NPWP tidak menyala hanya karena kolom profil kosong.
              </span>
            </span>
          </label>

          <label class="flex items-start gap-2 text-sm md:col-span-2">
            <input v-model="config.is_dtp" type="checkbox" class="mt-0.5 rounded border-(--border-soft)" />
            <span>
              <span class="font-medium text-(--text-main)">DTP (Ditanggung Pemerintah)</span>
              <span class="block text-xs text-(--text-muted)">
                Pajak tetap dihitung dan dilaporkan, tetapi tidak dipotong dari gaji
                (<code class="font-mono">pph_deducted = 0</code>). Baris tetap bisa di-override satu per satu.
              </span>
            </span>
          </label>

          <div class="md:col-span-2">
            <label class="block text-xs font-medium text-(--text-muted) mb-1">Catatan versi</label>
            <textarea v-model="config.description" rows="2" class="ui-input w-full"></textarea>
          </div>
        </div>
      </BaseCard>

      <BaseCard v-else-if="activeTab === 'ptkp'" padding="p-0">
        <div class="overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th class="w-24">Status</th>
                <th>Keterangan</th>
                <th class="w-1/3 text-right">Nilai (Rp/tahun)</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="rate in ptkp" :key="rate.id">
                <td class="font-medium">{{ rate.status_code }}</td>
                <td class="text-(--text-muted)">{{ rate.status_name }}</td>
                <td>
                  <input v-model.number="rate.value" type="number" min="0" step="1000" class="ui-input w-full text-right" />
                </td>
              </tr>
              <tr v-if="!ptkp.length">
                <td colspan="3" class="text-center py-8 text-(--text-muted)">Belum ada tarif PTKP pada versi ini.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <template v-else-if="activeTab === 'ter'">
        <BaseCard v-for="category in categories" :key="category" padding="p-0">
          <div class="border-b border-(--border-soft) bg-(--bg-elevated) px-4 py-2 text-sm font-semibold text-(--text-main)">
            Kategori TER {{ category }}
            <span class="ml-2 text-xs font-normal text-(--text-muted)">
              {{ category === 'A' ? 'TK/0, TK/1, K/0' : category === 'B' ? 'TK/2, TK/3, K/1, K/2' : 'K/3' }}
            </span>
          </div>

          <div class="max-h-[46vh] overflow-auto">
            <table class="ui-table">
              <thead class="sticky top-0 z-10">
                <tr>
                  <th class="text-right">Batas bawah (Rp)</th>
                  <th class="text-right">Batas atas (Rp)</th>
                  <th class="w-32 text-right">Tarif (%)</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="rate in ter.filter((item) => item.category === category)" :key="rate.id">
                  <td class="ui-table-num">
                    <input v-model.number="rate.min_income" type="number" min="0" class="ui-input w-full text-right" />
                  </td>
                  <td class="ui-table-num">
                    <input v-model.number="rate.max_income" type="number" min="0" placeholder="tak terhingga" class="ui-input w-full text-right" />
                  </td>
                  <td class="ui-table-num">
                    <input v-model.number="rate.rate" type="number" step="0.01" min="0" max="100" class="ui-input w-full text-right" />
                  </td>
                </tr>
                <tr v-if="!ter.some((item) => item.category === category)">
                  <td colspan="3" class="text-center py-6 text-(--text-muted)">Belum ada lapisan untuk kategori ini.</td>
                </tr>
              </tbody>
            </table>
          </div>
        </BaseCard>
      </template>

      <BaseCard v-else-if="activeTab === 'progresif'" padding="p-0">
        <div class="overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th class="w-16 text-center">Lapis</th>
                <th class="text-right">Batas bawah (Rp)</th>
                <th class="text-right">Batas atas (Rp)</th>
                <th class="w-32 text-right">Tarif (%)</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(rate, index) in progressive" :key="rate.id">
                <td class="text-center font-medium">{{ index + 1 }}</td>
                <td>
                  <input v-model.number="rate.min_income" type="number" min="0" class="ui-input w-full text-right" />
                </td>
                <td>
                  <input v-model.number="rate.max_income" type="number" min="0" placeholder="tak terhingga" class="ui-input w-full text-right" />
                </td>
                <td>
                  <input v-model.number="rate.rate" type="number" step="0.01" min="0" max="100" class="ui-input w-full text-right" />
                </td>
              </tr>
              <tr v-if="!progressive.length">
                <td colspan="4" class="text-center py-8 text-(--text-muted)">Belum ada lapisan progresif.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>

      <BaseCard v-else-if="activeTab === 'versi'" padding="p-0">
        <div class="overflow-x-auto">
          <table class="ui-table">
            <thead>
              <tr>
                <th class="w-20">Versi</th>
                <th>Berlaku</th>
                <th>Selesai</th>
                <th>Metode</th>
                <th>DTP</th>
                <th>Status</th>
                <th>Catatan</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="version in versions" :key="version.id">
                <td class="font-medium">{{ version.version }}</td>
                <td>{{ version.effective_date }}</td>
                <td>{{ version.end_date || '—' }}</td>
                <td>{{ version.calculation_method === 'ter' ? 'TER' : 'Progresif' }}</td>
                <td>{{ version.is_dtp ? 'Ya' : 'Tidak' }}</td>
                <td>
                  <Badge :variant="version.is_active ? 'success' : 'neutral'">
                    {{ version.is_active ? 'Aktif' : 'Arsip' }}
                  </Badge>
                </td>
                <td class="text-(--text-muted)">{{ version.description || '—' }}</td>
              </tr>
              <tr v-if="!versions.length">
                <td colspan="7" class="text-center py-8 text-(--text-muted)">Belum ada versi.</td>
              </tr>
            </tbody>
          </table>
        </div>
      </BaseCard>
      </fieldset>
    </template>

    <BaseModal :show="showPublish" title="Terbitkan Versi Konfigurasi" @close="showPublish = false">
      <div class="space-y-3 text-sm">
        <p class="text-(--text-muted)">
          Hitungan PPh selalu memakai <strong>versi aktif terbaru</strong>. Tanggal efektif hanya
          penanda kapan versi itu mulai berlaku.
        </p>

        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Tanggal efektif</label>
          <input v-model="publishForm.effective_date" type="date" class="ui-input w-full" />
          <p class="ui-help">
            Bila tanggal ini sudah dipakai versi lain, versi itu yang diperbarui (tidak menumpuk).
            Tanggal baru membuat versi baru dan menyalin seluruh tarif dari versi aktif.
          </p>
        </div>

        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Catatan</label>
          <input v-model="publishForm.description" type="text" class="ui-input w-full" placeholder="mis. Penyesuaian tarif 2027" />
        </div>

        <div v-if="config" class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3 text-xs text-(--text-muted)">
          Versi aktif sekarang: <strong class="text-(--text-main)">{{ config.version }}</strong>
          · {{ config.effective_date }}
          · {{ ptkp.length }} baris PTKP · {{ ter.length }} baris TER · {{ progressive.length }} lapis progresif
        </div>
      </div>

      <template #footer>
        <BaseButton variant="ghost" @click="showPublish = false">Batal</BaseButton>
        <BaseButton variant="primary" :disabled="publishing || !publishForm.effective_date" @click="publish">
          {{ publishing ? 'Menerbitkan…' : 'Terbitkan' }}
        </BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
