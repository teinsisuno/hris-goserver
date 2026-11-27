<script setup>
/**
 * Kartu karyawan di papan grouping.
 *
 * Bentuknya mengikuti kartu papan penempatan (`Karyawan/Components/PlacementCard.vue`)
 * supaya kedua papan terbaca sama: avatar `bg-(--primary)/10` + `text-(--primary)`
 * (bukan `text-white` hardcode), PIN sebagai chip `--bg-elevated`, dan ukuran teks
 * dari skala Tailwind — bukan `text-[9px]`.
 *
 * Status yang tampil adalah `employment_status` dari riwayat kerja terakhir
 * (label + warna dari konstanta). Karyawan resign/non-aktif tetap memakai status
 * terakhirnya, jadi kartunya tetap terbaca saat checkbox "tampilkan resign" aktif.
 *
 * Klik kartu = memilih (bukan membuka detail); pemilihan ditandai centang di kanan
 * supaya tidak bergantung pada warna saja.
 */
import StatusBadge from '../../../../../Components/StatusBadge.vue';

const props = defineProps({
    employee: { type: Object, required: true },
    isSelected: { type: Boolean, default: false }
});

const emit = defineEmits(['dragstart', 'toggleSelection']);

const getInitials = (name) => {
    if (!name) return '?';
    return name
        .split(' ')
        .map(n => n[0])
        .slice(0, 1)
        .join('')
        .toUpperCase();
};

const handleDragStart = () => {
    // Data transfer tidak dipakai — papan menyimpan id yang diangkat di state induk.
    emit('dragstart', props.employee.id);
};
</script>

<template>
    <div
        draggable="true"
        @dragstart="handleDragStart"
        @click="emit('toggleSelection', employee.id)"
        :class="[
            'flex items-center gap-2 p-2 rounded-md border bg-(--bg-card) shadow-sm cursor-pointer transition-colors',
            isSelected
                ? 'border-(--primary) ring-1 ring-(--primary)/40'
                : 'border-(--border-soft) hover:border-(--primary)/50'
        ]"
    >
        <div class="shrink-0">
            <img
                v-if="employee.photo_url"
                :src="employee.photo_url"
                :alt="employee.name"
                class="w-9 h-9 rounded-full object-cover border border-(--border-soft)"
            />
            <div
                v-else
                class="w-9 h-9 rounded-full bg-(--primary)/10 text-(--primary) flex items-center justify-center font-bold text-xs"
            >
                {{ getInitials(employee.name) }}
            </div>
        </div>

        <div class="min-w-0 flex-grow">
            <h4 class="text-xs font-bold text-(--text-main) truncate">{{ employee.name }}</h4>
            <div class="flex flex-wrap items-center gap-1 mt-0.5">
                <span class="inline-block text-[11px] font-medium px-1.5 py-0.5 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted)">
                    PIN {{ employee.nip || '—' }}
                </span>
                <StatusBadge
                    v-if="employee.employment_status_label"
                    :label="employee.employment_status_label"
                    :warna="employee.employment_status_warna"
                    :kode="employee.employment_status"
                />
            </div>
        </div>

        <i
            v-if="isSelected"
            class="bx bx-check-circle text-base text-(--primary) shrink-0"
            aria-hidden="true"
        ></i>
    </div>
</template>
