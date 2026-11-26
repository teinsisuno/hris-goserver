package engine

// Confidence converts evidence into a confidence score. Components that a run
// cannot know (because there is no profile) are left out and the rest are
// renormalized; the coverage factor then lowers the result. No-profile runs are
// capped so they can never auto-accept.
func Confidence(ev Evidence, hasProfile bool, cfg Config) (float64, []string) {
	totalWeight := 0.0
	weighted := 0.0
	add := func(weight, score float64) {
		totalWeight += weight
		weighted += weight * score
	}
	add(cfg.Weights.Duration, ev.Duration)
	add(cfg.Weights.Sequence, ev.Sequence)
	add(cfg.Weights.Quality, ev.DataQuality)
	if hasProfile {
		add(cfg.Weights.In, ev.InMatch)
		add(cfg.Weights.Out, ev.OutMatch)
		add(cfg.Weights.Behavior, ev.Behavior)
	}

	base := 0.0
	if totalWeight > 0 {
		base = weighted / totalWeight
	}
	coverageFactor := 0.6 + 0.4*clamp(ev.Coverage, 0, 1)
	marginFactor := 0.5 + 0.5*clamp(ev.Margin, 0, 1)
	conf := base * coverageFactor * marginFactor
	if !hasProfile && conf > cfg.NoProfileConfidenceCap {
		conf = cfg.NoProfileConfidenceCap
	}

	codes := make([]string, 0, 3)
	if ev.Margin < 0.15 {
		codes = append(codes, "AMBIGUOUS_SEQUENCE")
	}
	if !hasProfile {
		codes = append(codes, "NO_PROFILE")
	}
	if ev.Coverage < 0.46 {
		codes = append(codes, "LOW_HISTORY")
	}
	return conf, codes
}

// NeedsAudit reports whether the confidence falls below the audit threshold.
func NeedsAudit(conf float64, cfg Config) bool {
	return conf < cfg.AuditThreshold
}
