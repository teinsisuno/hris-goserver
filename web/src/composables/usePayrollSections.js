/**
 * Section tabel Gaji Karyawan — satu sumber untuk halaman Pengelolaan Gaji
 * (`/admin/payroll/gaji-karyawan`), Laporan Payroll, dan halaman Supervisor.
 *
 * Config payroll menyimpan dua peta yang sejajar:
 *
 *   sections       : { "A": ["ALL IN", "AUTO SPV"], "B": ["JAKARTA", …] }
 *   section_labels : { "A": "A. KARYAWAN ALL IN", "B": "B. KARYAWAN BULANAN PRINT" }
 *
 * `sections` sengaja tetap berupa peta supaya pembaca lama di laporan & ekspor
 * (`sections.A`, `sections.B`) tidak berubah; jumlah section-nya dinamis dan
 * HR menambah/menamainya lewat Pengaturan Gaji Karyawan. Label dipisah karena
 * dulu label A/B di-hardcode di halaman sehingga section baru tak punya nama.
 */

// Dipakai bila config belum punya section sama sekali (mis. config kosong).
const DEFAULT_SECTIONS = [
  { key: 'A', label: 'A. KARYAWAN ALL IN', codes: ['ALL IN', 'AUTO SPV'] },
  { key: 'B', label: 'B. KARYAWAN BULANAN PRINT', codes: ['JAKARTA', 'PRODUKSI', 'SECURITY', 'DRIVER'] },
]

// Label section lama yang tersimpan sebelum `section_labels` ada.
const LEGACY_LABELS = {
  A: 'A. KARYAWAN ALL IN',
  B: 'B. KARYAWAN BULANAN PRINT',
}

function defaultSections() {
  return DEFAULT_SECTIONS.map((section) => ({ ...section, codes: [...section.codes] }))
}

/**
 * Config → daftar section terurut: `[{ key, label, codes[] }]`.
 * Menerima bentuk peta (dipakai sekarang) maupun daftar objek (bentuk lain).
 */
export function normalizePayrollSections(config) {
  const raw = config?.sections
  const labels = config?.section_labels ?? {}

  const list = Array.isArray(raw)
    ? raw
    : Object.entries(raw ?? {}).map(([key, codes]) => ({ key, codes }))

  const sections = list.map((section, index) => {
    const key = String(section?.key ?? index)
    // Label kosong (input dikosongkan HR) jatuh ke label bawaan, bukan nama kosong.
    const label = section?.label || labels[key] || LEGACY_LABELS[key] || key

    return {
      key,
      label: String(label),
      codes: [...new Set((section?.codes ?? []).map(String))],
    }
  })

  return sections.length ? sections : defaultSections()
}

/**
 * Bagi record ke section-nya. Aturannya sama dengan yang dijaga server:
 *
 *   - record masuk section PERTAMA yang memuat salah satu kode grupnya;
 *   - grup yang belum ditempatkan HR **tidak ikut payroll** — record-nya tidak
 *     masuk section mana pun. Keikutsertaan payroll ditentukan penempatan
 *     section, jadi HR menambah/mengurangi cukup dengan memindahkan grup antar
 *     section di Pengaturan Gaji Karyawan.
 *
 * Hasil: `[{ key, label, codes, data[] }]` dengan urutan section apa adanya.
 */
export function groupByPayrollSections(records, sections) {
  const list = sections?.length ? sections : defaultSections()
  const buckets = new Map(list.map((section) => [section.key, []]))

  for (const record of records ?? []) {
    const groups = record?.groups ?? []
    const match = list.find((section) => section.codes.some((code) => groups.includes(code)))
    if (!match) continue

    buckets.get(match.key).push(record)
  }

  return list.map((section) => ({ ...section, data: buckets.get(section.key) ?? [] }))
}

/** Kode section berikutnya yang belum dipakai: A, B, C, … lalu S1, S2, … */
export function nextPayrollSectionKey(sections) {
  const used = new Set((sections ?? []).map((section) => String(section.key)))

  for (let i = 0; i < 26; i += 1) {
    const key = String.fromCharCode(65 + i)
    if (!used.has(key)) return key
  }

  let index = (sections?.length ?? 0) + 1
  while (used.has(`S${index}`)) index += 1
  return `S${index}`
}
