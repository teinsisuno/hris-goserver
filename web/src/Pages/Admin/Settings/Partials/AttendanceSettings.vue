<script setup>
import BaseCard from '../../../../Components/BaseCard.vue'
import BaseButton from '../../../../Components/BaseButton.vue'
</script>

<template>
  <div class="space-y-6">
    <div>
      <h2 class="text-lg font-medium text-(--text-main)">Pengaturan Absensi & Lembur</h2>
      <p class="text-sm text-(--text-muted)">
        Konfigurasi kehadiran dikelola di modul kehadiran agar aturan hitung, group, dan ekspor
        memakai satu sumber data.
      </p>
    </div>

    <BaseCard>
      <template #title>Konfigurasi Kehadiran</template>
      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div class="p-4 border border-(--border-soft) rounded-md bg-(--bg-main) flex items-center justify-between">
          <div>
            <h4 class="text-sm font-medium text-(--text-main)">Hitung Lembur dan UM</h4>
            <p class="text-xs text-(--text-muted)">Aturan kalkulasi, group, rate UM/OV, dan engine lembur.</p>
          </div>
          <BaseButton variant="ghost" size="sm" icon="bx bx-right-arrow-alt" @click="$router.push('/admin/attendance/hitung-lembur-dan-um')">
            Ke Menu
          </BaseButton>
        </div>

        <div class="p-4 border border-(--border-soft) rounded-md bg-(--bg-main) flex items-center justify-between">
          <div>
            <h4 class="text-sm font-medium text-(--text-main)">Aturan Lembur & Kalkulator</h4>
            <p class="text-xs text-(--text-muted)">Rule overtime dan konfigurasi kalkulator kehadiran.</p>
          </div>
          <BaseButton variant="ghost" size="sm" icon="bx bx-right-arrow-alt" @click="$router.push('/admin/payroll/configs')">
            Ke Menu
          </BaseButton>
        </div>

        <div class="p-4 border border-(--border-soft) rounded-md bg-(--bg-main) flex items-center justify-between">
          <div>
            <h4 class="text-sm font-medium text-(--text-main)">Pola Kerja & Shift</h4>
            <p class="text-xs text-(--text-muted)">Work pattern, shift, dan rotasi jadwal.</p>
          </div>
          <BaseButton variant="ghost" size="sm" icon="bx bx-right-arrow-alt" @click="$router.push('/admin/schedule/work-patterns')">
            Ke Menu
          </BaseButton>
        </div>
      </div>
    </BaseCard>
  </div>
</template>
