import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { api } from '../composables/useApi'
import {
  SCOPE_VIEW,
  SCOPE_CREATE,
  SCOPE_UPDATE,
  SCOPE_DELETE,
  hasScope,
} from '../utils/permissionScopes'

// Aksi yang hanya membaca. Permission dengan aksi lain dianggap mengubah data,
// jadi pemegangnya bukan user "baca saja" (dokumen 02 §4.5, dokumen 03 M1/M11).
const READ_ONLY_ACTIONS = ['view', 'export', 'print', 'switch']

export const useAuthStore = defineStore('auth', () => {
  const user = ref(null)
  const token = ref(localStorage.getItem('token') || null)

  const isAuthenticated = computed(() => !!token.value)
  const userName = computed(() => user.value?.name || '')

  // Nama role hanya untuk tampilan (label di topbar). Penentu akses = permission.
  const userRole = computed(() => {
    const role = user.value?.roles?.[0]
    if (role && typeof role === 'object') return role.name
    return role || null
  })

  // Role `superadmin` membuka beberapa jalur perbaikan data (mis. mengakhiri
  // karyawan nonaktif yang periode/terminasinya tertinggal tidak sinkron dari
  // impor). Ini bukan pengganti permission: endpoint tetap memeriksa izin.
  const isSuperadmin = computed(() => {
    if (user.value?.is_superadmin === true) return true
    const roles = user.value?.roles
    if (!Array.isArray(roles)) return false
    return roles.some((role) => (typeof role === 'object' ? role.name : role) === 'superadmin')
  })

  // Daftar permission dibaca dari /api/user. TIDAK ada daftar role→permission di
  // frontend (dokumen 02 K4, dokumen 03 M2/M3/M11).
  const permissions = computed(() => {
    const list = user.value?.permissions
    return Array.isArray(list) ? list : []
  })

  function can(permission) {
    if (!permission) return true
    if (isSuperadmin.value) return true
    return permissions.value.includes(permission)
  }

  function canAny(list = []) {
    return list.some((permission) => can(permission))
  }

  // Scope V/C/U/D per resource, dikirim backend di /api/user.
  const scopes = computed(() => {
    const map = user.value?.scopes
    return map && typeof map === 'object' ? map : {}
  })

  function canScope(resource, scope) {
    if (isSuperadmin.value) return true
    return hasScope(scopes.value, resource, scope)
  }

  const canView = (resource) => canScope(resource, SCOPE_VIEW)
  const canCreate = (resource) => canScope(resource, SCOPE_CREATE)
  const canUpdate = (resource) => canScope(resource, SCOPE_UPDATE)
  const canDelete = (resource) => canScope(resource, SCOPE_DELETE)
  const canProcess = (resource) => canScope(resource, SCOPE_CREATE) || canScope(resource, SCOPE_UPDATE)

  // "Baca saja" = tidak punya satu pun permission yang mengubah data.
  // Menggantikan flag baca-saja lama yang diturunkan dari nama role.
  const isReadOnly = computed(() => {
    if (isSuperadmin.value) return false
    return !permissions.value.some((permission) => {
      const action = String(permission).split(' ')[0]
      return !READ_ONLY_ACTIONS.includes(action)
    })
  })

  const canAccessCommissioning = computed(() => isSuperadmin.value
    || canView('commissioning')
    || canView('commissioning_dev')
    || canView('commissioning_hr'))
  const canAccessAdmin = computed(() => isSuperadmin.value || canView('admin.dashboard') || canAccessCommissioning.value)
  const canAccessSupervisor = computed(() => isSuperadmin.value || canView('supervisor.dashboard'))

  // Tombol pindah dashboard. Superadmin selalu bisa; user lain mengikuti
  // checkbox dashboard.switch di User Management.
  const canSwitchApplication = computed(() => isSuperadmin.value || canView('dashboard.switch'))

  // Rumah user (dokumen 02 §4.5). Null = belum diberi akses dashboard apa pun.
  const homeDashboard = computed(() => {
    const home = user.value?.home_dashboard
    if (home === 'admin' || home === 'supervisor') return home
    if (canAccessAdmin.value) return 'admin'
    if (canAccessSupervisor.value) return 'supervisor'
    return null
  })

  const homePath = computed(() => {
    if (canAccessCommissioning.value && !isSuperadmin.value && !canView('admin.dashboard')) {
      return '/admin/commissioning'
    }
    if (homeDashboard.value === 'admin') return '/admin'
    if (homeDashboard.value === 'supervisor') return '/supervisor'
    return '/login'
  })

  function setToken(value) {
    token.value = value
    if (value) {
      localStorage.setItem('token', value)
    } else {
      localStorage.removeItem('token')
    }
  }

  function clearSession() {
    setToken(null)
    user.value = null
  }

  async function login(credentials) {
    const data = await api('/api/login', {
      method: 'POST',
      body: JSON.stringify(credentials),
    })
    setToken(data.token)
    user.value = data.user
    return data
  }

  async function fetchUser() {
    try {
      const data = await api('/api/user')
      user.value = data.data || data
    } catch (error) {
      // 401 sudah ditangani useApi (sesi dibersihkan + diarahkan ke /login).
      if (error?.response?.status !== 401) {
        clearSession()
      }
    }
  }

  async function logout() {
    try {
      await api('/api/logout', { method: 'POST' })
    } catch {
      // Token mungkin sudah mati — tetap bersihkan sesi lokal.
    }
    clearSession()
  }

  async function logoutAll() {
    try {
      await api('/api/logout-all', { method: 'POST' })
    } catch {
      // idem
    }
    clearSession()
  }

  return {
    user,
    token,
    isAuthenticated,
    userRole,
    userName,
    isSuperadmin,
    permissions,
    scopes,
    can,
    canAny,
    canScope,
    canView,
    canCreate,
    canUpdate,
    canDelete,
    canProcess,
    isReadOnly,
    canAccessAdmin,
    canAccessSupervisor,
    canSwitchApplication,
    homeDashboard,
    homePath,
    login,
    fetchUser,
    logout,
    logoutAll,
    setToken,
    clearSession,
  }
})
