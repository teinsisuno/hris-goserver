<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useApi } from '@/composables/useApi'
import { useNotification } from '@/composables/useNotification'
import { usePermissionStore } from '@/Stores/permission'
import { useAuthStore } from '@/Stores/auth'
import BaseButton from '@/Components/BaseButton.vue'
import BaseCard from '@/Components/BaseCard.vue'
import BaseModal from '@/Components/BaseModal.vue'
import Badge from '@/Components/Badge.vue'
import ItemRow from './Components/ItemRow.vue'
import FindingModal from './Components/FindingModal.vue'
import ProgressBar from './Components/ProgressBar.vue'
import SignatureModal from './Components/SignatureModal.vue'

const route = useRoute()
const router = useRouter()
const api = useApi()
const notification = useNotification()
const permission = usePermissionStore()
const auth = useAuthStore()

const id = computed(() => route.params.id)
const detail = ref(null)
const loading = ref(true)
const filters = ref({ q: '', status: '', backfill: false })
const savingItems = ref({})
const noteModal = ref({ show: false, item: null, party: 'dev', text: '' })
const findingModal = ref({ show: false, item: null, finding: null })
const signatureModal = ref({ show: false, party: 'dev' })
const signatureUrls = ref({})

const session = computed(() => detail.value?.session || {})
const progress = computed(() => detail.value?.progress || { ready: false, dev_done: 0, dev_total: 0, hr_done: 0, hr_total: 0, p0_active: 0, p1_active: 0, p2_active: 0, problems: [] })
const locked = computed(() => ['partially_signed', 'completed', 'cancelled'].includes(session.value.status))
const canDev = computed(() => permission.canUpdate('commissioning_dev'))
const canHr = computed(() => permission.canUpdate('commissioning_hr'))
const canManage = computed(() => permission.canUpdate('commissioning'))
const devSignature = computed(() => (detail.value?.signatures || []).find((sig) => sig.party === 'dev'))
const hrSignature = computed(() => (detail.value?.signatures || []).find((sig) => sig.party === 'hr'))
const signingClosed = computed(() => ['completed', 'cancelled'].includes(session.value.status))
const canSignDev = computed(() => progress.value.ready && !devSignature.value && !signingClosed.value && canDev.value)
const canSignHR = computed(() => progress.value.ready && !hrSignature.value && !signingClosed.value && canHr.value)

const statusLabel = (value) => ({
  in_progress: 'Berjalan',
  ready_to_sign: 'Siap Ditandatangani',
  partially_signed: 'Sebagian Ditandatangani',
  completed: 'Selesai',
  cancelled: 'Dibatalkan',
}[value] || value)

const statusVariant = (value) => {
  if (value === 'completed') return 'success'
  if (value === 'partially_signed') return 'warning'
  if (value === 'ready_to_sign') return 'info'
  if (value === 'cancelled') return 'danger'
  return 'primary'
}

const filteredSections = computed(() => {
  if (!detail.value) return []
  const q = filters.value.q.trim().toLowerCase()
  const status = filters.value.status
  return detail.value.sections
    .map((section) => ({
      ...section,
      pages: section.pages
        .map((page) => ({
          ...page,
          items: page.items.filter((item) => {
            if (filters.value.backfill && !item.is_backfill) return false
            if (status && item.dev_status !== status && item.hr_status !== status) return false
            if (!q) return true
            return [section.title, page.title, item.process_text]
              .some((value) => String(value || '').toLowerCase().includes(q))
          }),
        }))
        .filter((page) => page.items.length > 0),
    }))
    .filter((section) => section.pages.length > 0)
})

function findingsFor(item) {
  return (detail.value?.findings || []).filter((finding) => finding.session_item_id === item.id)
}

async function loadSignatureUrls() {
  for (const url of Object.values(signatureUrls.value)) URL.revokeObjectURL(url)
  signatureUrls.value = {}
  const token = localStorage.getItem('token')
  for (const signature of detail.value?.signatures || []) {
    try {
      const response = await fetch(`/api/v1/commissioning/sessions/${id.value}/signatures/${signature.party}/image`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      })
      if (!response.ok) continue
      const blob = await response.blob()
      signatureUrls.value = { ...signatureUrls.value, [signature.party]: URL.createObjectURL(blob) }
    } catch {
      // Gambar tanda tangan opsional; detail tetap tampil tanpa pratinjau.
    }
  }
}

async function onSigned() {
  signatureModal.value.show = false
  await load()
}

onBeforeUnmount(() => {
  for (const url of Object.values(signatureUrls.value)) URL.revokeObjectURL(url)
})

async function load() {
  loading.value = true
  try {
    const response = await api.get(`/api/v1/commissioning/sessions/${id.value}`)
    detail.value = response.data
    await loadSignatureUrls()
  } catch (error) {
    notification.error(error.message || 'Gagal memuat sesi commissioning.')
  } finally {
    loading.value = false
  }
}

async function updateItem(item, party, status) {
  const key = `${item.id}:${party}`
  if (savingItems.value[key]) return
  savingItems.value = { ...savingItems.value, [key]: true }
  try {
    const response = await api.put(`/api/v1/commissioning/sessions/${id.value}/items/${item.id}/${party}`, {
      status,
      note: party === 'dev' ? item.dev_note : item.hr_note,
      lock_version: item.lock_version,
    })
    Object.assign(item, response.data)
    detail.value.progress = response.progress
    if (['in_progress', 'ready_to_sign'].includes(detail.value.session.status)) {
      detail.value.session.status = response.progress.ready ? 'ready_to_sign' : 'in_progress'
    }
  } catch (error) {
    if (error.response?.status === 409) {
      notification.warning('Data berubah di sesi lain. Memuat ulang...')
      await load()
    } else {
      notification.error(error.message || 'Gagal menyimpan pemeriksaan.')
    }
  } finally {
    const next = { ...savingItems.value }
    delete next[key]
    savingItems.value = next
  }
}

function openNote(item, party) {
  noteModal.value = {
    show: true,
    item,
    party,
    text: party === 'dev' ? item.dev_note || '' : item.hr_note || '',
  }
}

async function saveNote() {
  const { item, party, text } = noteModal.value
  if (!item) return
  item[party === 'dev' ? 'dev_note' : 'hr_note'] = text
  noteModal.value.show = false
  await updateItem(item, party, party === 'dev' ? item.dev_status : item.hr_status)
}

function openFinding(item, finding = null) {
  findingModal.value = { show: true, item, finding }
}

async function onFindingSaved() {
  findingModal.value.show = false
  await load()
}

async function cancelSession() {
  if (!confirm('Batalkan sesi commissioning ini?')) return
  try {
    await api.post(`/api/v1/commissioning/sessions/${id.value}/cancel`, {})
    notification.success('Sesi dibatalkan.')
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal membatalkan sesi.')
  }
}

async function reopenSession() {
  const reason = window.prompt('Alasan membuka kembali sesi:')
  if (!reason) return
  try {
    await api.post(`/api/v1/commissioning/sessions/${id.value}/reopen`, { reason })
    notification.success('Sesi dibuka kembali.')
    await load()
  } catch (error) {
    notification.error(error.message || 'Gagal membuka sesi.')
  }
}

async function download(format) {
  try {
    const token = localStorage.getItem('token')
    const response = await fetch(`/api/v1/commissioning/sessions/${id.value}/export.${format}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!response.ok) throw new Error('Gagal mengunduh berkas.')
    const blob = await response.blob()
    const disposition = response.headers.get('content-disposition') || ''
    const match = disposition.match(/filename="?([^"]+)"?/)
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = match?.[1] || `commissioning.${format}`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  } catch (error) {
    notification.error(error.message || 'Gagal export commissioning.')
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-col lg:flex-row lg:items-start justify-between gap-4">
      <div class="flex items-start gap-4">
        <BaseButton variant="secondary" size="sm" @click="router.push('/admin/commissioning')">
          <template #icon-left><i class="bx bx-arrow-back text-lg"></i></template>
          Kembali
        </BaseButton>
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h1 class="text-2xl font-bold text-(--text-main)">{{ session.title || 'Commissioning' }}</h1>
            <Badge :variant="statusVariant(session.status)">{{ statusLabel(session.status) }}</Badge>
          </div>
          <p class="text-sm text-(--text-muted) mt-1">
            {{ session.template_code }} v{{ session.template_version }}
            <span v-if="session.app_version"> · {{ session.app_version }}</span>
            <span v-if="session.company_name"> · {{ session.company_name }}</span>
          </p>
        </div>
      </div>
      <div class="flex flex-wrap gap-2">
        <BaseButton variant="secondary" size="sm" @click="download('xlsx')">
          <template #icon-left><i class="bx bx-spreadsheet text-lg"></i></template>
          Export Excel
        </BaseButton>
        <BaseButton variant="secondary" size="sm" @click="download('pdf')">
          <template #icon-left><i class="bx bx-file text-lg"></i></template>
          Export PDF
        </BaseButton>
        <BaseButton v-if="canManage && !locked" variant="danger" size="sm" @click="cancelSession">Batalkan</BaseButton>
        <BaseButton v-if="auth.isSuperadmin && ['partially_signed', 'completed'].includes(session.status)" variant="warning" size="sm" @click="reopenSession">Reopen</BaseButton>
      </div>
    </div>

    <div v-if="loading" class="p-12 flex flex-col items-center justify-center">
      <div class="w-10 h-10 border-4 border-(--primary)/30 border-t-(--primary) rounded-full animate-spin mb-4"></div>
      <p class="text-(--text-muted)">Memuat sesi commissioning...</p>
    </div>

    <template v-else-if="detail">
      <BaseCard class="space-y-4">
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <ProgressBar label="Pemeriksaan Dev" :done="progress.dev_done" :total="progress.dev_total" />
          <ProgressBar label="Pemeriksaan HR" :done="progress.hr_done" :total="progress.hr_total" />
        </div>
        <div class="flex flex-wrap items-center gap-3 text-xs text-(--text-muted)">
          <span>Temuan aktif: <strong class="text-(--text-main)">{{ progress.findings_active }}</strong></span>
          <span class="text-(--danger)">P0: {{ progress.p0_active }}</span>
          <span class="text-(--warning)">P1: {{ progress.p1_active }}</span>
          <span>P2: {{ progress.p2_active }}</span>
          <span v-if="progress.ready" class="text-(--success) font-semibold">Gate siap ditandatangani</span>
        </div>
        <div v-if="progress.problems?.length" class="text-xs space-y-1">
          <p
            v-for="problem in progress.problems.slice(0, 5)"
            :key="problem"
            :class="problem.includes('belum diperiksa') ? 'text-(--text-muted)' : 'text-(--danger)'"
          >- {{ problem }}</p>
          <p v-if="progress.problems.length > 5" class="text-(--text-muted)">… {{ progress.problems.length - 5 }} masalah lain</p>
        </div>
      </BaseCard>

      <BaseCard class="space-y-4">
        <div class="flex items-center justify-between gap-2">
          <h2 class="text-base font-semibold text-(--text-main)">Tanda Tangan</h2>
          <span class="text-xs text-(--text-muted)">Dev dan HR menandatangani setelah gate siap.</span>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div class="rounded-lg border border-(--border-soft) p-3 space-y-2">
            <div class="flex items-center justify-between">
              <span class="font-semibold text-sm text-(--text-main)">Dev</span>
              <Badge :variant="devSignature ? 'success' : 'neutral'">{{ devSignature ? 'Sudah' : 'Belum' }}</Badge>
            </div>
            <template v-if="devSignature">
              <p class="text-sm text-(--text-main)">{{ devSignature.signer_name }}</p>
              <p class="text-xs text-(--text-muted)">{{ devSignature.method }} · {{ String(devSignature.signed_at).replace('T', ' ').slice(0, 16) }}</p>
              <img v-if="signatureUrls.dev" :src="signatureUrls.dev" alt="Tanda tangan Dev" class="h-24 max-w-full rounded border border-(--border-soft) bg-white object-contain" />
            </template>
            <BaseButton v-if="canSignDev" variant="primary" size="sm" @click="signatureModal = { show: true, party: 'dev' }">Tanda Tangan Dev</BaseButton>
          </div>
          <div class="rounded-lg border border-(--border-soft) p-3 space-y-2">
            <div class="flex items-center justify-between">
              <span class="font-semibold text-sm text-(--text-main)">HR</span>
              <Badge :variant="hrSignature ? 'success' : 'neutral'">{{ hrSignature ? 'Sudah' : 'Belum' }}</Badge>
            </div>
            <template v-if="hrSignature">
              <p class="text-sm text-(--text-main)">{{ hrSignature.signer_name }}</p>
              <p class="text-xs text-(--text-muted)">{{ hrSignature.method }} · {{ String(hrSignature.signed_at).replace('T', ' ').slice(0, 16) }}</p>
              <img v-if="signatureUrls.hr" :src="signatureUrls.hr" alt="Tanda tangan HR" class="h-24 max-w-full rounded border border-(--border-soft) bg-white object-contain" />
            </template>
            <BaseButton v-if="canSignHR" variant="primary" size="sm" @click="signatureModal = { show: true, party: 'hr' }">Tanda Tangan HR</BaseButton>
          </div>
        </div>
      </BaseCard>

      <div class="flex flex-col sm:flex-row gap-2">
        <input v-model="filters.q" type="text" class="ui-input w-full sm:w-80" placeholder="Cari proses, halaman, atau bagian..." />
        <select v-model="filters.status" class="ui-select w-full sm:w-48">
          <option value="">Semua status</option>
          <option value="pending">Belum</option>
          <option value="pass">Lulus</option>
          <option value="fail">Gagal</option>
          <option value="na">N/A</option>
        </select>
        <label class="flex items-center gap-2 text-sm text-(--text-muted)">
          <input v-model="filters.backfill" type="checkbox" class="ui-checkbox" />
          Hanya backfill
        </label>
      </div>

      <BaseCard padding="p-0" class="overflow-hidden">
        <details v-for="section in filteredSections" :key="section.no" class="border-b border-(--border-soft) last:border-b-0" open>
          <summary class="cursor-pointer px-4 py-3 bg-(--bg-elevated) font-semibold text-(--text-main)">
            {{ section.no }}. {{ section.title }}
          </summary>
          <div v-for="page in section.pages" :key="page.no">
            <div class="px-4 py-2 text-xs font-semibold uppercase tracking-wide text-(--text-muted) bg-(--bg-card) border-b border-(--border-soft)">
              {{ page.no }} {{ page.title }}
            </div>
            <ItemRow
              v-for="item in page.items"
              :key="item.id"
              :item="item"
              :findings="findingsFor(item)"
              :can-dev="canDev"
              :can-hr="canHr"
              :can-edit-findings="canDev || canHr || canManage"
              :readonly="locked"
              @update-dev="updateItem(item, 'dev', $event)"
              @update-hr="updateItem(item, 'hr', $event)"
              @note-dev="openNote(item, 'dev')"
              @note-hr="openNote(item, 'hr')"
              @add-finding="openFinding(item)"
              @edit-finding="openFinding(item, $event)"
            />
          </div>
        </details>
        <div v-if="filteredSections.length === 0" class="p-10 text-center text-(--text-muted)">
          Tidak ada proses yang cocok dengan filter.
        </div>
      </BaseCard>
    </template>

    <BaseModal :show="noteModal.show" title="Catatan Pemeriksaan" @close="noteModal.show = false">
      <div>
        <p class="text-sm text-(--text-main) mb-2">{{ noteModal.item?.process_text }}</p>
        <label class="block text-sm font-medium text-(--text-main) mb-1">Catatan {{ noteModal.party === 'dev' ? 'Dev' : 'HR' }}</label>
        <textarea v-model="noteModal.text" rows="4" class="ui-textarea w-full" />
      </div>
      <template #footer>
        <BaseButton variant="secondary" @click="noteModal.show = false">Batal</BaseButton>
        <BaseButton variant="primary" @click="saveNote">Simpan Catatan</BaseButton>
      </template>
    </BaseModal>

    <FindingModal
      :show="findingModal.show"
      :session-id="id"
      :item="findingModal.item"
      :finding="findingModal.finding"
      :can-dev="canDev"
      :can-hr="canHr"
      :can-manage="canManage"
      @close="findingModal.show = false"
      @saved="onFindingSaved"
    />

    <SignatureModal
      :show="signatureModal.show"
      :session-id="id"
      :party="signatureModal.party"
      :signer-name="auth.userName"
      @close="signatureModal.show = false"
      @signed="onSigned"
    />
  </div>
</template>
