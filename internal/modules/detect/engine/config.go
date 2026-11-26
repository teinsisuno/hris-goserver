package engine

import "time"

// Weights are the initial component weights for the confidence score. They are
// a starting point, not a calibrated result, and are copied into every run's
// snapshot.
type Weights struct {
	In       float64
	Out      float64
	Duration float64
	Behavior float64
	Sequence float64
	Quality  float64
}

// Config controls parsing, scoring, confidence, and profile activation.
type Config struct {
	DuplicateWindow   time.Duration
	ClusterWindow     time.Duration
	MinSessionDuration time.Duration
	MaxSessionDuration time.Duration

	BufferDays        int
	HistoryWindowDays int

	ProfileHalfLifeDays   int
	MaxProfileWeight      float64
	PopulationPriorWeight float64

	AutoAcceptThreshold    float64
	AuditThreshold         float64
	NoProfileConfidenceCap float64

	UnmatchedPenalty  float64
	BootstrapMinGeometryScore float64
	BootstrapMinMargin        float64

	SingleModeMaxDistanceMinutes float64
	SingleAmbiguityGapMinutes    float64
	ProfileMatchToleranceMinutes float64

	CompareToleranceMinutes int

	Weights Weights
}

func DefaultConfig() Config {
	return Config{
		DuplicateWindow:    2 * time.Minute,
		ClusterWindow:      10 * time.Minute,
		MinSessionDuration: 2 * time.Hour,
		MaxSessionDuration: 18 * time.Hour,

		BufferDays:        1,
		HistoryWindowDays: 90,

		ProfileHalfLifeDays:   90,
		MaxProfileWeight:      0.80,
		PopulationPriorWeight: 0.25,

		AutoAcceptThreshold:    0.85,
		AuditThreshold:         0.65,
		NoProfileConfidenceCap: 0.84,

		UnmatchedPenalty:          1.5,
		BootstrapMinGeometryScore: 0.85,
		BootstrapMinMargin:        0.25,

		SingleModeMaxDistanceMinutes: 90,
		SingleAmbiguityGapMinutes:    30,
		ProfileMatchToleranceMinutes: 120,

		CompareToleranceMinutes: 5,

		Weights: Weights{
			In:       0.20,
			Out:      0.20,
			Duration: 0.20,
			Behavior: 0.15,
			Sequence: 0.15,
			Quality:  0.10,
		},
	}
}
