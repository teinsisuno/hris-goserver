<template>
  <div>
    <div class="flex items-center justify-between mb-6">
      <div>
        <h1 class="text-2xl font-bold text-(--text-main)">Generate Cuti Tahunan</h1>
        <p class="text-sm text-(--text-muted) mt-1">
          Semai jatah cuti untuk karyawan di dalam daftar Karyawan Periode, lalu tutup periode yang sudah berakhir.
        </p>
      </div>
    </div>

    <!-- Pratinjau cakupan: sebab operasi massal yang menyusut tanpa galat adalah cacat
         yang sudah terbukti di modul ini. -->
    <BaseCard class="mb-6">
      <template #title>Generate Kuota Cuti</template>
      <div class="space-y-4">
        <div class="p-4 rounded-md bg-(--primary)/5 border border-(--primary)/20 text-sm space-y-2">
          <h4 class="font-semibold flex items-center gap-2">
            <i class="bx bx-info-circle text-lg text-(--primary)"></i>
            Ketentuan
          </h4>
          <ul class="list-disc list-inside space-y-1 text-(--text-muted) text-xs">
            <li>Cakupan diambil lewat urutan baku: <strong>work base → Karyawan Periode → syarat kebijakan</strong>. Bukan seluruh tabel karyawan.</li>
            <li>Hanya karyawan dengan masa kerja <strong>1 tahun atau lebih</strong> — dihitung dari <code>tenure_start_date</code> riwayat kerja yang <strong>periode aktif</strong> — yang mendapat cuti tahunan.</li>
            <li>Karyawan yang genap 1 tahun di tengah periode muncul di notifikasi; HR cukup menekan generate ulang setelah tanggalnya tiba.</li>
            <li>Jatah boleh diberikan penuh, <strong>prorata</strong>, atau <strong>akrual bulanan</strong> — diatur di kebijakannya.</li>
            <li>Karyawan yang sudah punya jatah di periode itu <strong>dilewati</strong>, jadi tombol ini aman ditekan berulang.</li>
          </ul>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <SelectInput
              v-model="selectedPeriodId"
              label="Periode Target"
              :options="periodOptions"
              placeholder="Pilih periode cuti"
              :required="true"
              @update:model-value="resetPreview"
            />
          </div>
          <div>
            <SelectInput
              v-model="selectedPolicyId"
              label="Kebijakan Cuti"
              :options="policyOptions"
              placeholder="Pilih kebijakan cuti"
              :required="true"
              @update:model-value="resetPreview"
            />
          </div>
          <div>
            <SelectInput
              v-model="selectedWorkBaseId"
              label="Work Base"
              :options="workBaseOptions"
              placeholder="Semua work base"
              @update:model-value="resetPreview"
            />
          </div>
        </div>

        <!-- Notifikasi masa kerja: karyawan yang genap memenuhi syarat di tengah periode. -->
        <div
          v-if="preview && preview.anniversaries?.length"
          class="p-4 rounded-md bg-(--warning)/10 border border-(--warning)/30 text-sm space-y-2"
        >
          <h4 class="font-semibold flex items-center gap-2">
            <i class="bx bx-bell text-lg text-(--warning)"></i>
            Notifikasi Masa Kerja 1 Tahun
          </h4>
          <p class="text-xs text-(--text-muted)">
            <strong class="text-(--text-main)">{{ preview.anniversaries.length }}</strong> karyawan belum mendapat kuota dan mencapai masa kerja 1 tahun di dalam periode ini.
            <span v-if="preview.anniversary_due > 0">
              <strong class="text-(--text-main)">{{ preview.anniversary_due }}</strong> sudah bisa digenerate sekarang;
            </span>
            <span v-if="preview.anniversary_pending > preview.anniversary_due">
              <strong class="text-(--text-main)">{{ preview.anniversary_pending - preview.anniversary_due }}</strong> menunggu tanggalnya.
            </span>
          </p>
          <div class="max-h-48 overflow-y-auto">
            <table class="w-full text-xs">
              <thead class="bg-(--bg-card) text-(--text-muted) sticky top-0">
                <tr>
                  <th class="text-left px-3 py-1.5 font-medium">Nama</th>
                  <th class="text-left px-3 py-1.5 font-medium">NIP</th>
                  <th class="text-left px-3 py-1.5 font-medium">Genap 1 Tahun</th>
                  <th class="text-right px-3 py-1.5 font-medium">Kuota</th>
                  <th class="text-left px-3 py-1.5 font-medium">Status</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in preview.anniversaries" :key="row.employee_id" class="border-t border-(--border-soft)">
                  <td class="px-3 py-1.5 text-(--text-main)">{{ row.name }}</td>
                  <td class="px-3 py-1.5 font-mono text-(--text-muted)">{{ row.nip }}</td>
                  <td class="px-3 py-1.5">{{ row.eligible_date }}</td>
                  <td class="px-3 py-1.5 text-right font-semibold">{{ formatDays(row.days) }}</td>
                  <td class="px-3 py-1.5">
                    <Badge :variant="row.due ? 'warning' : 'neutral'">
                      {{ row.due ? 'Siap digenerate' : 'Menunggu tanggal' }}
                    </Badge>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="text-[11px] text-(--text-muted)">
            Karyawan yang sudah mendapat kuota tidak muncul di sini. Tombol <strong>Proses Generate Kuota</strong> hanya menyemai yang belum punya jatah.
          </p>
        </div>

        <!-- Hasil pratinjau -->
        <div v-if="preview" class="rounded-md border border-(--border-soft) overflow-hidden">
          <div class="px-3 py-2 bg-(--bg-elevated) text-xs text-(--text-muted) flex items-center justify-between">
            <span>
              Cakupan: <strong class="text-(--text-main)">{{ preview.scope?.members_in_scope ?? 0 }}</strong> karyawan di daftar periode,
              <strong class="text-(--text-main)">{{ preview.total }}</strong> di antaranya memenuhi syarat —
              total <strong class="text-(--text-main)">{{ formatDays(preview.days) }}</strong> hari.
            </span>
            <span class="italic">{{ preview.scope?.note }}</span>
          </div>
          <div class="max-h-56 overflow-y-auto">
            <table class="w-full text-xs">
              <thead class="bg-(--bg-card) text-(--text-muted) sticky top-0">
                <tr>
                  <th class="text-left px-3 py-1.5 font-medium">Nama</th>
                  <th class="text-left px-3 py-1.5 font-medium">NIP</th>
                  <th class="text-right px-3 py-1.5 font-medium">Jatah</th>
                  <th class="text-left px-3 py-1.5 font-medium">Keadaan</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in preview.rows" :key="row.employee_id" class="border-t border-(--border-soft)">
                  <td class="px-3 py-1.5 text-(--text-main)">{{ row.name }}</td>
                  <td class="px-3 py-1.5 font-mono text-(--text-muted)">{{ row.nip }}</td>
                  <td class="px-3 py-1.5 text-right font-semibold">{{ formatDays(row.days) }}</td>
                  <td class="px-3 py-1.5">
                    <Badge :variant="row.already_seeded ? 'neutral' : 'success'">
                      {{ row.already_seeded ? 'Sudah punya jatah' : 'Akan disemai' }}
                    </Badge>
                  </td>
                </tr>
                <tr v-if="preview.rows.length === 0">
                  <td colspan="4" class="px-3 py-4 text-center text-(--text-muted)">
                    Tidak ada karyawan dalam cakupan yang memenuhi syarat kebijakan ini.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            @click="loadPreview"
            :loading="previewing"
            :disabled="!selectedPeriodId || !selectedPolicyId || previewing"
          >
            <template #icon-left><i class="bx bx-show text-base"></i></template>
            Lihat Cakupan
          </BaseButton>

          <BaseButton
            variant="primary"
            @click="!canGenerate ? null : (showConfirmGenerate = true)"
            :loading="generating"
            :disabled="!canGenerate || !selectedPeriodId || !selectedPolicyId || generating || !preview"
            :class="!canGenerate ? 'opacity-50 cursor-not-allowed' : ''"
          >
            <template #icon-left><i class="bx bx-magic-wand text-base"></i></template>
            Proses Generate Kuota
          </BaseButton>

          <span v-if="!preview && selectedPeriodId && selectedPolicyId" class="text-xs text-(--text-muted)">
            Lihat cakupannya dulu sebelum menyemai.
          </span>
        </div>
      </div>
    </BaseCard>

    <!-- Periode Card -->
    <BaseCard>
      <template #title>Daftar Periode Cuti</template>
      <template #actions>
        <div class="flex items-center gap-2">
          <BaseButton
            variant="secondary"
            size="sm"
            @click="!canEditPeriods ? null : expireCarryForward()"
            :disabled="!canEditPeriods"
            :class="!canEditPeriods ? 'opacity-50 cursor-not-allowed' : ''"
            title="Hanguskan sisa bawaan yang sudah kedaluwarsa"
          >
            <template #icon-left><i class="bx bx-time-five text-base"></i></template>
            Hanguskan Bawaan Kedaluwarsa
          </BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            @click="!canCreatePeriods ? null : openPeriodForm(null)"
            :disabled="!canEditPeriods"
            :class="!canEditPeriods ? 'opacity-50 cursor-not-allowed' : ''"
          >
            <template #icon-left><i class="bx bx-plus text-base"></i></template>
            Tambah Periode
          </BaseButton>
        </div>
      </template>

      <DataTable
        :headers="periodHeaders"
        :items="periods"
        :loading="loadingPeriods"
        emptyText="Belum ada periode cuti. Silakan tambah periode terlebih dahulu."
      >
        <template #item.status="{ value }">
          <Badge :variant="periodBadgeVariant(value)">{{ value }}</Badge>
        </template>
        <template #item.is_carry_forward="{ value }">
          <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Ya' : 'Tidak' }}</Badge>
        </template>
        <template #item.is_generated="{ value }">
          <Badge :variant="value ? 'success' : 'warning'">{{ value ? 'Sudah' : 'Belum' }}</Badge>
        </template>
        <template #item.actions="{ item }">
          <div class="flex items-center gap-1">
            <BaseButton
              v-if="item.status === 'closed'"
              variant="ghost" size="sm"
              @click="!canEditPeriods ? null : runCarryForward(item)"
              :disabled="!canEditPeriods"
              title="Jalankan carry forward manual"
            >
              <template #icon-left><i class="bx bx-right-arrow-alt text-lg text-(--primary)"></i></template>
            </BaseButton>
            <BaseButton
              v-if="item.status !== 'closed'"
              variant="ghost" size="sm"
              @click="!canEditPeriods ? null : confirmClosePeriod(item)"
              :disabled="!canEditPeriods"
              title="Akhiri & tutup periode"
            >
              <template #icon-left><i class="bx bx-lock-alt text-lg text-(--warning)"></i></template>
            </BaseButton>
            <BaseButton
              v-if="item.status !== 'closed'"
              variant="ghost" size="sm"
              @click="!canEditPeriods ? null : openPeriodForm(item)"
              :disabled="!canEditPeriods"
            >
              <template #icon-left>
                <i class="bx bx-edit text-lg" :class="!canEditPeriods ? '' : 'text-(--primary)'"></i>
              </template>
            </BaseButton>
            <BaseButton
              variant="ghost" size="sm"
              @click="!canDeletePeriods ? null : confirmDeletePeriod(item)"
              :disabled="!canDeletePeriods"
            >
              <template #icon-left>
                <i class="bx bx-trash text-lg" :class="!canDeletePeriods ? '' : 'text-(--danger)'"></i>
              </template>
            </BaseButton>
          </div>
        </template>
      </DataTable>
    </BaseCard>

    <!-- Period Form Modal -->
    <BaseModal :show="showPeriodModal" :title="isEditingPeriod ? 'Edit Periode' : 'Tambah Periode'" size="sm" @close="showPeriodModal = false">
      <div class="space-y-4">
        <TextInput v-model="periodForm.name" label="Nama Periode" placeholder="Contoh: Periode 2026-2027" :required="true" :error="periodErrors.name" />
        <div class="grid grid-cols-2 gap-4">
          <TextInput v-model="periodForm.start_date" label="Tanggal Mulai" type="date" :required="true" :error="periodErrors.start_date" />
          <TextInput v-model="periodForm.end_date" label="Tanggal Selesai" type="date" :required="true" :error="periodErrors.end_date" />
        </div>
        <div>
          <label class="block text-xs font-medium text-(--text-muted) mb-1.5">Status</label>
          <select
            v-model="periodForm.status"
            class="w-full px-3 py-2 rounded-md border border-(--border-soft) bg-(--bg-card) text-(--text-main) text-sm h-10"
          >
            <option value="active">Aktif — hanya boleh satu periode aktif</option>
            <option value="recap">Rekap</option>
            <option value="closed">Ditutup</option>
          </select>
          <p class="text-xs text-(--text-muted) mt-1">
            Mengaktifkan periode ini otomatis menutup periode aktif yang lain.
          </p>
        </div>
        <div class="flex items-center gap-2">
          <input id="carryForward" v-model="periodForm.is_carry_forward" type="checkbox" class="rounded border-(--border-soft) text-(--primary) focus:ring-(--primary)" />
          <label for="carryForward" class="text-sm text-(--text-main)">
            Bawa sisa ke periode berikutnya
            <span class="block text-xs text-(--text-muted)">
              Gerbang tingkat periode. Berapa yang boleh dibawa diatur di kebijakan tiap jenis cuti.
            </span>
          </label>
        </div>
      </div>
      <template #footer>
        <BaseButton variant="ghost" @click="showPeriodModal = false">Batal</BaseButton>
        <BaseButton variant="primary" @click="submitPeriod" :loading="submittingPeriod">{{ isEditingPeriod ? 'Simpan' : 'Tambah' }}</BaseButton>
      </template>
    </BaseModal>

    <!-- Confirm Delete Period -->
    <ConfirmDialog
      :show="confirmDelete.show"
      title="Hapus Periode"
      :message="`Hapus periode '${confirmDelete.name}'? Periode yang sudah punya pengajuan atau saldo tidak bisa dihapus — tutup saja periodenya.`"
      variant="danger"
      @confirm="executeDeletePeriod"
      @cancel="confirmDelete.show = false"
    />

    <!-- Confirm Generate -->
    <ConfirmDialog
      :show="showConfirmGenerate"
      title="Generate Kuota Cuti"
      :message="generateConfirmMessage"
      variant="primary"
      @confirm="executeGenerate"
      @cancel="showConfirmGenerate = false"
    />

    <!-- Confirm Close Period -->
    <ConfirmDialog
      :show="confirmClose.show"
      title="Akhiri & Tutup Periode"
      :message="closeMessage"
      variant="danger"
      @confirm="executeClosePeriod"
      @cancel="confirmClose.show = false"
    />
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import BaseCard from '../../../Components/BaseCard.vue'
import BaseButton from '../../../Components/BaseButton.vue'
import BaseModal from '../../../Components/BaseModal.vue'
import Badge from '../../../Components/Badge.vue'
import TextInput from '../../../Components/TextInput.vue'
import SelectInput from '../../../Components/SelectInput.vue'
import ConfirmDialog from '../../../Components/ConfirmDialog.vue'
import DataTable from '../../../Components/Table/DataTable.vue'
import { useApi } from '../../../composables/useApi'
import { useAuth } from '../../../composables/useAuth'
import { useNotification } from '../../../composables/useNotification'
import { usePermission } from '../../../composables/usePermission'
import { useWorkBaseStore } from '../../../Stores/workBase'

const api = useApi()
const auth = useAuth()
const notify = useNotification()
const permission = usePermission()

const canGenerate = computed(() => permission.canCreate('leave_quota'))
const canCreatePeriods = computed(() => permission.canCreate('leave_settings'))
const canEditPeriods = computed(() => permission.canUpdate('leave_settings'))
const canDeletePeriods = computed(() => permission.canDelete('leave_settings'))
const workBase = useWorkBaseStore()

const periods = ref([])
const policies = ref([])
const selectedPeriodId = ref('')
const selectedPolicyId = ref('')
const selectedWorkBaseId = ref('')
const loadingPeriods = ref(false)
const previewing = ref(false)
const generating = ref(false)
const submittingPeriod = ref(false)
const preview = ref(null)

const showPeriodModal = ref(false)
const showConfirmGenerate = ref(false)
const isEditingPeriod = ref(false)

const periodForm = reactive({ id: null, name: '', start_date: '', end_date: '', is_carry_forward: false, status: 'active' })
const periodErrors = ref({})

const confirmDelete = reactive({ show: false, id: null, name: '' })
const confirmClose = reactive({ show: false, id: null, name: '', carryForward: false })

const periodOptions = computed(() => periods.value.map((p) => ({ value: p.id, label: `${p.name} (${p.status})` })))
const policyOptions = computed(() => policies.value
  .filter((p) => p.leave_type?.code === 'CT')
  .map((p) => ({ value: p.id, label: `${p.name} — ${p.leave_type?.name ?? ''}` })))
const workBaseOptions = computed(() => [
  { value: '', label: 'Semua work base' },
  ...workBase.activeItems.map((b) => ({ value: b.id, label: `${b.code} · ${b.name}` })),
])

const selectedPeriodName = computed(() => periods.value.find((x) => x.id === selectedPeriodId.value)?.name ?? '-')

const periodHeaders = [
  { key: 'name', label: 'Nama Periode' },
  { key: 'start_date', label: 'Tgl Mulai' },
  { key: 'end_date', label: 'Tgl Selesai' },
  { key: 'status', label: 'Status' },
  { key: 'is_carry_forward', label: 'Bawa Sisa' },
  { key: 'is_generated', label: 'Generated' },
  { key: 'actions', label: 'Aksi', sortable: false },
]

const closeMessage = computed(() => {
  const p = periods.value.find((x) => x.id === confirmClose.id)
  const carry = p?.is_carry_forward
  return `Tutup periode '${confirmClose.name}'? `
    + (carry
      ? 'Sisa cuti akan dipindahkan ke periode berikutnya sebatas yang diizinkan kebijakan tiap jenis cuti; selebihnya dihanguskan.'
      : 'Karena periode ini tidak membawa sisa, seluruh saldo yang tersisa akan DIHANGUSKAN.')
})

const generateConfirmMessage = computed(() => {
  const total = preview.value?.total ?? 0
  const days = formatDays(preview.value?.days ?? 0)
  const due = preview.value?.anniversary_due ?? 0
  const dueNote = due > 0 ? ` ${due} karyawan yang baru genap masa kerja ikut disemai.` : ''
  return `Semai jatah untuk ${total} karyawan (${days} hari) pada periode '${selectedPeriodName.value}'?${dueNote} Karyawan yang sudah punya jatah akan dilewati.`
})

function formatDays(value) {
  const n = Number(value ?? 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace('.', ',')
}

function resetPreview() {
  preview.value = null
}

// --- API ---
async function fetchPeriods() {
  loadingPeriods.value = true
  try {
    const res = await api.get('/api/v1/leave/periods')
    periods.value = res.data || []
    if (!selectedPeriodId.value && periods.value.length > 0) {
      selectedPeriodId.value = periods.value.find((p) => p.status === 'active')?.id ?? periods.value[0].id
    }
  } catch (err) {
    notify.error('Gagal memuat daftar periode.')
  } finally {
    loadingPeriods.value = false
  }
}

async function fetchPolicies() {
  try {
    const res = await api.get('/api/v1/leave/policies')
    // Spec §2: generate hanya untuk Cuti Tahunan (CT).
    policies.value = (res.data || []).filter((p) => p.leave_type?.code === 'CT')
    if (!selectedPolicyId.value && policies.value.length > 0) {
      selectedPolicyId.value = policies.value[0].id
    }
  } catch (err) {
    notify.error('Gagal memuat kebijakan cuti.')
  }
}

async function loadPreview() {
  previewing.value = true
  try {
    const params = new URLSearchParams({
      leave_period_id: selectedPeriodId.value,
      leave_policy_id: selectedPolicyId.value,
    })
    if (selectedWorkBaseId.value) params.append('work_base_id', selectedWorkBaseId.value)

    const res = await api.get(`/api/v1/leave/accrual/preview?${params.toString()}`)
    preview.value = res.data
  } catch (err) {
    notify.error(err.message || 'Gagal memuat cakupan.')
    preview.value = null
  } finally {
    previewing.value = false
  }
}

// --- Period CRUD ---
function openPeriodForm(item) {
  periodErrors.value = {}
  if (item) {
    isEditingPeriod.value = true
    Object.assign(periodForm, {
      id: item.id,
      name: item.name,
      start_date: item.start_date,
      end_date: item.end_date,
      is_carry_forward: !!item.is_carry_forward,
      status: item.status,
    })
  } else {
    isEditingPeriod.value = false
    Object.assign(periodForm, { id: null, name: '', start_date: '', end_date: '', is_carry_forward: false, status: 'active' })
  }
  showPeriodModal.value = true
}

async function submitPeriod() {
  periodErrors.value = {}
  if (!periodForm.name) periodErrors.value.name = 'Nama periode wajib diisi.'
  if (!periodForm.start_date) periodErrors.value.start_date = 'Tanggal mulai wajib dipilih.'
  if (!periodForm.end_date) periodErrors.value.end_date = 'Tanggal selesai wajib dipilih.'
  if (Object.keys(periodErrors.value).length > 0) return

  submittingPeriod.value = true
  try {
    const payload = {
      name: periodForm.name,
      start_date: periodForm.start_date,
      end_date: periodForm.end_date,
      is_carry_forward: periodForm.is_carry_forward,
      status: periodForm.status,
    }

    if (isEditingPeriod.value) {
      await api.put(`/api/v1/leave/periods/${periodForm.id}`, payload)
      notify.success('Periode diperbarui.')
    } else {
      await api.post('/api/v1/leave/periods', payload)
      notify.success('Periode ditambahkan.')
    }
    showPeriodModal.value = false
    await fetchPeriods()
  } catch (err) {
    notify.error(err.message || 'Gagal menyimpan periode.')
  } finally {
    submittingPeriod.value = false
  }
}

function confirmDeletePeriod(item) {
  confirmDelete.id = item.id
  confirmDelete.name = item.name
  confirmDelete.show = true
}

async function executeDeletePeriod() {
  confirmDelete.show = false
  try {
    await api.destroy(`/api/v1/leave/periods/${confirmDelete.id}`)
    notify.success('Periode dihapus.')
    await fetchPeriods()
  } catch (err) {
    notify.error(err.message || 'Gagal menghapus periode.')
  }
}

async function runCarryForward(item) {
  if (!confirm(`Jalankan carry forward manual untuk periode "${item.name}" ke periode berikutnya?`)) return
  try {
    const res = await api.post('/api/v1/leave/carry-forward/run', { leave_period_id: item.id })
    notify.success(res.message || 'Carry forward selesai.')
    fetchPeriods()
  } catch (err) {
    notify.error(err.message || 'Gagal menjalankan carry forward.')
  }
}

async function expireCarryForward() {
  if (!confirm('Hanguskan sisa bawaan yang sudah melewati tanggal kedaluwarsa?')) return
  try {
    const res = await api.post('/api/v1/leave/carry-forward/expire', {})
    notify.success(res.message || 'Bawaan kedaluwarsa dihanguskan.')
  } catch (err) {
    notify.error(err.message || 'Gagal menghanguskan bawaan kedaluwarsa.')
  }
}

function confirmClosePeriod(item) {
  confirmClose.id = item.id
  confirmClose.name = item.name
  confirmClose.show = true
}

async function executeClosePeriod() {
  const id = confirmClose.id
  confirmClose.show = false
  try {
    const res = await api.post('/api/v1/leave/recap-period', { leave_period_id: id })
    notify.success(res.message || 'Periode ditutup.')
    await fetchPeriods()
    resetPreview()
  } catch (err) {
    notify.error(err.message || 'Gagal menutup periode.')
  }
}

// --- Generate ---
async function executeGenerate() {
  showConfirmGenerate.value = false
  generating.value = true
  try {
    const payload = {
      leave_period_id: selectedPeriodId.value,
      leave_policy_id: selectedPolicyId.value,
    }
    if (selectedWorkBaseId.value) payload.work_base_id = selectedWorkBaseId.value

    const res = await api.post('/api/v1/leave/generate-quota', payload)

    if (res.generated_count === 0) {
      notify.warning(res.message || 'Tidak ada kuota yang disemai.')
    } else {
      notify.success(res.message || 'Kuota cuti tersemai.')
    }

    await fetchPeriods()
    await loadPreview()
  } catch (err) {
    notify.error(err.message || 'Gagal generate kuota cuti.')
  } finally {
    generating.value = false
  }
}

function periodBadgeVariant(status) {
  const map = { active: 'success', recap: 'warning', closed: 'neutral' }
  return map[status] || 'neutral'
}

onMounted(async () => {
  await workBase.fetch()
  await fetchPeriods()
  await fetchPolicies()
})
</script>
