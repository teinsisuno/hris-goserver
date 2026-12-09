package attendance

import (
	"database/sql"
	"testing"
	"time"
)

func fetchTimePtr(t *testing.T, s string) *time.Time {
	t.Helper()
	v := detectTime(t, s)
	return &v
}

func fetchNullTime(t *testing.T, s string) sql.NullTime {
	t.Helper()
	return sql.NullTime{Time: detectTime(t, s), Valid: true}
}

func formatTimePtr(v *time.Time) string {
	if v == nil {
		return "<nil>"
	}
	return v.Format("2006-01-02 15:04:05")
}

func TestResolveFetchedTimes(t *testing.T) {
	oldIn := fetchNullTime(t, "2099-03-01 07:00:00")
	oldOut := fetchNullTime(t, "2099-03-01 16:00:00")
	detIn := fetchTimePtr(t, "2099-03-01 07:55:00")
	detOut := fetchTimePtr(t, "2099-03-01 17:10:00")

	tests := []struct {
		name       string
		hasOld     bool
		overwrite  bool
		oldStatus  string
		oldIn      sql.NullTime
		oldOut     sql.NullTime
		detIn      *time.Time
		detOut     *time.Time
		wantIn     *time.Time
		wantOut    *time.Time
		wantReview string
	}{
		{
			name: "new row with times", detIn: detIn, detOut: detOut,
			wantIn: detIn, wantOut: detOut, wantReview: "lengkap",
		},
		{
			name: "new row empty", wantReview: "perhatian",
		},
		{
			name: "overwrite empties old times", hasOld: true, overwrite: true, oldStatus: "lengkap",
			oldIn: oldIn, oldOut: oldOut, wantReview: "perhatian",
		},
		{
			name: "overwrite replaces old times", hasOld: true, overwrite: true, oldStatus: "lengkap",
			oldIn: oldIn, oldOut: oldOut, detIn: detIn, detOut: detOut,
			wantIn: detIn, wantOut: detOut, wantReview: "lengkap",
		},
		{
			name: "no overwrite keeps filled sides", hasOld: true, oldStatus: "lengkap",
			oldIn: oldIn, oldOut: oldOut, detIn: detIn, detOut: detOut,
			wantIn: &oldIn.Time, wantOut: &oldOut.Time, wantReview: "lengkap",
		},
		{
			name: "no overwrite fills empty side", hasOld: true, oldStatus: "perhatian",
			oldIn: oldIn, detIn: detIn, detOut: detOut,
			wantIn: &oldIn.Time, wantOut: detOut, wantReview: "lengkap",
		},
		{
			name: "no overwrite leaves empty row unchanged", hasOld: true, oldStatus: "lengkap",
			wantReview: "lengkap",
		},
		{
			name: "no overwrite fills status-only row", hasOld: true, oldStatus: "lengkap",
			detIn: detIn, detOut: detOut,
			wantIn: detIn, wantOut: detOut, wantReview: "lengkap",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveFetchedTimes(tc.hasOld, tc.overwrite, tc.oldStatus, tc.oldIn, tc.oldOut, tc.detIn, tc.detOut)
			if formatTimePtr(got.CheckIn) != formatTimePtr(tc.wantIn) {
				t.Fatalf("check_in = %s, want %s", formatTimePtr(got.CheckIn), formatTimePtr(tc.wantIn))
			}
			if formatTimePtr(got.CheckOut) != formatTimePtr(tc.wantOut) {
				t.Fatalf("check_out = %s, want %s", formatTimePtr(got.CheckOut), formatTimePtr(tc.wantOut))
			}
			if got.ReviewStatus != tc.wantReview {
				t.Fatalf("review = %q, want %q", got.ReviewStatus, tc.wantReview)
			}
		})
	}
}
