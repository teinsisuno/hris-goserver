<script setup>
/**
 * Satu kolom papan grouping.
 *
 * Warna kepala kolom diambil dari token, bukan dari `color` yang dikirim halaman
 * (uistyle.md §0.3 melarang gaya sebaris berisi warna): kolom penampung
 * "Belum Ada Grup" — satu-satunya kolom ber-`value` null — memakai `--text-soft`,
 * sisanya `--primary`.
 *
 * Tinggi area jatuh dibatasi token `--table-max-h`, sama seperti area gulir tabel
 * (uistyle.md §10.2): papan memuat ratusan kartu, jadi kolom tidak boleh memanjang
 * tanpa batas. Angka `calc(100vh - …)` yang dulu ditulis di sini karena itu dihapus.
 */
import EmployeeCard from './EmployeeCard.vue';
import BaseButton from '../../../../../Components/BaseButton.vue';
import { computed } from 'vue';

const props = defineProps({
    category: { type: Object, required: true },
    employees: { type: Array, required: true },
    selectedIds: { type: Array, required: true },
    draggedEmployeeId: { type: [Number, String], default: null }
});

const emit = defineEmits(['drop', 'selectAllInGroup', 'dragstart', 'toggleSelection']);

const isUngrouped = computed(() => props.category.value === null);

// Ada kartu yang sedang diangkat — semua kolom menyala sebagai sasaran jatuh.
const isDragging = computed(() => props.draggedEmployeeId !== null);

const isAllSelected = computed(() => {
    if (props.employees.length === 0) return false;
    return props.employees.every(e => props.selectedIds.includes(e.id));
});

const handleDrop = () => {
    emit('drop', props.category.value);
};
</script>

<template>
    <div class="w-60 shrink-0 flex flex-col">
        <!-- Kepala kolom -->
        <div
            class="flex items-center justify-between gap-2 px-3 py-2 mb-2 rounded-md border-t-2 bg-(--bg-elevated)"
            :class="isUngrouped ? 'border-t-(--text-soft)' : 'border-t-(--primary)'"
        >
            <div class="flex items-center gap-2 min-w-0">
                <div
                    class="w-8 h-8 shrink-0 rounded-md flex items-center justify-center bg-(--bg-card) border border-(--border-soft)"
                    :class="isUngrouped ? 'text-(--text-muted)' : 'text-(--primary)'"
                >
                    <i :class="['bx', category.icon, 'text-lg']"></i>
                </div>
                <div class="min-w-0">
                    <p class="text-xs font-bold text-(--text-main) truncate">{{ category.label }}</p>
                    <p class="text-xs text-(--text-muted)">{{ employees.length }} orang</p>
                </div>
            </div>

            <BaseButton
                v-if="employees.length > 0"
                variant="ghost"
                size="sm"
                @click="emit('selectAllInGroup', employees)"
            >
                {{ isAllSelected ? 'Batalkan' : 'Pilih semua' }}
            </BaseButton>
        </div>

        <!-- Area jatuh -->
        <div
            class="flex-1 min-h-40 max-h-[var(--table-max-h)] space-y-2 p-2 rounded-md border-2 border-dashed overflow-y-auto transition-colors"
            :class="isDragging
                ? 'border-(--primary) bg-(--primary-soft)'
                : 'border-(--border-soft) bg-(--bg-elevated)'"
            @dragover.prevent
            @drop="handleDrop"
        >
            <EmployeeCard
                v-for="emp in employees"
                :key="emp.id"
                :employee="emp"
                :isSelected="selectedIds.includes(emp.id)"
                @dragstart="emit('dragstart', $event)"
                @toggleSelection="emit('toggleSelection', $event)"
            />

            <p v-if="employees.length === 0" class="py-8 text-center text-xs text-(--text-soft) italic">
                Geser karyawan ke sini
            </p>
        </div>
    </div>
</template>
