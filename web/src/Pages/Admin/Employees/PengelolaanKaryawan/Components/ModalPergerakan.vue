<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import SearchableSelect from '../../../../../Components/SearchableSelect.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import TextInput from '../../../../../Components/TextInput.vue'

/**
 * Satu modal untuk **enam** aksi pergerakan: Promosi, Demosi, Mutasi, Rotasi,
 * Transfer, Pengangkatan (dokumen 04 E13 — "satu komponen, dua pintu masuk").
 *
 * Yang membedakan keenamnya hanya judul dan bidang mana yang boleh diisi:
 *
 *   - Transfer    → memindahkan **work base** (tempat kerja)
 *   - Mutasi      → memindahkan **bagian/jabatan**
 *   - Promosi / Demosi / Rotasi → bagian & jabatan
 *   - Pengangkatan → **status kepegawaian + jenis kontrak** (HL → kontrak,
 *                    kontrak → tetap); bagian & jabatan boleh ikut, boleh tidak
 *
 * Mutasi dan Transfer sama-sama tersimpan sebagai `change_reason = 'transfer'`
 * (keputusan pemilik produk 5 Okt 2026) — yang membedakan keduanya di riwayat
 * adalah bidang yang berubah, bukan kodenya.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  employee: { type: Object, default: null },
  reason: { type: String, default: '' },
})

const emit = defineEmits(['close', 'success'])

const { get, post } = useApi()
const notification = useNotificationStore()

const TITLES = {
  promotion: 'Promosi Karyawan',
  demotion: 'Demosi Karyawan',
  mutation: 'Mutasi Karyawan',
  rotation: 'Rotasi Karyawan',
  transfer: 'Transfer Karyawan',
  appointment: 'Pengangkatan Karyawan',
}

/** Judul & bidang yang tampil ditentukan oleh tombol yang diklik. */
const title = computed(() => TITLES[props.reason] ?? 'Pergerakan Karyawan')
const isTransfer = computed(() => props.reason === 'transfer')
const isMutation = computed(() => props.reason === 'mutation')
const isAppointment = computed(() => props.reason === 'appointment')
const isDemotion = computed(() => props.reason === 'demotion')
const isContractChange = computed(() => isAppointment.value || isDemotion.value)

/** Kode yang dikirim ke API — Mutasi dan Transfer sama-sama `transfer`. */
const changeReason = computed(() => (isMutation.value || isTransfer.value ? 'transfer' : props.reason))

const workBases = ref([])
const departments = ref([])
const positions = ref([])
const loadingOptions = ref(false)

const submitting = ref(false)
const errors = ref({})

const form = ref(emptyForm())

function emptyForm() {
  const besok = new Date()
  besok.setDate(besok.getDate() + 1)

  return {
    effective_date: besok.toISOString().slice(0, 10),
    work_base_id: '',
    department_id: '',
    position_id: '',
    status_tujuan: '',
    contract_duration_months: '',
    notes: '',
  }
}

/**
 * Titik-titik pengangkatan. HL bukan status tersendiri — ia
 * `employment_status = 'contract'` + `contract_type = 'harian_lepas'` — jadi
 * tujuan dihitung dari **pasangan** keduanya, bukan dari status saja.
 *
 * Tangganya: Harian Lepas → Kontrak → Tetap, satu langkah tiap kali.
 *
 *   Magang / Utusan        → Kontrak (PKWT)
 *   Kontrak + Harian Lepas → Kontrak (PKWT)                        — satu langkah
 *   Kontrak + PKWT         → Tetap (PKWTT)
 *   Kontrak + jenis kosong → Kontrak (PKWT) · Tetap (PKWTT)        — levelnya belum
 *                            terbaca, jadi HR yang memilih (keputusan pemilik produk)
 *   Tetap                  → tidak ada (tombolnya sudah nonaktif di Index.vue)
 */
const TUJUAN_KONTRAK = {
  value: 'contract',
  label: 'Kontrak (PKWT)',
  employment_status: 'contract',
  contract_type: 'pkwt',
}

const TUJUAN_TETAP = {
  value: 'permanent',
  label: 'Tetap (PKWTT)',
  employment_status: 'permanent',
  contract_type: 'pkwtt',
}

const TUJUAN_HARIAN_LEPAS = {
  value: 'harian_lepas',
  label: 'Harian Lepas (HL)',
  employment_status: 'contract',
  contract_type: 'harian_lepas',
}

const statusBerjalan = computed(() => props.employee?.placement?.employment_status ?? null)
const jenisBerjalan = computed(() => props.employee?.placement?.contract_type ?? null)

/** Label status berjalan untuk kalimat bantu — "Harian Lepas", "Kontrak", "Magang". */
const labelBerjalan = computed(() =>
  props.employee?.placement?.contract_type_label
    ?? props.employee?.placement?.employment_status_label
    ?? '—',
)

const targetOptions = computed(() => {
  if (isDemotion.value) {
    // Demosi adalah kebalikan pengangkatan: PKWTT → PKWT, PKWT → HL.
    if (statusBerjalan.value === 'permanent') return [TUJUAN_KONTRAK]
    if (statusBerjalan.value === 'contract' && jenisBerjalan.value !== 'harian_lepas') {
      return [TUJUAN_HARIAN_LEPAS]
    }
    return []
  }
  if (!isAppointment.value || statusBerjalan.value === 'permanent') return []

  // Magang & Utusan belum berstatus kontrak: tujuan satu-satunya adalah kontrak.
  if (statusBerjalan.value !== 'contract') return [TUJUAN_KONTRAK]

  // Harian Lepas naik satu langkah dulu; PKWT hanya punya satu tujuan tersisa.
  if (jenisBerjalan.value === 'harian_lepas') return [TUJUAN_KONTRAK]
  if (jenisBerjalan.value === 'pkwt') return [TUJUAN_TETAP]

  // Jenisnya kosong (warisan impor lama): level sebenarnya belum terbaca, jadi
  // kedua tujuan ditawarkan dan HR yang memutuskan.
  return [TUJUAN_KONTRAK, TUJUAN_TETAP]
})

const targetTerpilih = computed(
  () => targetOptions.value.find((t) => t.value === form.value.status_tujuan)
    ?? targetOptions.value[0]
    ?? null,
)

/**
 * Karyawan tanpa tujuan pengangkatan (sudah Tetap). Hanya bisa terjadi kalau
 * tombolnya ditekan sebelum profilnya selesai dimuat ulang, tetapi modalnya tetap
 * menjelaskan, bukan diam.
 */
const tanpaTujuan = computed(() => isContractChange.value && targetOptions.value.length === 0)

/** Sehari setelah tanggal berakhir kontrak terakhir. */
function dayAfter(dateStr) {
  const [year, month, day] = String(dateStr).split('-').map(Number)
  const next = new Date(Date.UTC(year, month - 1, day + 1))
  return next.toISOString().slice(0, 10)
}

async function loadOptions() {
  loadingOptions.value = true

  try {
    const requests = [get('/api/organization/departments/options')]

    if (isTransfer.value) {
      requests.push(get('/api/organization/work-bases/options'))
    }

    const [departmentsRes, workBasesRes] = await Promise.all(requests)

    departments.value = (departmentsRes.data || []).map((d) => ({ value: d.id, label: d.name }))

    if (workBasesRes) {
      workBases.value = (workBasesRes.data || []).map((w) => ({
        value: w.id,
        label: `${w.code} — ${w.name}`,
      }))
    }

    if (!isTransfer.value) await loadPositions()
  } catch (e) {
    notification.error(e.message || 'Gagal memuat pilihan bagian & jabatan.')
  } finally {
    loadingOptions.value = false
  }
}

async function loadPositions() {
  const params = form.value.department_id ? `?department_id=${form.value.department_id}` : ''
  const res = await get(`/api/organization/positions/options${params}`)

  positions.value = (res.data || []).map((p) => ({ value: p.id, label: p.name }))
}

watch(() => props.show, (open) => {
  if (!open) return

  form.value = emptyForm()
  errors.value = {}
  positions.value = []

  // Pengangkatan/demosi selalu bertujuan ke titik berikutnya — kalau ada dua
  // pilihan (Kontrak/Tetap) yang terpilih adalah yang terdekat.
  form.value.status_tujuan = targetOptions.value[0]?.value ?? ''

  // Kontrak baru mulai sehari setelah kontrak terakhir berakhir.
  const contractEnd = props.employee?.contract?.end_date || props.employee?.latest_contract?.end_date
  if (isContractChange.value && contractEnd) {
    form.value.effective_date = dayAfter(contractEnd)
  }

  loadOptions()
})

// Berganti bagian berarti daftar jabatannya ikut berganti.
watch(() => form.value.department_id, (value, previous) => {
  if (value === previous) return

  form.value.position_id = ''
  if (!isTransfer.value) loadPositions()
})

async function submit() {
  errors.value = {}
  submitting.value = true

  try {
    const payload = {
      change_reason: changeReason.value,
      effective_date: form.value.effective_date,
      notes: form.value.notes || null,
    }

    if (isTransfer.value) {
      payload.work_base_id = form.value.work_base_id || null
    } else {
      payload.department_id = form.value.department_id || null
      payload.position_id = form.value.position_id || null

      // Pengangkatan **wajib** mengirim pasangan status + jenis kontrak: kalau
      // hanya salah satu yang datang, sisanya akan diwarisi periode lama dan
      // melahirkan kombinasi mustahil (mis. Tetap + Harian Lepas). Server menolak
      // pasangan setengah lewat `required_if`, jadi jangan pernah mengirim separuh.
      if (isContractChange.value) {
        payload.employment_status = targetTerpilih.value?.employment_status ?? null
        payload.contract_type = targetTerpilih.value?.contract_type ?? null
        if (targetTerpilih.value?.contract_type === 'pkwt') {
          payload.contract_duration_months = Number(form.value.contract_duration_months) || null
        }
      }
    }

    const res = await post(`/api/v1/employees/${props.employee.id}/movements`, payload)

    notification.success(res.message || 'Pergerakan karyawan berhasil dicatat.')
    emit('success', res.data)
  } catch (e) {
    if (e.response?.data?.errors) {
      errors.value = e.response.data.errors
    } else {
      notification.error(e.message || 'Gagal menyimpan pergerakan.')
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <BaseModal :show="show" :title="title" size="lg" :closeable="!submitting" @close="emit('close')">
    <div v-if="employee" class="space-y-4">
      <p class="text-sm text-(--text-muted)">
        Karyawan: <span class="text-(--text-main) font-medium">{{ employee.name }}</span>
        <span v-if="employee.employee_code"> · {{ employee.employee_code }}</span>
      </p>

      <TextInput
        v-model="form.effective_date"
        type="date"
        label="Tanggal Berlaku"
        :error="errors.effective_date?.[0]"
        helper="Periode kerja yang berjalan ditutup sehari sebelumnya, dan masa kerja diteruskan."
        required
      />

      <!-- ── Pengangkatan / Demosi: bentuk hubungan kerja berubah ─────── -->
      <template v-if="isContractChange">
        <div
          v-if="tanpaTujuan"
          class="p-3 rounded-md bg-(--warning)/10 border border-(--warning)/20 text-sm text-(--text-muted)"
        >
          <i class="bx bx-info-circle mr-1"></i>
          Tidak ada tujuan {{ isDemotion ? 'demosi' : 'pengangkatan' }} yang tersedia untuk
          status <span class="text-(--text-main) font-medium">{{ labelBerjalan }}</span>.
        </div>

        <SelectInput
          v-else
          v-model="form.status_tujuan"
          label="Status Tujuan"
          :options="targetOptions"
          :disabled="submitting"
          :error="errors.employment_status?.[0] || errors.contract_type?.[0]"
          :helper="`${labelBerjalan} → ${targetTerpilih?.label ?? '—'} · masa kerja diteruskan, tidak dihitung ulang.`"
          required
        />

        <TextInput
          v-if="targetTerpilih?.contract_type === 'pkwt'"
          v-model="form.contract_duration_months"
          type="number"
          min="1"
          label="Durasi Kontrak (bulan)"
          :error="errors.contract_duration_months?.[0]"
          helper="Tanggal berakhir dihitung sistem: tanggal mulai + durasi, tanggal yang sama."
          required
        />

        <p class="text-xs text-(--text-muted)">
          <i class="bx bx-info-circle mr-1"></i>
          Kontrak yang sedang berlaku otomatis ditutup sehari sebelum tanggal berlaku.
          Kontrak baru dibuat otomatis dengan nomor dari sistem; tanggal berakhir =
          tanggal mulai + durasi.
        </p>
      </template>

      <SearchableSelect
        v-if="isTransfer"
        v-model="form.work_base_id"
        label="Base Kerja Tujuan"
        :options="workBases"
        :disabled="loadingOptions || submitting"
        :error="errors.work_base_id?.[0]"
        helper="Karyawan pindah tempat kerja; bagian dan jabatannya tidak berubah."
        placeholder="Cari base kerja…"
      />

      <template v-else>
        <SearchableSelect
          v-model="form.department_id"
          label="Bagian"
          :options="departments"
          :disabled="loadingOptions || submitting"
          :error="errors.department_id?.[0]"
          :helper="isAppointment ? 'Biarkan kosong bila pengangkatan tidak mengubah bagian.' : undefined"
          :placeholder="isAppointment ? 'Tidak berubah' : 'Cari bagian…'"
        />

        <SearchableSelect
          v-model="form.position_id"
          label="Jabatan"
          :options="positions"
          :disabled="loadingOptions || submitting"
          :error="errors.position_id?.[0]"
          :helper="isAppointment ? 'Biarkan kosong bila pengangkatan tidak mengubah jabatan.' : undefined"
          :placeholder="isAppointment ? 'Tidak berubah' : 'Cari jabatan…'"
        />
      </template>

      <div class="ui-field">
        <label class="ui-label">Catatan</label>
        <textarea
          v-model="form.notes"
          rows="3"
          class="ui-textarea"
          placeholder="Nomor surat, pertimbangan, atau keterangan lain (opsional)"
        ></textarea>
        <p v-if="errors.notes" class="ui-error">{{ errors.notes[0] }}</p>
      </div>

      <p v-if="errors.employee" class="ui-error">{{ errors.employee[0] }}</p>
      <p v-if="errors.work_base_id && !isTransfer" class="ui-error">{{ errors.work_base_id[0] }}</p>
    </div>

    <template #footer>
      <BaseButton variant="secondary" :disabled="submitting" @click="emit('close')">Batal</BaseButton>
      <BaseButton
        variant="primary"
        :loading="submitting"
        :disabled="tanpaTujuan"
        @click="submit"
      >Simpan</BaseButton>
    </template>
  </BaseModal>
</template>
