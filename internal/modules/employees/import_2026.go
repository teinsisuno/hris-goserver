package employees

// ---------------------------------------------------------------------------
// Template "Karyawan 2026" — fixed column map (A–AD).
// ---------------------------------------------------------------------------

var importFields2026 = map[string]importField{
	"nip":                 {"NIP", "A", []string{"nip", "noinduk", "nomorinduk", "nomorindukkaryawan", "nikaryawan"}},
	"name":                {"Nama Lengkap", "B", []string{"namalengkap", "nama", "name", "namakaryawan"}},
	"gender":              {"L/P", "C", []string{"lp", "jeniskelamin", "jk", "gender", "sex"}},
	"nik":                 {"NIK", "D", []string{"nik", "nikktp", "noktp", "nomorktp", "ktp"}},
	"place_of_birth":      {"Tempat Lahir", "E", []string{"tempatlahir", "tempatlahirkota", "tempat"}},
	"date_of_birth":       {"Tanggal Lahir", "F", []string{"tanggallahir", "tgllahir", "birthdate", "dateofbirth"}},
	"religion":            {"Agama", "G", []string{"agama", "religion"}},
	"blood_type":          {"Gol. Darah", "H", []string{"goldarah", "golongandarah", "bloodtype"}},
	"address":             {"Alamat", "I", []string{"alamat", "alamatlengkap", "address"}},
	"department":          {"Departemen", "J", []string{"departemen", "department", "bagian"}},
	"position":            {"Jabatan", "K", []string{"jabatan", "position", "posisi", "pekerjaan"}},
	"end_date":            {"Tanggal Berakhir", "L", []string{"tanggalberakhir", "enddate", "tanggalakhir"}},
	"resign_date":         {"Tanggal Resign", "M", []string{"tanggalresign", "resigndate", "tanggalberhenti"}},
	"join_date":           {"Tanggal Bergabung", "N", []string{"tanggalbergabung", "tanggalmasuk", "tglmasuk", "joindate"}},
	"employment_status":   {"Status Kepegawaian", "O", []string{"statuskepegawaian", "statuspermanentcontract", "status", "employmentstatus"}},
	"payroll_cycle":       {"Tipe Gaji", "P", []string{"tipegaji", "tipegajimonthlydaily", "siklusgaji", "payrollcycle", "tipeupah"}},
	"bank_name":           {"Nama Bank", "Q", []string{"namabank", "bank"}},
	"bank_account_number": {"No. Rekening", "R", []string{"norekening", "nomorrekening", "norek", "rekening", "accountnumber"}},
	"bank_account_name":   {"Nama Rekening", "S", []string{"namarekening", "namadirekening", "pemilikrekening", "accountname"}},
	"family_relation":     {"Hubungan Keluarga", "W", []string{"hubungankeluarga", "hubungan", "relasi", "relationship"}},
	"emergency_name":      {"Nama Kontak Darurat", "X", []string{"namakontakdarurat", "namakontak", "kontakdarurat"}},
	"emergency_gender":    {"L/P", "Y", []string{"lp", "jeniskelaminkontak", "jkkontak", "genderkontak"}},
	"emergency_phone":     {"No. Telp", "Z", []string{"notelp", "notelepon", "notelpon", "notelpdarurat", "nohp", "phone"}},
	"npwp":                {"NPWP", "AA", []string{"npwp", "nomornpwp"}},
	"bpjs_tk":             {"BPJS Ketenagakerjaan", "AB", []string{"bpjstk", "bpjsketenagakerjaan", "bpjstenagakerjaan", "jamsostek"}},
	"bpjs_ks":             {"BPJS Kesehatan", "AC", []string{"bpjsks", "bpjskesehatan"}},
	"ptkp":                {"PTKP", "AD", []string{"ptkp", "statusptkp"}},
}

var importFieldOrder2026 = []string{
	"nip", "name", "gender", "nik", "place_of_birth", "date_of_birth", "religion",
	"blood_type", "address", "department", "position", "end_date", "resign_date",
	"join_date", "employment_status", "payroll_cycle", "bank_name",
	"bank_account_number", "bank_account_name", "family_relation", "emergency_name",
	"emergency_gender", "emergency_phone", "npwp", "bpjs_tk", "bpjs_ks", "ptkp",
}

var importGroups2026 = []importGroup{
	{"identitas", "Identitas", []string{"nip", "name", "gender", "nik"}},
	{"biodata", "Biodata", []string{"place_of_birth", "date_of_birth", "religion", "blood_type", "address"}},
	{"penempatan", "Penempatan", []string{"department", "position", "end_date", "resign_date", "join_date", "employment_status", "payroll_cycle"}},
	{"bank_pajak", "Bank & Pajak", []string{"bank_name", "bank_account_number", "bank_account_name", "npwp", "bpjs_tk", "bpjs_ks", "ptkp"}},
	{"kontak_darurat", "Kontak Darurat", []string{"family_relation", "emergency_name", "emergency_gender", "emergency_phone"}},
}

var importRequired2026 = map[string]bool{"name": true, "nik": true}

func defaultColumns2026() importColumns {
	m := map[string]string{}
	for field, def := range importFields2026 {
		m[field] = def.Column
	}
	return importColumns{HeaderRow: 1, Map: m}
}
