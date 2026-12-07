<template>
  <div class="space-y-4">
    <div class="flex items-start justify-between gap-4">
      <div>
        <h2 class="text-lg font-semibold text-(--text-main)">Role &amp; Izin</h2>
        <p class="text-sm text-(--text-muted)">Atur apa yang boleh dilakukan setiap role di ruang kerjanya.</p>
      </div>
      <BaseButton variant="secondary" :disabled="rolesLoading || matrixLoading" @click="reloadAll">
        <template #icon-left>
          <i class="bx bx-refresh text-lg" :class="{ 'animate-spin': rolesLoading || matrixLoading }"></i>
        </template>
        Muat ulang
      </BaseButton>
    </div>

    <div class="grid grid-cols-1 xl:grid-cols-[320px_minmax(0,1fr)] gap-4">
      <BaseCard padding="p-0" class="overflow-hidden">
        <div class="px-4 py-3 border-b border-(--border-soft)">
          <h3 class="text-sm font-semibold text-(--text-main)">Role</h3>
          <p class="text-xs text-(--text-muted)">{{ roles.length }} role</p>
        </div>

        <div v-if="rolesLoading" class="p-6 flex justify-center">
          <span class="loading loading-spinner text-(--primary)"></span>
        </div>

        <div v-else class="divide-y divide-(--border-soft) max-h-[65vh] overflow-auto">
          <button
            v-for="role in roles"
            :key="role.id"
            type="button"
            class="w-full text-left px-4 py-3 transition-colors"
            :class="selected?.id === role.id ? 'bg-(--primary)/5' : 'hover:bg-(--bg-elevated)'"
            @click="selectRole(role)"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-sm font-semibold text-(--text-main)">{{ roleLabel(role.name) }}</span>
              <Badge v-if="role.name === 'superadmin'" variant="primary">Penuh</Badge>
              <Badge v-else-if="role.name === 'management'" variant="neutral">View-only</Badge>
            </div>
            <div class="text-xs text-(--text-muted) mt-0.5">{{ role.name }}<span v-if="role.guard_name"> · {{ role.guard_name }}</span></div>
            <div class="text-xs text-(--text-soft) mt-1">
              {{ role.users_count || 0 }} pengguna · {{ role.scopes_count || 0 }} izin
            </div>
          </button>
          <div v-if="!roles.length" class="p-6 text-center text-sm text-(--text-muted)">Belum ada role.</div>
        </div>
      </BaseCard>

      <BaseCard padding="p-0" class="overflow-hidden">
        <div v-if="!selected" class="p-10 text-center text-sm text-(--text-muted)">Pilih role di kiri.</div>

        <template v-else>
          <div class="px-4 py-3 border-b border-(--border-soft) flex items-start justify-between gap-4">
            <div>
              <h3 class="text-base font-semibold text-(--text-main)">{{ roleLabel(selected.name) }}</h3>
              <p class="text-xs text-(--text-muted) mt-0.5">
                {{ selected.name }}<span v-if="selected.guard_name"> · {{ selected.guard_name }}</span>
                · {{ selected.users_count || 0 }} pengguna · {{ selected.scopes_count || 0 }} izin
              </p>
            </div>
            <Badge v-if="isSuperadminRole" variant="primary">Penuh</Badge>
            <Badge v-else-if="isManagementRole" variant="neutral">View-only</Badge>
          </div>

          <div v-if="isSuperadminRole" class="m-4 p-4 rounded-md border border-(--primary)/20 bg-(--primary)/5">
            <div class="flex items-center gap-2 text-sm font-semibold text-(--primary)">
              <i class="bx bx-info-circle text-lg"></i>
              Role ini memakai izin penuh
            </div>
            <p class="text-sm text-(--text-muted) mt-1">
              Akses sebenarnya berasal dari wildcard, bukan dari centang di bawah. Matriks tetap disunting untuk persiapan bila izin penuh dimatikan.
            </p>
          </div>

          <div v-if="loadError" class="m-4 p-4 rounded-md border border-(--danger)/20 bg-(--danger)/5 text-sm text-(--danger)">
            {{ loadError }}
          </div>

          <div v-else-if="matrixLoading" class="p-10 flex justify-center">
            <span class="loading loading-spinner text-(--primary)"></span>
          </div>

          <div v-else class="max-h-[60vh] overflow-auto">
            <table class="w-full text-sm">
              <thead class="sticky top-0 z-10 bg-(--bg-elevated) text-(--text-muted)">
                <tr>
                  <th class="text-left px-4 py-2 font-medium">Izin</th>
                  <th class="px-2 py-2 font-medium" title="Lihat">Lihat</th>
                  <th class="px-2 py-2 font-medium" title="Tambah">Tambah</th>
                  <th class="px-2 py-2 font-medium" title="Ubah">Ubah</th>
                  <th class="px-2 py-2 font-medium" title="Hapus">Hapus</th>
                </tr>
              </thead>
              <tbody>
                <template v-for="group in groups" :key="group.key">
                  <tr class="bg-(--bg-elevated)/70">
                    <td colspan="5" class="px-4 py-2 text-xs font-semibold uppercase tracking-wide text-(--text-muted)">
                      {{ group.label }} {{ groupChecked(group) }}/{{ group.resources.length }}
                    </td>
                  </tr>
                  <tr v-for="resource in group.resources" :key="resource.key" class="border-t border-(--border-soft)">
                    <td class="px-4 py-2">
                      <div class="font-medium text-(--text-main)">{{ resource.label }}</div>
                      <div class="text-xs text-(--text-soft)">{{ resource.key }}</div>
                    </td>
                    <td v-for="bit in bits" :key="bit" class="px-2 py-2 text-center">
                      <input
                        type="checkbox"
                        class="rounded text-(--primary) focus:ring-(--primary) border-(--border-soft) disabled:opacity-40"
                        :checked="checked(resource.key, bit)"
                        :disabled="disabled(resource, bit)"
                        @change="toggle(resource.key, bit, $event.target.checked)"
                      />
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>

          <div class="px-4 py-3 border-t border-(--border-soft) flex flex-wrap items-center justify-between gap-3">
            <span class="text-xs" :class="dirty ? 'text-(--text-muted)' : 'text-(--text-soft)'">
              {{ dirty ? 'Ada perubahan belum disimpan.' : 'Semua perubahan tersimpan.' }}
            </span>
            <div class="flex items-center gap-2">
              <BaseButton variant="ghost" :disabled="!dirty || saving" @click="reloadSelected">Batal</BaseButton>
              <BaseButton variant="primary" :disabled="!canSave || !dirty || saving" @click="save">
                <span v-if="saving" class="loading loading-spinner loading-sm mr-2"></span>
                Simpan matriks
              </BaseButton>
            </div>
          </div>
        </template>
      </BaseCard>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import BaseCard from '../../../../../Components/BaseCard.vue'
import BaseButton from '../../../../../Components/BaseButton.vue'
import Badge from '../../../../../Components/Badge.vue'
import { useApi } from '../../../../../composables/useApi'
import { useNotificationStore } from '../../../../../Stores/notification'
import { SCOPE_VIEW, SCOPE_CREATE, SCOPE_UPDATE, SCOPE_DELETE, hasScopeBits } from '../../../../../utils/permissionScopes'

const { get, put } = useApi()
const notificationStore = useNotificationStore()

const bits = [SCOPE_VIEW, SCOPE_CREATE, SCOPE_UPDATE, SCOPE_DELETE]
const roles = ref([])
const resources = ref([])
const selected = ref(null)
const scopes = ref({})
const original = ref({})
const rolesLoading = ref(true)
const matrixLoading = ref(false)
const saving = ref(false)
const catalogError = ref('')
const scopeError = ref('')
const catalogLoaded = ref(false)
const loadError = computed(() => catalogError.value || scopeError.value)

const ROLE_LABELS = {
  superadmin: 'Super Admin',
  management: 'Management',
  manajemen: 'Manajemen',
  hrmanager: 'HR Manager',
  hr_ast: 'HR Assistant',
  hrbranch: 'HR Branch',
  hrb_ast: 'HR Branch Assistant',
  adm_manager: 'Admin Manager',
  auditor: 'Auditor',
  pengawas: 'Pengawas',
  kasbon: 'Petugas Kasbon',
}

const GROUP_CONFIG = [
  {
    key: 'organisasi',
    label: 'Organisasi',
    resources: ['company_profile', 'work_bases', 'departments', 'positions', 'salary_grades', 'konstanta'],
  },
  { key: 'pengaturan', label: 'Pengaturan', resources: ['settings'] },
  { key: 'user', label: 'User Management', resources: ['admins'] },
  { key: 'kasbon', label: 'Kasbon', resources: ['kasbon'] },
  { key: 'cuti', label: 'Cuti', resources: ['leave', 'leave_types', 'leave_settings', 'leave_quota'] },
  { key: 'kehadiran', label: 'Kehadiran', resources: ['attendances', 'attendance_logs', 'attendance_export', 'overtime', 'consecutive_days', 'attendance_configs'] },
  { key: 'bpjs', label: 'BPJS', resources: ['bpjs_membership', 'bpjs_contributions', 'bpjs_configs', 'bpjs_export'] },
  { key: 'nonemployee', label: 'Non Karyawan', resources: ['non_employees', 'non_employee_income', 'non_employee_report', 'non_employee_export'] },
  { key: 'pph', label: 'PPh 21', resources: ['pph_roster', 'pph_configs', 'pph_report', 'pph_export'] },
  { key: 'payroll', label: 'Payroll', resources: ['payroll_periods', 'payroll_records', 'payroll_configs', 'payroll_payslips', 'payroll_thr', 'payroll_export', 'payroll_lock'] },
  { key: 'dashboard', label: 'Dashboard', resources: ['admin.dashboard', 'supervisor.dashboard', 'dashboard.switch'] },
]

const groups = computed(() => {
  const byKey = new Map(resources.value.map((resource) => [resource.key, resource]))
  const used = new Set()
  const out = []
  for (const config of GROUP_CONFIG) {
    const list = config.resources.map((key) => byKey.get(key)).filter(Boolean)
    list.forEach((resource) => used.add(resource.key))
    if (list.length) out.push({ key: config.key, label: config.label, resources: list })
  }
  const rest = resources.value.filter((resource) => !used.has(resource.key))
  if (rest.length) out.push({ key: 'lainnya', label: 'Lainnya', resources: rest })
  return out
})

const isSuperadminRole = computed(() => selected.value?.name === 'superadmin')
const isManagementRole = computed(() => selected.value?.name === 'management')
const dirty = computed(() => {
  const keys = new Set([...Object.keys(scopes.value), ...Object.keys(original.value)])
  for (const key of keys) {
    if (Number(scopes.value[key] || 0) !== Number(original.value[key] || 0)) return true
  }
  return false
})
const canSave = computed(() => !!selected.value && !isSuperadminRole.value && catalogLoaded.value && resources.value.length > 0 && !loadError.value)

function roleLabel(name) {
  if (!name) return ''
  if (ROLE_LABELS[name]) return ROLE_LABELS[name]
  return name.replace(/[_-]+/g, ' ').replace(/\b\w/g, (char) => char.toUpperCase())
}

async function fetchRoles() {
  rolesLoading.value = true
  try {
    const response = await get('/api/roles?all=1')
    roles.value = response.data || []
    if (selected.value) {
      selected.value = roles.value.find((role) => role.id === selected.value.id) || null
    }
    if (!selected.value && roles.value.length) {
      selected.value = roles.value[0]
    }
  } catch {
    notificationStore.addNotification('Gagal mengambil data role', 'error')
  } finally {
    rolesLoading.value = false
  }
}

async function fetchResources() {
  try {
    const response = await get('/api/rbac/resources')
    resources.value = response.data || []
    catalogLoaded.value = resources.value.length > 0
    catalogError.value = ''
  } catch {
    catalogLoaded.value = false
    resources.value = []
    notificationStore.addNotification('Gagal mengambil katalog resource', 'error')
    catalogError.value = 'Katalog resource tidak dapat dimuat. Pastikan backend sudah di-rebuild.'
  }
}

async function selectRole(role) {
  selected.value = role
  await loadSelectedScopes()
}

async function loadSelectedScopes() {
  if (!selected.value) return
  matrixLoading.value = true
  scopeError.value = ''
  scopes.value = {}
  original.value = {}
  try {
    const response = await get(`/api/roles/${selected.value.id}/scopes`)
    const data = response.data || {}
    scopes.value = { ...(data.scopes || {}) }
    original.value = { ...(data.scopes || {}) }
  } catch (error) {
    scopeError.value = error.response?.data?.message || 'Hak akses role tidak dapat dimuat.'
  } finally {
    matrixLoading.value = false
  }
}

async function reloadSelected() {
  await loadSelectedScopes()
}

async function reloadAll() {
  await Promise.all([fetchRoles(), fetchResources()])
  await loadSelectedScopes()
}

function checked(resourceKey, bit) {
  return hasScopeBits(scopes.value[resourceKey], bit)
}

function disabled(resource, bit) {
  if (isSuperadminRole.value) return true
  if (isManagementRole.value && bit !== SCOPE_VIEW) return true
  if (bit === SCOPE_CREATE && !resource.allow_create) return true
  if (bit === SCOPE_UPDATE && !resource.allow_update) return true
  if (bit === SCOPE_DELETE && !resource.allow_delete) return true
  if (bit !== SCOPE_VIEW && !checked(resource.key, SCOPE_VIEW)) return true
  return false
}

function toggle(resourceKey, bit, on) {
  let value = Number(scopes.value[resourceKey] || 0)
  if (bit === SCOPE_VIEW) {
    value = on ? (value | SCOPE_VIEW) : 0
  } else if (on) {
    value |= bit
  } else {
    value &= ~bit
  }
  scopes.value = { ...scopes.value, [resourceKey]: value }
}

function groupChecked(group) {
  return group.resources.filter((resource) => Number(scopes.value[resource.key] || 0) > 0).length
}

async function save() {
  if (!selected.value || !canSave.value || !dirty.value) return
  saving.value = true
  scopeError.value = ''
  try {
    await put(`/api/roles/${selected.value.id}/scopes`, { scopes: scopes.value })
    original.value = { ...scopes.value }
    notificationStore.addNotification('Matriks izin berhasil disimpan.', 'success')
    await fetchRoles()
    await loadSelectedScopes()
  } catch (error) {
    if (error.response?.status === 422) {
      const fields = error.response.data?.errors || {}
      scopeError.value = Object.values(fields).flat().join(' ')
    } else {
      scopeError.value = error.response?.data?.message || 'Gagal menyimpan matriks izin.'
    }
  } finally {
    saving.value = false
  }
}

onMounted(async () => {
  await Promise.all([fetchRoles(), fetchResources()])
  await loadSelectedScopes()
})
</script>
