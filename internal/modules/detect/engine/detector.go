package engine

import (
	"sort"
	"time"
)

// Detector runs the pipeline for one employee at a time. It holds only the
// configuration, so it is safe to reuse across employees.
type Detector struct {
	cfg Config
}

func New(cfg Config) *Detector {
	return &Detector{cfg: cfg}
}

// DetectEmployee runs parser → cluster → candidates → DP → sessions. Period
// bounds are compared date-only and inclusively; scans outside the bounds may
// still complete a pair, but their sessions are counted in BufferDropped.
func (d *Detector) DetectEmployee(emp EmployeeTaps, profile Profile, periodStart, periodEnd time.Time) Result {
	res := Result{EmpID: emp.EmpID, EmpCode: emp.EmpCode}
	res.NoProfile = ProfileWeight(profile, d.cfg) == 0

	taps, _ := Parse(emp.Taps, d.cfg.DuplicateWindow)
	clusters := ClusterTaps(taps, d.cfg.ClusterWindow)
	res.Clusters = len(clusters)
	if len(clusters) == 0 {
		return res
	}

	candidates := GenerateCandidates(clusters, profile, emp.ShiftHint, d.cfg)
	plan := Optimize(clusters, candidates, d.cfg)
	hasProfile := ProfileWeight(profile, d.cfg) > 0
	start, end := dateOnly(periodStart), dateOnly(periodEnd)
	seq := make(map[string]int)

	add := func(s Session) {
		// Identitas karyawan diisi di sini, bukan oleh pairSession/
		// singleSession: store memakai Session.EmpID pada unique key
		// (run_id, employee_id, work_date, seq).
		s.EmpID = emp.EmpID
		s.EmpCode = emp.EmpCode
		key := s.WorkDate.Format("2006-01-02")
		seq[key]++
		s.Seq = seq[key]
		if s.WorkDate.Before(start) || s.WorkDate.After(end) {
			res.BufferDropped++
			return
		}
		res.Sessions = append(res.Sessions, s)
	}

	for _, step := range plan.Steps {
		switch step.Kind {
		case StepPair:
			add(d.pairSession(clusters, step, plan.Margin, profile, hasProfile))
		case StepSingle:
			add(d.singleSession(clusters[step.Cluster], plan.Margin, profile, hasProfile))
		}
	}

	sort.SliceStable(res.Sessions, func(i, j int) bool {
		if res.Sessions[i].WorkDate.Equal(res.Sessions[j].WorkDate) {
			return res.Sessions[i].Seq < res.Sessions[j].Seq
		}
		return res.Sessions[i].WorkDate.Before(res.Sessions[j].WorkDate)
	})
	return res
}

func (d *Detector) pairSession(clusters []Cluster, step Step, margin float64, profile Profile, hasProfile bool) Session {
	in := clusters[step.Pair.Start].FirstTS
	out := clusters[step.Pair.End].LastTS
	s := Session{
		InTime:    &in,
		OutTime:   &out,
		Duration:  out.Sub(in),
		Status:    StatusNormalPair,
		InLogIDs:  append([]int64(nil), clusters[step.Pair.Start].LogIDs...),
		OutLogIDs: append([]int64(nil), clusters[step.Pair.End].LogIDs...),
		TapCount:  clusters[step.Pair.Start].Count + clusters[step.Pair.End].Count,
	}
	s.WorkDate = WorkDate(s.Status, s.InTime, s.OutTime)
	s.Type = SessionTypeOf(s.InTime, s.OutTime, s.WorkDate)

	ev := step.Pair.Evidence
	ev.Margin = margin
	conf, codes := Confidence(ev, hasProfile, d.cfg)
	s.Evidence = ev
	s.Confidence = conf
	s.NeedsAudit = NeedsAudit(conf, d.cfg)
	codes = append(codes, Anomalies(s, profile, d.cfg)...)
	s.AuditCodes = uniqueCodes(codes)
	return s
}

func (d *Detector) singleSession(c Cluster, margin float64, profile Profile, hasProfile bool) Session {
	at := c.FirstTS
	status, codes := ClassifySingle(at, profile, d.cfg)
	s := Session{
		Status:   status,
		TapCount: c.Count,
		Evidence: Evidence{
			Coverage:    0.45,
			Margin:      margin,
			DataQuality: dataQuality(c.Count),
		},
	}
	switch status {
	case StatusSingleIn:
		s.InTime = &at
		s.InLogIDs = append([]int64(nil), c.LogIDs...)
	case StatusSingleOut:
		s.OutTime = &at
		s.OutLogIDs = append([]int64(nil), c.LogIDs...)
	default:
		s.InLogIDs = append([]int64(nil), c.LogIDs...)
		s.OutLogIDs = append([]int64(nil), c.LogIDs...)
	}
	s.WorkDate = WorkDate(status, s.InTime, s.OutTime)
	if s.WorkDate.IsZero() {
		s.WorkDate = dateOnly(at)
	}
	s.Type = SessionTypeOf(s.InTime, s.OutTime, s.WorkDate)

	conf, confCodes := Confidence(s.Evidence, hasProfile, d.cfg)
	s.Confidence = conf
	s.NeedsAudit = NeedsAudit(conf, d.cfg) || status == StatusSingleUnknown
	codes = append(codes, confCodes...)
	codes = append(codes, Anomalies(s, profile, d.cfg)...)
	s.AuditCodes = uniqueCodes(codes)
	return s
}

// BootstrapSamples runs a geometry-only pass over the employee's history and
// returns the complete pairs that are clean enough to teach the profile.
func (d *Detector) BootstrapSamples(emp EmployeeTaps, before time.Time) []Session {
	if len(emp.Taps) == 0 {
		return nil
	}
	earliest := emp.Taps[0].ScanAt
	for _, t := range emp.Taps[1:] {
		if t.ScanAt.Before(earliest) {
			earliest = t.ScanAt
		}
	}
	res := d.DetectEmployee(emp, Profile{}, earliest, dateOnly(before))
	out := make([]Session, 0, len(res.Sessions))
	for _, s := range res.Sessions {
		if s.Status != StatusNormalPair || s.OutTime == nil || !s.OutTime.Before(before) {
			continue
		}
		// Margin dihitung untuk seluruh histori sekaligus; satu hari yang
		// ambigu membuat margin 0 dan membuang SEMUA sampel karyawan itu,
		// sehingga ia jatuh ke profil populasi. Bukti lokal (geometry) sudah
		// cukup untuk menyaring sampel bootstrap.
		if s.Evidence.Geometry < d.cfg.BootstrapMinGeometryScore {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (d *Detector) BootstrapProfile(emp EmployeeTaps, before time.Time) (Profile, bool) {
	samples := d.BootstrapSamples(emp, before)
	if len(samples) == 0 {
		return Profile{}, false
	}
	return BuildProfile(emp.EmpID, samples, before, d.cfg), true
}

// Detect runs every employee in a stable order so repeated runs are identical.
func (d *Detector) Detect(input PeriodInput) []Result {
	employees := append([]EmployeeTaps(nil), input.Employees...)
	sort.SliceStable(employees, func(i, j int) bool { return employees[i].EmpID < employees[j].EmpID })
	out := make([]Result, 0, len(employees))
	for _, emp := range employees {
		out = append(out, d.DetectEmployee(emp, input.Profiles[emp.EmpID], input.PeriodStart, input.PeriodEnd))
	}
	return out
}

func dataQuality(count int) float64 {
	if count <= 1 {
		return 1
	}
	return clamp(1-0.25*float64(count-1), 0, 1)
}

func uniqueCodes(codes []string) []string {
	if len(codes) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}
