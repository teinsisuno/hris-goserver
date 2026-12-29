package readservice

import "testing"

func TestApplyManualInsentif(t *testing.T) {
	records := map[int64]map[string]float64{
		1: {"insentif": 100000},
		2: {"insentif": 100000},
		3: {"insentif": 100000},
	}
	applyManualInsentif(records, map[int64]float64{1: 250000, 2: 0, 3: -1})

	if got := records[1]["insentif"]; got != 250000 {
		t.Fatalf("manual non-zero harus menimpa salary, got %v", got)
	}
	if got := records[2]["insentif"]; got != 100000 {
		t.Fatalf("manual 0 harus mempertahankan hak komponen (salary), got %v", got)
	}
	if got := records[3]["insentif"]; got != 100000 {
		t.Fatalf("manual 0/null harus mempertahankan salary, got %v", got)
	}
}
