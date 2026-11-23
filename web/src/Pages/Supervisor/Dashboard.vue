<template>
  <!-- Supervisor Dashboard — premium, no short links -->
  <div class="ui-page">
    <!-- Header -->
    <div class="ui-page-head">
      <div class="min-w-0">
        <div class="flex items-center gap-2">
          <h1 class="ui-page-title leading-none">{{ greetingText }}</h1>
          <span class="hidden sm:inline-flex items-center gap-1.5 text-[11px] font-semibold tracking-widest uppercase text-(--text-muted) bg-(--bg-elevated) border border-(--border-soft) px-2 py-0.5 rounded-full">
            <span class="w-1.5 h-1.5 rounded-full bg-(--success) animate-pulse"></span>
            Supervisor
          </span>
        </div>
        <p class="ui-page-sub flex items-center gap-1.5">
          {{ formattedDate }} · Ringkasan tim Anda
        </p>
      </div>
      <div class="ui-toolbar">
        <BaseButton variant="secondary" size="sm" @click="refreshAll" :loading="loading">
          <template #icon-left><IconRefresh class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" /></template>
          Refresh
        </BaseButton>
      </div>
    </div>

    <!-- KPI — dense premium (hapus short link → langsung KPI) -->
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
            </div>
            <p class="text-[11px] text-(--text-muted) mt-1 truncate">{{ card.sub }}</p>
          </div>
          <div class="w-9 h-9 rounded-md flex items-center justify-center shrink-0 border border-current/10" :class="[card.iconBg, card.iconColor]">
            <component :is="card.icon" class="w-4 h-4" />
          </div>
        </div>
        <div class="mt-3 flex items-center justify-between gap-2">
          <svg class="w-[88px] h-6 opacity-70 group-hover:opacity-100 transition-opacity" viewBox="0 0 100 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" :class="card.iconColor"><path :d="card.sparkline" /></svg>
          <span class="text-[11px] font-medium text-(--text-soft) group-hover:text-(--text-muted)">Bulan ini</span>
        </div>
      </div>
    </div>

    <!-- Statistik Tim -->
    <BaseCard padding="p-4">
      <template #title>
        <div class="flex items-center gap-2.5">
          <span class="w-8 h-8 rounded-md bg-(--primary)/10 border border-(--primary)/15 flex items-center justify-center text-(--primary)"><IconChartBar class="w-4 h-4" /></span>
          <div>
            <div class="text-[13px] font-bold tracking-tight text-(--text-main) leading-none">Statistik Tim</div>
            <div class="text-[11px] text-(--text-muted) font-medium">attendance_autologs & supervisor_breakdowns</div>
          </div>
        </div>
      </template>

      <div v-if="loadingStatistik" class="py-10 text-center text-sm text-(--text-muted)">Memuat statistik…</div>
      <template v-else>
        <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
          <!-- Kehadiran -->
          <div class="lg:col-span-2 rounded-md border border-(--border-soft)/60 bg-(--bg-elevated)/20 p-4 flex flex-col">
            <div class="flex items-center justify-between gap-2">
              <span class="text-[11px] font-bold tracking-widest uppercase text-(--text-muted)">Kehadiran — {{ kehadiranMonthLabel }}</span>
              <select v-model="kehadiranBulan" @change="fetchStatistik" class="ui-select ui-btn-sm w-auto font-semibold">
                <option v-for="m in kehadiranMonths" :key="m.ym" :value="m.ym">{{ m.label }}</option>
              </select>
            </div>

            <div class="grid grid-cols-2 md:grid-cols-5 gap-2 mt-3">
              <div v-for="c in kehadiranChips" :key="c.label" class="rounded-md border border-(--border-soft) bg-(--bg-card) p-2.5">
                <div class="text-[10px] font-bold tracking-widest uppercase" :style="{ color: c.color }">{{ c.label }}</div>
                <div class="text-lg font-extrabold text-(--text-main) leading-none mt-1">{{ c.value }}</div>
              </div>
            </div>

            <div class="space-y-2 mt-4">
              <div v-for="bar in kehadiranChart" :key="bar.label" class="flex items-center gap-2.5">
                <span class="w-14 text-xs font-semibold text-(--text-main) text-right shrink-0">{{ bar.label }}</span>
                <div class="flex-1 h-6 rounded-full bg-(--bg-card) border border-(--border-soft) overflow-hidden">
                  <div class="h-full rounded-full flex items-center justify-end pr-2 transition-all duration-500" :style="{ width: khBarPct(bar.value)+'%', background: bar.color }">
                    <span v-if="bar.value>0" class="text-[11px] font-bold text-white">{{ bar.value }}</span>
                  </div>
                </div>
                <span class="w-10 text-xs font-medium text-(--text-muted) shrink-0">{{ khBarPct(bar.value) }}%</span>
              </div>
            </div>

            <div class="mt-4 flex-1">
              <div class="text-[11px] font-bold tracking-widest uppercase text-(--text-muted) mb-2">Hadir per hari</div>
              <div class="overflow-x-auto -mx-1 px-1">
                <div class="flex items-end gap-[2px] min-w-max pb-3 border-b border-(--border-soft)/50" style="height:96px">
                  <div v-for="d in kehadiranDaily" :key="d.date" class="flex flex-col items-center gap-1 w-[15px] shrink-0 h-full justify-end" :title="`${d.date}: ${d.present}/${d.total} hadir`">
                    <div v-if="d.total>0" class="w-full rounded-t-sm bg-[#10b981] transition-all" :style="{ height: Math.max(3, (d.present / kehadiranMaxDaily)*76)+'px' }"></div>
                    <div v-else class="w-full h-[3px] bg-(--border-soft)/60 rounded-sm"></div>
                    <span class="text-[8px] font-medium" :class="d.total>0 ? 'text-(--text-muted)' : 'text-(--text-soft)'">{{ d.label }}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- Payroll donut -->
          <div class="rounded-md border border-(--border-soft) bg-(--bg-card) p-4 flex flex-col">
            <div class="flex items-center justify-between gap-2">
              <span class="text-[11px] font-bold tracking-widest uppercase text-(--text-muted)">Gaji per Jabatan</span>
              <select v-model="payrollBulan" @change="fetchStatistik" class="h-8 px-2 rounded-md border border-(--border-soft) bg-(--bg-elevated) text-xs font-semibold text-(--text-main) focus:outline-none focus:ring-2 focus:ring-(--primary)/20">
                <option v-for="m in payrollMonths" :key="m.ym" :value="m.ym">{{ m.label }}</option>
              </select>
            </div>
            <div v-if="!payrollPie.length" class="py-10 text-center text-sm text-(--text-soft) border border-dashed border-(--border-soft) rounded-md mt-3 bg-(--bg-elevated)/20">Belum ada breakdown.</div>
            <template v-else>
              <div class="relative w-full max-w-[180px] mx-auto mt-3">
                <svg viewBox="0 0 120 120" class="w-full">
                  <g transform="rotate(-90 60 60)">
                    <circle v-for="(seg,i) in payrollPie" :key="i" cx="60" cy="60" :r="PIE_R" fill="none" :stroke="seg.color" :stroke-width="PIE_STROKE" :stroke-dasharray="`${seg.len} ${seg.gap}`" :stroke-dashoffset="seg.offset" class="transition-all duration-500" />
                  </g>
                </svg>
                <div class="absolute inset-0 flex flex-col items-center justify-center text-center">
                  <div class="text-[10px] font-bold tracking-widest uppercase text-(--text-muted)">Total</div>
                  <div class="text-[13px] font-extrabold text-(--text-main) leading-tight" dir="ltr">{{ formatRupiahShort(payrollTotal) }}</div>
                  <div class="text-[10px] text-(--text-soft)">{{ payrollMonthLabel }}</div>
                </div>
              </div>
              <div class="mt-3 space-y-1.5 max-h-[180px] overflow-y-auto pr-1 [&::-webkit-scrollbar]:w-1 [&::-webkit-scrollbar-thumb]:bg-(--border-soft) [&::-webkit-scrollbar-thumb]:rounded-full">
                <div v-for="(seg,i) in payrollPie" :key="i" class="flex items-center justify-between gap-2 text-sm py-1 border-b border-(--border-soft)/40 last:border-0">
                  <span class="flex items-center gap-1.5 font-medium text-(--text-main) min-w-0">
                    <span class="w-2 h-2 rounded-full shrink-0" :style="{ background: seg.color }"></span>
                    <span class="truncate text-xs">{{ seg.position }}</span>
                    <span class="text-[10px] text-(--text-soft) shrink-0">({{ seg.count }})</span>
                  </span>
                  <span class="font-bold text-(--text-main) shrink-0 text-xs" dir="ltr">{{ formatRupiahShort(seg.gaji) }}</span>
                </div>
              </div>
            </template>
          </div>
        </div>
      </template>
    </BaseCard>

    <!-- Bottom 3 col -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <BaseCard padding="p-4" class="flex flex-col max-h-[460px]">
        <template #title>
          <div class="flex items-center gap-2">
            <span class="w-8 h-8 rounded-md bg-(--primary)/10 border border-(--primary)/15 flex items-center justify-center text-(--primary)"><IconFileInvoice class="w-4 h-4" /></span>
            <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Kontrak Berakhir</span>
          </div>
        </template>
        <template #actions>
          <router-link to="/supervisor/employee-data/kontrak-kerja" class="inline-flex items-center gap-1 text-[11px] font-semibold text-(--primary) bg-(--primary)/8 hover:bg-(--primary)/12 px-2 py-1 rounded-full transition-colors">Semua <IconChevronRight class="w-3 h-3" /></router-link>
        </template>
        <div v-if="loading" class="py-8 text-center text-sm text-(--text-muted)">Memuat…</div>
        <div v-else-if="contractsExpiring.length===0" class="py-8 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Tidak ada kontrak 30 hari ke depan.</div>
        <div v-else class="space-y-2 flex-1 min-h-0 overflow-y-auto pr-1 [&::-webkit-scrollbar]:w-1 [&::-webkit-scrollbar-thumb]:bg-(--border-soft) [&::-webkit-scrollbar-thumb]:rounded-full">
          <div v-for="c in contractsExpiring" :key="c.id" class="flex items-center gap-2.5 p-2 rounded-md hover:bg-(--bg-elevated)/30 border border-transparent hover:border-(--border-soft) transition-colors">
            <div class="w-8 h-8 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted) flex items-center justify-center font-bold text-[11px] shrink-0 uppercase">{{ getInitials(c.employee_name) }}</div>
            <div class="flex-1 min-w-0">
              <p class="text-sm font-semibold text-(--text-main) truncate leading-none">{{ c.employee_name }}</p>
              <p class="text-[11px] text-(--text-muted) truncate">{{ c.contract_type }} · {{ c.department }}</p>
              <p class="text-[11px] text-(--text-soft)">{{ formatDateShort(c.end_date) }}</p>
            </div>
            <Badge :variant="sisaVariant(c.days_left)" class="shrink-0 text-[11px] px-1.5 py-0">{{ c.days_left }}h</Badge>
          </div>
        </div>
      </BaseCard>

      <BaseCard padding="p-4" class="flex flex-col max-h-[460px]">
        <template #title>
          <div class="flex items-center gap-2">
            <span class="w-8 h-8 rounded-md bg-(--primary)/10 border border-(--primary)/15 flex items-center justify-center text-(--primary)"><IconChartBar class="w-4 h-4" /></span>
            <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Aktivitas Terbaru</span>
          </div>
        </template>
        <template #actions><span class="text-[11px] font-semibold tracking-widest uppercase text-(--text-muted) bg-(--bg-elevated) border border-(--border-soft) px-2 py-1 rounded-full">Audit Log</span></template>
        <div v-if="loading" class="py-8 text-center text-sm text-(--text-muted)">Memuat…</div>
        <div v-else-if="recentAuditLogs.length===0" class="py-8 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Belum ada aktivitas.</div>
        <div v-else class="flex-1 min-h-0 overflow-y-auto -mx-1 px-1">
          <DataTable :headers="auditHeaders" :items="recentAuditLogs">
            <template #item.user_name="{ item }">
              <div class="flex items-center gap-2">
                <div class="w-7 h-7 rounded-md bg-(--bg-elevated) border border-(--border-soft) text-(--text-muted) flex items-center justify-center font-bold text-[10px] shrink-0 uppercase">{{ getInitials(item.user_name) }}</div>
                <span class="text-sm font-medium text-(--text-main) truncate max-w-[110px]">{{ item.user_name }}</span>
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
        </div>
      </BaseCard>

      <BaseCard padding="p-4" class="flex flex-col max-h-[460px]">
        <template #title>
          <div class="flex items-center gap-2">
            <span class="w-8 h-8 rounded-md bg-(--warning)/10 border border-(--warning)/15 flex items-center justify-center text-(--warning)"><IconGift class="w-4 h-4" /></span>
            <span class="text-[13px] font-bold tracking-tight text-(--text-main)">Ulang Tahun</span>
          </div>
        </template>
        <div v-if="loading" class="py-8 text-center text-sm text-(--text-muted)">Memuat…</div>
        <div v-else-if="birthdays.length===0" class="py-8 text-center text-sm text-(--text-muted) border border-dashed border-(--border-soft) rounded-md bg-(--bg-elevated)/20">Tidak ada ultah bulan ini.</div>
        <div v-else class="space-y-2 flex-1 min-h-0 overflow-y-auto pr-1 [&::-webkit-scrollbar]:w-1 [&::-webkit-scrollbar-thumb]:bg-(--border-soft) [&::-webkit-scrollbar-thumb]:rounded-full">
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
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { useApi } from '../../composables/useApi.js'
import BaseCard from '../../Components/BaseCard.vue'
import DataTable from '../../Components/Table/DataTable.vue'
import Badge from '../../Components/Badge.vue'
import BaseButton from '../../Components/BaseButton.vue'
import { IconUsers, IconCalendarCheck, IconClock, IconRefresh, IconChevronRight, IconGift, IconFileInvoice, IconChartBar } from '../../Components/Icons/index.js'

const { get } = useApi()
const loading = ref(true)
const stats = ref({ totalKaryawan: 0, hadirHariIni: 0, menungguCuti: 0, totalPayroll: 'Rp 0', totalPayrollMode: 'on_record' })
const contractsExpiring = ref([])
const recentAuditLogs = ref([])
const birthdays = ref([])
const statistik = ref(null)
const kehadiranBulan = ref(new Date().toISOString().slice(0,7))
const payrollBulan = ref(new Date().toISOString().slice(0,7))
const loadingStatistik = ref(false)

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
  { label: 'Hadir Hari Ini', value: stats.value.hadirHariIni, sub: `dari ${stats.value.totalKaryawan} karyawan`, icon: IconCalendarCheck, accent: 'bg-(--success)', accentRGB: 'rgba(5,150,105,0.14)', iconBg: 'bg-(--success)/10', iconColor: 'text-(--success)', sparkline: 'M 5 15 L 20 18 L 40 8 L 60 12 L 80 6 L 95 4' },
  { label: 'Menunggu Cuti', value: stats.value.menungguCuti, sub: 'Perlu persetujuan', icon: IconClock, accent: 'bg-(--warning)', accentRGB: 'rgba(217,119,6,0.14)', iconBg: 'bg-(--warning)/10', iconColor: 'text-(--warning)', sparkline: 'M 5 18 L 22 14 L 42 10 L 62 18 L 82 12 L 95 9' },
  { label: 'Total Payroll', value: stats.value.totalPayroll, sub: stats.value.totalPayrollMode === 'on_the_fly' ? 'Estimasi bulan ini' : 'Bulan ini', icon: IconFileInvoice, accent: 'bg-(--primary-hover)', accentRGB: 'rgba(13,94,89,0.14)', iconBg: 'bg-(--primary-hover)/10', iconColor: 'text-(--primary-hover)', sparkline: 'M 5 18 Q 30 16, 55 10 T 95 3' },
])

const auditHeaders = [
  { key: 'user_name', label: 'User' },
  { key: 'action', label: 'Aksi' },
  { key: 'module', label: 'Detail' },
  { key: 'created_at', label: 'Waktu' },
]
function getInitials(n){ if(!n) return '?'; const p=n.trim().split(/\s+/); return p.length===1 ? p[0].slice(0,2).toUpperCase() : (p[0][0]+p[1][0]).toUpperCase() }
function formatDateShort(d){ if(!d) return '-'; const x=new Date(d); return isNaN(x)?d:x.toLocaleDateString('id-ID',{day:'numeric',month:'short'}) }
function formatTime(s){ if(!s) return '-'; const d=new Date(s); return isNaN(d)?s:d.toLocaleTimeString('id-ID',{hour:'2-digit',minute:'2-digit'})+' · '+d.toLocaleDateString('id-ID',{day:'numeric',month:'short'}) }
function formatBirthday(dob){
  if(!dob) return '-'
  const p=dob.split('-')
  if(p.length===3){ const m=['Jan','Feb','Mar','Apr','Mei','Jun','Jul','Agu','Sep','Okt','Nov','Des']; return `${parseInt(p[2],10)} ${m[parseInt(p[1],10)-1]||''}` }
  return dob
}
function sisaVariant(s){ if(s==null) return 'neutral'; if(s>14) return 'success'; if(s>=7) return 'warning'; return 'danger' }
function actionVariant(a){ switch(a){ case 'created': return 'success'; case 'updated': return 'info'; case 'deleted': return 'danger'; case 'approved': return 'success'; case 'rejected': return 'danger'; default: return 'neutral' } }

async function fetchDashboard(){
  loading.value=true
  try{
    const res=await get('/api/v1/supervisor/dashboard')
    stats.value=res.stats
    contractsExpiring.value=res.contractsExpiring
    recentAuditLogs.value=res.recentAuditLogs
    birthdays.value=res.birthdays
  }catch(e){ console.error(e) }finally{ loading.value=false }
}
async function fetchStatistik(){
  loadingStatistik.value=true
  try{
    const res=await get(`/api/v1/supervisor/dashboard/statistik?kehadiran_month=${kehadiranBulan.value}&payroll_month=${payrollBulan.value}`)
    statistik.value=res
    const khValid=res.kehadiran.months?.some(m=>m.ym===kehadiranBulan.value)
    if(!khValid && res.kehadiran.months?.length) kehadiranBulan.value=res.kehadiran.months[0].ym
    const payValid=res.payroll.months?.some(m=>m.ym===payrollBulan.value)
    if(!payValid && res.payroll.months?.length) payrollBulan.value=res.payroll.months[0].ym
  }catch(e){ console.error(e) }finally{ loadingStatistik.value=false }
}
function refreshAll(){ fetchDashboard(); fetchStatistik() }
function formatRupiahShort(n){
  if(!n) return 'Rp 0'
  if(n>=1_000_000_000) return 'Rp '+(n/1_000_000_000).toFixed(1).replace('.',',')+' M'
  if(n>=1_000_000) return 'Rp '+Math.round(n/1_000_000)+' Jt'
  if(n>=1000) return 'Rp '+Math.round(n/1000)+' Rb'
  return 'Rp '+new Intl.NumberFormat('id-ID').format(Math.round(n))
}
const kehadiranMonths = computed(()=> statistik.value?.kehadiran?.months || [])
const kehadiranMonthLabel = computed(()=> statistik.value?.kehadiran?.month_label || '')
const kehadiranChart = computed(()=> statistik.value?.kehadiran?.chart || [])
const kehadiranDaily = computed(()=> statistik.value?.kehadiran?.daily_trend || [])
const kehadiranMaxDaily = computed(()=> Math.max(1, ...kehadiranDaily.value.map(d=>d.total)))
const kehadiranChips = computed(()=>{
  const s=statistik.value?.kehadiran?.summary
  if(!s) return []
  return [
    { label:'Total', value:s.total, color:'#94a3b8' },
    { label:'Hadir', value:s.present, color:'#10b981' },
    { label:'Absen', value:s.absent, color:'#ef4444' },
    { label:'Cuti', value:s.leave, color:'#3b82f6' },
    { label:'Sakit/Izin', value:(s.sakit||0)+(s.izin||0), color:'#f59e0b' },
  ]
})
function khBarPct(v){ const t=statistik.value?.kehadiran?.summary?.total || 1; return t?Math.round(v/t*100):0 }
const payrollMonths = computed(()=> statistik.value?.payroll?.months || [])
const payrollMonthLabel = computed(()=> statistik.value?.payroll?.month_label || '')
const payrollTotal = computed(()=> statistik.value?.payroll?.total || 0)
const PIE_R=40, PIE_STROKE=18
const PIE_COLORS=['#2563eb','#10b981','#f59e0b','#8b5cf6','#ef4444','#06b6d4','#ec4899','#84cc16','#f97316','#64748b','#14b8a6','#a855f7','#eab308','#3b82f6','#22c55e','#f43f5e','#6366f1','#0ea5e9','#d946ef','#a3e635','#fb7185','#a78bfa','#34d399','#fbbf24']
const payrollPie = computed(()=>{
  if(!statistik.value?.payroll?.data?.length) return []
  const total=statistik.value.payroll.total||1
  const C=2*Math.PI*PIE_R
  let run=0
  return statistik.value.payroll.data.map((d,i)=>{
    const frac=total>0?Math.max(0,d.gaji/total):0
    const len=frac*C
    const seg={ ...d, color:PIE_COLORS[i%PIE_COLORS.length], len, gap:Math.max(0,C-len), offset:-run }
    run+=len
    return seg
  })
})
watch(kehadiranBulan, fetchStatistik)
watch(payrollBulan, fetchStatistik)
onMounted(refreshAll)
</script>
