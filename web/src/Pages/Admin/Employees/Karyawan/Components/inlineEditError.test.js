import test from 'node:test'
import assert from 'node:assert/strict'
import { inlineEditErrorMessage } from './inlineEditError.js'

test('uses the server message for a 422 period error', () => {
  const error = Object.assign(
    new Error('Masih ada periode aktif. Nonaktifkan periode itu dulu.'),
    { response: { status: 422, data: { errors: { periode_aktif: ['Masih ada periode aktif. Nonaktifkan periode itu dulu.'] } } } },
  )

  assert.equal(
    inlineEditErrorMessage(error),
    'Masih ada periode aktif. Nonaktifkan periode itu dulu.',
  )
})

test('falls back to a 422 hint when the server sends no message', () => {
  const error = Object.assign(new Error(''), { response: { status: 422, data: {} } })

  assert.equal(inlineEditErrorMessage(error), 'Periksa kembali isian yang ditandai.')
})

test('falls back to a generic message for other errors', () => {
  assert.equal(inlineEditErrorMessage(new Error('')), 'Gagal memperbarui periode kerja.')
})
