package employeedata

import "testing"

func TestSnapshotNominalInsentif(t *testing.T) {
	insentif := componentDef{Code: "INSENTIF", Template: "konektor", Konfigurasi: []byte(`{"kolom":"insentif"}`)}
	gaji := componentDef{Code: "GAJI_POKOK", Template: "konektor", Konfigurasi: []byte(`{"kolom":"gaji_pokok"}`)}
	manualByColumn := componentDef{Code: "TUNJANGAN", Template: "konektor", Konfigurasi: []byte(`{"kolom":"insentif"}`)}

	if got := snapshotNominal(insentif, 100000, 250000); got != 250000 {
		t.Fatalf("manual non-zero harus menimpa hak komponen, got %v", got)
	}
	if got := snapshotNominal(insentif, 100000, 0); got != 100000 {
		t.Fatalf("manual 0 harus jatuh ke hak komponen, got %v", got)
	}
	if got := snapshotNominal(gaji, 4000000, 250000); got != 4000000 {
		t.Fatalf("komponen non-insentif tidak boleh tertimpa manual, got %v", got)
	}
	if got := snapshotNominal(manualByColumn, 0, 250000); got != 250000 {
		t.Fatalf("komponen konektor kolom insentif harus memakai manual, got %v", got)
	}
}
