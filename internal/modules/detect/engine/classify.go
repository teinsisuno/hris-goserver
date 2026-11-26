package engine

import (
	"math"
	"time"
)

// WorkDate assigns a session to the date its working day belongs to. A pair
// belongs to the IN date, including overnight pairs.
func WorkDate(status SessionStatus, in, out *time.Time) time.Time {
	if status == StatusSingleOut && out != nil {
		return dateOnly(*out)
	}
	if in != nil {
		return dateOnly(*in)
	}
	if out != nil {
		return dateOnly(*out)
	}
	return time.Time{}
}

// SessionTypeOf describes the shape of a session without changing its status.
func SessionTypeOf(in, out *time.Time, workDate time.Time) SessionType {
	if in == nil || out == nil {
		return TypeUnknown
	}
	if !dateOnly(*out).Equal(dateOnly(*in)) {
		return TypeOvernight
	}
	if out.Hour() < in.Hour() {
		return TypeOvernight
	}
	if in.Hour() < 12 {
		return TypeMorning
	}
	return TypeIrregular
}

// ClassifySingle decides whether a lone tap is IN, OUT, or genuinely unknown.
// It never forces a role when the tap sits between the two modes or when there
// is no history.
func ClassifySingle(at time.Time, profile Profile, cfg Config) (SessionStatus, []string) {
	if profile.Samples == 0 && !profile.FromPopulation {
		return StatusSingleUnknown, []string{"LOW_HISTORY"}
	}
	minutes := minuteOfDay(at)
	inDist, inMode := nearestMode(profile.InModes, minutes)
	outDist, outMode := nearestMode(profile.OutModes, minutes)
	inTol := modeTolerance(inMode, cfg)
	outTol := modeTolerance(outMode, cfg)

	if inDist <= inTol && outDist-inDist >= cfg.SingleAmbiguityGapMinutes {
		return StatusSingleIn, nil
	}
	if outDist <= outTol && inDist-outDist >= cfg.SingleAmbiguityGapMinutes {
		return StatusSingleOut, nil
	}
	return StatusSingleUnknown, []string{"AMBIGUOUS_ROLE"}
}

func nearestMode(modes []Mode, minutes float64) (float64, Mode) {
	best := math.Inf(1)
	var bestMode Mode
	for _, m := range modes {
		d := CircularDistance(minutes, m.CenterMinutes)
		if d < best {
			best = d
			bestMode = m
		}
	}
	return best, bestMode
}

func modeTolerance(m Mode, cfg Config) float64 {
	tol := cfg.SingleModeMaxDistanceMinutes
	if spread := 2 * m.SpreadMinutes; spread > tol {
		tol = spread
	}
	return tol
}
