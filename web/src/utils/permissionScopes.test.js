import test from 'node:test'
import assert from 'node:assert/strict'

import {
  SCOPE_VIEW,
  SCOPE_CREATE,
  SCOPE_UPDATE,
  SCOPE_DELETE,
  hasScopeBits,
  hasScope,
} from './permissionScopes.js'

test('hasScopeBits requires the requested bit', () => {
  assert.equal(hasScopeBits(SCOPE_VIEW | SCOPE_UPDATE, SCOPE_VIEW), true)
  assert.equal(hasScopeBits(SCOPE_VIEW | SCOPE_UPDATE, SCOPE_UPDATE), true)
  assert.equal(hasScopeBits(SCOPE_VIEW, SCOPE_CREATE), false)
  assert.equal(hasScopeBits(SCOPE_VIEW, SCOPE_DELETE), false)
})

test('hasScopeBits rejects zero and missing bits', () => {
  assert.equal(hasScopeBits(0, SCOPE_VIEW), false)
  assert.equal(hasScopeBits(undefined, SCOPE_VIEW), false)
  assert.equal(hasScopeBits(SCOPE_VIEW, 0), false)
})

test('hasScope resolves the resource bitmask', () => {
  const scopes = { konstanta: SCOPE_VIEW | SCOPE_CREATE }
  assert.equal(hasScope(scopes, 'konstanta', SCOPE_VIEW), true)
  assert.equal(hasScope(scopes, 'konstanta', SCOPE_CREATE), true)
  assert.equal(hasScope(scopes, 'konstanta', SCOPE_UPDATE), false)
  assert.equal(hasScope(scopes, 'salary_grades', SCOPE_VIEW), false)
})
