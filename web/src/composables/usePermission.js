import { useAuthStore } from '../Stores/auth'
import {
  SCOPE_VIEW,
  SCOPE_CREATE,
  SCOPE_UPDATE,
  SCOPE_DELETE,
  SCOPE_ALL,
} from '../utils/permissionScopes'

export { SCOPE_VIEW, SCOPE_CREATE, SCOPE_UPDATE, SCOPE_DELETE, SCOPE_ALL }

/**
 * Helper UI untuk RBAC V/C/U/D. Sumber data tetap /api/user -> auth store.
 * Jangan menaruh daftar role di sini.
 */
export function usePermission() {
  const auth = useAuthStore()

  return {
    scopes: auth.scopes,
    can: auth.can,
    canAny: auth.canAny,
    canScope: auth.canScope,
    canView: auth.canView,
    canCreate: auth.canCreate,
    canUpdate: auth.canUpdate,
    canDelete: auth.canDelete,
    canProcess: auth.canProcess,
  }
}
