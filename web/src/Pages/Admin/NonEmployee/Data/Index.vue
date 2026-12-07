<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotification } from '../../../../composables/useNotification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import Badge from '../../../../Components/Badge.vue'
import DataTable from '../../../../Components/Table/DataTable.vue'
import TextInput from '../../../../Components/TextInput.vue'
import SelectInput from '../../../../Components/SelectInput.vue'

/**
 * Halaman **Data Non Karyawan** — master penerima penghasilan yang bukan
 * karyawan: freelance/tenaga ahli, intern/magang, dan komisaris.
 *
 * Modul ini berdiri sendiri: tidak menyentuh data karyawan, absensi, atau
 * payroll. Yang disimpan hanya identitas pajak (NIK/NPWP/PTKP), kategori,
 * buku, dan informasi bayar.
 */
const api = useApi()
const route = useRoute()
const notification = useNotification()
const permission = usePermissionStore()
const workBase = useWorkBaseStore()

const ready = ref(false)
const loading = ref(false)
const saving = ref(false)
const removing = ref(false)

const rows = ref([])
const stats = ref({ total: 0, aktif: 0, nonaktif: 0 })
const search = ref('')
const category = ref('')
const activeFilter = ref('')

const showForm = ref(false)
const showOptional = ref(false)
const editing = ref(null)
const errors = ref({})
const warnings = ref([])
const form = ref(emptyForm())

const canCreate = computed(() => permission.canCreate('non_employees'))
const canUpdate = computed(() => permission.canUpdate('non_employees'))
const canDelete = computed(() => permission.canDelete('non_employees'))
const showUnassigned = ref(false)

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

const categoryOptions = [
  { value: '', label: 'Semua kategori' },
  { value: 'freelance', label: 'Freelance / Tenaga Ahli' },
  { value: 'intern', label: 'Intern / Magang' },
  { value: 'komisaris', label: 'Komisaris' },
]

const statusOptions = [
  { value: '', label: 'Semua status' },
  { value: '1', label: 'Aktif' },
  { value: '0', label: 'Nonaktif' },
]

const methodOptions = computed(() => {
  switch (form.value.category) {
    case 'intern':
      return [
        { value: 'ter_bulanan', label: 'TER Bulanan — uang saku bulanan' },
        { value: 'ter_harian', label: 'TER Harian — dibayar per hari' },
        { value: 'bebas', label: 'Bebas pajak — tunjangan belajar/transport' },
      ]
    case 'komisaris':
      return [{ value: 'ter_bulanan', label: 'TER Bulanan — honor tidak teratur' }]
    default:
      return [{ value: 'bukan_pegawai', label: 'Bukan Pegawai — 50% bruto × Pasal 17' }]
  }
})

const ptkpOptions = ['TK/0', 'TK/1', 'TK/2', 'TK/3', 'K/0', 'K/1', 'K/2', 'K/3'].map((value) => ({
  value,
  label: value,
}))

const genderOptions = [
  { value: '', label: '—' },
  { value: 'L', label: 'Laki-laki' },
  { value: 'P', label: 'Perempuan' },
]

const workBaseOptions = computed(() => [
  { value: '', label: '—' },
  ...workBase.activeItems.map((item) => ({ value: String(item.id), label: `${item.code} · ${item.name}` })),
])

const headers = [
  { key: 'code', label: 'Kode', width: '96px' },
  { key: 'name', label: 'Nama', width: '220px' },
  { key: 'category_label', label: 'Kategori', width: '170px' },
  { key: 'nik', label: 'NIK / NPWP', width: '200px' },
  { key: 'ptkp_status', label: 'PTKP', width: '80px', align: 'center' },
  { key: 'calc_method_label', label: 'Metode', width: '210px' },
  { key: 'is_active', label: 'Status', width: '96px', align: 'center' },
  { key: 'actions', label: 'Aksi', sortable: false, align: 'right', width: '96px' },
]

const statCards = computed(() => [
  { label: 'Total penerima', value: stats.value.total ?? 0, icon: 'bx bx-group', tone: 'text-(--primary)' },
  { label: 'Aktif', value: stats.value.aktif ?? 0, icon: 'bx bx-check-circle', tone: 'text-(--success)' },
  { label: 'Nonaktif', value: stats.value.nonaktif ?? 0, icon: 'bx bx-pause-circle', tone: 'text-(--text-muted)' },
])

function emptyForm() {
  return {
    name: '',
    category: 'freelance',
    calc_method: 'bukan_pegawai',
    nik: '',
    npwp: '',
    has_npwp: false,
    ptkp_status: 'TK/0',
    gender: '',
    work_base_id: '',
    position_title: '',
    contract_start: '',
    contract_end: '',
    bank_name: '',
    bank_account_number: '',
    bank_account_name: '',
    email: '',
    phone: '',
    address: '',
    is_active: true,
    notes: '',
  }
}

function methodLabel(value) {
  if (value === 'bukan_pegawai') return 'primary'
  if (value === 'ter_bulanan') return 'warning'
  if (value === 'ter_harian') return 'info'
  return 'neutral'
}

function categoryVariant(value) {
  if (value === 'freelance') return 'info'
  if (value === 'intern') return 'primary'
  return 'warning'
}

function applyErrors(error) {
  const fields = error?.response?.data?.errors
  warnings.value = []
  if (fields && typeof fields === 'object') {
    const mapped = {}
    Object.keys(fields).forEach((key) => {
      mapped[key] = Array.isArray(fields[key]) ? fields[key][0] : String(fields[key])
    })
    errors.value = mapped
  } else {
    errors.value = {}
  }
  notification.error(error.message || 'Gagal menyimpan data.')
}

async function load() {
  if (!showUnassigned.value && !activeWorkBase.value?.id) return
  loading.value = true
  try {
    const params = new URLSearchParams({
      work_base_id: showUnassigned.value ? '0' : String(activeWorkBase.value.id),
    })
    if (search.value.trim()) params.set('search', search.value.trim())
    if (category.value) params.set('category', category.value)
    if (activeFilter.value) params.set('is_active', activeFilter.value)

    const response = await api.get(`/api/v1/non-employees?${params.toString()}`)
    rows.value = response.data ?? []
    stats.value = response.stats ?? { total: 0, aktif: 0, nonaktif: 0 }
  } catch (error) {
    notification.error(error.message || 'Gagal memuat data non karyawan.')
  } finally {
    loading.value = false
  }
}

function toggleUnassigned() {
  showUnassigned.value = !showUnassigned.value
  load()
}

function openCreate() {
  editing.value = null
  errors.value = {}
  warnings.value = []
  showOptional.value = false
  form.value = emptyForm()
  form.value.work_base_id = activeWorkBase.value?.id ? String(activeWorkBase.value.id) : ''
  showForm.value = true
}

async function openEdit(row) {
  errors.value = {}
  warnings.value = []
  editing.value = row
  try {
    const response = await api.get(`/api/v1/non-employees/${row.id}`)
    const data = response.data ?? {}
    form.value = {
      ...emptyForm(),
      ...{
        name: data.name ?? '',
        category: data.category ?? 'freelance',
        calc_method: data.calc_method ?? 'bukan_pegawai',
        nik: data.nik ?? '',
        npwp: data.npwp ?? '',
        has_npwp: !!data.has_npwp,
        ptkp_status: data.ptkp_status ?? 'TK/0',
        gender: data.gender ?? '',
        work_base_id: data.work_base_id ? String(data.work_base_id) : '',
        position_title: data.position_title ?? '',
        contract_start: data.contract_start ?? '',
        contract_end: data.contract_end ?? '',
        bank_name: data.bank_name ?? '',
        bank_account_number: data.bank_account_number ?? '',
        bank_account_name: data.bank_account_name ?? '',
        email: data.email ?? '',
        phone: data.phone ?? '',
        address: data.address ?? '',
        is_active: !!data.is_active,
        notes: data.notes ?? '',
      },
    }
    showOptional.value = Boolean(
      form.value.contract_start ||
        form.value.contract_end ||
        form.value.bank_name ||
        form.value.bank_account_number ||
        form.value.email ||
        form.value.phone ||
        form.value.address ||
        form.value.notes
    )
    showForm.value = true
  } catch (error) {
    notification.error(error.message || 'Gagal memuat detail non karyawan.')
  }
}

function payload() {
  const value = form.value
  return {
    name: value.name,
    category: value.category,
    calc_method: value.calc_method,
    nik: value.nik || '',
    npwp: value.npwp || '',
    has_npwp: !!value.has_npwp,
    ptkp_status: value.ptkp_status || '',
    gender: value.gender || '',
    work_base_id: value.work_base_id ? Number(value.work_base_id) : null,
    position_title: value.position_title || '',
    contract_start: value.contract_start || '',
    contract_end: value.contract_end || '',
    bank_name: value.bank_name || '',
    bank_account_number: value.bank_account_number || '',
    bank_account_name: value.bank_account_name || '',
    email: value.email || '',
    phone: value.phone || '',
    address: value.address || '',
    is_active: !!value.is_active,
    notes: value.notes || '',
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  errors.value = {}
  try {
    const body = payload()
    const response = editing.value
      ? await api.put(`/api/v1/non-employees/${editing.value.id}`, body)
      : await api.post('/api/v1/non-employees', body)

    warnings.value = response.warnings ?? []
    notification.success(response.message ?? 'Data disimpan.')
    showForm.value = false
    await load()
  } catch (error) {
    applyErrors(error)
  } finally {
    saving.value = false
  }
}

async function destroy(row) {
  if (!canDelete.value || removing.value) return
  if (!confirm(`Hapus non karyawan ${row.name}?`)) return
  removing.value = true
  try {
    const response = await api.destroy(`/api/v1/non-employees/${row.id}`)
    notification.success(response.message ?? 'Non karyawan dihapus.')
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal menghapus non karyawan.')
  } finally {
    removing.value = false
  }
}

watch(
  () => form.value.category,
  () => {
    const allowed = methodOptions.value.map((option) => option.value)
    if (!allowed.includes(form.value.calc_method)) {
      form.value.calc_method = allowed[0] ?? ''
    }
  }
)

let searchTimeout = null
watch(search, () => {
  clearTimeout(searchTimeout)
  searchTimeout = setTimeout(load, 400)
})

watch([category, activeFilter, () => activeWorkBase.value?.id], () => {
  showUnassigned.value = false
  load()
})

onMounted(async () => {
  await workBase.fetch()
  ready.value = true
  await load()
})
</script>

<template>
  <div class="ui-page">
    <PageTabs :tabs="tabs" query="tab" variant="strip" />

    <div class="ui-page-head">
      <div>
        <h1 class="ui-page-title">Data Non Karyawan</h1>
        <p class="ui-page-sub">
          Freelance, intern, dan komisaris — penerima penghasilan yang bukan karyawan
          <template v-if="showUnassigned"> · Belum ditugaskan ke work base</template>
          <template v-else-if="activeWorkBase"> · {{ activeWorkBase.code }} — {{ activeWorkBase.name }}</template>
        </p>
      </div>

      <div class="ui-toolbar">
        <BaseButton variant="ghost" :disabled="loading" @click="load">
          <template #icon-left><i class="bx bx-refresh text-lg"></i></template>
          Muat ulang
        </BaseButton>
        <BaseButton variant="secondary" :disabled="loading" @click="toggleUnassigned">
          <template #icon-left><i class="bx bx-filter text-lg"></i></template>
          {{ showUnassigned ? 'Kembali ke buku aktif' : 'Belum ditugaskan' }}
        </BaseButton>
        <BaseButton v-if="canCreate" variant="primary" @click="openCreate">
          <template #icon-left><i class="bx bx-plus text-lg"></i></template>
          Tambah Non Karyawan
        </BaseButton>
      </div>
    </div>

    <div class="grid grid-cols-2 gap-2 md:grid-cols-3">
      <div v-for="card in statCards" :key="card.label" class="ui-card flex items-center gap-3">
        <i :class="[card.icon, card.tone, 'text-xl']"></i>
        <div>
          <div :class="['text-base font-semibold', card.tone]">{{ card.value }}</div>
          <div class="text-xs text-(--text-muted)">{{ card.label }}</div>
        </div>
      </div>
    </div>

    <div
      v-if="warnings.length"
      class="ui-card border-(--warning)/40 bg-(--warning)/5"
    >
      <div class="flex items-start gap-2 text-sm">
        <i class="bx bx-error-circle text-(--warning) text-lg mt-0.5"></i>
        <div>
          <p class="font-medium text-(--text-main)">Perlu diperiksa</p>
          <ul class="mt-1 space-y-0.5 text-xs text-(--text-muted)">
            <li v-for="warning in warnings" :key="warning">• {{ warning }}</li>
          </ul>
        </div>
      </div>
    </div>

    <BaseCard padding="p-0">
      <div class="flex flex-wrap items-end gap-3 p-3 border-b border-(--border-soft)">
        <div class="min-w-[220px] flex-1">
          <label class="block text-xs font-medium text-(--text-muted) mb-1">Cari</label>
          <input v-model="search" type="search" class="ui-input w-full" placeholder="Nama, kode, NIK, atau NPWP…" />
        </div>
        <SelectInput v-model="category" label="Kategori" class="w-52" :options="categoryOptions" />
        <SelectInput v-model="activeFilter" label="Status" class="w-40" :options="statusOptions" />
      </div>

      <div class="p-3">
        <DataTable
          :headers="headers"
          :items="rows"
          :loading="loading"
          empty-text="Belum ada non karyawan di buku ini"
        >
          <template #item.code="{ value }">
            <span class="font-mono text-xs">{{ value }}</span>
          </template>

          <template #item.name="{ item }">
            <div class="font-medium text-(--text-main)">{{ item.name }}</div>
            <div v-if="item.position_title" class="text-xs text-(--text-muted)">{{ item.position_title }}</div>
          </template>

          <template #item.category_label="{ item }">
            <Badge :variant="categoryVariant(item.category)">{{ item.category_label }}</Badge>
          </template>

          <template #item.nik="{ item }">
            <div class="text-xs">
              <span v-if="item.nik">NIK {{ item.nik }}</span>
              <span v-else class="text-(--text-soft) italic">NIK belum ada</span>
            </div>
            <div class="text-xs">
              <span v-if="item.npwp">NPWP {{ item.npwp }}</span>
              <span v-else-if="item.has_npwp" class="text-(--danger)">NPWP kosong</span>
              <span v-else class="text-(--text-soft)">tanpa NPWP</span>
            </div>
          </template>

          <template #item.ptkp_status="{ value }">
            <span class="px-1.5 py-0.5 rounded bg-(--bg-elevated) font-mono text-[11px]">{{ value || 'TK/0' }}</span>
          </template>

          <template #item.calc_method_label="{ item }">
            <Badge :variant="methodLabel(item.calc_method)">{{ item.calc_method_label }}</Badge>
          </template>

          <template #item.is_active="{ value }">
            <Badge :variant="value ? 'success' : 'neutral'">{{ value ? 'Aktif' : 'Nonaktif' }}</Badge>
          </template>

          <template #item.actions="{ item }">
            <div class="flex items-center justify-end gap-1">
              <button
                v-if="canUpdate"
                class="ui-row-action ui-row-action-primary"
                title="Ubah"
                @click="openEdit(item)"
              >
                <i class="bx bx-pencil text-lg"></i>
              </button>
              <button
                v-if="canDelete"
                class="ui-row-action ui-row-action-danger"
                title="Hapus"
                @click="destroy(item)"
              >
                <i class="bx bx-trash text-lg"></i>
              </button>
            </div>
          </template>
        </DataTable>
      </div>
    </BaseCard>

    <BaseModal
      :show="showForm"
      :title="editing ? 'Ubah Non Karyawan' : 'Tambah Non Karyawan'"
      size="lg"
      @close="showForm = false"
    >
      <div class="space-y-4">
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <TextInput v-model="form.name" label="Nama" required :error="errors.name" placeholder="Nama lengkap" />
          <SelectInput v-model="form.category" label="Kategori" required :options="[
            { value: 'freelance', label: 'Freelance / Tenaga Ahli' },
            { value: 'intern', label: 'Intern / Magang' },
            { value: 'komisaris', label: 'Komisaris' },
          ]" :error="errors.category" />
          <SelectInput
            v-model="form.calc_method"
            label="Metode PPh"
            required
            :options="methodOptions"
            :error="errors.calc_method"
            helper="Menentukan rumus PPh 21 yang dipakai modul ini."
          />
          <SelectInput v-model="form.ptkp_status" label="Status PTKP" :options="ptkpOptions" :error="errors.ptkp_status" />
          <TextInput v-model="form.nik" label="NIK" :error="errors.nik" placeholder="16 digit" />
          <TextInput v-model="form.npwp" label="NPWP" :error="errors.npwp" placeholder="15/16 digit" />
          <SelectInput v-model="form.gender" label="Jenis kelamin" :options="genderOptions" :error="errors.gender" />
          <SelectInput
            v-model="form.work_base_id"
            label="Buku (work base)"
            :options="workBaseOptions"
            :error="errors.work_base_id"
          />
          <TextInput
            v-model="form.position_title"
            label="Jabatan / posisi"
            :error="errors.position_title"
            placeholder="Konsultan pajak, Komisaris Independen, …"
          />
          <div class="flex items-end">
            <label class="flex items-center gap-2 text-sm text-(--text-main)">
              <input v-model="form.has_npwp" type="checkbox" class="ui-checkbox" />
              Memiliki NPWP
            </label>
          </div>
          <div class="flex items-end">
            <label class="flex items-center gap-2 text-sm text-(--text-main)">
              <input v-model="form.is_active" type="checkbox" class="ui-checkbox" />
              Aktif — tampil di pilihan pencatatan penghasilan
            </label>
          </div>
        </div>

        <div class="border-t border-(--border-soft) pt-3">
          <button
            type="button"
            class="flex w-full items-center justify-between text-left text-sm text-(--text-main)"
            @click="showOptional = !showOptional"
          >
            <span class="font-medium">Data opsional — kontrak, bank, kontak</span>
            <i :class="['bx text-lg text-(--text-muted)', showOptional ? 'bx-chevron-up' : 'bx-chevron-down']"></i>
          </button>

          <div v-show="showOptional" class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
            <TextInput v-model="form.contract_start" type="date" label="Kontrak mulai" :error="errors.contract_start" />
            <TextInput v-model="form.contract_end" type="date" label="Kontrak selesai" :error="errors.contract_end" />
            <TextInput v-model="form.bank_name" label="Bank" :error="errors.bank_name" />
            <TextInput v-model="form.bank_account_number" label="Nomor rekening" :error="errors.bank_account_number" />
            <TextInput v-model="form.bank_account_name" label="Nama pemilik rekening" :error="errors.bank_account_name" />
            <TextInput v-model="form.email" type="email" label="Email" :error="errors.email" />
            <TextInput v-model="form.phone" label="Telepon" :error="errors.phone" />
            <div class="md:col-span-2">
              <label class="ui-label">Alamat</label>
              <textarea v-model="form.address" class="ui-textarea w-full" rows="2"></textarea>
            </div>
            <div class="md:col-span-2">
              <label class="ui-label">Catatan</label>
              <textarea v-model="form.notes" class="ui-textarea w-full" rows="2"></textarea>
            </div>
          </div>
        </div>

        <div
          v-if="warnings.length"
          class="rounded-md border border-(--warning)/40 bg-(--warning)/5 p-3 text-xs text-(--text-main)"
        >
          <ul class="space-y-1">
            <li v-for="warning in warnings" :key="warning">• {{ warning }}</li>
          </ul>
        </div>
      </div>

      <template #footer>
        <BaseButton variant="secondary" @click="showForm = false">Batal</BaseButton>
        <BaseButton variant="primary" :loading="saving" @click="save">
          {{ editing ? 'Simpan perubahan' : 'Simpan' }}
        </BaseButton>
      </template>
    </BaseModal>
  </div>
</template>
