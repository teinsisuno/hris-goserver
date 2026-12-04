<script setup>
/**
 * Tab sistem **"Karyawan Periode"** — daftar karyawan yang mendapat gaji pada satu
 * periode (`notes/karyawan-periode.md` K3–K5).
 *
 * Bentuknya sengaja **bukan** papan kanban seperti tab grup HR di sebelahnya:
 * kolomnya tetap dua ("Belum Masuk Periode" dan periode terpilih), dan kolom
 * periode memuat **daftar memanjang**, bukan kartu. Sebabnya, isinya bukan
 * sekadar "siapa di kolom mana" — HR harus bisa menilai dari barisnya sendiri
 * apakah orang ini pantas digaji periode ini, jadi komponen gaji beserta
 * nominalnya, status kontrak, dan status kepegawaian ikut tampil.
 *
 * **Isi papan = seluruh karyawan buku yang sedang dipegang**, tanpa saringan
 * tanggal dan tanpa saringan keaktifan (keputusan pemilik produk 26 Okt 2026):
 * yang berhenti sebelum periode mulai atau baru ditempatkan sesudahnya tetap
 * harus bisa ditandai, sebab daftar ini kewenangan HR. Satu-satunya pengecualian,
 * dan itu bukan penyaring melainkan penjaga: anggota periode yang penempatan
 * terakhirnya sudah pindah buku tetap ditampilkan, supaya tidak ada baris
 * keanggotaan yang tak terjangkau tombol "keluarkan".
 *
 * Halamannya **permukaan kontrol**, bukan tempat perbaikan (K6): yang salah
 * ditemukan di sini, tetapi dibereskannya di halaman lain — kontrak di Kontrak
 * Kerja, komponen di Pengelolaan Gaji.
 *
 * Dua hal yang membedakannya dari kanban di sebelah:
 *
 *   1. **Sekali klik = tersimpan.** Kanban mengumpulkan perubahan lalu meminta
 *      "Simpan Perubahan"; di sini setiap tindakan langsung dikirim. Papan kontrol
 *      tidak boleh menyisakan selisih antara yang terlihat dan yang tersimpan.
 *   2. **Periodenya hidup di alamat halaman** (`?period=YYYY-MM`), bukan di store —
 *      sama seperti tab work base di atasnya, supaya muat ulang dan tautan yang
 *      dibagikan menampilkan periode yang sama.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '../../../../../composables/useApi'
import { useCurrency } from '../../../../../composables/useCurrency'
import { useNotificationStore } from '../../../../../Stores/notification'
import { usePermissionStore } from '../../../../../Stores/permission'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseCard from '../../../../../Components/BaseCard.vue'
import Badge from '../../../../../Components/Badge.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'
import PeriodFileUpdateModal from './PeriodFileUpdateModal.vue'

const ENDPOINT = '/api/v1/employees/grouping/period'

const props = defineProps({
    /** Buku yang sedang dipegang — `null` bila instance belum punya work base. */
    workBaseId: { type: Number, default: null },
})

const route = useRoute()
const router = useRouter()
const { get, post } = useApi()
const { format: rupiah } = useCurrency()
const notification = useNotificationStore()
const permission = usePermissionStore()

// Papan ini menulis keanggotaan periode **sekaligus hak komponennya** (S15), jadi
// izinnya mengikuti halaman yang kini memilikinya — Pengelolaan Gaji — bukan
// `manage employee grouping` seperti waktu ia masih menumpang Group Karyawan (S18).
const canManage = computed(() => permission.canUpdate('employee_salaries'))

// ── Periode: hidup di URL ───────────────────────────────────────────────

const now = new Date()
const fallbackPeriod = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`

const queryPeriod = computed(() => {
    const raw = route.query.period
    const value = Array.isArray(raw) ? raw[0] : raw

    return /^\d{4}-\d{2}$/.test(value ?? '') ? value : null
})

const selectedPeriod = ref(queryPeriod.value ?? fallbackPeriod)

const selectedYear = computed(() => Number(selectedPeriod.value?.split('-')[0]) || now.getFullYear())
const selectedMonth = computed(() => Number(selectedPeriod.value?.split('-')[1]) || now.getMonth() + 1)

const yearOptions = computed(() => data.value.years ?? [])

/** Tab bulan untuk tahun terpilih — hanya bulan yang memang punya periode gaji. */
const monthTabs = computed(() =>
    (data.value.periods ?? []).filter((period) => period.period_year === selectedYear.value)
)

// ── Papan ───────────────────────────────────────────────────────────────

const data = ref({ period: null, years: [], periods: [], summary: {}, employees: [] })
const isLoading = ref(true)
const isSaving = ref(false)
const showFileUpdate = ref(false)
const searchQuery = ref('')
const leftSelection = ref([])
const rightSelection = ref([])

const periodName = computed(() => data.value.period?.name ?? '')
const periodRange = computed(() => {
    const period = data.value.period
    if (!period?.start_date || !period?.end_date) return ''

    return `${shortDate(period.start_date)} – ${shortDate(period.end_date)}`
})

function shortDate(value) {
    return new Date(`${String(value).slice(0, 10)}T00:00:00`)
        .toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}

// Pencarian disaring di klien: seluruh karyawan buku ini memang sudah dimuat
// sekaligus, jadi menembak server tiap ketikan hanya menambah tunggu.
const visibleEmployees = computed(() => {
    const term = searchQuery.value.trim().toLowerCase()
    if (!term) return data.value.employees ?? []

    return (data.value.employees ?? []).filter(
        (employee) =>
            employee.name?.toLowerCase().includes(term) ||
            employee.employee_code?.toLowerCase().includes(term) ||
            employee.nik?.toLowerCase().includes(term)
    )
})

const inPeriod = computed(() => visibleEmployees.value.filter((employee) => employee.in_period))
const notInPeriod = computed(() => visibleEmployees.value.filter((employee) => !employee.in_period))

/**
 * Gaji pokok bernilai nol = hak komponennya belum diisi, dan itu justru temuan yang
 * dicari papan kontrol ini. Namanya ditandai merah supaya barisnya tidak lolos dari
 * pandangan — nominalnya dibiarkan apa adanya (`Rp0`), bukan disembunyikan.
 */
function isZeroGajiPokok(component) {
    return component.code === 'GAJI_POKOK' && !Number(component.nominal)
}

const headers = {
    left: [
        { key: 'name', label: 'Nama' },
        { key: 'employee_code', label: 'Kode', width: '128px' },
    ],
    right: [
        { key: 'name', label: 'Nama', width: '220px' },
        { key: 'salary', label: 'Komponen Gaji', sortable: false },
        { key: 'contract_type_label', label: 'Status Kontrak', width: '150px' },
        { key: 'employment_status_label', label: 'Status Kepegawaian', width: '160px' },
        { key: 'actions', label: '', sortable: false, align: 'right', width: '64px' },
    ],
}

// ── Muat ────────────────────────────────────────────────────────────────

/**
 * Penanda bahwa `selectedPeriod` sedang dinormalkan dari jawaban server, bukan
 * dipilih HR. Tanpa ini, penormalan memicu watcher yang memuat ulang papan sekali
 * lagi untuk periode yang sama.
 */
let normalizingPeriod = false

async function fetchBoard() {
    // S15: papan periode adalah daftar berperiode; server menolak tanpa buku.
    // Tunggu tab work base aktif sebelum memanggil.
    if (!props.workBaseId) {
        data.value = { period: null, years: [], periods: [], summary: {}, employees: [] }
        isLoading.value = false
        return
    }

    isLoading.value = true

    try {
        const params = new URLSearchParams({ period: selectedPeriod.value })
        params.set('work_base_id', props.workBaseId)

        const response = await get(`${ENDPOINT}?${params.toString()}`)
        data.value = response.data ?? { period: null, years: [], periods: [], summary: {}, employees: [] }

        // Periode yang tidak ada di daftar periode gaji dinormalkan ke periode yang
        // benar-benar dipakai server — kalau tidak, papan menampilkan bulan yang
        // berbeda dari yang tertulis di alamat halaman.
        if (data.value.period?.code && data.value.period.code !== selectedPeriod.value) {
            normalizingPeriod = true
            selectedPeriod.value = data.value.period.code
        }
    } catch (error) {
        notification.addNotification(error.message || 'Gagal memuat karyawan periode.', 'error')
    } finally {
        isLoading.value = false
        leftSelection.value = []
        rightSelection.value = []
    }
}

onMounted(fetchBoard)

// Pindah buku = pindah isi papan. Komponen ini baru dipasang setelah daftar work
// base selesai dimuat (halaman induk menahannya), jadi setiap perubahan prop di
// sini memang pergantian tab — bukan penormalan URL saat pemuatan pertama.
watch(() => props.workBaseId, fetchBoard)

// Periode ikut hidup di alamat halaman, supaya muat ulang dan tautan yang
// dibagikan menampilkan periode yang sama.
watch(selectedPeriod, (value) => {
    if (value && value !== queryPeriod.value) {
        router.replace({ query: { ...route.query, period: value } })
    }

    if (normalizingPeriod) {
        normalizingPeriod = false

        return
    }

    fetchBoard()
})

function pickYear(year) {
    // Tahun berganti = bulan terdekat yang ada di tahun itu; kalau bulannya sama
    // dan memang ada, tetap di bulan itu.
    const sameMonth = monthTabsFor(year).find((period) => period.period_month === selectedMonth.value)

    selectedPeriod.value = (sameMonth ?? monthTabsFor(year)[0])?.code ?? `${year}-01`
}

function monthTabsFor(year) {
    return (data.value.periods ?? []).filter((period) => period.period_year === Number(year))
}

// ── Tulis ───────────────────────────────────────────────────────────────

async function changeMembership(employees, isInPeriod) {
    if (!canManage.value || isSaving.value || employees.length === 0) return

    isSaving.value = true

    try {
        const response = await post(`${ENDPOINT}/bulk-update`, {
            work_base_id: props.workBaseId,
            period: selectedPeriod.value,
            changes: employees.map((employee) => ({ employee_id: employee.id, in_period: isInPeriod })),
        })

        // Ringkasan server disebut apa adanya: sebagian baris bisa gagal tanpa
        // membatalkan sisanya.
        const summary = response.data?.summary
        const message = summary
            ? isInPeriod
                ? `${summary.updated} karyawan masuk periode ${periodName.value}${summary.unchanged ? `, ${summary.unchanged} sudah di sana` : ''}${summary.failed ? `, ${summary.failed} gagal` : ''}.`
                : `${summary.removed} karyawan dikeluarkan dari periode ${periodName.value}${summary.failed ? `, ${summary.failed} gagal` : ''}.`
            : 'Perubahan tersimpan.'

        notification.addNotification(message, summary?.failed ? 'warning' : 'success')
        await fetchBoard()
    } catch (error) {
        notification.addNotification(error.message || 'Gagal menyimpan perubahan.', 'error')
    } finally {
        isSaving.value = false
    }
}

const addToPeriod = (employees) => changeMembership(employees, true)
const removeFromPeriod = (employees) => changeMembership(employees, false)

// Berkas diterapkan = papan dimuat ulang; pesannya menyebut angka apa adanya:
// sebagian baris bisa gagal tanpa membatalkan sisanya (lihat `changeMembership`).
function onFileApplied(result) {
    const summary = result?.summary ?? {}
    const message = `Daftar ${periodName.value} diselaraskan: ${summary.updated ?? 0} masuk, ${summary.removed ?? 0} keluar`
        + `${summary.unchanged ? `, ${summary.unchanged} tetap` : ''}`
        + `${summary.unknown ? `, ${summary.unknown} tak dikenal` : ''}`
        + `${summary.failed ? `, ${summary.failed} gagal` : ''}.`

    notification.addNotification(message, summary.failed ? 'warning' : 'success')
    fetchBoard()
}

async function carryForward() {
    if (!canManage.value || isSaving.value) return

    isSaving.value = true

    try {
        const response = await post(`${ENDPOINT}/carry-forward`, {
            work_base_id: props.workBaseId,
            period: selectedPeriod.value,
        })

        const result = response.data ?? {}

        // Server mengirim alasan ketika tidak ada yang bisa disalin (periode paling
        // awal, atau daftar periode sebelumnya memang kosong). Menampilkannya apa
        // adanya lebih berguna daripada "berhasil, 0 karyawan".
        if (result.reason) {
            notification.addNotification(result.reason, 'warning')
        } else {
            notification.addNotification(
                `${result.carried} karyawan disalin dari ${result.source}${result.skipped ? `, ${result.skipped} sudah ada` : ''}${result.failed ? `, ${result.failed} gagal` : ''}.`,
                result.failed ? 'warning' : 'success'
            )
        }

        await fetchBoard()
    } catch (error) {
        notification.addNotification(error.message || 'Gagal menyalin daftar periode sebelumnya.', 'error')
    } finally {
        isSaving.value = false
    }
}
</script>

<template>
    <div class="space-y-4">
        <!-- Penyaring: kontrol periode berdiri **di kiri kotak pencarian** (K3). -->
        <BaseCard padding="p-3">
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex flex-wrap items-center gap-3">
                    <select
                        :value="selectedYear"
                        class="ui-select w-28"
                        aria-label="Tahun periode"
                        @change="pickYear($event.target.value)"
                    >
                        <option v-for="year in yearOptions" :key="year" :value="year">{{ year }}</option>
                    </select>

                    <!-- Dua belas bulan harus muat sebaris bersama kotak pencarian di
                         sebelah kanannya (K3) — di 1366 px sisanya tinggal ~300 px.
                         Karena itu tombolnya sempit dan **tidak** memuat jumlah
                         anggota: angkanya ada di kepala kolom kanan, dan nama penuh
                         + jumlahnya di `title`. -->
                    <div class="flex flex-wrap items-center gap-1" role="tablist" aria-label="Bulan periode">
                        <button
                            v-for="month in monthTabs"
                            :key="month.code"
                            type="button"
                            role="tab"
                            :aria-selected="month.code === selectedPeriod"
                            class="px-2.5 text-xs font-medium rounded-md border transition-colors h-9 min-w-11"
                            :class="month.code === selectedPeriod
                                ? 'bg-(--primary) text-white border-transparent'
                                : 'bg-(--bg-card) text-(--text-muted) border-(--border-soft) hover:text-(--text-main)'"
                            :title="month.members
                                ? `${month.name} · ${month.members} karyawan`
                                : `${month.name} · belum ada daftar`"
                            @click="selectedPeriod = month.code"
                        >
                            {{ month.label }}
                        </button>
                    </div>
                </div>

                <div class="relative w-full sm:w-72">
                    <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
                        <i class="bx bx-search text-lg"></i>
                    </span>
                    <input
                        v-model="searchQuery"
                        type="text"
                        placeholder="Cari nama, kode, atau NIK…"
                        class="ui-input ui-input-icon"
                    />
                </div>
            </div>
        </BaseCard>

        <div v-if="isLoading" class="ui-empty">
            <div class="ui-spinner"></div>
            <p>Memuat karyawan periode…</p>
        </div>

        <div v-else-if="!data.period" class="ui-empty">
            <i class="bx bx-calendar-x"></i>
            <p>Belum ada periode gaji yang bisa dipilih. Periode dibuat di pengaturan Payroll.</p>
        </div>

        <template v-else>
            <p class="text-xs text-(--text-muted)">
                Daftar ini kewenangan HR — ditandai, bukan dihitung sistem. Yang salah ditemukan di
                sini, tetapi dibereskannya di halaman lain (Kontrak Kerja, Pengelolaan Gaji).
                Kolom kiri memuat <span class="font-medium text-(--text-main)">seluruh karyawan
                buku ini</span> — aktif maupun tidak, tanpa saringan tanggal — supaya siapa pun
                yang memang harus digaji tetap bisa ditandai.
                <span v-if="periodRange" class="font-medium text-(--text-main)">Rentang {{ periodRange }}.</span>
            </p>

            <div class="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(280px,1fr)_minmax(0,2.6fr)]">
                <!-- Kolom kiri — B5: "Belum Masuk Periode", menyebut tindakannya
                     (memasukkan), dan tetap tepat untuk karyawan yang sudah masuk
                     periode lain. "Belum Ditempatkan" sudah dipakai untuk karyawan
                     tanpa work base, jadi tidak dipakai lagi di sini. -->
                <BaseCard padding="p-0">
                    <div class="flex items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
                        <div class="min-w-0">
                            <p class="text-sm font-semibold text-(--text-main) truncate">Belum Masuk Periode</p>
                            <p class="text-xs text-(--text-muted)">{{ notInPeriod.length }} orang</p>
                        </div>

                        <BaseButton
                            v-if="canManage && leftSelection.length > 0"
                            variant="primary"
                            size="sm"
                            :loading="isSaving"
                            @click="addToPeriod(leftSelection)"
                        >
                            <template #icon-left><i class="bx bx-right-arrow-alt text-base"></i></template>
                            Masukkan {{ leftSelection.length }}
                        </BaseButton>
                    </div>

                    <div class="p-3">
                        <DataTable
                            v-model:selected="leftSelection"
                            selectable
                            :headers="headers.left"
                            :items="notInPeriod"
                            empty-text="Semua karyawan sudah masuk periode ini"
                        >
                            <template #item.name="{ item }">
                                <span class="text-sm text-(--text-main)">{{ item.name }}</span>
                            </template>
                        </DataTable>
                    </div>
                </BaseCard>

                <!-- Kolom kanan — daftar memanjang (K5), bukan kartu. -->
                <BaseCard padding="p-0">
                    <div class="flex flex-wrap items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
                        <div class="min-w-0">
                            <p class="text-sm font-semibold text-(--text-main) truncate">
                                {{ periodName }}
                            </p>
                            <p class="text-xs text-(--text-muted)">{{ inPeriod.length }} orang</p>
                        </div>

                        <div class="flex flex-wrap items-center gap-2">
                            <BaseButton
                                v-if="canManage && rightSelection.length > 0"
                                variant="secondary"
                                size="sm"
                                :loading="isSaving"
                                @click="removeFromPeriod(rightSelection)"
                            >
                                <template #icon-left><i class="bx bx-left-arrow-alt text-base"></i></template>
                                Keluarkan {{ rightSelection.length }}
                            </BaseButton>

                            <BaseButton
                                v-if="canManage"
                                variant="ghost"
                                size="sm"
                                :loading="isSaving"
                                title="Salin daftar periode sebelumnya sebagai titik awal"
                                @click="carryForward"
                            >
                                <template #icon-left><i class="bx bx-copy-alt text-base"></i></template>
                                Salin periode sebelumnya
                            </BaseButton>

                            <BaseButton
                                v-if="canManage"
                                variant="ghost"
                                size="sm"
                                :loading="isSaving"
                                title="Selaraskan daftar ke spreadsheet yang sudah diunggah di File Manager"
                                @click="showFileUpdate = true"
                            >
                                <template #icon-left><i class="bx bx-file-find text-base"></i></template>
                                Update dari file
                            </BaseButton>
                        </div>
                    </div>

                    <div class="p-3">
                        <DataTable
                            v-model:selected="rightSelection"
                            selectable
                            :headers="headers.right"
                            :items="inPeriod"
                            empty-text="Belum ada karyawan yang ditandai digaji periode ini"
                        >
                            <!-- Nama = tautan ke profil karyawan (tab Gaji), karena
                                 papan ini memang cuma penemu masalah: komponen gaji,
                                 kontrak, dan kompensasi dibereskan di sana (K6).
                                 Kode/NIK tetap di bawahnya sebagai pembeda nama kembar. -->
                            <template #item.name="{ item }">
                                <RouterLink
                                    :to="`/admin/employees/${item.id}?tab=gaji`"
                                    class="text-sm text-(--primary) hover:underline"
                                    :title="`Buka detail ${item.name}`"
                                >
                                    {{ item.name }}
                                </RouterLink>
                                <span class="block text-xs text-(--text-muted)">
                                    {{ item.employee_code || item.nik || '—' }}
                                </span>
                            </template>

                            <!-- "Apa saja dan berapa" (K5). Kosong berarti belum ada
                                 baris hak — bukan deretan nol, dan justru itu temuan
                                 yang dicari halaman kontrol ini. -->
                            <template #item.salary="{ item }">
                                <div v-if="item.salary_components.length" class="flex flex-wrap gap-1">
                                    <span
                                        v-for="component in item.salary_components"
                                        :key="component.code"
                                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-xs text-(--text-muted)"
                                    >
                                        <span :class="isZeroGajiPokok(component) ? 'font-semibold text-(--danger)' : ''">
                                            {{ component.name }}
                                        </span>
                                        <span class="font-medium text-(--text-main)">
                                            {{ rupiah(component.nominal) }}
                                        </span>
                                    </span>
                                </div>
                                <span v-else class="text-xs italic text-(--text-soft)">
                                    Belum ada komponen gaji
                                </span>
                            </template>

                            <template #item.contract_type_label="{ item }">
                                <!-- K11: dibaca dari riwayat kerja, bukan
                                     `employee_contracts` — tabel itu hanya berisi
                                     baris PKWT, sehingga non-PKWT tampil kosong. -->
                                <Badge v-if="item.contract_type_label" :variant="item.contract_type_warna || 'neutral'">
                                    {{ item.contract_type_label }}
                                </Badge>
                                <span v-else class="text-xs italic text-(--text-soft)">Belum diatur</span>
                            </template>

                            <template #item.employment_status_label="{ item }">
                                <Badge v-if="item.employment_status_label" :variant="item.employment_status_warna || 'neutral'">
                                    {{ item.employment_status_label }}
                                </Badge>
                                <span v-else class="text-xs italic text-(--text-soft)">—</span>
                            </template>

                            <template #item.actions="{ item }">
                                <button
                                    v-if="canManage"
                                    type="button"
                                    class="ui-row-action ui-row-action-danger"
                                    title="Keluarkan dari periode"
                                    :disabled="isSaving"
                                    @click="removeFromPeriod([item])"
                                >
                                    <i class="bx bx-x text-lg"></i>
                                </button>
                            </template>
                        </DataTable>
                    </div>
                </BaseCard>
            </div>
        </template>

        <PeriodFileUpdateModal
            :show="showFileUpdate"
            :work-base-id="workBaseId"
            :period="selectedPeriod"
            :period-name="periodName"
            @close="showFileUpdate = false"
            @applied="onFileApplied"
        />
    </div>
</template>
