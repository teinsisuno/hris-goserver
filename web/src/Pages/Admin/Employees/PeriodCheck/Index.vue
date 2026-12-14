<script setup>
/**
 * Halaman uji **read-only**: membandingkan dua sumber karyawan pada satu
 * periode payroll.
 *
 *   1. **Hasil Query Aktif** — formula kanonik dari `employee_work_histories`:
 *      karyawan yang punya baris kerja beririsan dengan periode. HL tetap
 *      dihitung aktif; kolom Acuan Masa Kerja kosong untuk HL.
 *   2. **Karyawan Periode** — isi `employee_period_members` untuk periode dan
 *      work base yang sama.
 *
 * Tujuannya menemukan selisih antara formula dan keanggotaan periode sebelum
 * formula itu dipakai di halaman lain. Halaman ini **tidak menulis** apa pun;
 * penanda "tanpa anggota" / "tanpa aktif" hanya membantu pembacaan.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import BaseCard from '../../../../Components/BaseCard.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import Badge from '../../../../Components/Badge.vue'

const { get } = useApi()
const notification = useNotificationStore()

const options = ref({ work_bases: [], periods: [] })
// SelectInput mengirim string; simpan ID sebagai string.
const workBaseId = ref('')
const periodId = ref('')
const active = ref([])
const members = ref([])
const loading = ref(false)
const search = ref('')

const workBaseOptions = computed(() =>
  (options.value.work_bases ?? []).map((wb) => ({
    value: String(wb.id),
    label: `${wb.code} · ${wb.name}`,
  }))
)
const periodOptions = computed(() =>
  (options.value.periods ?? []).map((p) => ({
    value: String(p.id),
    label: p.name,
  }))
)

function defaultPeriod(periods) {
  const today = new Date().toISOString().slice(0, 10)
  return periods.find((p) => p.start_date <= today && p.end_date >= today)
    ?? periods.find((p) => p.start_date <= today)
    ?? periods[0]
    ?? null
}

onMounted(async () => {
  try {
    const res = await get('/api/v1/employees/period-check/options')
    options.value = res.data ?? { work_bases: [], periods: [] }
    workBaseId.value = options.value.work_bases?.[0]
      ? String(options.value.work_bases[0].id)
      : ''
    const period = defaultPeriod(options.value.periods ?? [])
    periodId.value = period ? String(period.id) : ''
  } catch (e) {
    notification.addNotification(e.message || 'Gagal memuat opsi uji periode.', 'error')
  }
})

async function fetchData() {
  if (!workBaseId.value || !periodId.value) {
    active.value = []
    members.value = []
    return
  }
  loading.value = true
  try {
    const res = await get(
      `/api/v1/employees/period-check?work_base_id=${workBaseId.value}&pay_period_id=${periodId.value}`
    )
    // `id` dipakai DataTable sebagai key baris; employee_id bisa kembar di kolom NIP/nama.
    active.value = (res.data?.active ?? []).map((row) => ({ ...row, id: row.employee_id }))
    members.value = (res.data?.members ?? []).map((row) => ({ ...row, id: row.employee_id }))
  } catch (e) {
    active.value = []
    members.value = []
    notification.addNotification(e.message || 'Gagal memuat data uji periode.', 'error')
  } finally {
    loading.value = false
  }
}

watch([workBaseId, periodId], fetchData)

const memberIds = computed(() => new Set(members.value.map((row) => row.employee_id)))
const activeIds = computed(() => new Set(active.value.map((row) => row.employee_id)))
const activeOnly = computed(() => active.value.filter((row) => !memberIds.value.has(row.employee_id)))
const membersOnly = computed(() => members.value.filter((row) => !activeIds.value.has(row.employee_id)))

const term = computed(() => search.value.trim().toLowerCase())
function matches(row) {
  if (!term.value) return true
  return (
    String(row.name ?? '').toLowerCase().includes(term.value) ||
    String(row.nip ?? '').toLowerCase().includes(term.value)
  )
}
const filteredActive = computed(() => active.value.filter(matches))
const filteredMembers = computed(() => members.value.filter(matches))

const activeHeaders = [
  { key: 'nip', label: 'NIP' },
  { key: 'name', label: 'Nama' },
  { key: 'contract_type_label', label: 'Kontrak' },
  { key: 'start_date', label: 'Mulai' },
  { key: 'end_date', label: 'Berakhir' },
  { key: 'tenure_start_date', label: 'Acuan Masa Kerja' },
]
const memberHeaders = [
  { key: 'name', label: 'Nama' },
  { key: 'nip', label: 'NIP' },
]

function formatDate(value) {
  if (!value) return '—'
  const date = new Date(`${String(value).slice(0, 10)}T00:00:00`)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

/** Jumlah baris tabel: total, atau "ditampilkan dari total" saat mencari. */
function countText(shown, total) {
  return shown === total ? `${total} karyawan` : `${shown} dari ${total} karyawan`
}

const hasSelection = computed(() => Boolean(workBaseId.value && periodId.value))
</script>

<template>
  <div class="ui-page">
    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Uji Query Periode</h1>
        <p class="ui-page-sub">
          Halaman baca-saja: bandingkan karyawan aktif menurut riwayat kerja
          dengan isi Karyawan Periode.
        </p>
      </div>
    </div>

    <BaseCard class="mb-4">
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <SelectInput
          v-model="workBaseId"
          label="Work Base"
          :options="workBaseOptions"
          placeholder="Pilih work base"
          required
        />
        <SelectInput
          v-model="periodId"
          label="Periode"
          :options="periodOptions"
          placeholder="Pilih periode"
          required
        />
      </div>
    </BaseCard>

    <BaseCard>
      <div class="flex flex-wrap items-center gap-3 mb-4">
        <div class="flex-1 min-w-[220px]">
          <input
            v-model="search"
            type="text"
            placeholder="Cari nama atau NIP…"
            class="ui-input w-full"
          />
        </div>
        <div class="text-sm text-(--text-muted)">
          {{ active.length }} di tabel kiri · {{ members.length }} di tabel kanan ·
          {{ active.length - activeOnly.length }} di keduanya ·
          {{ activeOnly.length }} hanya di kiri ·
          {{ membersOnly.length }} hanya di kanan
        </div>
      </div>

      <div v-if="!hasSelection" class="text-sm text-(--text-muted)">
        Pilih work base dan periode untuk melihat hasil.
      </div>
      <div v-else class="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <div class="lg:col-span-2">
          <h3 class="text-base font-semibold mb-2">
            Hasil Query Aktif
            <span class="text-sm font-normal text-(--text-muted)">
              — {{ countText(filteredActive.length, active.length) }} · riwayat kerja
            </span>
          </h3>
          <DataTable
            :headers="activeHeaders"
            :items="filteredActive"
            :loading="loading"
            :show-search="false"
            empty-text="Tidak ada karyawan aktif pada periode ini."
          >
            <template #item.nip="{ item }">{{ item.nip || '—' }}</template>
            <template #item.name="{ item }">
              <div class="flex items-center gap-2">
                <span>{{ item.name }}</span>
                <Badge v-if="!memberIds.has(item.employee_id)" variant="warning">
                  tanpa anggota
                </Badge>
              </div>
            </template>
            <template #item.start_date="{ item }">{{ formatDate(item.start_date) }}</template>
            <template #item.end_date="{ item }">{{ formatDate(item.end_date) }}</template>
            <template #item.tenure_start_date="{ item }">
              {{ formatDate(item.tenure_start_date) }}
            </template>
          </DataTable>
        </div>

        <div>
          <h3 class="text-base font-semibold mb-2">
            Karyawan Periode
            <span class="text-sm font-normal text-(--text-muted)">
              — {{ countText(filteredMembers.length, members.length) }}
            </span>
          </h3>
          <DataTable
            :headers="memberHeaders"
            :items="filteredMembers"
            :loading="loading"
            :show-search="false"
            empty-text="Tidak ada anggota Karyawan Periode."
          >
            <template #item.name="{ item }">
              <div class="flex items-center gap-2">
                <span>{{ item.name }}</span>
                <Badge v-if="!activeIds.has(item.employee_id)" variant="danger">
                  tanpa aktif
                </Badge>
              </div>
            </template>
            <template #item.nip="{ item }">{{ item.nip || '—' }}</template>
          </DataTable>
        </div>
      </div>
    </BaseCard>
  </div>
</template>
