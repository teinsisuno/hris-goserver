// Pesan error inline edit: utamakan pesan server (mis. "Masih ada periode
// aktif..."), lalu hint 422, lalu fallback umum.
export function inlineEditErrorMessage(error) {
  if (error?.message) {
    return error.message
  }
  if (error?.response?.status === 422) {
    return 'Periksa kembali isian yang ditandai.'
  }
  return 'Gagal memperbarui periode kerja.'
}
