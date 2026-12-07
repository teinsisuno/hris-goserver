<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useCurrency } from '../../../../composables/useCurrency'
import { useNotification } from '../../../../composables/useNotification'
import { usePermission } from '../../../../composables/usePermission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import SelectInput from '../../../../Components/SelectInput.vue'

/**
 * Halaman **Pajak Karyawan** — roster PPh 21 per periode di satu work base.
 *
 * Daftarnya adalah **anggota Karyawan Periode** di buku terpilih, bukan hasil
 * generate: orang yang belum dihitung tetap tampil dengan penanda "Belum
 * dihitung" supaya HR tahu siapa yang tertinggal. NPWP/PTKP hanya dibaca dari
 * profil karyawan (disalin saat generate), karena itu di sini tidak bisa
 * disunting.
 */
const api = useApi()
const route = useRoute()
const notification = useNotification()
const { format: formatRupiah } = useCurrency()
const { canCreate, canUpdate, canDelete } = usePermission()
const workBase = useWorkBaseStore()

const ready = ref(false)
const loading = ref(false)
const generating = ref(false)
const periods = ref([])
const periodId = ref('')
const search = ref('')
const rows = ref([])
const stats = ref({})
const warnings = ref([])
const activeConfig = ref(null)
const activePeriod = ref(null)

const showEdit = ref(false)
const saving = ref(false)
const editTarget = ref(null)
const form = ref({})

const canGenerate = computed(() => canCreate('pph_roster') || canUpdate('pph_roster'))
const canEdit = computed(() => canUpdate('pph_roster'))
const canRemove = computed(() => canDelete('pph_roster'))

// ── Tab work base (pola sama dengan halaman Data Karyawan) ────────────────
const tabs = computed(() => {
  if (!ready.value) return []

  return workBase.activeItems.map((item) => ({
    key: item.code,
    label: `${item.code} · ${item.name}`,
    icon: 'bx bx-map-pin',
  }))
})

const activeKey = computed(() => {
  const raw = route.query.tab
  const value = Array.isArray(raw) ? raw[0] : raw

  if (value && tabs.value.some((tab) => tab.key === value)) return value

  return tabs.value[0]?.key ?? null
})

const activeWorkBase = computed(() => workBase.findByCode(activeKey.value))

const periodOptions = computed(() =>
  periods.value.map((period) => ({ value: String(period.id), label: period.name }))
)

const hasRows = computed(() => rows.value.length > 0)
const generatedCount = computed(() => stats.value.total_dihitung ?? 0)

const statCards = computed(() => [
  { label: 'Karyawan', value: stats.value.total_karyawan ?? 0, icon: 'bx bx-group', tone: 'text-(--text-main)' },
  { label: 'Sudah dihitung', value: generatedCount.value, icon: 'bx bx-check-circle', tone: 'text-(--text-main)' },
  { label: 'PPh laporan', value: formatRupiah(stats.value.total_pph ?? 0), icon: 'bx bx-receipt', tone: 'text-(--primary)' },
  { label: 'Dipotong', value: formatRupiah(stats.value.total_dipotong ?? 0), icon: 'bx bx-minus-circle', tone: 'text-(--danger)' },
  { label: 'DTP', value: stats.value.total_dtp ?? 0, icon: 'bx bx-shield-quarter', tone: 'text-(--text-main)' },
  { label: 'Non-NPWP', value: stats.value.total_non_npwp ?? 0, icon: 'bx bx-id-card', tone: 'text-(--text-muted)' },
])

async function fetchPeriods() {
  try {
    const response = await api.get('/api/v1/pph/periods')
    periods.value = response.data || []

    if (!periodId.value && periods.value.length > 0) {
      // Periode terbaru lebih dulu — yang paling sering dibuka HR.
      periodId.value = String(periods.value[0].id)
    }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat daftar periode.')
  }
}

async function load() {
  if (!activeWorkBase.value?.id || !periodId.value) {
    rows.value = []
    stats.value = {}
    return
  }

  loading.value = true

  try {
    const params = new URLSearchParams({
      period_id: periodId.value,
      work_base_id: activeWorkBase.value.id,
    })

    if (search.value) params.set('search', search.value)

    const response = await api.get(`/api/v1/pph/roster?${params}`)

    rows.value = response.data || []
    stats.value = response.stats || {}
    warnings.value = response.warnings || []
    activeConfig.value = response.config || null
    activePeriod.value = response.period || null
  } catch (error) {
    notification.error(error.message || 'Gagal memuat roster PPh.')
    rows.value = []
    stats.value = {}
  } finally {
    loading.value = false
  }
}

async function generate(force = false) {
  if (!activeWorkBase.value?.id || !periodId.value) return

  if (force && !confirm('Hapus semua baris PPh periode ini di work base ini lalu hitung ulang?')) {
    return
  }

  generating.value = true

  try {
    const response = await api.post('/api/v1/pph/roster/generate', {
      period_id: Number(periodId.value),
      work_base_id: activeWorkBase.value.id,
      force,
    })

    notification.success(response.message)

    if (response.errors?.length) {
      notification.warning(`${response.errors.length} karyawan gagal dihitung: ${response.errors[0]}`)
    }

    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghitung PPh.')
  } finally {
    generating.value = false
  }
}

function openEdit(row) {
  if (!row.has_record) {
    notification.warning('Hitung PPh periode ini dulu sebelum mengoreksi barisnya.')
    return
  }

  editTarget.value = row
  form.value = {
    gaji_pokok: row.gaji_pokok,
    premi: row.premi,
    tunjangan: row.tunjangan,
    lembur_bonus_thr: row.lembur_bonus_thr,
    bpjs_jkk_perusahaan: row.bpjs_jkk_perusahaan,
    bpjs_jkm_perusahaan: row.bpjs_jkm_perusahaan,
    bpjs_kes_perusahaan: row.bpjs_kes_perusahaan,
    biaya_jabatan: row.biaya_jabatan,
    bpjs_jht_karyawan: row.bpjs_jht_karyawan,
    bpjs_jp_karyawan: row.bpjs_jp_karyawan,
    bpjs_kes_karyawan: row.bpjs_kes_karyawan,
    pph_rate: row.pph_rate,
    pph_amount: row.pph_amount,
    is_dtp: row.is_dtp,
  }
  showEdit.value = true
}

async function saveEdit() {
  if (!editTarget.value) return

  saving.value = true

  try {
    const response = await api.put(`/api/v1/pph/roster/${editTarget.value.id}`, form.value)

    notification.success(response.message)
    showEdit.value = false
    await load()
  } catch (error) {
    if (error.response?.status === 422) {
      notification.error('Periksa kembali angka yang diisi.')
    } else {
      notification.error(error.message || 'Gagal menyimpan koreksi.')
    }
  } finally {
    saving.value = false
  }
}

async function destroyRow() {
  if (!editTarget.value) return
  if (!confirm('Hapus baris PPh karyawan ini? Ia akan tampil sebagai "belum dihitung".')) return

  try {
    await api.destroy(`/api/v1/pph/roster/${editTarget.value.id}`)
    notification.success('Baris PPh dihapus.')
    showEdit.value = false
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghapus baris.')
  }
}

function fmtShort(value) {
  const number = Number(value || 0)
  if (number >= 1_000_000) return `Rp${(number / 1_000_000).toFixed(1)}jt`
  if (number >= 1_000) return `Rp${Math.round(number / 1_000)}rb`

  return `Rp${number}`
}

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(load, 400)
})

watch([periodId, () => activeWorkBase.value?.id], load)

onMounted(async () => {
  await workBase.fetch()
  ready.value = true

  await fetchPeriods()
  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Pajak Karyawan</h1>
        <p class="ui-page-sub">
          PPh 21 per periode dari anggota Karyawan Periode
          <template v-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
          <template v-if="activeConfig"> · tarif versi {{ activeConfig.version }}</template>
        </p>
        <p v-if="activeConfig?.is_dtp" class="mt-1 text-xs font-medium text-(--warning)">
          DTP global aktif: PPh dihitung dan dilaporkan, tetapi tidak dipotong dari gaji.
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" @click="load" :disabled="loading">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>

        <BaseButton
          variant="outline"
          :disabled="!canGenerate || generating || !hasRows"
          @click="generate(true)"
        >
          <template #icon-left><i class="bx bx-revision text-lg"></i></template>
          Hitung ulang
        </BaseButton>

        <BaseButton
          variant="primary"
          :disabled="!canGenerate || generating || !periodId"
          @click="generate(false)"
        >
          <template #icon-left><i class="bx bx-calculator text-lg"></i></template>
          {{ generating ? 'Menghitung…' : 'Hitung PPh' }}
        </BaseButton>
      </div>
    </div>

    <BaseCard padding="p-3">
      <div class="flex flex-wrap items-end gap-3">
        <SelectInput
          v-model="periodId"
          label="Periode"
          class="w-56"
          :options="periodOptions"
          placeholder="Pilih periode"
        />

        <div class="min-w-[200px] flex-1">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari karyawan</label>
          <input
            v-model="search"
            type="search"
            class="ui-input w-full"
            placeholder="Nama atau kode karyawan…"
          />
        </div>

        <span class="text-xs text-(--text-muted)">
          {{ stats.total_belum_dihitung ?? 0 }} belum dihitung
        </span>
      </div>
    </BaseCard>

    <div v-if="warnings.length" class="ui-card border-(--warning)/40 bg-(--warning)/5">
      <div class="flex items-start gap-2 text-sm">
        <i class="bx bx-error-circle text-(--warning) text-lg mt-0.5"></i>
        <div>
          <p class="font-medium text-(--text-main)">Keanggotaan ganda terdeteksi</p>
          <ul class="mt-1 space-y-0.5 text-xs text-(--text-muted)">
            <li v-for="warning in warnings" :key="warning">• {{ warning }}</li>
          </ul>
        </div>
      </div>
    </div>

    <div class="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-6">
      <div v-for="card in statCards" :key="card.label" class="ui-card flex items-center gap-3">
        <i :class="[card.icon, card.tone, 'text-xl']"></i>
        <div>
          <div :class="['text-base font-semibold', card.tone]">{{ card.value }}</div>
          <div class="text-xs text-(--text-muted)">{{ card.label }}</div>
        </div>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="overflow-x-auto max-h-[52vh]">
        <table class="ui-table">
          <thead class="sticky top-0 z-10">
            <tr>
              <th class="min-w-[220px]">Karyawan</th>
              <th class="text-right">Gaji Pokok</th>
              <th class="text-right">Premi</th>
              <th class="text-right">Tunjangan</th>
              <th class="text-right">Lembur</th>
              <th class="text-right">Bruto</th>
              <th class="text-right">Neto</th>
              <th class="text-right">Tarif</th>
              <th class="text-right">PPh</th>
              <th class="text-center">DTP</th>
              <th class="text-right w-16">Aksi</th>
            </tr>
          </thead>

          <tbody>
            <tr v-if="loading">
              <td colspan="11" class="text-center py-10 text-(--text-muted)">Memuat roster…</td>
            </tr>

            <tr v-else-if="!hasRows">
              <td colspan="11" class="text-center py-12 text-(--text-muted)">
                <i class="bx bx-user-x text-3xl block mb-2 opacity-30"></i>
                Belum ada anggota Karyawan Periode di periode ini untuk work base terpilih.
              </td>
            </tr>

            <tr v-for="row in rows" v-else :key="row.employee_id">
              <td>
                <div class="flex items-center gap-2">
                  <span class="font-medium text-(--text-main)">{{ row.employee_name }}</span>
                  <Badge v-if="!row.has_record" variant="warning">Belum dihitung</Badge>
                </div>
                <div class="text-xs text-(--text-muted) flex items-center gap-1.5">
                  {{ row.employee_code }}
                  <span class="px-1 py-0.5 rounded bg-(--bg-elevated) font-mono text-[10px]">{{ row.ptkp_status }}</span>
                  <i v-if="!row.has_npwp" class="bx bx-id-card text-(--danger)" title="Non-NPWP"></i>
                </div>
              </td>
              <td class="ui-table-num">{{ fmtShort(row.gaji_pokok) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.premi) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.tunjangan) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.lembur_bonus_thr) }}</td>
              <td class="ui-table-num font-medium">{{ fmtShort(row.gross_income) }}</td>
              <td class="ui-table-num">{{ fmtShort(row.netto_income) }}</td>
              <td class="ui-table-num text-(--text-muted)">{{ row.pph_rate }}%</td>
              <td class="ui-table-num font-semibold" :class="row.is_dtp ? 'text-(--success)' : 'text-(--danger)'">
                {{ row.has_record ? fmtShort(row.pph_amount) : '—' }}
              </td>
              <td class="text-center">
                <Badge v-if="row.has_record && row.is_dtp" variant="success">DTP</Badge>
                <span v-else class="text-(--text-muted)">—</span>
              </td>
              <td class="text-right">
                <button
                  v-if="row.has_record"
                  class="ui-row-action"
                  title="Koreksi baris"
                  :disabled="!canEdit"
                  @click="openEdit(row)"
                >
                  <i class="bx bx-pencil"></i>
                </button>
                <span v-else class="text-(--text-muted)">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </BaseCard>

    <BaseModal :show="showEdit" title="Koreksi Data PPh" @close="showEdit = false">
      <div v-if="editTarget" class="space-y-3 text-sm">
        <div class="rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
          <p class="font-medium text-(--text-main)">{{ editTarget.employee_name }}</p>
          <p class="text-xs text-(--text-muted)">
            {{ editTarget.employee_code }} · PTKP {{ editTarget.ptkp_status }}
            <template v-if="editTarget.npwp"> · NPWP/NIK {{ editTarget.npwp }}</template>
          </p>
          <p class="text-xs text-(--text-muted) mt-1">
            Bruto, total pengurang, dan neto dihitung ulang dari komponen di bawah.
          </p>
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div v-for="field in [
            ['gaji_pokok', 'Gaji Pokok'],
            ['tunjangan', 'Tunjangan'],
            ['premi', 'Premi / Insentif'],
            ['lembur_bonus_thr', 'Lembur / Bonus / THR'],
            ['bpjs_jkk_perusahaan', 'JKK Perusahaan'],
            ['bpjs_jkm_perusahaan', 'JKM Perusahaan'],
            ['bpjs_kes_perusahaan', 'BPJS Kes Perusahaan'],
            ['biaya_jabatan', 'Biaya Jabatan'],
            ['bpjs_jht_karyawan', 'JHT Karyawan'],
            ['bpjs_jp_karyawan', 'JP Karyawan'],
            ['bpjs_kes_karyawan', 'BPJS Kes Karyawan'],
          ]" :key="field[0]">
            <label class="block text-xs font-medium text-(--text-muted) mb-1">{{ field[1] }}</label>
            <input v-model.number="form[field[0]]" type="number" min="0" step="1" class="ui-input w-full" />
          </div>

          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">Tarif PPh (%)</label>
            <input v-model.number="form.pph_rate" type="number" min="0" step="0.01" class="ui-input w-full" />
          </div>

          <div>
            <label class="block text-xs font-medium text-(--text-muted) mb-1">PPh Amount</label>
            <input v-model.number="form.pph_amount" type="number" min="0" step="1" class="ui-input w-full" />
          </div>
        </div>

        <label class="flex items-center gap-2 pt-2 border-t border-(--border-soft)">
          <input v-model="form.is_dtp" type="checkbox" class="rounded border-(--border-soft)" />
          <span class="text-sm text-(--text-main)">
            DTP (Ditanggung Pemerintah) — pajak tetap dilaporkan, tidak dipotong.
          </span>
        </label>
      </div>

      <template #footer>
        <div class="flex items-center justify-between gap-2 w-full">
          <BaseButton variant="danger" size="sm" :disabled="!canRemove" @click="destroyRow">Hapus baris</BaseButton>
          <div class="flex gap-2">
            <BaseButton variant="ghost" @click="showEdit = false">Batal</BaseButton>
            <BaseButton variant="primary" :disabled="saving" @click="saveEdit">
              {{ saving ? 'Menyimpan…' : 'Simpan' }}
            </BaseButton>
          </div>
        </div>
      </template>
    </BaseModal>
  </div>
</template>
