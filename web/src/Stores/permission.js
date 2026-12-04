import { defineStore } from 'pinia'
import { useAuthStore } from './auth'

/**
 * Penentu akses & tampilan = permission yang dimiliki user, dibaca dari /api/user.
 * Frontend tidak menyimpan daftar role→permission sendiri (dokumen 03 M2, M3, M11).
 * Semua penetapan dilakukan dari halaman User Management.
 */
export const usePermissionStore = defineStore('permission', () => {
  const auth = useAuthStore()

  function can(permission) {
    return auth.can(permission)
  }

  function canAny(permissions = []) {
    return permissions.some((p) => can(p))
  }

  function canAll(permissions = []) {
    return permissions.every((p) => can(p))
  }

  function canScope(resource, scope) {
    return auth.canScope(resource, scope)
  }

  return {
    can,
    canAny,
    canAll,
    canScope,
    canView: (resource) => auth.canView(resource),
    canCreate: (resource) => auth.canCreate(resource),
    canUpdate: (resource) => auth.canUpdate(resource),
    canDelete: (resource) => auth.canDelete(resource),
    canProcess: (resource) => auth.canProcess(resource),
  }
})
