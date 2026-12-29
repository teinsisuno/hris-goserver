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
import Offcanvas from '../../../../../Components/Offcanvas.vue'
import PageTabs from '../../../../../Components/PageTabs.vue'
import PeriodBoardSettingsOffcanvas from './PeriodBoardSettingsOffcanvas.vue'
import PeriodFileUpdateModal from './PeriodFileUpdateModal.vue'

const ENDPOINT = '/api/v1/employees/grouping/period'

const props = defineProps({
    /** Buku yang sedang dipegang — `null` bila instance belum punya work base. */
    workBaseId: { type: Number, default: null },
})

const route = useRoute()
const router = useRouter()
const { get, post, patch } = useApi()
const { format: rupiah } = useCurrency()
const notification = useNotificationStore()
const permission = usePermissionStore()

// Papan ini menulis keanggotaan periode **sekaligus hak komponennya** (S15), jadi
// izinnya mengikuti halaman yang kini memilikinya — Pengelolaan Gaji — bukan
// `manage employee grouping` seperti waktu ia masih menumpang Group Karyawan (S18).
const canManage = computed(() => permission.canUpdate('employee_salaries'))

// ── Periode: hidup di URL ───────────────────────────────────────────────

const now = new Date()

const queryPeriod = computed(() => {
    const raw = route.query.period
    const value = Array.isArray(raw) ? raw[0] : raw

    return /^\d{4}-\d{2}$/.test(value ?? '') ? value : null
})

// Tanpa ?period=, kosongkan supaya server memilih periode yang memuat tanggal
// hari ini (periode payroll 25–24, mis. 29 Des → Januari 2027); kode dari
// server lalu dinormalkan ke URL.
const selectedPeriod = ref(queryPeriod.value ?? '')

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
const showNotInPeriod = ref(false)
const editing = ref(null)
const savingCell = ref(false)
const isUpdatingData = ref(false)
const showBoardSettings = ref(false)
const displayGroupLabel = ref('MANAJEMEN GAJI')
const displayTabs = ref([])
const activeViewTab = ref('all')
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

function segmentRange(segment) {
    return `${shortDate(segment.start_date)} – ${shortDate(segment.end_date)}`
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

const notInPeriod = computed(() => visibleEmployees.value.filter((employee) => !employee.in_period))

const viewTabItems = computed(() => [
    { key: 'all', label: 'Semua' },
    ...displayTabs.value.map((tab) => ({ key: tab.id, label: tab.name, icon: 'bx bx-group' })),
])

const inPeriod = computed(() => {
    const rows = visibleEmployees.value.filter((employee) => employee.in_period)
    const activeTab = displayTabs.value.find((tab) => tab.id === activeViewTab.value)
    if (!activeTab || !activeTab.codes?.length) return rows
    return rows.filter((employee) =>
        (employee.groups ?? []).some((group) => activeTab.codes.includes(group.code))
    )
})

function applyBoardSettings(data) {
    const payload = data ?? {}
    displayGroupLabel.value = payload.display_group_label || 'MANAJEMEN GAJI'
    displayTabs.value = Array.isArray(payload.display_tabs)
        ? payload.display_tabs.map((tab) => ({
            id: String(tab.id),
            name: String(tab.name || ''),
            codes: [...(tab.codes || [])],
        }))
        : []
    if (activeViewTab.value !== 'all' && !displayTabs.value.some((tab) => tab.id === activeViewTab.value)) {
        activeViewTab.value = 'all'
    }
}

async function loadBoardSettings() {
    try {
        const res = await get('/api/v1/employees/grouping/period/settings')
        applyBoardSettings(res.data)
    } catch {
        // Pengaturan tab opsional; tabel tetap tampil tanpa penyaring.
    }
}

onMounted(() => {
    fetchBoard()
    loadBoardSettings()
})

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
        { key: 'groups', label: 'Group', sortable: false },
        { key: 'manual_insentif', label: 'Manual Insentif', width: '150px', sortable: false },
        { key: 'pot_bank', label: 'Pot. Bank', width: '130px', sortable: false },
        { key: 'revisi', label: 'Revisi', width: '130px', sortable: false },
        { key: 'actions', label: '', sortable: false, align: 'right', width: '56px' },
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

function isEditing(item, field) {
    return editing.value?.employeeId === item.id && editing.value?.field === field
}

function startEdit(item, field) {
    if (!canManage.value || item.locked || savingCell.value) return
    editing.value = { employeeId: item.id, field, value: item[field] ?? 0 }
}

function cancelEdit() {
    editing.value = null
}

async function commitEdit(item) {
    const current = editing.value
    if (!current || savingCell.value) return
    editing.value = null
    const numeric = Number(current.value)
    if (!Number.isFinite(numeric) || numeric === Number(item[current.field] ?? 0)) return
    savingCell.value = true
    try {
        const response = await patch('/api/v1/employees/grouping/period/member-fields', {
            work_base_id: props.workBaseId,
            period: selectedPeriod.value,
            employee_id: item.id,
            [current.field]: numeric,
        })
        const data = response.data ?? {}
        item.manual_insentif = data.manual_insentif ?? item.manual_insentif
        item.pot_bank = data.pot_bank ?? item.pot_bank
        item.revisi = data.revisi ?? item.revisi
    } catch (error) {
        notification.addNotification(error.message || 'Gagal menyimpan data karyawan periode.', 'error')
    } finally {
        savingCell.value = false
    }
}

async function updateData() {
    if (!canManage.value || isUpdatingData.value) return
    if (!confirm(`Ambil ulang snapshot group, komponen gaji, & pot. bank untuk ${periodName.value}? Manual insentif dan revisi tidak ditimpa.`)) return
    isUpdatingData.value = true
    try {
        const response = await post('/api/v1/employees/grouping/period/update-data', {
            work_base_id: props.workBaseId,
            period: selectedPeriod.value,
        })
        const data = response.data ?? {}
        notification.addNotification(
            `Snapshot diperbarui: ${data.updated ?? 0} dari ${data.total ?? 0} karyawan.`,
            'success'
        )
        await fetchBoard()
    } catch (error) {
        notification.addNotification(error.message || 'Gagal memperbarui snapshot.', 'error')
    } finally {
        isUpdatingData.value = false
    }
}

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

async function addToPeriod(employees) {
    await changeMembership(employees, true)
    showNotInPeriod.value = false
}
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
            <BaseCard padding="p-0">
                <div class="flex flex-wrap items-center justify-between gap-2 p-3 border-b border-(--border-soft)">
                    <div class="min-w-0">
                        <p class="text-sm font-semibold text-(--text-main) truncate">
                            {{ periodName }}
                            <span class="font-normal text-(--text-muted)">· {{ inPeriod.length }} orang</span>
                        </p>
                        <p v-if="periodRange" class="text-xs text-(--text-muted)">Rentang {{ periodRange }}</p>
                    </div>

                    <div class="flex flex-wrap items-center gap-2">
                        <BaseButton
                            variant="secondary"
                            size="sm"
                            @click="showNotInPeriod = true"
                        >
                            <template #icon-left><i class="bx bx-user-plus text-base"></i></template>
                            Belum Masuk Periode ({{ notInPeriod.length }})
                        </BaseButton>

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
                            :loading="isUpdatingData"
                            title="Ambil ulang snapshot group, komponen gaji, dan pot. bank dari data terbaru"
                            @click="updateData"
                        >
                            <template #icon-left><i class="bx bx-refresh text-base"></i></template>
                            Update Data
                        </BaseButton>

                        <BaseButton
                            v-if="canManage"
                            variant="ghost"
                            size="sm"
                            title="Pengaturan tab filter group"
                            @click="showBoardSettings = true"
                        >
                            <template #icon-left><i class="bx bx-cog text-base"></i></template>
                            Pengaturan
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

                <div v-if="displayTabs.length" class="px-3 pt-3">
                    <PageTabs v-model="activeViewTab" :tabs="viewTabItems" />
                </div>

                <div class="p-3">
                    <DataTable
                        v-model:selected="rightSelection"
                        selectable
                        :headers="headers.right"
                        :items="inPeriod"
                        empty-text="Belum ada karyawan yang ditandai digaji periode ini"
                    >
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

                        <template #item.salary="{ item }">
                            <div v-if="item.salary_segments?.length" class="space-y-1">
                                <div
                                    v-for="segment in item.salary_segments"
                                    :key="segment.key"
                                    class="flex flex-wrap items-center gap-1"
                                >
                                    <span class="text-[11px] font-semibold text-(--text-soft) whitespace-nowrap">
                                        Segmen {{ segment.key }} · {{ segmentRange(segment) }}
                                    </span>
                                    <span
                                        v-for="component in segment.components"
                                        :key="`${segment.key}-${component.code}`"
                                        class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-xs text-(--text-muted)"
                                    >
                                        <span :class="isZeroGajiPokok(component) ? 'font-semibold text-(--danger)' : ''">
                                            {{ component.name || component.code }}
                                        </span>
                                        <span class="font-medium text-(--text-main)">
                                            {{ rupiah(component.nominal) }}
                                        </span>
                                    </span>
                                </div>
                            </div>
                            <div v-else-if="item.salary_components.length" class="flex flex-wrap gap-1">
                                <span
                                    v-for="component in item.salary_components"
                                    :key="component.code"
                                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-xs text-(--text-muted)"
                                >
                                    <span :class="isZeroGajiPokok(component) ? 'font-semibold text-(--danger)' : ''">
                                        {{ component.name || component.code }}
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

                        <template #item.groups="{ item }">
                            <div v-if="item.groups?.length" class="flex flex-wrap gap-1">
                                <span
                                    v-for="group in item.groups"
                                    :key="`${group.label}-${group.master_id}`"
                                    class="inline-flex items-center px-1.5 py-0.5 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-xs text-(--text-muted)"
                                    :title="group.label"
                                >
                                    {{ group.name || group.code }}
                                </span>
                            </div>
                            <span v-else class="text-xs italic text-(--text-soft)">—</span>
                        </template>

                        <template #item.manual_insentif="{ item }">
                            <input
                                v-if="isEditing(item, 'manual_insentif')"
                                v-model="editing.value"
                                type="number"
                                step="any" min="0"
                                class="ui-input h-8 w-32 text-sm"
                                :disabled="savingCell"
                                autofocus
                                @keydown.enter.prevent="commitEdit(item)"
                                @keydown.esc.prevent="cancelEdit"
                                @blur="commitEdit(item)"
                            />
                            <button
                                v-else
                                type="button"
                                class="text-sm text-left w-full rounded px-1 py-0.5 text-(--text-main)"
                                :class="canManage && !item.locked ? 'hover:bg-(--bg-elevated) cursor-text' : 'cursor-default'"
                                :disabled="!canManage || item.locked"
                                :title="canManage && !item.locked ? 'Klik untuk mengubah' : ''"
                                @click="startEdit(item, 'manual_insentif')"
                            >
                                {{ rupiah(item.manual_insentif ?? 0) }}
                            </button>
                        </template>

                        <template #item.pot_bank="{ item }">
                            <input
                                v-if="isEditing(item, 'pot_bank')"
                                v-model="editing.value"
                                type="number"
                                step="any" min="0"
                                class="ui-input h-8 w-32 text-sm"
                                :disabled="savingCell"
                                autofocus
                                @keydown.enter.prevent="commitEdit(item)"
                                @keydown.esc.prevent="cancelEdit"
                                @blur="commitEdit(item)"
                            />
                            <button
                                v-else
                                type="button"
                                class="text-sm text-left w-full rounded px-1 py-0.5 text-(--text-main)"
                                :class="canManage && !item.locked ? 'hover:bg-(--bg-elevated) cursor-text' : 'cursor-default'"
                                :disabled="!canManage || item.locked"
                                :title="canManage && !item.locked ? 'Klik untuk mengubah' : ''"
                                @click="startEdit(item, 'pot_bank')"
                            >
                                {{ rupiah(item.pot_bank ?? 0) }}
                            </button>
                        </template>

                        <template #item.revisi="{ item }">
                            <input
                                v-if="isEditing(item, 'revisi')"
                                v-model="editing.value"
                                type="number"
                                step="any"
                                class="ui-input h-8 w-32 text-sm"
                                :disabled="savingCell"
                                autofocus
                                @keydown.enter.prevent="commitEdit(item)"
                                @keydown.esc.prevent="cancelEdit"
                                @blur="commitEdit(item)"
                            />
                            <button
                                v-else
                                type="button"
                                class="text-sm text-left w-full rounded px-1 py-0.5 text-(--text-main)"
                                :class="canManage && !item.locked ? 'hover:bg-(--bg-elevated) cursor-text' : 'cursor-default'"
                                :disabled="!canManage || item.locked"
                                :title="canManage && !item.locked ? 'Klik untuk mengubah' : ''"
                                @click="startEdit(item, 'revisi')"
                            >
                                {{ rupiah(item.revisi ?? 0) }}
                            </button>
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
        </template>

        <Offcanvas
            side="left"
            :show="showNotInPeriod"
            title="Belum Masuk Periode"
            :subtitle="`${notInPeriod.length} orang`"
            size="md"
            @close="showNotInPeriod = false"
        >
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

            <template #footer>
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
            </template>
        </Offcanvas>

        <PeriodFileUpdateModal
            :show="showFileUpdate"
            :work-base-id="workBaseId"
            :period="selectedPeriod"
            :period-name="periodName"
            @close="showFileUpdate = false"
            @applied="onFileApplied"
        />

        <PeriodBoardSettingsOffcanvas
            :show="showBoardSettings"
            @close="showBoardSettings = false"
            @saved="applyBoardSettings"
        />
    </div>
</template>
