package reports

import "testing"

func TestRekapUmBucket(t *testing.T) {
	cases := []struct {
		name       string
		code       string
		isSaturday bool
		wantBucket string
		wantColumn string
	}{
		{"DUA Saturday", "DUA", true, "2", "lembur_sabtu"},
		{"DUA workday", "DUA", false, "UM", "uang_makan"},
		{"Half Saturday", "Half", true, "2", "lembur_sabtu"},
		{"Half workday", "Half", false, "HALF", "lembur_minggu"},
		{"FULL Saturday", "FULL", true, "FULL", "lembur_sabtu"},
		{"FULL workday", "FULL", false, "FULL_D", "lembur_minggu"},
		{"empty code", "", false, "", ""},
		{"unknown code", "XYZ", true, "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bucket, column := rekapUmBucket(tc.code, tc.isSaturday)
			if bucket != tc.wantBucket {
				t.Errorf("bucket = %q, want %q", bucket, tc.wantBucket)
			}
			if column != tc.wantColumn {
				t.Errorf("column = %q, want %q", column, tc.wantColumn)
			}
		})
	}
}
