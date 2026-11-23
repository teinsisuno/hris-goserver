import { computed, ref } from 'vue'
import { useApi } from './useApi'

/**
 * Keluarga kode eksternal shift — cermin dari
 * `App\Core\Modules\Schedule\Support\ShiftFamilyRule` (PHP).
 *
 * Dipakai halaman Shift untuk dua hal:
 *
 *   1. Mengisi dropdown `external_code` yang dikelompokkan per keluarga, supaya
 *      kode baru tidak bisa diketik bebas dan salah tulis.
 *   2. Memberi peringatan **langsung** saat jam kerja, nama, atau kode diisi
 *      tidak sejalan — tanpa menunggu simpan.
 *
 * Daftar keluarga **tidak** ditulis di sini: ia dibaca dari
 * `GET /api/schedule/shift-families`, yang mengambilnya dari tabel `konstanta`.
 * Endpoint itu dijaga `view shifts`, bukan `view konstanta`, supaya role yang
 * boleh melihat shift tetapi tidak boleh membaca konstanta tetap dapat daftarnya.
 *
 * Dua ambang jam di bawah adalah satu-satunya aturan yang terduplikasi dari PHP.
 * Bila diubah, ubah keduanya bersamaan — `ShiftFamilyRuleTest` menguji sisi PHP.
 */

/** Jam mulai (inklusif) saat keluarga berubah dari Pagi ke Siang/Sore. */
const BATAS_PAGI = 12

/** Jam mulai (inklusif) saat keluarga berubah dari Siang/Sore ke Malam. */
const BATAS_MALAM = 18

/** Kata kunci nama shift => keluarga. Diperiksa berurutan, yang pertama menang. */
const KATA_KUNCI = [
  ['PAGI', 'P'],
  ['SIANG', 'S'],
  ['SORE', 'S'],
  ['MALAM', 'ML'],
  ['MINGGU', 'M'],
  ['LIBUR', 'L'],
]

// State tingkat modul — halaman Shift Admin dan Supervisor memakai daftar yang
// sama, jadi cukup sekali muat per sesi halaman.
const families = ref([])
const loaded = ref(false)
let pending = null

function toMinutes(value) {
  const text = String(value ?? '').trim()
  if (!text) return null

  const parts = text.split(':')
  if (parts.length < 2) return null

  const hours = Number(parts[0])
  const minutes = Number(parts[1])
  if (!Number.isFinite(hours) || !Number.isFinite(minutes)) return null

  return hours * 60 + minutes
}

function normalize(code) {
  return String(code ?? '').trim().toUpperCase()
}

export function useShiftFamily() {
  const { get } = useApi()

  async function load() {
    if (loaded.value) return
    if (pending) return pending

    pending = get('/api/schedule/shift-families')
      .then((res) => {
        families.value = res.data || []
        loaded.value = true
      })
      .catch(() => {
        // Gagal memuat bukan alasan memblokir halaman: dropdown tinggal kosong
        // dan peringatan tidak muncul. Simpan tetap bisa dilakukan.
        families.value = []
      })
      .finally(() => {
        pending = null
      })

    return pending
  }

  /** Peta `kode ternormalisasi => keluarga`. */
  const familyByCode = computed(() => {
    const map = {}

    for (const group of families.value) {
      for (const option of group.codes || []) {
        map[normalize(option.value)] = group.family
      }
    }

    return map
  })

  /** Keluarga sebuah kode, atau `null` bila bukan kode shift yang terdaftar. */
  function familyOf(code) {
    const key = normalize(code)

    return key ? familyByCode.value[key] || null : null
  }

  /** Label keluarga untuk ditampilkan di pesan peringatan. */
  function labelFor(family) {
    return families.value.find((group) => group.family === family)?.label || family
  }

  /**
   * Keluarga yang seharusnya menurut jam kerja. `null` bila jamnya tidak ada
   * atau tidak bermakna (mis. 00:00–00:00 pada `M` dan `L`).
   */
  function expectedFamilyFromHours(start, end) {
    const from = toMinutes(start)
    const to = toMinutes(end)

    if (from === null) return null
    if (from === 0 && (to === null || to === 0)) return null

    if (from < BATAS_PAGI * 60) return 'P'

    return from < BATAS_MALAM * 60 ? 'S' : 'ML'
  }

  /** Keluarga yang tersirat dari nama shift, atau `null`. */
  function familyFromName(name) {
    const text = String(name ?? '').trim().toUpperCase()
    if (!text) return null

    for (const [kata, family] of KATA_KUNCI) {
      if (text.includes(kata)) return family
    }

    return null
  }

  function formatRange(start, end) {
    const from = String(start ?? '').slice(0, 5) || '—'
    const to = String(end ?? '').slice(0, 5) || '—'

    return `${from}–${to}`
  }

  /**
   * Daftar peringatan untuk satu shift (objek apa pun yang punya `name`,
   * `external_code`, `work_hour_start`, `work_hour_end`). Kosong berarti aman.
   */
  function warnings(shift) {
    const expected = expectedFamilyFromHours(shift?.work_hour_start, shift?.work_hour_end)

    // Tanpa jam kerja tidak ada dasar untuk memperingatkan apa pun.
    if (!expected) return []

    const range = formatRange(shift.work_hour_start, shift.work_hour_end)
    const code = shift?.external_code
    const codeFamily = familyOf(code)
    const list = []

    if (!normalize(code)) {
      list.push({
        kode: 'kode_kosong',
        pesan: `Kode eksternal belum diisi, padahal jam kerjanya ${range} (keluarga ${labelFor(expected)}).`,
      })
    } else if (!codeFamily) {
      list.push({
        kode: 'kode_tak_dikenal',
        pesan: `Kode eksternal "${code}" belum terdaftar, sehingga keluarganya tidak diketahui. Jam kerjanya ${range} (keluarga ${labelFor(expected)}).`,
      })
    } else if (codeFamily !== expected) {
      list.push({
        kode: 'kode_tidak_cocok',
        pesan: `Kode eksternal "${code}" masuk keluarga ${labelFor(codeFamily)}, tetapi jam kerjanya ${range} (keluarga ${labelFor(expected)}).`,
      })
    }

    const nameFamily = familyFromName(shift?.name)

    if (nameFamily && nameFamily !== expected) {
      list.push({
        kode: 'nama_tidak_cocok',
        pesan: `Nama "${shift.name}" menyiratkan keluarga ${labelFor(nameFamily)}, tetapi jam kerjanya ${range} (keluarga ${labelFor(expected)}).`,
      })
    }

    return list
  }

  return {
    families,
    loaded,
    load,
    familyOf,
    familyFromName,
    expectedFamilyFromHours,
    warnings,
  }
}
