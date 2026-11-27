package engine

import "time"

// RawTap is one fingerprint scan as read from att_raw_logs.
type RawTap struct {
	LogID   int64
	EmpID   int64
	EmpCode string
	ScanAt  time.Time
}

// Tap is a normalized scan. Duplicates folded into it are counted, not
// discarded from the evidence.
type Tap struct {
	LogID      int64
	EmpID      int64
	ScanAt     time.Time
	Duplicates int
}

// Cluster is one activity made of consecutive scans close in time.
type Cluster struct {
	FirstTS time.Time
	LastTS  time.Time
	Count   int
	LogIDs  []int64
}

// Mode is one peak of an employee's time-of-day distribution.
type Mode struct {
	CenterMinutes float64
	SpreadMinutes float64
	Samples       int
}

// Profile is the behavioral history used to score candidates and classify
// single taps. Samples == 0 means no profile at all.
type Profile struct {
	EmpID           int64
	InModes         []Mode
	OutModes        []Mode
	DurationMedian  float64
	DurationStdDev  float64
	DurationSamples int
	Samples         int
	FromPopulation  bool
	ComputedBefore  time.Time
}

type SessionStatus string

const (
	StatusNormalPair    SessionStatus = "NORMAL_PAIR"
	StatusSingleIn      SessionStatus = "SINGLE_IN"
	StatusSingleOut     SessionStatus = "SINGLE_OUT"
	StatusSingleUnknown SessionStatus = "SINGLE_UNKNOWN"
)

type SessionType string

const (
	TypeMorning   SessionType = "MORNING"
	TypeOvernight SessionType = "OVERNIGHT"
	TypeIrregular SessionType = "IRREGULAR"
	TypeUnknown   SessionType = "UNKNOWN"
)

// Evidence holds the component scores used to explain a decision.
type Evidence struct {
	InMatch     float64 `json:"in_match"`
	OutMatch    float64 `json:"out_match"`
	Duration    float64 `json:"duration"`
	Behavior    float64 `json:"behavior"`
	Sequence    float64 `json:"sequence"`
	DataQuality float64 `json:"data_quality"`
	Coverage    float64 `json:"coverage"`
	Margin      float64 `json:"margin"`
	Geometry    float64 `json:"geometry"`
}

// Session is one detected work session.
type Session struct {
	EmpID      int64
	EmpCode    string
	WorkDate   time.Time
	Seq        int
	InTime     *time.Time
	OutTime    *time.Time
	Duration   time.Duration
	Status     SessionStatus
	Type       SessionType
	Confidence float64
	NeedsAudit bool
	AuditCodes []string
	Evidence   Evidence
	InLogIDs   []int64
	OutLogIDs  []int64
	TapCount   int
}

// ShiftWindow is one shift in the employee's work pattern.
type ShiftWindow struct {
	StartMinutes float64
	EndMinutes   float64
	Overnight    bool
}

// ShiftHint is the direction implied by the employee's work pattern. It only
// breaks the day/night ambiguity of two-tap days; all evidence still comes
// from raw scans. A zero hint means "tidak diketahui" and changes nothing.
type ShiftHint struct {
	DayOnly   bool
	NightOnly bool
	Shifts    []ShiftWindow
	ByDate    map[string]ShiftHint
}

// HintForDate memakai hint khusus tanggal bila ada, selain itu arah cadangan.
func (h ShiftHint) HintForDate(day time.Time) ShiftHint {
	if h.ByDate != nil {
		if specific, ok := h.ByDate[day.Format("2006-01-02")]; ok {
			return specific
		}
	}
	return ShiftHint{DayOnly: h.DayOnly, NightOnly: h.NightOnly}
}

// HintFromShifts derives the direction from a work pattern's shift windows.
// Shifts without a real window (mis. hari Minggu 00:00–00:00) are ignored.
func HintFromShifts(shifts []ShiftWindow) ShiftHint {
	hint := ShiftHint{}
	day, night := 0, 0
	for _, s := range shifts {
		if s.StartMinutes == 0 && s.EndMinutes == 0 {
			continue
		}
		hint.Shifts = append(hint.Shifts, s)
		// Shift yang berakhir <= mulai melintasi tengah malam walaupun flag
		// is_overnight di data belum diisi.
		if s.Overnight || s.EndMinutes <= s.StartMinutes {
			night++
		} else {
			day++
		}
	}
	hint.DayOnly = day > 0 && night == 0
	hint.NightOnly = night > 0 && day == 0
	return hint
}

// EmployeeTaps groups raw scans for one employee.
type EmployeeTaps struct {
	EmpID     int64
	EmpCode   string
	Taps      []RawTap
	ShiftHint ShiftHint
}

// Result is the detection output for one employee.
type Result struct {
	EmpID         int64
	EmpCode       string
	Sessions      []Session
	Clusters      int
	BufferDropped int
	NoProfile     bool
}

// PeriodInput is everything the detector needs for one run.
type PeriodInput struct {
	PeriodStart time.Time
	PeriodEnd   time.Time
	Employees   []EmployeeTaps
	Profiles    map[int64]Profile
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
