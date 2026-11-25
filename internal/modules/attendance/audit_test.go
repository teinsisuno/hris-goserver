package attendance

import (
	"testing"
	"time"
)

func intPtr(v int) *int { return &v }

func TestAuditReviewForDurationUsesMaxWorkMinutes(t *testing.T) {
	cases := []struct {
		name string
		ctx  map[string]any
		want string
	}{
		{
			name: "duration above limit is over hour",
			ctx:  map[string]any{"duration_minutes": intPtr(481), "max_work_minutes": 480},
			want: "over_hour",
		},
		{
			name: "duration equal to limit is complete",
			ctx:  map[string]any{"duration_minutes": intPtr(480), "max_work_minutes": 480},
			want: "lengkap",
		},
		{
			name: "duration below limit is complete even above work minutes",
			ctx: map[string]any{
				"duration_minutes": intPtr(540),
				"max_work_minutes": 600,
				"work_minutes":     intPtr(480),
				"pattern":          "FIXED",
			},
			want: "lengkap",
		},
		{
			name: "unset limit disables over hour",
			ctx:  map[string]any{"duration_minutes": intPtr(600), "max_work_minutes": 0},
			want: "lengkap",
		},
		{
			name: "excluded employee is complete",
			ctx: map[string]any{
				"duration_minutes":        intPtr(600),
				"max_work_minutes":        480,
				"excluded_from_over_hour": true,
			},
			want: "lengkap",
		},
		{
			name: "shift above limit is over hour",
			ctx: map[string]any{
				"duration_minutes": intPtr(600),
				"max_work_minutes": 480,
				"pattern":          "SHIFT",
			},
			want: "over_hour",
		},
		{
			name: "shift below limit never under hour",
			ctx: map[string]any{
				"duration_minutes": intPtr(300),
				"max_work_minutes": 480,
				"work_minutes":     intPtr(480),
				"pattern":          "LONGSHIFT",
			},
			want: "lengkap",
		},
		{
			name: "non-shift below work minutes minus tolerance is under hour",
			ctx: map[string]any{
				"duration_minutes":  intPtr(400),
				"work_minutes":      intPtr(480),
				"tolerance_minutes": 0,
				"pattern":           "FIXED",
			},
			want: "under_hour",
		},
		{
			name: "non-shift shortfall within tolerance is complete",
			ctx: map[string]any{
				"duration_minutes":  intPtr(460),
				"work_minutes":      intPtr(480),
				"tolerance_minutes": 30,
				"pattern":           "FIXED",
			},
			want: "lengkap",
		},
		{
			name: "missing duration is complete",
			ctx:  map[string]any{"max_work_minutes": 480},
			want: "lengkap",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := auditReviewForDuration(tc.ctx); got != tc.want {
				t.Fatalf("auditReviewForDuration() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAuditEvaluateUsesMaxWorkMinutesForBothClocks(t *testing.T) {
	ctx := map[string]any{
		"pattern":           "FIXED",
		"has_in":            true,
		"has_out":           true,
		"duration_minutes":  intPtr(540),
		"work_minutes":      intPtr(480),
		"max_work_minutes":  480,
		"tolerance_minutes": 0,
	}

	status, review := auditEvaluate(ctx)
	if status != "hadir" || review != "over_hour" {
		t.Fatalf("auditEvaluate() = (%q, %q), want (hadir, over_hour)", status, review)
	}

	ctx["max_work_minutes"] = 600
	status, review = auditEvaluate(ctx)
	if status != "hadir" || review != "lengkap" {
		t.Fatalf("auditEvaluate() = (%q, %q), want (hadir, lengkap)", status, review)
	}
}

func TestAuditReviewForManualSaveUsesMaxWorkMinutes(t *testing.T) {
	ctx := map[string]any{
		"status":           "hadir",
		"has_in":           true,
		"has_out":          true,
		"duration_minutes": intPtr(540),
		"work_minutes":     intPtr(480),
		"max_work_minutes": 480,
	}

	if got := auditReviewForManualSave(ctx); got != "over_hour" {
		t.Fatalf("above limit: got %q, want over_hour", got)
	}

	ctx["max_work_minutes"] = 600
	if got := auditReviewForManualSave(ctx); got != "lengkap" {
		t.Fatalf("below limit: got %q, want lengkap", got)
	}

	ctx["max_work_minutes"] = 480
	ctx["excluded_from_over_hour"] = true
	if got := auditReviewForManualSave(ctx); got != "lengkap" {
		t.Fatalf("excluded: got %q, want lengkap", got)
	}
}

func TestAuditDurationMinutesOvernight(t *testing.T) {
	in := time.Date(2026, 11, 24, 23, 0, 0, 0, time.UTC)
	out := time.Date(2026, 11, 25, 7, 0, 0, 0, time.UTC)

	got := auditDurationMinutes(&in, &out)
	if got == nil || *got != 480 {
		t.Fatalf("auditDurationMinutes() = %v, want 480", got)
	}
}

func TestAuditMaxWorkMinutes(t *testing.T) {
	cases := []struct {
		value any
		want  int
	}{
		{nil, 0},
		{0, 0},
		{-2, 0},
		{8, 480},
		{7.5, 450},
		{0.5, 30},
		{"8", 480},
	}

	for _, tc := range cases {
		cfg := map[string]any{"audit_max_work_hours": tc.value}
		if got := auditMaxWorkMinutes(cfg); got != tc.want {
			t.Errorf("auditMaxWorkMinutes(%v) = %d, want %d", tc.value, got, tc.want)
		}
	}
}

func TestBuildAuditContextPassesMaxWorkMinutes(t *testing.T) {
	h := &handler{}
	facts := &auditFacts{maxWorkMinutes: 450}
	ctx := h.buildAuditContext(prepareRow{EmployeeID: 1, Date: "2026-11-25"}, facts)

	if got := toInt(ctx["max_work_minutes"]); got != 450 {
		t.Fatalf("max_work_minutes = %d, want 450", got)
	}
	if _, exists := ctx["max_overtime_minutes"]; exists {
		t.Fatal("max_overtime_minutes must no longer be part of the audit context")
	}
}
