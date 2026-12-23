<script setup>
/**
 * Modal "Update dari file" untuk tab Karyawan Periode.
 *
 * HR memilih spreadsheet yang sudah diunggah di File Manager (mis. rekap dari
 * mesin absensi), melihat pratinjau dampaknya, lalu menerapkannya: yang ada di
 * berkas masuk periode, anggota buku ini yang tidak ada di berkas keluar.
 * Kolom selain identitas (mis. TOTAL) diabaikan — yang dibaca hanya *siapa*.
 *
 * Cakupannya **buku yang sedang dipegang**: papan dan berkas memakai daftar
 * karyawan yang sama (penempatan terakhir di buku ini, ditambah anggota periode
 * yang sudah tercatat). Yang dilaporkan `outside_scope` adalah karyawan yang
 * cocok NIP tetapi penempatan terakhirnya di buku lain, atau belum punya
 * penempatan sama sekali.
 *
 * Daftar berkas diambil lewat endpoint periode (`.../period/files`), bukan
 * endpoint File Manager — supaya pemegang izin Pengelolaan Gaji bisa memilih
 * berkas tanpa memegang `manage file manager`.
 */
import { computed, ref, watch } from 'vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import BaseButton from '../../../../../Components/BaseButton.vue'
import BaseModal from '../../../../../Components/BaseModal.vue'
import Badge from '../../../../../Components/Badge.vue'
import DataTable from '../../../../../Components/Table/DataTable.vue'

const ENDPOINT = '/api/v1/employees/grouping/period'

const props = defineProps({
    show: { type: Boolean, default: false },
    /** Buku yang sedang dipegang — daftar diselaraskan per buku (K9). */
    workBaseId: { type: Number, default: null },
    /** Kode periode `YYYY-MM` yang sedang dibuka di papan. */
    period: { type: String, default: '' },
    periodName: { type: String, default: '' },
})

const emit = defineEmits(['close', 'applied'])

const { get, post } = useApi()
const notification = useNotificationStore()

const files = ref([])
const filesTruncated = ref(false)
const isLoadingFiles = ref(false)
const fileSearch = ref('')
const selectedPath = ref('')

const preview = ref(null)
const isLoadingPreview = ref(false)
const isApplying = ref(false)

const selectedFile = computed(() => files.value.find((file) => file.path === selectedPath.value) ?? null)

const summary = computed(() => preview.value?.summary ?? {})

const unknownHeaders = [
    { key: 'id', label: 'Identitas di berkas' },
    { key: 'name', label: 'Nama di berkas' },
]

let searchTimer = null

watch(() => props.show, (visible) => {
    if (!visible) return

    // Dibuka ulang = mulai dari daftar berkas yang segar; pilihan dan
    // pratinjau lama dibuang supaya tidak diterapkan ke periode yang salah.
    selectedPath.value = ''
    preview.value = null
    fileSearch.value = ''
    fetchFiles()
})

watch(fileSearch, () => {
    clearTimeout(searchTimer)
    searchTimer = setTimeout(fetchFiles, 400)
})

async function fetchFiles() {
    isLoadingFiles.value = true

    try {
        const params = new URLSearchParams()
        if (fileSearch.value.trim()) params.set('search', fileSearch.value.trim())

        const response = await get(`${ENDPOINT}/files?${params.toString()}`)
        files.value = response.data?.files ?? []
        filesTruncated.value = response.data?.truncated === true

        // Berkas yang tadi dipilih masih ada setelah penyaring berubah — biarkan;
        // kalau hilang dari daftar, pratinjau ikut dibuang.
        if (selectedPath.value && !files.value.some((file) => file.path === selectedPath.value)) {
            selectedPath.value = ''
            preview.value = null
        }
    } catch (error) {
        notification.addNotification(error.message || 'Gagal memuat daftar berkas.', 'error')
        files.value = []
    } finally {
        isLoadingFiles.value = false
    }
}

async function pickFile(path) {
    if (isLoadingPreview.value || isApplying.value) return

    selectedPath.value = path
    preview.value = null

    isLoadingPreview.value = true

    try {
        const response = await post(`${ENDPOINT}/import-from-file/preview`, {
            work_base_id: props.workBaseId,
            period: props.period,
            path,
        })
        preview.value = response.data ?? null
    } catch (error) {
        notification.addNotification(error.message || 'Gagal membaca berkas.', 'error')
        selectedPath.value = ''
    } finally {
        isLoadingPreview.value = false
    }
}

async function applyImport() {
    if (!preview.value || isApplying.value) return

    isApplying.value = true

    try {
        const response = await post(`${ENDPOINT}/import-from-file`, {
            work_base_id: props.workBaseId,
            period: props.period,
            path: selectedPath.value,
        })
        emit('applied', response.data ?? {})
        emit('close')
    } catch (error) {
        notification.addNotification(error.message || 'Gagal menerapkan berkas.', 'error')
    } finally {
        isApplying.value = false
    }
}

function formatSize(bytes) {
    if (bytes === null || bytes === undefined) return '—'
    if (bytes < 1024) return `${bytes} B`
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`

    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}
</script>

<template>
    <BaseModal :show="show" title="Update dari file" size="lg" @close="emit('close')">
        <div class="space-y-4">
            <p class="text-sm text-(--text-muted)">
                Selaraskan daftar <span class="font-medium text-(--text-main)">{{ periodName }}</span>
                ke spreadsheet yang sudah ada di File Manager: yang ada di berkas
                <span class="font-medium text-(--text-main)">masuk periode</span>, anggota buku ini
                yang tidak ada di berkas <span class="font-medium text-(--text-main)">keluar</span>.
                Dibaca hanya kolom identitas (<span class="font-medium text-(--text-main)">NIK</span>,
                atau NIP/kode karyawan) dan NAMA sebagai konteks — kolom lain seperti TOTAL diabaikan.
            </p>

            <!-- Langkah 1: pilih berkas -->
            <div class="ui-field">
                <label class="ui-label" for="period-file-search">Berkas spreadsheet di File Manager</label>
                <div class="relative">
                    <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
                        <i class="bx bx-search text-lg"></i>
                    </span>
                    <input
                        id="period-file-search"
                        v-model="fileSearch"
                        type="search"
                        placeholder="Cari nama berkas…"
                        class="ui-input ui-input-icon"
                    />
                </div>
            </div>

            <div v-if="isLoadingFiles" class="ui-empty">
                <div class="ui-spinner"></div>
                <p>Memuat daftar berkas…</p>
            </div>

            <div v-else-if="!files.length" class="ui-empty">
                <i class="bx bx-file-blank"></i>
                <p>
                    {{ fileSearch.trim() ? 'Tidak ada spreadsheet yang cocok.' : 'Belum ada spreadsheet di File Manager.' }}
                    Unggah dulu berkasnya di halaman File Manager.
                </p>
            </div>

            <ul v-else class="max-h-56 overflow-y-auto divide-y divide-(--border-soft) rounded-md border border-(--border-soft)">
                <li v-for="file in files" :key="file.path">
                    <button
                        type="button"
                        class="flex w-full items-center gap-3 px-3 py-2 text-left transition-colors hover:bg-(--bg-hover)"
                        :class="file.path === selectedPath ? 'bg-(--primary-soft)' : ''"
                        @click="pickFile(file.path)"
                    >
                        <i class="bx bxs-spreadsheet text-xl text-(--success)"></i>
                        <span class="min-w-0 flex-1">
                            <span class="block truncate text-sm font-medium text-(--text-main)">{{ file.name }}</span>
                            <span class="block truncate text-xs text-(--text-muted)">
                                {{ file.path }} · {{ formatSize(file.size) }}
                            </span>
                        </span>
                        <i v-if="file.path === selectedPath" class="bx bx-check-circle text-xl text-(--primary)"></i>
                    </button>
                </li>
            </ul>

            <p v-if="filesTruncated" class="text-xs text-(--text-muted)">
                Daftar dipotong — ketik kata kunci untuk mempersempit.
            </p>

            <!-- Langkah 2: pratinjau dampak -->
            <div v-if="isLoadingPreview" class="ui-empty">
                <div class="ui-spinner"></div>
                <p>Membaca {{ selectedFile?.name }}…</p>
            </div>

            <div v-else-if="preview" class="space-y-3 rounded-md border border-(--border-soft) bg-(--bg-elevated) p-3">
                <div class="flex flex-wrap gap-2">
                    <Badge variant="success">+ {{ summary.will_add ?? 0 }} masuk</Badge>
                    <Badge variant="danger">− {{ summary.will_remove ?? 0 }} keluar</Badge>
                    <Badge variant="neutral">{{ summary.will_unchanged ?? 0 }} tetap</Badge>
                    <Badge v-if="summary.unknown" variant="warning">{{ summary.unknown }} tak dikenal</Badge>
                    <Badge v-if="summary.outside_no_placement" variant="info">
                        {{ summary.outside_no_placement }} belum ada penempatan
                    </Badge>
                    <Badge v-if="summary.outside_other_base" variant="info">
                        {{ summary.outside_other_base }} di buku lain
                    </Badge>
                </div>

                <p class="text-xs text-(--text-muted)">
                    {{ summary.in_file ?? 0 }} identitas di berkas cocok dengan karyawan buku ini.
                    <span v-if="summary.outside_no_placement || summary.outside_other_base">
                        Dilewati:
                        <template v-if="summary.outside_no_placement">
                            {{ summary.outside_no_placement }} belum punya penempatan kerja
                        </template>
                        <template v-if="summary.outside_no_placement && summary.outside_other_base"> dan </template>
                        <template v-if="summary.outside_other_base">
                            {{ summary.outside_other_base }} penempatan terakhirnya di buku lain
                        </template>.
                    </span>
                </p>

                <div v-if="preview.unknown_total">
                    <p class="mb-1 text-xs font-medium text-(--text-main)">
                        Tak dikenal di aplikasi ({{ preview.unknown_total }}) — tidak akan ditandai.
                        Perbaiki datanya di Daftar Karyawan, atau perbaiki berkasnya di File Manager.
                    </p>
                    <DataTable
                        :headers="unknownHeaders"
                        :items="preview.unknown ?? []"
                        :empty-text="`Semua identitas cocok`"
                    >
                        <template #item.name="{ value }">
                            <span class="text-sm text-(--text-main)">{{ value || '—' }}</span>
                        </template>
                    </DataTable>
                    <p v-if="preview.unknown_total > (preview.unknown ?? []).length" class="mt-1 text-xs text-(--text-muted)">
                        …dan {{ preview.unknown_total - (preview.unknown ?? []).length }} lainnya.
                    </p>
                </div>
            </div>
        </div>

        <template #footer>
            <BaseButton variant="ghost" :disabled="isApplying" @click="emit('close')">Batal</BaseButton>
            <BaseButton
                variant="primary"
                :disabled="!preview || isLoadingPreview"
                :loading="isApplying"
                @click="applyImport"
            >
                <template #icon-left><i class="bx bx-upload text-base"></i></template>
                Terapkan ke {{ periodName }}
            </BaseButton>
        </template>
    </BaseModal>
</template>
