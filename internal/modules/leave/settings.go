package leave

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"
)

type settingMeta struct {
	Key   string
	Type  string
	Value any
	Label string
	Hint  string
}

// settingDefs mirrors LeaveSettings::DEFAULTS (order matters: forForm returns in this order).
// `self_service_enabled` sudah dihapus: pengajuan cuti tidak pernah dibuat karyawan
// sendiri, seluruh input dilakukan pemegang `manage leave`.
var settingDefs = []settingMeta{
	{"approval_mode", "string", "single_hr", "Model persetujuan", "Perusahaan ini memakai satu tingkat di tangan HR. Jangan diubah tanpa keputusan pemilik produk."},
	{"default_day_count_basis", "string", "working", "Dasar hitung hari bawaan", "Dipakai jenis cuti yang belum diatur. \"working\" = hari kerja saja, \"calendar\" = hari kalender."},
	{"allow_half_day", "bool", false, "Izinkan setengah hari", "Saklar utama. Jenis cuti tetap harus menyalakan \"Boleh setengah hari\" masing-masing."},
	{"working_day_source_priority", "json", []string{"roster", "work_pattern", "calendar"}, "Urutan sumber hari kerja", "Sumber pertama yang punya jawaban dipakai. \"calendar\" selalu bisa menjawab (cadangan terakhir)."},
	{"default_min_notice_days", "int", 0, "Tenggang pengajuan bawaan (hari)", "Dipakai jenis cuti yang belum diatur. 0 = boleh mengajukan untuk hari ini."},
	{"allow_backdated", "bool", false, "Izinkan pengajuan tanggal lampau", "Cuti sakit & izin biasanya perlu ini. Bila mati, tanggal mulai tidak boleh sebelum hari ini."},
	{"allow_negative_balance", "bool", false, "Izinkan saldo minus", "Bila mati, pengajuan yang melebihi saldo ditolak. Kebijakan per jenis cuti bisa menimpanya."},
	{"auto_carry_forward_on_close", "bool", true, "Jalankan carry forward saat periode ditutup", "Bila mati, sisa tidak dipindahkan otomatis — HR harus menjalankannya sendiri."},
	{"expire_carry_forward", "bool", false, "Hanguskan bawaan yang kedaluwarsa", "Menghanguskan sisa bawaan yang melewati batas bulan pada kebijakan."},
	{"attachment_required_by_default", "bool", false, "Lampiran wajib untuk Cuti Sakit", "Berlaku hanya untuk Cuti Sakit (SKT). Jenis cuti lain tidak memakai setting ini."},
	{"attachment_max_size_kb", "int", 5120, "Ukuran maksimal lampiran (KB)", ""},
	{"attachment_allowed_mimes", "string", "pdf,jpg,jpeg,png", "Jenis berkas lampiran", ""},
	{"document_number_format", "string", "{n} / {prefix} / KUS / {roman} / {year}", "Format nomor dokumen", "Penanda: {n} urutan, {roman} bulan romawi, {year} tahun, {month} bulan angka, {code} kode jenis cuti, {prefix} SPC (cuti) / SPI (izin) / SPIS (sakit)."},
	{"calendar_show_team", "bool", true, "Tampilkan kalender tim", ""},
	{"calendar_show_company", "bool", true, "Tampilkan kalender perusahaan", ""},
	{"calendar_density_warning", "int", 3, "Ambang peringatan penumpukan cuti (orang/hari)", "Sel di kalender ditandai bila jumlah orang cuti pada tanggal itu mencapai angka ini."},
	{"notify_on_submit", "bool", true, "Kirim notifikasi saat pengajuan masuk", ""},
	{"notify_on_decision", "bool", true, "Kirim notifikasi saat disetujui / ditolak", ""},
	{"notify_low_balance_threshold", "int", 2, "Ambang peringatan saldo menipis (hari)", "0 = matikan peringatan saldo menipis."},
}

type LeaveSettings struct {
	db     *gorm.DB
	values map[string]any
}

func NewLeaveSettings(db *gorm.DB) *LeaveSettings {
	s := &LeaveSettings{db: db}
	s.load()
	return s
}

func (s *LeaveSettings) load() {
	stored := map[string]string{}
	var rows []struct {
		Key   string  `gorm:"column:key"`
		Value *string `gorm:"column:value"`
	}
	_ = s.db.Table("system_settings").Select("`key`, value").
		Where("`group` = ? AND deleted_at IS NULL", "leave").Scan(&rows)
	for _, r := range rows {
		if r.Value != nil {
			stored[r.Key] = *r.Value
		}
	}
	s.values = make(map[string]any, len(settingDefs))
	for _, d := range settingDefs {
		raw, ok := stored[d.Key]
		if !ok || raw == "" {
			s.values[d.Key] = d.Value
			continue
		}
		s.values[d.Key] = s.cast(raw, d.Type)
	}
}

func (s *LeaveSettings) cast(raw, typ string) any {
	switch typ {
	case "bool":
		return raw == "1" || strings.EqualFold(raw, "true")
	case "int":
		return atoiOr(raw, 0)
	case "json":
		var arr []string
		if json.Unmarshal([]byte(raw), &arr) == nil {
			return arr
		}
		return []string{}
	default:
		return raw
	}
}

func (s *LeaveSettings) All() map[string]any { return s.values }

func (s *LeaveSettings) Get(key string, fallback any) any {
	if v, ok := s.values[key]; ok {
		return v
	}
	return fallback
}

func (s *LeaveSettings) Bool(key string) bool {
	b, _ := s.values[key].(bool)
	return b
}

func (s *LeaveSettings) Int(key string) int {
	switch v := s.values[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

func (s *LeaveSettings) String(key string) string {
	v, _ := s.values[key].(string)
	return v
}

func (s *LeaveSettings) Array(key string) []string {
	switch v := s.values[key].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return []string{}
}

// ForForm returns the ordered [{key,value,type,label,hint}] payload.
func (s *LeaveSettings) ForForm() []map[string]any {
	out := make([]map[string]any, 0, len(settingDefs))
	for _, d := range settingDefs {
		out = append(out, map[string]any{
			"key":   d.Key,
			"value": s.values[d.Key],
			"type":  d.Type,
			"label": d.Label,
			"hint":  nullableString(d.Hint),
		})
	}
	return out
}

func (s *LeaveSettings) encode(value any, typ string) string {
	switch typ {
	case "bool":
		if boolOf(value) {
			return "1"
		}
		return "0"
	case "int":
		return itoa(int(floatOf(value)))
	case "json":
		list, ok := value.([]string)
		if !ok {
			if arr, ok2 := value.([]any); ok2 {
				list = make([]string, 0, len(arr))
				for _, x := range arr {
					list = append(list, strOf(x))
				}
			} else {
				list = []string{}
			}
		}
		b, _ := json.Marshal(list)
		return string(b)
	default:
		return strOf(value)
	}
}

func (s *LeaveSettings) dbType(typ string) string {
	if typ == "bool" {
		return "boolean"
	}
	return typ
}

// Put upserts known settings and returns the keys that actually changed.
func (s *LeaveSettings) Put(values map[string]any, userID int64) []string {
	changed := []string{}
	for _, d := range settingDefs {
		value, ok := values[d.Key]
		if !ok {
			continue
		}
		encoded := s.encode(value, d.Type)

		var existing struct {
			ID    int64   `gorm:"column:id"`
			UUID  *string `gorm:"column:uuid"`
			Value *string `gorm:"column:value"`
		}
		err := s.db.Table("system_settings").Select("id, uuid, value").
			Where("`group` = ? AND `key` = ?", "leave", d.Key).Take(&existing).Error
		if err == nil && existing.Value != nil && *existing.Value == encoded {
			continue
		}

		if err == nil {
			s.db.Table("system_settings").Where("id = ?", existing.ID).Updates(map[string]any{
				"value":       encoded,
				"type":        s.dbType(d.Type),
				"description": d.Label,
				"updated_by":  userID,
				"updated_at":  sqlNow(),
			})
		} else {
			s.db.Exec("INSERT INTO system_settings (`uuid`, scope_type, `group`, `key`, value, type, description, created_by, updated_by, created_at, updated_at) VALUES (?, 'instance', 'leave', ?, ?, ?, ?, ?, ?, NOW(), NOW())",
				uuid(), d.Key, encoded, s.dbType(d.Type), d.Label, userID, userID)
		}
		changed = append(changed, d.Key)
	}
	s.load()
	return changed
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
