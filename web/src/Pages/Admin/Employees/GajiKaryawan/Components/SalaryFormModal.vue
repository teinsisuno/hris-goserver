<script setup>
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import BaseModal from '../../../../../Components/BaseModal.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import TextInput from '../../../../../Components/TextInput.vue'
import SelectInput from '../../../../../Components/SelectInput.vue'
import SearchableSelect from '../../../../../Components/SearchableSelect.vue'
import { useCurrency } from '../../../../../composables/useCurrency'

/**
 * Form satu record gaji — dipakai untuk menambah dan mengubah.
 *
 * Dua hal yang menentukan bentuk form ini:
 *
 *   1. **Kolom yang tampil adalah komponen `konektor` yang aktif di katalog**,
 *      bukan delapan kolom tabel. Jadi namanya bisa diatur HR ("Tunjangan
 *      Skill") tanpa mengubah nama kolom di database.
 *   2. **Sel kosong berarti "warisi record sebelumnya"**, bukan nol. Nol yang
 *      disengaja tetap bisa diisi dan berbeda artinya.
 *
 * Peringatan "belum menjadi hak" muncul untuk kolom yang komponennya belum
 * dicentang di Pengelolaan Gaji: nilai seperti itu **tidak ikut dihitung** oleh
 * resolver. Form ini menanyakan sendiri hak karyawan pada periode yang memuat
 * tanggal efektif, karena hanya pemilik halaman itu yang tahu periode mana yang
 * dimaksud.
 */
const props = defineProps({
  show: { type: Boolean, default: false },
  // `null` = tambah; berisi record = ubah.
  record: { type: Object, default: null },
  // Karyawan yang sedang dibuka (halaman Detail). Kosong = pilih dulu di form.
  employee: { type: Object, default: null },
  columns: { type: Array, default: () => [] },
  changeTypes: { type: Array, default: () => [] },
  // Work base yang sedang dibuka di halaman induk. Pilihan karyawan mengikutinya,
  // supaya form tidak menawarkan orang di luar daftar yang sedang dilihat HR.
  workBaseId: { type: [Number, String], default: null },
  // Record yang berlaku sebelum tanggal ini — sumber nilai warisan.
  previous: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  errors: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['close', 'submit'])

const api = useApi()
const { format: formatRupiah } = useCurrency()

const employeeId = ref('')
const form = ref(emptyForm())

const employees = ref([])
/** Work base yang melahirkan `employees` — dipakai untuk tahu daftarnya basi. */
const employeesWorkBase = ref(undefined)
const entitled = ref([])
const periodName = ref('')
/** `false` = hak sudah diketahui; `null` = belum/tidak diketahui. */
const entitlementsKnown = ref(false)

function emptyForm() {
  return {
    effective_date: '',
    end_date: '',
    change_type: 'initial',
    letter_number: '',
    reason: '',
    values: {},
  }
}

watch(
  () => props.show,
  async (show) => {
    if (!show) return

    employeeId.value = props.employee?.id ?? props.record?.employee_id ?? ''

    form.value = {
      effective_date: props.record?.effective_date ?? '',
      end_date: props.record?.end_date ?? '',
      change_type: props.record?.change_type ?? 'initial',
      letter_number: props.record?.letter_number ?? '',
      reason: props.record?.reason ?? '',
      values: Object.fromEntries(
        props.columns.map((column) => [column.slot, props.record?.nilai?.[column.slot] ?? ''])
      ),
    }

    // Dimuat kalau belum pernah, atau kalau work base di halaman induk berganti —
    // daftar lama tidak boleh dipakai untuk buku yang lain.
    const stale = employeesWorkBase.value !== (props.workBaseId ?? null)

    if (!props.employee && (stale || !employees.value.length)) {
      await loadEmployees()
    }

    await loadEntitlements()
  },
  { immediate: true }
)

// Hak bergantung pada karyawan DAN tanggal efektifnya.
watch([employeeId, () => form.value.effective_date], () => {
  if (props.show) loadEntitlements()
})

async function loadEmployees() {
  try {
    const params = new URLSearchParams()
    if (props.workBaseId) params.set('work_base_id', props.workBaseId)

    const response = await api.get(`/api/v1/employees/salary-records/employees?${params}`)
    employees.value = response.data || []
    // Dicatat supaya daftar tidak dipakai ulang untuk work base yang berbeda.
    employeesWorkBase.value = props.workBaseId ?? null
  } catch {
    employees.value = []
    employeesWorkBase.value = props.workBaseId ?? null
  }
}

async function loadEntitlements() {
  entitled.value = []
  entitlementsKnown.value = false

  if (!employeeId.value || !form.value.effective_date) {
    periodName.value = ''
    return
  }

  try {
    const response = await api.get(
      `/api/v1/employees/salary-records/entitlements?employee_id=${employeeId.value}`
        + `&effective_date=${form.value.effective_date}`
    )

    entitled.value = response.data?.entitled || []
    periodName.value = response.data?.period?.name || ''
    entitlementsKnown.value = true
  } catch {
    // Tidak diketahui: lebih baik diam daripada menuduh kolomnya belum berhak.
    entitlementsKnown.value = false
  }
}

const employeeOptions = computed(() =>
  employees.value.map((item) => ({
    value: item.id,
    label: `${item.name}${item.nip ? ` — ${item.nip}` : ''}`,
  }))
)

const title = computed(() => (props.record ? 'Ubah Gaji' : 'Tambah Gaji'))

/** `true` berhak, `false` belum, `null` belum bisa dipastikan. */
function entitlementOf(column) {
  if (!entitlementsKnown.value) return null

  return entitled.value.includes(column.component_id)
}

/** Nilai warisan dari record sebelumnya, ditampilkan sebagai placeholder. */
function inheritedPlaceholder(column) {
  const value = props.previous?.nilai?.[column.slot]

  return value
    ? `Kosong = ikut ${formatRupiah(value)}`
    : 'Kosong = ikut record sebelumnya'
}

function submit() {
  const values = {}

  for (const column of props.columns) {
    const raw = form.value.values[column.slot]

    // Kosong berarti "warisi", dan itu dikirim sebagai null.
    values[column.slot] = raw === '' || raw === null || raw === undefined ? null : Number(raw)
  }

  emit('submit', {
    employee_id: employeeId.value || undefined,
    effective_date: form.value.effective_date,
    end_date: form.value.end_date || null,
    change_type: form.value.change_type || null,
    letter_number: form.value.letter_number || null,
    reason: form.value.reason || null,
    ...values,
  })
}
</script>

<template>
  <BaseModal :show="show" :title="title" size="lg" @close="emit('close')">
    <div class="space-y-4">
      <div v-if="!employee" class="ui-field">
        <label class="ui-label ui-label-required">Karyawan</label>
        <SearchableSelect
          v-model="employeeId"
          :options="employeeOptions"
          placeholder="Cari nama atau NIP…"
          :error="errors.employee_id?.[0]"
        />
      </div>

      <p v-else class="text-sm text-(--text-muted)">
        Karyawan: <strong class="text-(--text-main)">{{ employee.name }}</strong>
        <template v-if="employee.nip"> · {{ employee.nip }}</template>
      </p>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <TextInput
          v-model="form.effective_date"
          type="date"
          label="Tanggal Efektif"
          required
          :error="errors.effective_date?.[0]"
          helper="Berlaku mulai tanggal ini; gaji selalu berlaku di awal periode."
        />
        <TextInput
          v-model="form.end_date"
          type="date"
          label="Tanggal Akhir"
          :error="errors.end_date?.[0]"
          helper="Opsional — kosong berarti tidak ada batasnya."
        />
        <SelectInput
          v-model="form.change_type"
          label="Jenis Perubahan"
          :options="changeTypes"
          :error="errors.change_type?.[0]"
        />
        <TextInput
          v-model="form.letter_number"
          label="Nomor Surat"
          :error="errors.letter_number?.[0]"
          helper="Opsional."
        />
      </div>

      <TextInput
        v-model="form.reason"
        label="Alasan"
        :error="errors.reason?.[0]"
        helper="Opsional."
      />

      <div class="border-t border-(--border-soft) pt-4">
        <h3 class="text-sm font-semibold text-(--text-main) mb-1">Nilai Komponen</h3>
        <p class="text-xs text-(--text-muted) mb-3">
          Kosongkan kolom yang tidak berubah — nilainya diwarisi dari record sebelumnya, jadi tiap
          record tetap satu versi utuh.
          <template v-if="periodName">
            Hak komponen mengikuti periode <strong>{{ periodName }}</strong>.
          </template>
        </p>

        <div v-if="columns.length" class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div v-for="column in columns" :key="column.component_id" class="ui-field">
            <label class="ui-label">{{ column.name }}</label>
            <input
              v-model="form.values[column.slot]"
              type="number"
              min="0"
              step="1"
              class="ui-input text-right"
              :placeholder="inheritedPlaceholder(column)"
            />
            <p v-if="entitlementOf(column) === false" class="ui-help text-(--warning)">
              Belum menjadi hak karyawan{{ periodName ? ` di periode ${periodName}` : '' }} —
              nilainya tidak ikut dihitung sampai centangnya dinyalakan di
              <strong>Pengelolaan Gaji</strong>.
            </p>
            <p v-else-if="errors[column.slot]" class="ui-error">
              {{ errors[column.slot]?.[0] }}
            </p>
          </div>
        </div>

        <p v-else class="text-sm text-(--text-muted)">
          Belum ada komponen <strong class="text-(--text-main)">konektor</strong> yang aktif di
          katalog. Nilai per karyawan hanya bisa disimpan untuk komponen bertemplate itu —
          tambahkan dulu di halaman <strong class="text-(--text-main)">Komponen Gaji</strong>.
        </p>
      </div>
    </div>

    <template #footer>
      <BaseButton variant="ghost" @click="emit('close')">Batal</BaseButton>
      <BaseButton variant="primary" :loading="saving" @click="submit">Simpan</BaseButton>
    </template>
  </BaseModal>
</template>
