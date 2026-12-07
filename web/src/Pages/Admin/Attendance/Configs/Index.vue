<template>
  <div>
    <div class="mb-6">
      <h1 class="text-xl font-semibold text-(--text-main)">Konfigurasi Kehadiran</h1>
      <p class="text-sm text-(--text-muted) mt-1">Aturan lembur dan konfigurasi kalkulasi kehadiran</p>
    </div>

    <div class="border-b border-(--border-soft) mb-6">
      <nav class="flex gap-0 -mb-px">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          :class="[
            'px-4 py-2.5 text-sm font-medium transition-colors border-b-2 rounded-t-md',
            activeTab === tab.key
              ? 'text-(--primary) border-(--primary)'
              : 'text-(--text-muted) border-transparent hover:text-(--text-main) hover:border-(--border-soft)',
          ]"
          @click="activeTab = tab.key"
        >
          {{ tab.label }}
        </button>
      </nav>
    </div>

    <fieldset class="mt-4" :disabled="!canManage">
      <OvertimeRulesTab v-if="activeTab === 'overtime'" />
      <CalculatorConfigsTab v-if="activeTab === 'calculator'" />
    </fieldset>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { usePermissionStore } from '@/Stores/permission'
import OvertimeRulesTab from './Tabs/OvertimeRulesTab.vue'
import CalculatorConfigsTab from './Tabs/CalculatorConfigsTab.vue'

const permission = usePermissionStore()
const canManage = permission.canUpdate('attendance_configs')
const activeTab = ref('overtime')
const tabs = [
  { key: 'overtime', label: 'Aturan Lembur' },
  { key: 'calculator', label: 'Konfigurasi Kalkulasi' },
]
</script>
