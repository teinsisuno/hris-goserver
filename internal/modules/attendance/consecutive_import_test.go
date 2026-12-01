package attendance

import "testing"

func templateImportRows() [][]string {
	return [][]string{
		{"REKAP CONSECUTIVE DAY"},
		{"Periode: Periode 2026-2027 (Pasca Lebaran)"},
		{},
		{"No", "NIP", "Nama Karyawan", "Tipe", "Dari", "Sampai", "Hari", "Catatan"},
		{"1", "50653", "NOR INAYAH", "Hadir", "2026-11-24", "2026-11-24", "1", "consecutive"},
		{"2", "50647", "LAILI LUTFIYAH", "Hadir", "2026-11-24", "2026-11-26", "3", "consecutive"},
	}
}

func TestParseConsecutiveImportTemplateLayout(t *testing.T) {
	records, errs, warnings := parseConsecutiveImportRows(templateImportRows())
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 records, got %d", len(records))
	}
	first := records[0]
	if first.Row != 5 || first.NIP != "50653" || first.Type != "worked" ||
		first.Start != "2026-11-24" || first.End != "2026-11-24" || first.Days != 1 ||
		first.Notes != "consecutive" {
		t.Fatalf("unexpected first record: %+v", first)
	}
	if records[1].Days != 3 || records[1].End != "2026-11-26" {
		t.Fatalf("unexpected second record: %+v", records[1])
	}
}

func TestParseConsecutiveImportWithoutHeaderUsesTemplateColumns(t *testing.T) {
	rows := [][]string{
		{"1", "50653", "NOR INAYAH", "Absen", "2026-11-24", "2026-11-25", "2", "-"},
	}
	records, errs, _ := parseConsecutiveImportRows(rows)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Type != "absent" || records[0].Days != 2 || records[0].Notes != "" {
		t.Fatalf("unexpected record: %+v", records[0])
	}
}

func TestParseConsecutiveImportHeaderOrderIsHonoured(t *testing.T) {
	rows := [][]string{
		{"No", "Nama", "NIP", "Dari", "Sampai", "Tipe"},
		{"1", "BUDI", "9001", "24/11/2026", "25/11/2026", "hadir"},
	}
	records, errs, _ := parseConsecutiveImportRows(rows)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || records[0].NIP != "9001" || records[0].Start != "2026-11-24" || records[0].Type != "worked" {
		t.Fatalf("unexpected records: %+v", records)
	}
}

func TestParseConsecutiveImportValidatesRows(t *testing.T) {
	rows := [][]string{
		{"No", "NIP", "Nama Karyawan", "Tipe", "Dari", "Sampai", "Hari", "Catatan"},
		{"1", "", "TANPA NIP", "Hadir", "2026-11-24", "2026-11-24", "1", ""},
		{"2", "50653", "TIPI SALAH", "Libur", "2026-11-24", "2026-11-24", "1", ""},
		{"3", "50653", "TANGGAL SALAH", "Hadir", "bukan tanggal", "2026-11-24", "1", ""},
		{"4", "50653", "TERBALIK", "Hadir", "2026-11-25", "2026-11-24", "2", ""},
	}
	records, errs, _ := parseConsecutiveImportRows(rows)
	if len(records) != 0 {
		t.Fatalf("expected no records, got %+v", records)
	}
	if len(errs) != 4 {
		t.Fatalf("expected 4 errors, got %d: %v", len(errs), errs)
	}
}

func TestParseConsecutiveImportDuplicateAndDayMismatch(t *testing.T) {
	rows := [][]string{
		{"No", "NIP", "Nama Karyawan", "Tipe", "Dari", "Sampai", "Hari", "Catatan"},
		{"1", "50653", "NOR INAYAH", "Hadir", "2026-11-24", "2026-11-26", "1", ""},
		{"2", "50653", "NOR INAYAH", "Hadir", "2026-11-24", "2026-11-26", "3", ""},
	}
	records, errs, warnings := parseConsecutiveImportRows(rows)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 {
		t.Fatalf("expected duplicate to be dropped, got %d records", len(records))
	}
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings (day mismatch + duplicate), got %d: %v", len(warnings), warnings)
	}
}

func TestConsecutiveEmployeeLookupByNIPOnly(t *testing.T) {
	idx := consecutiveEmployeeIndex{
		byNIP: map[string]int64{"75": 175},
		byID:  map[int64]employeeRow{175: {ID: 175, Name: "NOR INAYAH"}},
	}
	if id := idx.lookup("75"); id != 175 {
		t.Fatalf("nip lookup failed: %d", id)
	}
	if id := idx.lookup(" 75 "); id != 175 {
		t.Fatalf("nip lookup should ignore surrounding spaces: %d", id)
	}
	// Employee code and name must not be accepted as identifier.
	if id := idx.lookup("50653"); id != 0 {
		t.Fatalf("employee code must not match, got %d", id)
	}
	if id := idx.lookup("NOR INAYAH"); id != 0 {
		t.Fatalf("name must not match, got %d", id)
	}
	if id := idx.lookup("999"); id != 0 {
		t.Fatalf("expected unknown employee, got %d", id)
	}
}

func TestNIKHeaderIsNotTreatedAsNIP(t *testing.T) {
	if isNIPHeader("nik") {
		t.Fatal("NIK must not be treated as NIP")
	}
	if !isNIPHeader("nip") || !isNIPHeader("pin") {
		t.Fatal("NIP header must be recognised")
	}
	// A sheet whose only identifier header is NIK must not be silently parsed as
	// the NIP column; the header row is skipped and rows are rejected.
	rows := [][]string{
		{"No", "NIK", "Nama Karyawan", "Tipe", "Dari", "Sampai", "Hari", "Catatan"},
		{"1", "50653", "NOR INAYAH", "Hadir", "2026-11-24", "2026-11-24", "1", ""},
	}
	records, errs, _ := parseConsecutiveImportRows(rows)
	if len(records) != 0 || len(errs) == 0 {
		t.Fatalf("expected rows to be rejected, got records=%+v errors=%v", records, errs)
	}
}

func TestParseConsecutiveImportAlternateHeaderNames(t *testing.T) {
	rows := [][]string{
		{"No", "NIP", "Nama Karyawan", "Tipe", "Tanggal Mulai", "Tanggal Selesai", "Jumlah Hari", "Keterangan"},
		{"1", "75", "NOR INAYAH", "Hadir", "2026-11-24", "2026-11-26", "3", "consecutive"},
	}
	records, errs, _ := parseConsecutiveImportRows(rows)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(records) != 1 || records[0].Days != 3 || records[0].Notes != "consecutive" {
		t.Fatalf("unexpected records: %+v", records)
	}
}

func TestSameEmployeeName(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"NOR INAYAH", "nor inayah", true},
		{"NOR  INAYAH", " Nor Inayah ", true},
		{"NOR INAYAH", "NOR INAYAH2", false},
	}
	for _, c := range cases {
		if got := sameEmployeeName(c.a, c.b); got != c.want {
			t.Fatalf("sameEmployeeName(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
