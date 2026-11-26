package engine

import "math"

// Anomalies lists inspection flags for a finished session. They are hints, not
// verdicts that the attendance is wrong.
func Anomalies(s Session, profile Profile, cfg Config) []string {
	codes := make([]string, 0, 6)
	if s.InTime == nil {
		codes = append(codes, "MISSING_IN")
	}
	if s.OutTime == nil {
		codes = append(codes, "MISSING_OUT")
	}

	unusualDuration := s.Duration < cfg.MinSessionDuration || s.Duration > cfg.MaxSessionDuration
	if !unusualDuration && profile.DurationSamples > 0 && profile.DurationStdDev > 0 {
		unusualDuration = math.Abs(s.Duration.Minutes()-profile.DurationMedian) > 3*profile.DurationStdDev
	}
	if unusualDuration {
		codes = append(codes, "UNUSUAL_DURATION")
	}

	if profile.Samples > 0 {
		if s.InTime != nil && MatchScore(profile.InModes, minuteOfDay(*s.InTime), cfg.ProfileMatchToleranceMinutes) == 0 {
			codes = append(codes, "UNUSUAL_IN_TIME")
		}
		if s.OutTime != nil && MatchScore(profile.OutModes, minuteOfDay(*s.OutTime), cfg.ProfileMatchToleranceMinutes) == 0 {
			codes = append(codes, "UNUSUAL_OUT_TIME")
		}
	}
	if profile.Samples == 0 {
		codes = append(codes, "LOW_HISTORY")
		if !profile.FromPopulation {
			codes = append(codes, "NO_PROFILE")
		}
	}
	return codes
}
