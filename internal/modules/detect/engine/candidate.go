package engine

import "math"

// PairCandidate is one possible IN/OUT pair made of two consecutive clusters.
type PairCandidate struct {
	Start    int
	End      int
	Cost     float64
	Score    float64
	Evidence Evidence
}

// GenerateCandidates scores every consecutive cluster pair. Only pairs whose
// duration falls inside the configured bounds are produced; profile components
// are scaled by the profile weight and the remaining weight goes to geometry.
// The shift hint only penalizes pairs whose direction contradicts the work
// pattern — it never adds evidence.
func GenerateCandidates(clusters []Cluster, profile Profile, hint ShiftHint, cfg Config) map[int][]PairCandidate {
	out := make(map[int][]PairCandidate)
	w := ProfileWeight(profile, cfg)
	profileWeight := cfg.Weights.In + cfg.Weights.Out + cfg.Weights.Behavior
	geometryWeight := cfg.Weights.Duration + cfg.Weights.Sequence + cfg.Weights.Quality
	totalWeight := profileWeight*w + geometryWeight*(1-w)

	for i := 0; i+1 < len(clusters); i++ {
		dur := clusters[i+1].LastTS.Sub(clusters[i].FirstTS)
		if dur < cfg.MinSessionDuration || dur > cfg.MaxSessionDuration {
			continue
		}

		ev := Evidence{
			InMatch:  MatchScore(profile.InModes, minuteOfDay(clusters[i].FirstTS), cfg.ProfileMatchToleranceMinutes),
			OutMatch: MatchScore(profile.OutModes, minuteOfDay(clusters[i+1].LastTS), cfg.ProfileMatchToleranceMinutes),
			Sequence: 1,
		}
		ev.Behavior = (ev.InMatch + ev.OutMatch) / 2

		// Tanpa sampel durasi, jangan menilai durasi terhadap asumsi 8 jam.
		// Bootstrap justru memakai skor geometri untuk Mempelajari durasi shift
		// nyata (mis. shift pabrik 12 jam); target 8 jam akan menolak semua
		// kandidat dan karyawan tidak pernah punya profil sendiri.
		ev.Duration = 1
		if profile.DurationSamples > 0 {
			ev.Duration = clamp(1-math.Abs(dur.Minutes()-profile.DurationMedian)/240, 0, 1)
		}
		duplicates := 0
		if clusters[i].Count > 1 {
			duplicates += clusters[i].Count - 1
		}
		if clusters[i+1].Count > 1 {
			duplicates += clusters[i+1].Count - 1
		}
		ev.DataQuality = clamp(1-0.25*float64(duplicates), 0, 1)
		ev.Coverage = totalWeight
		ev.Geometry = GeometryScore(ev)

		cost := 0.0
		cost += cfg.Weights.In * w * (1 - ev.InMatch)
		cost += cfg.Weights.Out * w * (1 - ev.OutMatch)
		cost += cfg.Weights.Behavior * w * (1 - ev.Behavior)
		cost += cfg.Weights.Duration * (1 - w) * (1 - ev.Duration)
		cost += cfg.Weights.Sequence * (1 - w) * (1 - ev.Sequence)
		cost += cfg.Weights.Quality * (1 - w) * (1 - ev.DataQuality)
		if totalWeight > 0 {
			cost /= totalWeight
		}

		// Pola kerja menentukan arah: pola siang tidak boleh memasangkan tap
		// sore dengan tap pagi berikutnya, dan sebaliknya.
		local := hint.HintForDate(clusters[i].FirstTS)
		overnight := !dateOnly(clusters[i].FirstTS).Equal(dateOnly(clusters[i+1].LastTS))
		if (local.DayOnly && overnight) || (local.NightOnly && !overnight) {
			cost += cfg.MisalignedShiftPenalty
		}

		out[i] = append(out[i], PairCandidate{
			Start:    i,
			End:      i + 1,
			Cost:     cost,
			Score:    1 - cost,
			Evidence: ev,
		})
	}
	return out
}

// GeometryScore blends the three components that need no profile history. It
// is the eligibility signal for bootstrap samples.
func GeometryScore(ev Evidence) float64 {
	cfg := DefaultConfig()
	w := cfg.Weights.Duration + cfg.Weights.Sequence + cfg.Weights.Quality
	if w <= 0 {
		return 0
	}
	return (cfg.Weights.Duration*ev.Duration + cfg.Weights.Sequence*ev.Sequence + cfg.Weights.Quality*ev.DataQuality) / w
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
