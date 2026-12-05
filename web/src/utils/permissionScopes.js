export const SCOPE_VIEW = 1
export const SCOPE_CREATE = 2
export const SCOPE_UPDATE = 4
export const SCOPE_DELETE = 8
export const SCOPE_ALL = SCOPE_VIEW | SCOPE_CREATE | SCOPE_UPDATE | SCOPE_DELETE

export function hasScopeBits(bits, scope) {
  const value = Number(bits) || 0
  return scope !== 0 && (value & scope) === scope
}

export function scopeBits(scopes, resource) {
  if (!scopes || !resource) return 0
  return Number(scopes[resource]) || 0
}

export function hasScope(scopes, resource, scope) {
  return hasScopeBits(scopeBits(scopes, resource), scope)
}
