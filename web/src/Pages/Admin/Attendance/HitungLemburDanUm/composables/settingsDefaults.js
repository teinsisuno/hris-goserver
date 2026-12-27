/**
 * Bentuk record dan normalisasi untuk lima tab Pengaturan Hitung Lembur dan UM.
 *
 * Nilai di SETTINGS_DEFAULTS harus sama dengan `defaultsFor()` di
 * `internal/modules/attendance/util.go`. Backend bisa mengirim record lama
 * yang belum lengkap (merge config di server dangkal), jadi `normalizeSettings`
 * mengisi kunci yang hilang sebelum dibaca komponen.
 */

export const SETTINGS_PAGES = {
  general: 'hitung-lembur-general',
  group: 'hitung-lembur-group',
  umOv: 'hitung-lembur-um-ov',
  kalkulasiOv: 'hitung-lembur-kalkulasi-ov',
  rateUm: 'hitung-lembur-rate-um',
}

export const RULE_OPTIONS = ['rule_1', 'rule_2', 'rule_shift', 'rule_logshift']
export const SHIFT_FAMILIES = ['P', 'S', 'ML']
export const UM_OV_TEMPLATES = ['umakan_general', 'ulembur_general', 'umakan_teknisi', 'ulembur_spesifik', 'tidak_dihitung']
export const UM_OV_TEMPLATE_LABELS = {
  umakan_general: 'Uang Makan General',
  ulembur_general: 'Uang Lembur General',
  umakan_teknisi: 'Uang Makan Teknisi',
  ulembur_spesifik: 'Uang Lembur Spesifik',
  tidak_dihitung: 'Tidak dihitung',
}
export const UM_OV_DAYS = ['workday', 'saturday', 'sunday_holiday']
export const RATE_ROWS = ['KABAG', 'KASHIFT', 'ALLIN']
export const RATE_DAYS = ['weekday', 'sabtu_dua', 'sabtu_full', 'minggu_half', 'minggu_full']
export const TECHNICIAN_RATE_KEYS = ['work_day', 'sabtu', 'minggu']
export const BUCKET_ROWS = ['KABAG', 'KASHIFT']

export const SETTINGS_DEFAULTS = {
  'hitung-lembur-general': {
    late_tolerance_minutes: 0,
    rounding_tolerance_minutes: 6,
    max_overtime_minutes: { workday: 0, saturday: 0, sunday_holiday: 0 },
    sunday_holiday_exempt_employee_ids: [],
    incentive_group_label: 'MANAJEMEN GAJI',
    incentive_by_label: {},
  },
  'hitung-lembur-group': {
    source_group_label: 'MANAJEMEN GAJI',
    by_label: {},
  },
  'hitung-lembur-um-ov': {
    source_group_label: 'PERHITUNGAN',
    by_label: {},
    excluded_employee_ids: [],
    excluded_weekend_meal_employee_ids: [],
  },
  'hitung-lembur-kalkulasi-ov': {
    rules: {},
  },
  'hitung-lembur-rate-um': {
    rates: {
      KABAG: { weekday: 15000, sabtu_dua: 55000, sabtu_full: 110000, minggu_half: 110000, minggu_full: 220000 },
      KASHIFT: { weekday: 15000, sabtu_dua: 52522, sabtu_full: 105000, minggu_half: 105000, minggu_full: 210000 },
      ALLIN: { weekday: 15000, sabtu_dua: 50000, sabtu_full: 100000, minggu_half: 100000, minggu_full: 200000 },
    },
    technician_rates: { work_day: 0, sabtu: 100000, minggu: 200000 },
    bucket_members: { KABAG: [], KASHIFT: [] },
  },
}

function isPlainObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

function deepMerge(target, source) {
  for (const [key, value] of Object.entries(source)) {
    if (isPlainObject(value) && isPlainObject(target[key])) {
      deepMerge(target[key], value)
    } else if (Array.isArray(value)) {
      target[key] = [...value]
    } else if (isPlainObject(value)) {
      target[key] = deepMerge({}, value)
    } else if (value !== undefined) {
      target[key] = value
    }
  }
  return target
}

/** Isi kunci yang hilang pada config tersimpan dengan nilai default. */
export function normalizeSettings(page, cfg) {
  const base = clone(SETTINGS_DEFAULTS[page] || {})
  const merged = isPlainObject(cfg) ? deepMerge(base, cfg) : base

  // Config lama menyimpan `entitlement`; sekarang record memakai `template`.
  // Migrasikan saat dibaca supaya tab menampilkan pilihan yang benar.
  if (page === SETTINGS_PAGES.umOv && isPlainObject(merged.by_label)) {
    for (const rows of Object.values(merged.by_label)) {
      if (!Array.isArray(rows)) continue
      for (const row of rows) {
        if (!isPlainObject(row)) continue
        row.template = normalizeTemplate(row)
        delete row.entitlement
      }
    }
  }

  // Config lama memakai `rule_3`/`rule_special`; engine baru memakai
  // `rule_shift`/`rule_logshift`.
  if (page === SETTINGS_PAGES.kalkulasiOv && isPlainObject(merged.rules)) {
    for (const [code, cells] of Object.entries(merged.rules)) {
      if (code) merged.rules[code] = ruleCells(cells)
    }
  }

  return merged
}

function minutes(value) {
  return Math.max(0, Math.floor(Number(value) || 0))
}

function money(value) {
  return Math.max(0, Number(value) || 0)
}

/** Rate teknisi selalu bilangan bulat; `150000.4` disimpan `150000`. */
function wholeMoney(value) {
  return Math.round(Math.max(0, Number(value) || 0))
}

function uniqueStrings(value) {
  if (!Array.isArray(value)) return []
  return [...new Set(value.map((v) => String(v ?? '').trim()).filter(Boolean))]
}

function uniqueIds(value) {
  if (!Array.isArray(value)) return []
  return [...new Set(value.map(Number).filter((id) => Number.isFinite(id) && id > 0))]
}

const UM_OV_LEGACY_TEMPLATES = {
  um: 'umakan_general',
  ov: 'ulembur_general',
  um_khusus: 'umakan_teknisi',
  ov_khusus: 'ulembur_spesifik',
  khusus: 'ulembur_spesifik',
}

/** `template` yang valid menang; selain itu jatuh ke `entitlement` lama. */
function normalizeTemplate(row) {
  const template = String(row?.template ?? '')
  if (UM_OV_TEMPLATES.includes(template)) return template
  const legacy = UM_OV_LEGACY_TEMPLATES[String(row?.entitlement ?? '')]
  return legacy || 'tidak_dihitung'
}

function normalizeRule(value) {
  const key = String(value ?? '')
  if (key === 'rule_3') return 'rule_shift'
  if (key === 'rule_special') return 'rule_logshift'
  return key
}

function ruleCells(cells) {
  const source = isPlainObject(cells) ? cells : {}
  return Object.fromEntries(
    SHIFT_FAMILIES.map((family) => {
      const value = normalizeRule(source[family])
      return [family, RULE_OPTIONS.includes(value) ? value : 'rule_2']
    }),
  )
}

/**
 * Validasi + bentuk akhir yang dikirim ke `save`. Tidak memutasi `draft`.
 * `ctx.patterns` hanya dipakai kalkulasi OV: semua pola yang tampil ditulis
 * lengkap, pola lain yang sudah tersimpan dipertahankan.
 */
export function prepareForSave(page, draft, ctx = {}) {
  const d = isPlainObject(draft) ? draft : {}

  if (page === SETTINGS_PAGES.general) {
    const max = isPlainObject(d.max_overtime_minutes) ? d.max_overtime_minutes : {}
    const byLabel = {}
    if (isPlainObject(d.incentive_by_label)) {
      for (const [label, codes] of Object.entries(d.incentive_by_label)) {
        if (label) byLabel[label] = uniqueStrings(codes)
      }
    }
    return {
      late_tolerance_minutes: minutes(d.late_tolerance_minutes),
      rounding_tolerance_minutes: minutes(d.rounding_tolerance_minutes),
      max_overtime_minutes: {
        workday: minutes(max.workday),
        saturday: minutes(max.saturday),
        sunday_holiday: minutes(max.sunday_holiday),
      },
      sunday_holiday_exempt_employee_ids: uniqueIds(d.sunday_holiday_exempt_employee_ids),
      incentive_group_label: String(d.incentive_group_label ?? ''),
      incentive_by_label: byLabel,
    }
  }

  if (page === SETTINGS_PAGES.group) {
    const byLabel = {}
    if (isPlainObject(d.by_label)) {
      for (const [label, tabs] of Object.entries(d.by_label)) {
        if (!label) continue
        byLabel[label] = (Array.isArray(tabs) ? tabs : [])
          .map((tab) => ({
            id: String(tab?.id ?? ''),
            name: String(tab?.name ?? '').trim().slice(0, 100),
            codes: uniqueStrings(tab?.codes),
          }))
          .filter((tab) => tab.id && tab.name)
      }
    }
    return { source_group_label: String(d.source_group_label ?? ''), by_label: byLabel }
  }

  if (page === SETTINGS_PAGES.umOv) {
    const byLabel = {}
    if (isPlainObject(d.by_label)) {
      for (const [label, rows] of Object.entries(d.by_label)) {
        if (!label) continue
        byLabel[label] = (Array.isArray(rows) ? rows : [])
          .map((row) => {
            const days = isPlainObject(row?.days) ? row.days : {}
            return {
              code: String(row?.code ?? ''),
              template: normalizeTemplate(row),
              days: Object.fromEntries(UM_OV_DAYS.map((day) => [day, Boolean(days[day])])),
            }
          })
          .filter((row) => row.code)
      }
    }
    return {
      source_group_label: String(d.source_group_label ?? ''),
      by_label: byLabel,
      excluded_employee_ids: uniqueIds(d.excluded_employee_ids),
      excluded_weekend_meal_employee_ids: uniqueIds(d.excluded_weekend_meal_employee_ids),
    }
  }

  if (page === SETTINGS_PAGES.kalkulasiOv) {
    const rules = {}
    if (isPlainObject(d.rules)) {
      for (const [code, cells] of Object.entries(d.rules)) {
        if (code) rules[code] = ruleCells(cells)
      }
    }
    const patterns = Array.isArray(ctx.patterns) ? ctx.patterns : []
    for (const pattern of patterns) {
      const code = String(pattern?.code ?? '')
      if (!code) continue
      rules[code] = ruleCells(d.rules?.[code])
    }
    return { rules }
  }

  if (page === SETTINGS_PAGES.rateUm) {
    const rates = {}
    for (const row of RATE_ROWS) {
      const cells = isPlainObject(d.rates?.[row]) ? d.rates[row] : {}
      rates[row] = Object.fromEntries(RATE_DAYS.map((day) => [day, money(cells[day])]))
    }
    const technicianRates = {}
    for (const key of TECHNICIAN_RATE_KEYS) {
      technicianRates[key] = wholeMoney(d.technician_rates?.[key])
    }
    const bucketMembers = {}
    for (const row of BUCKET_ROWS) {
      const ids = Array.isArray(d.bucket_members?.[row]) ? d.bucket_members[row] : []
      bucketMembers[row] = [...new Set(ids.map(Number).filter((id) => Number.isFinite(id) && id > 0))]
    }
    return { rates, technician_rates: technicianRates, bucket_members: bucketMembers }
  }

  return d
}
