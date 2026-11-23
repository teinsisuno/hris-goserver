/**
 * Kop dokumen cetak (slip gaji, kontrak, laporan) dari data company & branch.
 *
 * Satu modul untuk halaman Admin dan Supervisor supaya kop keduanya tidak bisa
 * berbeda isi. Profilnya dikirim backend lewat `DocumentProfileService`
 * (kunci `company` dan `branch` pada respons API).
 *
 * Isinya murni fungsi string — tidak menyimpan state, jadi aman dipanggil dari
 * generator HTML di dalam fungsi cetak.
 */

const HTML_ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }

/** Nilai dari database wajib di-escape sebelum masuk template HTML. */
export function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch])
}

/** Alamat bisa multi-baris; kop tetap satu baris agar tinggi slip tidak bertambah. */
export function singleLine(value) {
  return escapeHtml(String(value ?? '').replace(/\s+/g, ' ').trim())
}

/**
 * Profil kop dari respons API. Alamat & telepon memakai milik cabang, dengan
 * cadangan data perusahaan bila profil cabang belum diisi.
 */
export function buildDocumentHeader(company, branch) {
  const c = company || {}
  const b = branch || {}
  const pick = (...values) => values.map((v) => (v ?? '').toString().trim()).find((v) => v !== '') || ''

  return {
    name: pick(c.name),
    logoUrl: pick(c.logo_url),
    branchName: pick(b.name),
    address: pick(b.address, c.address),
    phone: pick(b.phone, c.phone),
    signerName: pick(b.hr_name),
  }
}

/** HTML kop: logo company, nama company, nama cabang, alamat, telepon. */
export function renderDocumentHeader(profile) {
  const p = profile || {}

  // Logo hanya dekorasi kop: bila berkasnya hilang, sembunyikan tanpa
  // menyisakan ikon gambar rusak di lembar cetak.
  const logo = p.logoUrl
    ? `<img class="co-logo" src="${escapeHtml(p.logoUrl)}" alt="" onerror="this.remove()">`
    : ''
  // Nama cabang tidak diulang bila isinya sama dengan nama perusahaan.
  const showBranch = p.branchName && p.branchName.toUpperCase() !== p.name.toUpperCase()
  const lines = [
    p.name ? `<b class="co-name">${escapeHtml(p.name)}</b>` : '',
    showBranch ? `<div class="co-sub">${escapeHtml(p.branchName)}</div>` : '',
    p.address ? `<div class="co-addr">${singleLine(p.address)}</div>` : '',
    p.phone ? `<div class="co-addr">${singleLine(p.phone)}</div>` : '',
  ].join('')

  if (!logo && !lines) return ''
  return `<div class="co-header">${logo}<div class="co-text">${lines}</div></div>`
}

/** Gaya kop yang dipakai semua dokumen cetak A4 (6 slip per lembar). */
export const documentHeaderCss = `
.co-header{display:flex;align-items:center;gap:2mm;border-bottom:1px solid #000;padding-bottom:1mm;margin-bottom:1mm}
.co-logo{width:9mm;height:9mm;object-fit:contain;flex:0 0 auto}
.co-text{flex:1 1 auto;min-width:0}
.co-name{font-size:8pt;text-transform:uppercase}
.co-sub{font-style:italic;font-size:6.5pt}
.co-addr{font-size:6pt;color:#555}`
