<script setup>
/**
 * Group Karyawan — papan kanban yang kolomnya dibaca dari data.
 *
 * Kolom tidak lagi ditentukan kode: deret tab dibaca dari `employee_group_settings`
 * (diatur lewat offcanvas "Pengaturan Grouping" di halaman ini), dan tiap tab
 * menampilkan `employee_group_masters` yang `group_label`-nya sama dengan label
 * tab tersebut. Menambah dimensi grouping baru = menambah data, bukan mengubah
 * berkas ini.
 *
 * Papan memuat karyawan work base terpilih **apa adanya** — termasuk yang sudah
 * resign/non-aktif — supaya keanggotaan grup historis tetap terbaca dan bisa
 * dirapikan. Checkbox di baris pencarian hanya menyembunyikan baris tersebut di
 * peramban; server selalu mengirim semuanya.
 *
 * Dua deret tab hidup berdampingan dan **tidak** digabung (dokumen 16 §5.3 butir 5):
 *   - pita work base (`?tab=CODE`, varian `strip`) — buku kerja yang sedang dipegang;
 *   - tab konten (Master Group) — dimensi yang sedang dilihat, disimpan sebagai
 *     state halaman karena `?tab` sudah dipakai pita di atasnya.
 *
 * Yang sudah dibuang dari halaman ini (keputusan pemilik produk 16 Okt 2026):
 * tab `Tipe Karyawan` dan `Siklus Payroll` beserta fitur yang menempel padanya
 * (Auto Enroll, impor/ekspor grouping). Keduanya menulis ke tabel lain
 * (`employment_status`, enrollment periode) dan membuat papan ini punya dua arti.
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useApi } from '../../../../composables/useApi'
import { useNotificationStore } from '../../../../Stores/notification'
import { usePermissionStore } from '../../../../Stores/permission'
import { useWorkBaseStore } from '../../../../Stores/workBase'
import PageTabs from '../../../../Components/PageTabs.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseModal from '../../../../Components/BaseModal.vue'
import SelectInput from '../../../../Components/SelectInput.vue'
import HorizontalScroller from '../../../../Components/HorizontalScroller.vue'
import KanbanColumn from './Components/KanbanColumn.vue'
import GroupingSettingsOffcanvas from './Components/GroupingSettingsOffcanvas.vue'
import GroupingImportModal from './Components/GroupingImportModal.vue'

const ENDPOINT = '/api/v1/employees/grouping'

// Nilai kolom "Belum Ada Grup": karyawan yang belum masuk grup mana pun pada tab
// yang sedang dibuka.
const UNGROUPED = null

const route = useRoute()
const { get, post } = useApi()
const notification = useNotificationStore()
const permission = usePermissionStore()
const canEdit = computed(() => permission.canUpdate('employee_grouping'))
const workBase = useWorkBaseStore()

/**
 * Pita tab work base — buku kerja yang sedang dipegang (dokumen 00 §13.1 S14,
 * dokumen 16 §5.3). Tab hidup di alamat halaman (`?tab=CODE`), bukan store.
 */
const ready = ref(false)

const workBaseTabs = computed(() => {
    // Ditahan sampai daftar work base selesai dimuat, kalau tidak `PageTabs`
    // menormalkan URL ke tab kosong. Pita tetap tampil walau work base aktif
    // hanya satu — sama dengan halaman Gaji Karyawan, Kontrak Kerja, dan Roster.
    if (!ready.value) return [];

    return workBase.activeItems.map((item) => ({
        key: item.code,
        label: `${item.code} · ${item.name}`,
        icon: 'bx bx-map-pin',
    }));
});

// Sumber kebenaran tab aktif adalah URL; `PageTabs` menormalkan URL ke tab
// pertama begitu daftar tab terisi.
const activeKey = computed(() => {
    const raw = route.query.tab;
    const value = Array.isArray(raw) ? raw[0] : raw;

    if (value && workBaseTabs.value.some((tab) => tab.key === value)) return value;

    return workBaseTabs.value[0]?.key ?? null;
});

const activeWorkBaseId = computed(() => workBase.findByCode(activeKey.value)?.id ?? null);
const activeWorkBaseLabel = computed(() => {
    const item = workBase.findByCode(activeKey.value);
    return item ? `${item.code} — ${item.name}` : '';
});

// ── Tab konten: dimensi grouping dari `employee_group_settings` ──────────

const tabSettings = ref([]);
const groupsMaster = ref([]);
const activeTab = ref(null);

// ── Periode payroll ──────────────────────────────────────────────────────

const periods = ref([]);
const period = ref(null);
const selectedPeriod = ref(null);
let normalizingPeriod = false;

const periodOptions = computed(() =>
    periods.value.map((item) => ({
        value: item.code,
        label: `${item.code} · ${item.name}`,
    }))
);

const periodRange = computed(() => {
    const item = period.value;

    return item?.start_date && item?.end_date
        ? `${item.start_date} – ${item.end_date}`
        : '';
});

/** Nama ikon Boxicon tanpa awalan `bx` — kolom kanban menambahkannya sendiri. */
const iconName = (icon) => (icon || 'bx-folder').trim().replace(/^bx\s+/, '');

const contentTabs = computed(() =>
    tabSettings.value
        .filter((setting) => setting.is_active !== false)
        .map((setting) => ({
            key: setting.tab_id,
            label: setting.tab_name,
            // `PageTabs` memasang nilai ini apa adanya, jadi harus lengkap `bx bx-…`.
            icon: `bx ${iconName(setting.icon)}`,
        }))
);

const activeSetting = computed(
    () => tabSettings.value.find((setting) => setting.tab_id === activeTab.value) ?? null
);

// `PageTabs` hanya menormalkan pilihan saat prop `query` dipakai; di sini tidak
// (URL-nya milik pita work base), jadi halaman yang harus menjaga agar tab aktif
// selalu ada — termasuk saat tabnya baru dibuat atau baru dihapus.
watch(
    contentTabs,
    (list) => {
        if (!list.some((tab) => tab.key === activeTab.value)) {
            activeTab.value = list[0]?.key ?? null;
        }
    },
    { immediate: true }
);

// ── Papan ───────────────────────────────────────────────────────────────

const employees = ref([]);
const localEmployees = ref([]);
const isLoading = ref(true);
const searchQuery = ref('');
/** Papan memuat karyawan resign/non-aktif sejak awal; centang ini hanya menyembunyikannya. */
const showInactive = ref(true);
const selectedIds = ref([]);
const draggedEmployeeId = ref(null);
const hasChanges = ref(false);

const isBatchModalOpen = ref(false);
const isSettingsOpen = ref(false);
const isImportOpen = ref(false);
const isExporting = ref(false);
const batchForm = ref({ employee_ids: [], employee_group_id: '', processing: false });

const fetchBoard = async () => {
    isLoading.value = true;

    try {
        // Buku yang sedang dipegang ikut dikirim: pindah tab = pindah isi papan.
        // Tanpa pita (hanya satu work base aktif), `work_base_id` tidak dikirim
        // sama sekali sehingga perilaku halaman tidak berubah.
        const params = new URLSearchParams();

        if (activeWorkBaseId.value) params.set('work_base_id', activeWorkBaseId.value);
        if (selectedPeriod.value) params.set('period', selectedPeriod.value);

        const query = params.toString();
        const response = await get(`${ENDPOINT}${query ? `?${query}` : ''}`);
        const data = response.data ?? {};

        employees.value = data.employees ?? [];
        groupsMaster.value = data.groups_master ?? [];
        tabSettings.value = data.tab_settings ?? [];
        periods.value = data.periods ?? [];
        period.value = data.period ?? null;

        if (data.period?.code && data.period.code !== selectedPeriod.value) {
            normalizingPeriod = true;
            selectedPeriod.value = data.period.code;
        }

        localEmployees.value = JSON.parse(JSON.stringify(employees.value));
        hasChanges.value = false;
        selectedIds.value = [];
    } catch (error) {
        notification.addNotification(error.message || 'Gagal memuat papan grouping.', 'error');
    } finally {
        isLoading.value = false;
    }
};

onMounted(async () => {
    // Daftar work base dimuat lebih dulu supaya pita tab tidak menormalkan URL
    // ke daftar yang belum lengkap (pola halaman Daftar Karyawan & Roster).
    await workBase.fetch();
    ready.value = true;

    fetchBoard();
});

// Pindah buku = pindah isi papan. `old === null` dilewati karena itu normalisasi
// URL saat pemuatan pertama, bukan pergantian tab.
watch(activeWorkBaseId, (val, old) => {
    if (!ready.value || old === null) return;
    fetchBoard();
});

watch(selectedPeriod, (val, old) => {
    if (val === old) return;

    if (normalizingPeriod) {
        normalizingPeriod = false;

        return;
    }

    if (!ready.value) return;
    fetchBoard();
});

// ── Kolom & isinya ──────────────────────────────────────────────────────

const columns = computed(() => {
    const setting = activeSetting.value;
    if (!setting) return [];

    // Warna kepala kolom tidak ikut dikirim: `KanbanColumn` menandai kolom
    // penampung dari `value === null` dan mengambil warnanya dari token
    // (`--primary` / `--text-soft`) — bukan dari gaya sebaris di halaman.
    const list = groupsMaster.value
        .filter((group) => group.group_label === setting.group_label && group.is_active !== false)
        .map((group) => ({
            label: group.name,
            value: group.id,
            icon: iconName(setting.icon),
        }));

    // Kolom penampung: karyawan yang belum masuk grup mana pun pada tab ini.
    // Selalu ada supaya tidak ada karyawan yang hilang dari papan.
    list.push({ label: 'Belum Ada Grup', value: UNGROUPED, icon: 'bx-help-circle' });

    return list;
});

const getEmployeesByValue = (value) => {
    let filtered = localEmployees.value;

    if (searchQuery.value) {
        const query = searchQuery.value.toLowerCase();
        filtered = filtered.filter(
            (employee) =>
                employee.name?.toLowerCase().includes(query) ||
                employee.nip?.toLowerCase().includes(query) ||
                employee.employee_code?.toLowerCase().includes(query) ||
                employee.nik?.toLowerCase().includes(query)
        );
    }

    // Karyawan resign/non-aktif tetap ada di muatan papan; centang di baris
    // pencarian hanya menyaring tampilannya.
    if (!showInactive.value) {
        filtered = filtered.filter((employee) => !employee.is_inactive);
    }

    const setting = activeSetting.value;

    // Penyaring tab (mis. hanya karyawan tetap) disimpan di `filters` tab itu.
    if (setting?.filters) {
        Object.keys(setting.filters).forEach((key) => {
            const allowedValues = setting.filters[key] || [];

            if (allowedValues.length > 0) {
                filtered = filtered.filter((employee) =>
                    allowedValues.includes(employee[key] ? String(employee[key]).toLowerCase() : '')
                );
            }
        });
    }

    return filtered.filter((employee) => (employee.dynamic_groups?.[activeTab.value] ?? UNGROUPED) === value);
};

// ── Geser & simpan ──────────────────────────────────────────────────────

const onDragStart = (id) => {
    if (!canEdit.value) return
    draggedEmployeeId.value = id;
};

const onDrop = (value) => {
    if (!canEdit.value) return
    if (!draggedEmployeeId.value || !activeTab.value) return;

    const employeeIds = selectedIds.value.includes(draggedEmployeeId.value)
        ? [...selectedIds.value]
        : [draggedEmployeeId.value];

    localEmployees.value = localEmployees.value.map((employee) => {
        if (!employeeIds.includes(employee.id)) return employee;

        return {
            ...employee,
            dynamic_groups: { ...(employee.dynamic_groups || {}), [activeTab.value]: value },
        };
    });

    hasChanges.value = true;
    draggedEmployeeId.value = null;
};

const saveChanges = async () => {
    const changes = localEmployees.value
        .filter((employee) => {
            const original = employees.value.find((row) => row.id === employee.id);
            const before = original?.dynamic_groups?.[activeTab.value] ?? UNGROUPED;
            const after = employee.dynamic_groups?.[activeTab.value] ?? UNGROUPED;

            return before !== after;
        })
        .map((employee) => ({
            employee_id: employee.id,
            group_id: employee.dynamic_groups?.[activeTab.value] ?? null,
        }));

    if (changes.length === 0) {
        hasChanges.value = false;

        return;
    }

    try {
        const response = await post(`${ENDPOINT}/bulk-update`, {
            tab: activeTab.value,
            work_base_id: activeWorkBaseId.value,
            period: selectedPeriod.value,
            changes,
        });

        // Ringkasan dari server disebutkan apa adanya: sebagian baris bisa gagal
        // (mis. karyawan sudah tidak aktif) tanpa membatalkan sisanya.
        const summary = response.data?.summary;
        const message = summary
            ? `Tersimpan: ${summary.updated} dipindah, ${summary.removed} dilepas, ${summary.unchanged} tidak berubah${summary.failed ? `, ${summary.failed} gagal` : ''}.`
            : 'Perubahan berhasil disimpan.';

        notification.addNotification(message, summary?.failed ? 'warning' : 'success');
        fetchBoard();
    } catch (error) {
        notification.addNotification(error.message || 'Gagal menyimpan perubahan.', 'error');
    }
};

const cancelChanges = () => {
    localEmployees.value = JSON.parse(JSON.stringify(employees.value));
    hasChanges.value = false;
    selectedIds.value = [];
};

const exportGroups = async () => {
    if (!activeWorkBaseId.value || isExporting.value) return;
    isExporting.value = true;

    try {
        const token = localStorage.getItem('token');
        const res = await fetch(`${ENDPOINT}/export?work_base_id=${activeWorkBaseId.value}`, {
            headers: { Authorization: `Bearer ${token}` },
        });
        if (!res.ok) throw new Error('Gagal export group karyawan.');

        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;

        const disposition = res.headers.get('Content-Disposition') || '';
        const nama = disposition.match(/filename="?([^"]+)"?/)?.[1];
        link.download = nama || `group-karyawan-${new Date().toISOString().slice(0, 10)}.xlsx`;

        document.body.appendChild(link);
        link.click();
        link.remove();
        URL.revokeObjectURL(url);
    } catch (error) {
        notification.addNotification(error.message || 'Gagal mengekspor group karyawan.', 'error');
    } finally {
        isExporting.value = false;
    }
};

// ── Pilih banyak & assign sekaligus ─────────────────────────────────────

const toggleSelection = (id) => {
    if (!canEdit.value) return
    const index = selectedIds.value.indexOf(id);
    if (index > -1) {
        selectedIds.value.splice(index, 1);
    } else {
        selectedIds.value.push(id);
    }
};

const selectAllInGroup = (groupEmployees) => {
    const ids = groupEmployees.map((employee) => employee.id);
    const allSelected = ids.every((id) => selectedIds.value.includes(id));

    if (allSelected) {
        selectedIds.value = selectedIds.value.filter((id) => !ids.includes(id));
    } else {
        selectedIds.value = [...new Set([...selectedIds.value, ...ids])];
    }
};

const activeTabGroups = computed(() =>
    groupsMaster.value.filter(
        (group) => group.group_label === activeSetting.value?.group_label && group.is_active !== false
    )
);

const openBatchAssign = () => {
    if (selectedIds.value.length === 0) return;

    batchForm.value.employee_ids = [...selectedIds.value];
    // SelectInput memakai `<select>` bawaan, yang selalu mengembalikan string —
    // jadi "Belum Ada Grup" diwakili string kosong dan diterjemahkan di `submitBatch()`.
    batchForm.value.employee_group_id = '';
    isBatchModalOpen.value = true;
};

const submitBatch = () => {
    const target = batchForm.value.employee_group_id === ''
        ? null
        : Number(batchForm.value.employee_group_id);

    localEmployees.value = localEmployees.value.map((employee) => {
        if (!batchForm.value.employee_ids.includes(employee.id)) return employee;

        return {
            ...employee,
            dynamic_groups: { ...(employee.dynamic_groups || {}), [activeTab.value]: target },
        };
    });

    hasChanges.value = true;
    isBatchModalOpen.value = false;
    selectedIds.value = [];
    batchForm.value = { employee_ids: [], employee_group_id: '', processing: false };

    saveChanges();
};
</script>

<template>
    <div class="ui-page">
        <!-- Pita tab work base: buku kerja yang sedang dipegang (`?tab=CODE`).
             Wajib anak pertama root — varian `strip` memakai margin negatif untuk
             membatalkan padding halaman (uistyle.md §4.10). -->
        <PageTabs :tabs="workBaseTabs" :query="'tab'" variant="strip" />

        <div class="ui-page-head">
            <div>
                <h1 class="ui-page-title">Grouping Karyawan</h1>
                <p class="ui-page-sub">
                    <template v-if="activeSetting">
                        Kolom “{{ activeSetting.tab_name }}” dari master group berlabel
                        {{ activeSetting.group_label || '—' }}
                    </template>
                    <template v-else>Kelola keanggotaan karyawan pada tiap grup</template>
                    <template v-if="activeWorkBaseLabel"> · {{ activeWorkBaseLabel }}</template>
                </p>
            </div>

            <div class="ui-toolbar">
                <BaseButton v-if="hasChanges" variant="ghost" @click="cancelChanges">Batal</BaseButton>
                <BaseButton v-if="hasChanges" variant="primary" @click="saveChanges">
                    Simpan Perubahan
                </BaseButton>

                <BaseButton
                    v-if="!hasChanges && selectedIds.length > 0"
                    variant="primary"
                    @click="openBatchAssign"
                >
                    <template #icon-left><i class="bx bx-move text-lg"></i></template>
                    Pindahkan {{ selectedIds.length }} Karyawan
                </BaseButton>

                <BaseButton
                    v-if="permission.canCreate('employee_grouping')"
                    variant="secondary"
                    :disabled="!activeWorkBaseId"
                    @click="isImportOpen = true"
                >
                    <template #icon-left><i class="bx bx-upload text-lg"></i></template>
                    Import
                </BaseButton>

                <BaseButton
                    variant="secondary"
                    :loading="isExporting"
                    :disabled="!activeWorkBaseId"
                    @click="exportGroups"
                >
                    <template #icon-left><i class="bx bx-download text-lg"></i></template>
                    Export
                </BaseButton>

                <BaseButton
                    v-if="permission.canUpdate('employee_grouping')"
                    variant="secondary"
                    @click="isSettingsOpen = true"
                >
                    <template #icon-left><i class="bx bx-cog text-lg"></i></template>
                    Pengaturan Grouping
                </BaseButton>
            </div>
        </div>

        <div v-if="isLoading" class="ui-empty">
            <div class="ui-spinner"></div>
            <p>Memuat papan…</p>
        </div>

        <!-- Papan tanpa tab: bukan galat, memang belum ada dimensi grouping yang
             diatur. Jalan keluarnya ditawarkan langsung di sini. -->
        <div v-else-if="contentTabs.length === 0" class="ui-empty">
            <i class="bx bx-layer"></i>
            <p>
                Belum ada tab grouping. Tab papan dibaca dari Master Group — tambahkan
                minimal satu master, lalu satu tab yang menunjuk labelnya.
            </p>
            <BaseButton
                v-if="permission.canUpdate('employee_grouping')"
                variant="primary"
                @click="isSettingsOpen = true"
            >
                <template #icon-left><i class="bx bx-cog text-lg"></i></template>
                Buka Pengaturan Grouping
            </BaseButton>
        </div>

        <template v-else>
            <!-- Tab konten: dimensi grouping yang sedang dilihat. -->
            <PageTabs v-model="activeTab" :tabs="contentTabs" />

            <!-- Baris penyaring: bentuk baku blok filter halaman
                 (uistyle.md §5 — `BaseCard padding="p-3"` berisi kontrol). -->
            <BaseCard padding="p-3">
                    <div class="flex flex-wrap items-center justify-between gap-3">
                        <p class="flex items-center gap-2 text-xs text-(--text-muted)">
                            <i class="bx bx-info-circle text-base shrink-0"></i>
                            Geser kartu antar kolom, lalu simpan. Kolom dibaca dari master group
                            berlabel tab ini.
                        </p>

                        <div class="flex flex-wrap items-center gap-3">
                            <div class="flex items-center gap-2">
                                <label
                                    for="grouping-period"
                                    class="text-xs font-medium text-(--text-muted) whitespace-nowrap"
                                >
                                    Periode
                                </label>
                                <select
                                    id="grouping-period"
                                    v-model="selectedPeriod"
                                    class="ui-select w-52"
                                >
                                    <option v-if="periodOptions.length === 0" :value="null" disabled>
                                        Belum ada periode
                                    </option>
                                    <option
                                        v-for="item in periodOptions"
                                        :key="item.value"
                                        :value="item.value"
                                    >
                                        {{ item.label }}
                                    </option>
                                </select>
                                <span
                                    v-if="periodRange"
                                    class="text-xs text-(--text-muted) whitespace-nowrap hidden lg:inline"
                                >
                                    {{ periodRange }}
                                </span>
                            </div>

                            <label class="flex items-center gap-2 text-xs font-medium text-(--text-muted) whitespace-nowrap cursor-pointer">
                                <input v-model="showInactive" type="checkbox" class="ui-checkbox" />
                                Tampilkan resign/non-aktif
                            </label>

                            <div class="relative w-full sm:w-72">
                                <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-(--text-muted)">
                                    <i class="bx bx-search text-lg"></i>
                                </span>
                                <input
                                    v-model="searchQuery"
                                    type="text"
                                    placeholder="Cari nama, PIN, atau NIK…"
                                    class="ui-input ui-input-icon"
                                />
                            </div>
                        </div>
                    </div>
                </BaseCard>

                <!-- Kolom berjajar mendatar, bukan petak yang turun ke bawah: papan
                     grouping dibaca kiri-ke-kanan sebagai satu deret grup. Kalau
                     totalnya lebih lebar daripada halaman, palang gulirnya muncul di
                     atas papan (lihat `HorizontalScroller`). -->
                <HorizontalScroller>
                    <KanbanColumn
                        v-for="column in columns"
                        :key="String(column.value)"
                        :category="column"
                        :employees="getEmployeesByValue(column.value)"
                        :selectedIds="selectedIds"
                        :draggedEmployeeId="draggedEmployeeId"
                        @drop="onDrop"
                        @dragstart="onDragStart"
                        @toggleSelection="toggleSelection"
                        @selectAllInGroup="selectAllInGroup"
                    />
                </HorizontalScroller>
        </template>

        <BaseModal
            :show="isBatchModalOpen"
            title="Pindahkan Karyawan ke Grup"
            @close="isBatchModalOpen = false"
        >
            <div class="space-y-4">
                <p class="text-sm text-(--text-muted)">
                    {{ batchForm.employee_ids.length }} karyawan terpilih akan dipindahkan pada tab
                    “{{ activeSetting?.tab_name }}”.
                </p>

                <SelectInput
                    v-model="batchForm.employee_group_id"
                    label="Pindahkan ke Grup"
                    :options="[
                        { value: '', label: 'Belum Ada Grup' },
                        ...activeTabGroups.map((group) => ({ value: group.id, label: group.name })),
                    ]"
                />
            </div>

            <template #footer>
                <BaseButton variant="ghost" @click="isBatchModalOpen = false">Batal</BaseButton>
                <BaseButton variant="primary" @click="submitBatch">Terapkan</BaseButton>
            </template>
        </BaseModal>

        <GroupingSettingsOffcanvas
            :show="isSettingsOpen"
            @close="isSettingsOpen = false"
            @saved="fetchBoard"
        />

        <GroupingImportModal
            :show="isImportOpen"
            :work-base-id="activeWorkBaseId"
            :work-base-label="activeWorkBaseLabel"
            @close="isImportOpen = false"
            @imported="fetchBoard"
        />
    </div>
</template>
