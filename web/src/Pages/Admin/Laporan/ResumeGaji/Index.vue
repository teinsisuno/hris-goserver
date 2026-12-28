<template>
  <div class="space-y-3">
    <!-- Checkbox kelompok kompensasi (blok F) -->
    <div class="rounded-md border border-(--border-soft) p-3 print-hide">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs font-semibold uppercase tracking-wide text-(--text-muted)">Kelompok Kompensasi (F)</span>
        <span v-if="compGroups.length === 0 && !loading" class="text-xs italic text-(--text-muted)">
          Belum ada kelompok kompensasi pada work base &amp; periode ini.
        </span>
        <label
          v-for="group in compGroups"
          :key="'cg-' + group.name"
          class="flex cursor-pointer select-none items-center gap-2 rounded-md border border-(--border-soft) px-2.5 py-1.5 text-sm"
          :class="checkedCompGroups.includes(group.name) ? 'bg-(--primary)/10 border-(--primary)/40' : 'hover:bg-(--bg-hover)'"
        >
          <input
            type="checkbox"
            class="ui-checkbox"
            :value="group.name"
            :checked="checkedCompGroups.includes(group.name)"
            @change="toggleCompGroup(group.name, $event)"
          />
          <span class="font-medium text-(--text-main)">{{ group.name }}</span>
          <span class="text-xs text-(--text-muted)">{{ group.member_count }} karyawan</span>
        </label>
      </div>
    </div>

    <div v-if="period?.is_split" class="flex items-center gap-2 print-hide">
      <span class="text-xs text-(--text-muted)">Segmen</span>
      <BaseButton
        v-for="seg in ['A', 'B']"
        :key="seg"
        size="sm"
        :variant="segment === seg ? 'primary' : 'secondary'"
        @click="switchSegment(seg)"
      >
        Seg-{{ seg === 'A' ? '1' : '2' }}
      </BaseButton>
    </div>

    <div v-if="loading" class="ui-empty">
      <div class="ui-spinner"></div>
      <p>Memuat data…</p>
    </div>

    <div v-else-if="!workBaseId || !periodId" class="ui-empty">
      <i class="bx bx-calendar"></i>
      <p>Pilih work base dan periode untuk melihat resume gaji.</p>
    </div>

    <template v-else>
      <div class="text-sm font-bold uppercase text-(--text-main)">I. KARYAWAN BULANAN</div>

      <!-- Blok dari pengaturan section (A-C) -->
      <div
        v-for="section in sections"
        :key="'sec-' + section.key"
        class="overflow-hidden rounded-md border border-(--border-soft)"
      >
        <div class="border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2 text-sm font-bold uppercase text-(--text-main)">
          {{ section.label }}
        </div>
        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="text-center">No</th>
                <th class="text-left">BAGIAN</th>
                <th class="text-center">L</th>
                <th class="text-center">P</th>
                <th class="ui-table-num">GAJI 26</th>
                <th class="ui-table-num">TJ. MASA KERJA</th>
                <th class="ui-table-num">REVISI</th>
                <th class="ui-table-num">TUNJANGAN</th>
                <th class="ui-table-num">PREMI HADIR</th>
                <th class="ui-table-num">INSENTIVE</th>
                <th class="ui-table-num">PBLT</th>
                <th class="ui-table-num">TOTAL</th>
                <th class="ui-table-num">LEMBUR'26</th>
                <th class="ui-table-num">TOTAL</th>
                <th class="ui-table-num">BPJS TK</th>
                <th class="ui-table-num">BPJS KES</th>
                <th class="ui-table-num">BPJS PENSIUN</th>
                <th class="ui-table-num">POT BANK</th>
                <th class="ui-table-num">CASHBON</th>
                <th class="ui-table-num">PPH 21</th>
                <th class="ui-table-num font-bold text-(--primary)">TOTAL TERIMA</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="section.rows.length === 0">
                <td colspan="21" class="px-4 py-5 text-center text-sm italic text-(--text-muted)">
                  Tidak ada data.
                </td>
              </tr>
              <tr v-for="(r, idx) in section.rows" :key="section.key + '-' + r.bagian">
                <td class="text-center text-(--text-muted)">{{ idx + 1 }}</td>
                <td class="font-medium text-(--text-main)">{{ r.bagian }}</td>
                <td class="text-center">{{ r.jml_karyawan_l }}</td>
                <td class="text-center">{{ r.jml_karyawan_p }}</td>
                <td class="ui-table-num">{{ formatNumber(r.gaji_pokok) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.tj_masa_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.revisi) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.tunjangan) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.premi_hadir) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.insentive) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.pblt) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(r.total) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.lembur) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(r.total_plus_lembur) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.bpjs_tk) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.bpjs_ks) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.bpjs_pen) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.pot_bank) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.cashbon) }}</td>
                <td class="ui-table-num text-(--danger)">{{ formatNumber(r.pph) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(r.total_terima) }}</td>
              </tr>
            </tbody>
            <tfoot v-if="section.rows.length > 0">
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="2" class="text-right uppercase">TOTAL BULANAN</td>
                <td class="text-center">{{ section.totals.jml_karyawan_l }}</td>
                <td class="text-center">{{ section.totals.jml_karyawan_p }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.gaji_pokok) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.tj_masa_kerja) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.revisi) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.tunjangan) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.premi_hadir) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.insentive) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.pblt) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.lembur) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.total_plus_lembur) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_tk) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_ks) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.bpjs_pen) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.pot_bank) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.cashbon) }}</td>
                <td class="ui-table-num">{{ formatNumber(section.totals.pph) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(section.totals.total_terima) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>

      <!-- D. UANG MAKAN -->
      <div v-if="um.rows && um.rows.length > 0" class="overflow-hidden rounded-md border border-(--border-soft)">
        <div class="border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2 text-sm font-bold uppercase text-(--text-main)">
          D. UANG MAKAN
        </div>
        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="text-center">No</th>
                <th class="text-left">BAGIAN</th>
                <th class="text-center">L</th>
                <th class="text-center">P</th>
                <th class="ui-table-num">UANG MAKAN HARI BIASA</th>
                <th class="ui-table-num">UANG MAKAN HARI SABTU</th>
                <th class="ui-table-num">UANG MAKAN MINGGU</th>
                <th class="ui-table-num font-bold text-(--primary)">TOTAL</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, idx) in um.rows" :key="'um-' + r.bagian">
                <td class="text-center text-(--text-muted)">{{ idx + 1 }}</td>
                <td class="font-medium text-(--text-main)">{{ r.bagian }}</td>
                <td class="text-center">{{ r.jml_karyawan_l }}</td>
                <td class="text-center">{{ r.jml_karyawan_p }}</td>
                <td class="ui-table-num">{{ formatNumber(r.uang_makan_biasa) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.uang_makan_sabtu) }}</td>
                <td class="ui-table-num">{{ formatNumber(r.uang_makan_minggu) }}</td>
                <td class="ui-table-num font-bold">{{ formatNumber(r.total) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="2" class="text-right uppercase">TOTAL BULANAN</td>
                <td class="text-center">{{ um.totals?.jml_karyawan_l || 0 }}</td>
                <td class="text-center">{{ um.totals?.jml_karyawan_p || 0 }}</td>
                <td class="ui-table-num">{{ formatNumber(um.totals?.uang_makan_biasa) }}</td>
                <td class="ui-table-num">{{ formatNumber(um.totals?.uang_makan_sabtu) }}</td>
                <td class="ui-table-num">{{ formatNumber(um.totals?.uang_makan_minggu) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(um.totals?.total) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
      <div v-else-if="um.groups && um.groups.length === 0" class="text-xs italic text-(--text-muted)">
        D. UANG MAKAN belum diatur — pilih Group Karyawan di Pengaturan.
      </div>

      <!-- F. KOMPENSASI PERKONTAK -->
      <div v-if="checkedCompGroups.length > 0 && komp.rows && komp.rows.length > 0" class="overflow-hidden rounded-md border border-(--border-soft)">
        <div class="border-b border-(--border-soft) bg-(--bg-soft) px-3 py-2 text-sm font-bold uppercase text-(--text-main)">
          F. KOMPENSASI PERKONTAK
        </div>
        <div class="overflow-auto" style="max-height: var(--table-max-h)">
          <table class="ui-table text-[11px] whitespace-nowrap">
            <thead>
              <tr>
                <th class="text-center">No</th>
                <th class="text-left">BAGIAN</th>
                <th class="text-center">L</th>
                <th class="text-center">P</th>
                <th class="ui-table-num">KOMPENSASI</th>
                <th class="ui-table-num">TOTAL</th>
                <th class="ui-table-num font-bold text-(--primary)">TOTAL TERIMA</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, idx) in komp.rows" :key="'kp-' + r.bagian">
                <td class="text-center text-(--text-muted)">{{ idx + 1 }}</td>
                <td class="font-medium text-(--text-main)">{{ r.bagian }}</td>
                <td class="text-center">{{ r.jml_karyawan_l }}</td>
                <td class="text-center">{{ r.jml_karyawan_p }}</td>
                <td class="ui-table-num">{{ formatNumber(r.kompensasi) }}</td>
                <td class="ui-table-num font-semibold">{{ formatNumber(r.total) }}</td>
                <td class="ui-table-num font-bold text-(--primary)">{{ formatNumber(r.total_terima) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="font-bold bg-(--bg-elevated)">
                <td colspan="2" class="text-right uppercase">TOTAL BULANAN</td>
                <td class="text-center">{{ komp.totals?.jml_karyawan_l || 0 }}</td>
                <td class="text-center">{{ komp.totals?.jml_karyawan_p || 0 }}</td>
                <td class="ui-table-num">{{ formatNumber(komp.totals?.kompensasi) }}</td>
                <td class="ui-table-num">{{ formatNumber(komp.totals?.total) }}</td>
                <td class="ui-table-num text-(--primary)">{{ formatNumber(komp.totals?.total_terima) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>

      <!-- Grand total -->
      <div class="flex flex-wrap items-center justify-end gap-6 rounded-md border border-(--primary)/20 bg-(--primary)/5 px-3 py-2 text-sm font-bold">
        <span class="uppercase text-(--primary)">Grand Total All</span>
        <span class="text-(--text-main)">{{ formatNumber(grandTotal) }}</span>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseButton from '@/Components/BaseButton.vue'
import { useApi } from '@/composables/useApi'

const props = defineProps({
  workBaseId: { type: [Number, String], default: '' },
  periodId: { type: [Number, String], default: '' },
  period: { type: Object, default: null },
})

const { get } = useApi()

const sections = ref([])
const um = ref({ groups: [], rows: [], totals: {} })
const komp = ref({ groups: [], selected: [], rows: [], totals: {} })
const grandTotal = ref(0)
const loading = ref(false)
const segment = ref('')
const checkedCompGroups = ref([])

const compGroups = computed(() => komp.value.groups || [])

function formatNumber(value) {
  const number = Number(value) || 0
  if (number === 0) return '-'
  return new Intl.NumberFormat('id-ID', { minimumFractionDigits: 0, maximumFractionDigits: 2 }).format(number)
}

function paramsForRequest() {
  const params = new URLSearchParams()
  params.append('work_base_id', props.workBaseId)
  params.append('period_id', props.periodId)
  if (segment.value) params.append('segment', segment.value)
  for (const group of checkedCompGroups.value) params.append('comp_groups[]', group)
  return params
}

async function fetchData() {
  if (!props.workBaseId || !props.periodId) {
    sections.value = []
    um.value = { groups: [], rows: [], totals: {} }
    komp.value = { groups: [], selected: [], rows: [], totals: {} }
    grandTotal.value = 0
    return
  }
  loading.value = true
  try {
    const res = await get(`/api/v1/laporan/resume-gaji?${paramsForRequest().toString()}`)
    sections.value = res.sections || []
    um.value = res.um || { groups: [], rows: [], totals: {} }
    komp.value = res.kompensasi || { groups: [], selected: [], rows: [], totals: {} }
    grandTotal.value = res.grand_total || 0
  } catch (error) {
    console.error('Gagal memuat resume gaji', error)
  } finally {
    loading.value = false
  }
}

function toggleCompGroup(name, event) {
  if (event.target.checked) {
    if (!checkedCompGroups.value.includes(name)) checkedCompGroups.value = [...checkedCompGroups.value, name]
  } else {
    checkedCompGroups.value = checkedCompGroups.value.filter((item) => item !== name)
  }
  fetchData()
}

function switchSegment(seg) {
  if (segment.value === seg) return
  segment.value = seg
  fetchData()
}

watch(
  () => [props.workBaseId, props.periodId],
  () => {
    segment.value = props.period?.is_split ? 'A' : ''
    checkedCompGroups.value = []
    fetchData()
  },
  { immediate: true },
)

async function exportData() {
  if (!props.workBaseId || !props.periodId) return
  const token = localStorage.getItem('token')
  const res = await fetch(`/api/v1/laporan/resume-gaji/export?${paramsForRequest().toString()}`, {
    headers: { Authorization: `Bearer ${token}` },
  })
  if (!res.ok) throw new Error('Gagal export Excel')
  const blob = await res.blob()
  const downloadUrl = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = downloadUrl
  link.setAttribute('download', 'Resume_Gaji.xlsx')
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(downloadUrl)
}

function reload() {
  return fetchData()
}

defineExpose({ reload, exportData })
</script>
