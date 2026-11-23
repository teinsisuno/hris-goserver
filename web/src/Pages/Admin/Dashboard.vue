<template>
  <!-- Premium Enterprise Dashboard — no short links -->
  <div class="ui-page">
    <!-- Header -->
    <div class="ui-page-head">
      <div class="min-w-0">
        <div class="flex items-center gap-2">
          <h1 class="ui-page-title leading-none">
            {{ greetingText }}, Admin
          </h1>
          <span class="hidden sm:inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-widest uppercase text-(--text-muted) bg-(--bg-elevated) border border-(--border-soft) px-2 py-0.5 rounded-full">
            <span class="w-1.5 h-1.5 rounded-full bg-(--success) animate-pulse"></span>
            Live
          </span>
        </div>
        <p class="ui-page-sub flex items-center gap-1.5">
          {{ formattedDate }} · KPI & aktivitas HRIS hari ini
        </p>
      </div>
      <div class="ui-toolbar">
        <span class="hidden md:inline text-[11px] text-(--text-soft)">Terakhir diperbarui baru saja</span>
        <BaseButton variant="secondary" size="sm" @click="fetchDashboard" :loading="loading">
          <template #icon-left>
            <IconRefresh class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          </template>
          Refresh
        </BaseButton>
      </div>
    </div>

    <!-- KPI Strip — dense, desktop-like -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
      <div
        v-for="card in statCards"
        :key="card.label"
        class="group relative overflow-hidden bg-(--bg-card) border border-(--border-soft) rounded-md p-4 hover:border-(--primary)/30 hover:shadow-md transition-all duration-300"
      >
        <div class="absolute left-0 top-0 bottom-0 w-[3px]" :class="card.accent"></div>
        <div class="absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none" :style="{ background: `radial-gradient(380px circle at 100% 0%, ${card.accentRGB} 0%, transparent 62%)` }"></div>

        <div class="flex items-start justify-between gap-3 relative">
          <div class="min-w-0 flex-1">
            <p class="text-[10px] font-bold tracking-widest uppercase text-(--text-muted)">{{ card.label }}</p>
            <div class="mt-1.5 flex items-baseline gap-2">
              <span class="text-[26px] font-extrabold tracking-tight text-(--text-main) leading-none">{{ card.value }}</span>
              <span v-if="card.label === 'Total Payroll'" class="text-[10px] font-bold px-1.5 py-0.5 rounded-full bg-(--success)/10 text-(--success) border border-(--success)/15">Aktif</span>
              <span v-else-if="card.label === 'Total Karyawan'" class="text-[10px] font-bold px-1.5 py-0.5 rounded-full bg-(--primary)/10 text-(--primary) border border-(--primary)/15">Aktif</span>
            </div>
            <p class="text-[11px] text-(--text-muted) mt-1 truncate">{{ card.sub }}</p>
          </div>
          <div class="w-9 h-9 rounded-md flex items-center justify-center shrink-0 border" :class="[card.iconBg, card.iconColor, 'border-current/10']">
            <component :is="card.icon" class="w-4 h-4" />
          </div>
        </div>

        <div class="mt-3 flex items-center justify-between gap-2">
          <svg class="w-[88px] h-6 opacity-70 group-hover:opacity-100 transition-opacity shrink-0" viewBox="0 0 100 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" :class="card.iconColor">
            <path :d="card.sparkline" />
          </svg>
          <span class="text-[11px] font-medium text-(--text-soft) group-hover:text-(--text-muted) transition-colors">Bulan ini</span>
        </div>
      </div>
    </div>

    <!-- Middle: Payroll chart 2/3 + Contracts 1/3 -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4 items-stretch">
      <!-- Payroll chart -->
      <div class="lg:col-span-2 flex">
        <BaseCard padding="p-4" class="h-full flex flex-col w-full">
          <template #title>
            <div class="flex items-center gap-2.5">
              <span class="w-8 h-8 rounded-md bg-(--success)/10 border border-(--success)/15 flex items-center justify-center text-(--success)">
                <IconChartBar class="w-4 h-4" />
              </span>
              <div>
                <div class="text-[13px] font-bold tracking-tight text-(--text-main) leading-none">Progress Gaji Bulanan</div>
                <div class="text-[11px] text-(--text-muted) font-medium">6 periode terakhir · pay_records</div>
              </div>
            </div>
          </template>
          <template #actions>
            <router-link to="/admin/statistik" class="inline-flex items-center gap-1 text-xs font-semibold text-(--primary) hover:text-(--primary-hover) bg-(--primary)/8 hover:bg-(--primary)/12 px-2.5 py-1 rounded-full transition-colors">
              Statistik <IconChevronRight class="w-3 h-3" />
            </router-link>
          </template>

          <div v-if="loading" class="py-10 text-center text-sm text-(--text-muted)">Memuat chart…</div>
          <div v-else-if="payrollChart.length === 0" class="py-10 text-center text-sm text-(--text-muted)">Belum ada data payroll.</div>
          <div v-else class="flex flex-col gap-3 flex-1">
            <div class="flex flex-wrap items-center gap-2 text-xs">
              <span class="inline-flex items-center gap-1.5 font-medium text-(--text-main)"><span class="w-2.5 h-2.5 rounded-full bg-[#2563eb]"></span> Kotor</span>
              <span class="inline-flex items-center gap-1.5 font-medium text-(--text-main)"><span class="w-2.5 h-2.5 rounded-full bg-[#10b981]"></span> Bersih</span>
              <span class="ml-auto text-[11px] font-semibold text-(--text-muted) bg-(--bg-elevated) border border-(--border-soft) px-2 py-0.5 rounded-full">max {{ chartMaxLabel }}</span>
            </div>

            <div class="relative bg-(--bg-elevated)/25 rounded-md border border-(--border-soft)/60 p-3 sm:p-4 flex flex-col flex-1 min-h-[220px]">
              <div class="relative flex items-stretch justify-between gap-2 sm:gap-3 flex-1">
                <div v-for="p in payrollChart" :key="p.period_id" class="flex-1 flex flex-col items-center justify-end min-w-0 group/bar">
                  <div class="relative flex items-end justify-center gap-1 w-full flex-1 min-h-[150px]">
                    <div class="absolute inset-x-0 top-6 bottom-0 pointer-events-none flex flex-col justify-between">
                      <div class="border-t border-dashed border-(--border-soft)/40"></div>
                      <div class="border-t border-dashed border-(--border-soft)/40"></div>
                      <div class="border-t border-dashed border-(--border-soft)/40"></div>
                      <div class="border-t border-(--border-soft)/30"></div>
                    </div>
                    <!-- tooltip -->
                    <div class="pointer-events-none absolute top-0 left-1/2 -translate-x-1/2 hidden group-hover/bar:flex flex-col items-center gap-0.5 z-10">
                      <div class="bg-(--bg-card) border border-(--border-soft) rounded-md shadow-lg px-2 py-1 whitespace-nowrap">
                        <div class="text-[11px] font-bold text-[#2563eb]">Kotor {{ formatRupiahShort(p.total_kotor) }}</div>
                        <div class="text-[11px] font-bold text-[#059669]">Bersih {{ formatRupiahShort(p.total_bersih) }}</div>
                      </div>
                      <div class="w-2 h-2 rotate-45 bg-(--bg-card) border-r border-b border-(--border-soft) -mt-1.5"></div>
                    </div>
                    <div class="flex flex-col items-center justify-end w-[24px] h-full">
                      <div v-if="p.total_kotor > 0" class="w-full rounded-t-md bg-gradient-to-t from-[#1d4ed8] to-[#3b82f6] shadow-[0_2px_8px_rgba(37,99,235,0.28)]" :style="{ height: barPx(p.total_kotor) }"></div>
                      <div v-else class="w-full rounded-t-md border border-dashed border-(--border-soft) bg-(--bg-card)/60" style="height:6px"></div>
                    </div>
                    <div class="flex flex-col items-center justify-end w-[24px] h-full">
                      <div v-if="p.total_bersih > 0" class="w-full rounded-t-md bg-gradient-to-t from-[#059669] to-[#34d399] shadow-[0_2px_8px_rgba(16,185,129,0.24)]" :style="{ height: barPx(p.total_bersih) }"></div>
                      <div v-else class="w-full rounded-t-md border border-dashed border-(--border-soft) bg-(--bg-card)/60" style="height:6px"></div>
                    </div>
                  </div>
                  <div class="text-center leading-tight mt-2.5">
                    <div class="text-[11px] font-bold text-(--text-main)">{{ p.label }}</div>
                    <div class="text-[10px] font-medium" :class="p.count>0 ? 'text-(--text-muted)' : 'text-(--text-soft)'">{{ p.count>0 ? p.count+' org' : '—' }}</div>
                  </div>
                </div>
              </div>
            </div>

            <div class="flex items-center justify-between pt-2.5 border-t border-(--border-soft)/50">
              <span class="text-xs text-(--text-muted)">Total 6 periode <b class="text-(--text-main)">{{ formatRupiahShort(chartTotalKotor) }}</b> · {{ payrollChart.reduce((a,c)=>a+c.count,0) }} data</span>
              <router-link to="/admin/payroll/gaji-karyawan" class="inline-flex items-center gap-1 text-xs font-bold text-(--primary) hover:gap-1.5 transition-all">
                Detail Gaji <IconChevronRight class="w-3 h-3" />
              </router-link>
            </div>
          </div>
        </BaseCard>
      </div>

      <!-- Contracts -->
      <div class="lg:col-span-1 flex">
        <BaseCard padding="p-4" class="h-full flex flex-col w-full">
          <template #title>
            <div class="flex items-center gap-2">
              <span class="w-8 h-8 rounded-md bg-(--primary)/10 border border-(--primary)/15 flex items-center justify-center text-(--primary)">
                <IconFileInvoice class="w-4 h-4" />
              </span>
              <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Kontrak Berakhir</span>
            </div>
          </template>
          <template #actions>
            <router-link to="/admin/employees/contracts" class="inline-flex items-center gap-1 text-[11px] font-semibold text-(--primary) hover:text-(--primary-hover) bg-(--primary)/8 hover:bg-(--primary)/12 px-2 py-1 rounded-full transition-colors">
              Semua <IconChevronRight class="w-3 h-3" />
            </router-link>
          </template>

          <div v-if="loading" class="py-8 text-center text-sm text-(--text-muted)">Memuat…</div>
          <div v-else-if="contractsExpiring.length===0" class="py-8 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Tidak ada kontrak 30 hari ke depan.</div>
          <div v-else class="divide-y divide-(--border-soft)/50 -mx-4 flex-1">
            <div v-for="item in contractsExpiring.slice(0,6)" :key="item.id" class="flex items-center gap-3 px-4 py-3 hover:bg-(--bg-elevated)/30 transition-colors">
              <div class="w-8 h-8 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted) flex items-center justify-center font-bold text-[11px] shrink-0 uppercase">
                {{ getInitials(item.employee_name) }}
              </div>
              <div class="flex-1 min-w-0">
                <div class="text-[13px] font-semibold leading-tight text-(--text-main) truncate">{{ item.employee_name }}</div>
                <div class="text-[11px] text-(--text-muted) truncate flex items-center gap-1">
                  <span class="truncate">{{ item.department }}</span>
                  <span class="w-1 h-1 rounded-full bg-(--border-soft) shrink-0"></span>
                  <span class="truncate">{{ item.contract_type }}</span>
                </div>
                <div class="text-[11px] text-(--text-soft)">{{ formatDateLong(item.end_date) }}</div>
              </div>
              <Badge :variant="sisaVariant(item.days_left)" class="shrink-0 text-[11px] px-1.5 py-0">{{ item.days_left }}h</Badge>
            </div>
          </div>
          <div v-if="contractsExpiring.length>6" class="pt-2.5 mt-auto border-t border-(--border-soft)/50 text-center">
            <span class="text-xs text-(--text-muted)">+{{ contractsExpiring.length-6 }} lainnya</span>
          </div>
        </BaseCard>
      </div>
    </div>

    <!-- Bottom: Audit log 2/3 + Birthdays 1/3 -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <div class="lg:col-span-2">
        <BaseCard padding="p-4" class="h-full flex flex-col">
          <template #title>
            <div class="flex items-center gap-2">
              <span class="w-8 h-8 rounded-md bg-(--primary)/10 border border-(--primary)/15 flex items-center justify-center text-(--primary)">
                <IconChartBar class="w-4 h-4" />
              </span>
              <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Aktivitas Terbaru</span>
            </div>
          </template>
          <template #actions>
            <span class="text-[11px] font-semibold tracking-widest uppercase text-(--text-muted) bg-(--bg-elevated) border border-(--border-soft) px-2 py-1 rounded-full">Audit Log</span>
          </template>

          <div v-if="loading" class="py-6 text-center text-sm text-(--text-muted)">Memuat…</div>
          <div v-else-if="recentAuditLogs.length===0" class="py-10 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Belum ada aktivitas.</div>
          <DataTable v-else :headers="auditHeaders" :items="recentAuditLogs">
            <template #item.user_name="{ item }">
              <div class="flex items-center gap-2">
                <div class="w-7 h-7 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted) flex items-center justify-center font-bold text-[10px] shrink-0 uppercase">{{ getInitials(item.user_name) }}</div>
                <span class="text-sm font-medium text-(--text-main) truncate max-w-[140px]">{{ item.user_name }}</span>
              </div>
            </template>
            <template #item.action="{ value }"><Badge :variant="actionVariant(value)" class="text-[11px]">{{ value }}</Badge></template>
            <template #item.module="{ item }">
              <div class="min-w-0 py-0.5">
                <p class="text-sm font-semibold text-(--text-main) leading-none">{{ item.module }}</p>
                <p class="text-[11px] text-(--text-muted) mt-1">{{ item.model_type }}</p>
              </div>
            </template>
            <template #item.created_at="{ value }"><span class="text-xs text-(--text-muted) font-medium whitespace-nowrap">{{ formatTime(value) }}</span></template>
          </DataTable>
        </BaseCard>
      </div>

      <div>
        <BaseCard padding="p-4" class="h-full flex flex-col">
          <template #title>
            <div class="flex items-center gap-2">
              <span class="w-8 h-8 rounded-md bg-(--warning)/10 border border-(--warning)/15 flex items-center justify-center text-(--warning)">
                <IconGift class="w-4 h-4" />
              </span>
              <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Ulang Tahun Bulan Ini</span>
            </div>
          </template>
          <div v-if="loading" class="py-6 text-center text-sm text-(--text-muted)">Memuat…</div>
          <div v-else-if="birthdays.length===0" class="py-8 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Tidak ada ultah bulan ini.</div>
          <div v-else class="space-y-2 max-h-[320px] overflow-y-auto pr-1 [&::-webkit-scrollbar]:w-1 [&::-webkit-scrollbar-thumb]:bg-(--border-soft) [&::-webkit-scrollbar-thumb]:rounded-full">
            <div v-for="emp in birthdays" :key="emp.id" class="flex items-center gap-2.5 p-2 rounded-md hover:bg-(--bg-elevated)/40 border border-transparent hover:border-(--border-soft) transition-colors">
              <div class="w-8 h-8 rounded-full bg-gradient-to-tr from-(--warning)/15 to-(--warning)/5 text-(--warning) border border-(--warning)/10 flex items-center justify-center shrink-0 text-xs">🎈</div>
              <div class="flex-1 min-w-0">
                <p class="text-sm font-semibold text-(--text-main) truncate leading-none">{{ emp.name }}</p>
                <p class="text-[11px] text-(--text-muted) truncate">{{ emp.department }}</p>
              </div>
              <span class="text-[11px] font-bold text-(--warning) bg-(--warning)/10 border border-(--warning)/10 px-2 py-0.5 rounded-full shrink-0">{{ formatBirthday(emp.dob) }}</span>
            </div>
          </div>
        </BaseCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useApi } from '../../composables/useApi.js'
import BaseCard from '../../Components/BaseCard.vue'
import DataTable from '../../Components/Table/DataTable.vue'
import Badge from '../../Components/Badge.vue'
import BaseButton from '../../Components/BaseButton.vue'
import {
  IconUsers,
  IconClock,
  IconDollarSign,
  IconRefresh,
  IconChevronRight,
  IconUmbrella,
  IconGift,
  IconFileInvoice,
  IconChartBar
} from '../../Components/Icons/index.js'

const { get } = useApi()

const loading = ref(true)
const stats = ref({ totalKaryawan: 0, cutiPeriodeIni: 0, izinPeriodeIni: 0, totalPayroll: 'Rp 0', totalPayrollMode: 'on_record' })
const contractsExpiring = ref([])
const recentAuditLogs = ref([])
const birthdays = ref([])
const payrollChart = ref([])

const chartMax = computed(() => Math.max(1, ...payrollChart.value.map(p => p.total_kotor)))
const chartMaxLabel = computed(() => formatRupiahShort(chartMax.value))
const chartTotalKotor = computed(() => payrollChart.value.reduce((s, p) => s + (p.total_kotor || 0), 0))
const PLOT_H = 150
function barPx(val) {
  if (!val || chartMax.value <= 1) return '4px'
  return Math.max(4, Math.round((val / chartMax.value) * PLOT_H)) + 'px'
}
function formatRupiahShort(n) {
  if (!n) return 'Rp 0'
  if (n >= 1_000_000_000) return 'Rp ' + (n / 1_000_000_000).toFixed(1).replace('.', ',') + ' M'
  if (n >= 1_000_000) return 'Rp ' + Math.round(n / 1_000_000) + ' Jt'
  if (n >= 1000) return 'Rp ' + Math.round(n / 1000) + ' Rb'
  return 'Rp ' + new Intl.NumberFormat('id-ID').format(Math.round(n))
}
function formatRupiahFull(n) {
  if (!n) return 'Rp 0'
  return 'Rp ' + new Intl.NumberFormat('id-ID').format(Math.round(n))
}

const greetingText = computed(() => {
  const hr = new Date().getHours()
  if (hr < 11) return 'Selamat Pagi'
  if (hr < 15) return 'Selamat Siang'
  if (hr < 19) return 'Selamat Sore'
  return 'Selamat Malam'
})
const formattedDate = computed(() => new Date().toLocaleDateString('id-ID', { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' }))

const statCards = computed(() => [
  { label: 'Total Karyawan', value: stats.value.totalKaryawan, sub: 'Karyawan aktif', icon: IconUsers, accent: 'bg-(--primary)', accentRGB: 'rgba(15,118,110,0.14)', iconBg: 'bg-(--primary)/10', iconColor: 'text-(--primary)', sparkline: 'M 5 18 Q 25 16, 50 13 T 95 4' },
  { label: 'Cuti Periode Ini', value: stats.value.cutiPeriodeIni, sub: 'CT bulan ini', icon: IconUmbrella, accent: 'bg-(--success)', accentRGB: 'rgba(5,150,105,0.14)', iconBg: 'bg-(--success)/10', iconColor: 'text-(--success)', sparkline: 'M 5 14 L 22 18 L 42 8 L 62 16 L 82 6 L 95 9' },
  { label: 'Izin Periode Ini', value: stats.value.izinPeriodeIni, sub: 'IZN bulan ini', icon: IconClock, accent: 'bg-(--warning)', accentRGB: 'rgba(217,119,6,0.14)', iconBg: 'bg-(--warning)/10', iconColor: 'text-(--warning)', sparkline: 'M 5 18 L 20 16 L 38 9 L 58 18 L 78 14 L 95 12' },
  { label: 'Total Payroll', value: stats.value.totalPayroll, sub: stats.value.totalPayrollMode === 'on_the_fly' ? 'Estimasi bulan berjalan' : 'Realisasi bulan ini', icon: IconDollarSign, accent: 'bg-(--primary-hover)', accentRGB: 'rgba(13,94,89,0.14)', iconBg: 'bg-(--primary-hover)/10', iconColor: 'text-(--primary-hover)', sparkline: 'M 5 18 Q 30 16, 55 10 T 95 3' },
])

const auditHeaders = [
  { key: 'user_name', label: 'User' },
  { key: 'action', label: 'Aksi' },
  { key: 'module', label: 'Detail' },
  { key: 'created_at', label: 'Waktu' },
]

function getInitials(name) {
  if (!name) return '?'
  const p = name.trim().split(/\s+/)
  if (p.length === 1) return p[0].slice(0,2).toUpperCase()
  return (p[0][0]+p[1][0]).toUpperCase()
}
function formatDateLong(d){ if(!d) return '-'; const x=new Date(d); return isNaN(x)?d:x.toLocaleDateString('id-ID',{day:'numeric',month:'short',year:'numeric'}) }
function formatTime(s){ if(!s) return '-'; const d=new Date(s); return isNaN(d)?s:d.toLocaleTimeString('id-ID',{hour:'2-digit',minute:'2-digit'})+' · '+d.toLocaleDateString('id-ID',{day:'numeric',month:'short'}) }
function formatBirthday(dob){
  if(!dob) return '-'
  const parts=dob.split('-')
  if(parts.length===3){
    const m=['Jan','Feb','Mar','Apr','Mei','Jun','Jul','Agu','Sep','Okt','Nov','Des']
    return `${parseInt(parts[2],10)} ${m[parseInt(parts[1],10)-1]||''}`
  }
  return dob
}
function sisaVariant(s){ if(s==null) return 'neutral'; if(s>14) return 'success'; if(s>=7) return 'warning'; return 'danger' }
function actionVariant(a){ switch(a){ case 'created': return 'success'; case 'updated': return 'info'; case 'deleted': return 'danger'; case 'approved': return 'success'; case 'rejected': return 'danger'; default: return 'neutral' } }

async function fetchDashboard(){
  loading.value=true
  try{
    const res=await get('/api/v1/dashboard')
    stats.value=res.stats
    contractsExpiring.value=res.contractsExpiring
    recentAuditLogs.value=res.recentAuditLogs
    birthdays.value=res.birthdays
    payrollChart.value=res.payrollChart??[]
  }catch(e){ console.error(e) }finally{ loading.value=false }
}
onMounted(fetchDashboard)
</script>
