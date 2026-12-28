package employeedata

import "testing"

func TestBankImportColumns(t *testing.T) {
	cases := []struct {
		name  string
		head  []string
		want  bankImportCols
		wantE bool
	}{
		{
			name: "nama_bank template",
			head: []string{"NIP", "NAMA BANK", "NOMOR REKENING", "NAMA DI REKENING"},
			want: bankImportCols{nip: 0, bank: 1, norek: 2, nama: 3},
		},
		{
			name: "reordered aliases",
			head: []string{"Nama Bank", "No Rekening", "NIP", "Nama Pemilik Rekening"},
			want: bankImportCols{nip: 2, bank: 0, norek: 1, nama: 3},
		},
		{
			name:  "missing column",
			head:  []string{"NIP", "NAMA BANK", "NOMOR REKENING"},
			wantE: true,
		},
		{
			name:  "empty file",
			head:  nil,
			wantE: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw [][]string
			if tc.head != nil {
				raw = [][]string{tc.head}
			}
			got, errMsg := bankImportColumns(raw)
			if tc.wantE {
				if errMsg == "" {
					t.Fatalf("expected header error, got columns %+v", got)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected header error: %s", errMsg)
			}
			if got != tc.want {
				t.Fatalf("columns = %+v, want %+v", got, tc.want)
			}
		})
	}
}
