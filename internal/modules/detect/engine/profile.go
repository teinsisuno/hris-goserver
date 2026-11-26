package engine

import (
	"math"
	"sort"
	"time"
)

// WeightedMinute is one time-of-day sample and its decay weight.
type WeightedMinute struct {
	Minutes float64
	Weight  float64
}

// CircularDistance returns the shortest distance in minutes between two
// times of day, so 23:50 and 00:10 are 20 minutes apart.
func CircularDistance(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 720 {
		d = 1440 - d
	}
	return d
}

// CircularMean returns the weighted mean time of day in [0,1440) and the
// resultant length R in [0,1]. No samples returns (0,0).
func CircularMean(samples []WeightedMinute) (float64, float64) {
	var sumSin, sumCos, sumW float64
	for _, s := range samples {
		rad := s.Minutes / 1440.0 * 2 * math.Pi
		sumSin += s.Weight * math.Sin(rad)
		sumCos += s.Weight * math.Cos(rad)
		sumW += s.Weight
	}
	if sumW <= 0 {
		return 0, 0
	}
	mean := math.Atan2(sumSin, sumCos) / (2 * math.Pi) * 1440
	if mean < 0 {
		mean += 1440
	}
	return mean, math.Hypot(sumSin, sumCos) / sumW
}

// CircularKDE finds the modes of a time-of-day distribution. It evaluates a
// Gaussian kernel on a 10-minute grid on the circle and merges peaks closer
// than mergeMinutes, keeping the denser one. Ties keep the earlier peak, so the
// result is deterministic.
func CircularKDE(samples []WeightedMinute, bandwidthMinutes, mergeMinutes float64) []Mode {
	if len(samples) == 0 || bandwidthMinutes <= 0 {
		return nil
	}
	const gridStep = 10.0
	const gridN = 144
	var density [gridN]float64
	for i := 0; i < gridN; i++ {
		center := float64(i) * gridStep
		for _, s := range samples {
			d := CircularDistance(center, s.Minutes) / bandwidthMinutes
			density[i] += s.Weight * math.Exp(-0.5*d*d)
		}
	}

	type peak struct {
		center  float64
		density float64
	}
	var peaks []peak
	for i := 0; i < gridN; i++ {
		left := density[(i+gridN-1)%gridN]
		right := density[(i+1)%gridN]
		cur := density[i]
		if cur <= 0 {
			continue
		}
		if cur >= left && cur >= right && (cur > left || cur > right) {
			peaks = append(peaks, peak{center: float64(i) * gridStep, density: cur})
		}
	}
	if len(peaks) == 0 {
		best := 0
		for i := 1; i < gridN; i++ {
			if density[i] > density[best] {
				best = i
			}
		}
		peaks = append(peaks, peak{center: float64(best) * gridStep, density: density[best]})
	}

	sort.SliceStable(peaks, func(i, j int) bool { return peaks[i].center < peaks[j].center })
	merged := make([]peak, 0, len(peaks))
	for _, p := range peaks {
		if len(merged) > 0 && CircularDistance(p.center, merged[len(merged)-1].center) < mergeMinutes {
			if p.density > merged[len(merged)-1].density {
				merged[len(merged)-1] = p
			}
			continue
		}
		merged = append(merged, p)
	}

	modes := make([]Mode, 0, len(merged))
	for _, p := range merged {
		count := 0
		for _, s := range samples {
			if CircularDistance(s.Minutes, p.center) <= bandwidthMinutes*1.5 {
				count++
			}
		}
		modes = append(modes, Mode{CenterMinutes: p.center, SpreadMinutes: bandwidthMinutes, Samples: count})
	}
	return modes
}

// MatchScore is 1 at a mode center and falls linearly to 0 at
// toleranceMinutes. No mode within tolerance scores 0.
func MatchScore(modes []Mode, minutes, toleranceMinutes float64) float64 {
	if len(modes) == 0 || toleranceMinutes <= 0 {
		return 0
	}
	best := 0.0
	for _, m := range modes {
		d := CircularDistance(minutes, m.CenterMinutes)
		if d <= toleranceMinutes {
			if s := 1 - d/toleranceMinutes; s > best {
				best = s
			}
		}
	}
	return best
}

// ProfileWeight is n/(n+8) capped by MaxProfileWeight. A population profile is
// deliberately weak, and no samples means no profile influence.
func ProfileWeight(p Profile, cfg Config) float64 {
	if p.Samples == 0 {
		return 0
	}
	if p.FromPopulation {
		return cfg.PopulationPriorWeight
	}
	w := float64(p.Samples) / (float64(p.Samples) + 8)
	if w > cfg.MaxProfileWeight {
		w = cfg.MaxProfileWeight
	}
	return w
}

// BuildProfile learns one employee's IN/OUT modes and duration from trusted
// sessions that finished strictly before the cutoff.
func BuildProfile(empID int64, samples []Session, before time.Time, cfg Config) Profile {
	return buildProfile(empID, samples, before, cfg, false)
}

// BuildPopulationProfile is the weak fallback prior learned from every
// employee's trusted sessions.
func BuildPopulationProfile(samples []Session, before time.Time, cfg Config) Profile {
	return buildProfile(0, samples, before, cfg, true)
}

func buildProfile(empID int64, samples []Session, before time.Time, cfg Config, population bool) Profile {
	p := Profile{EmpID: empID, ComputedBefore: before, FromPopulation: population}
	var in, out []WeightedMinute
	var durations []float64
	halfLife := float64(cfg.ProfileHalfLifeDays)
	if halfLife <= 0 {
		halfLife = 90
	}
	for _, s := range samples {
		if s.Status != StatusNormalPair || s.InTime == nil || s.OutTime == nil {
			continue
		}
		if !s.OutTime.Before(before) {
			continue
		}
		age := before.Sub(s.WorkDate).Hours() / 24
		if age < 0 {
			age = 0
		}
		w := math.Pow(0.5, age/halfLife)
		in = append(in, WeightedMinute{Minutes: minuteOfDay(*s.InTime), Weight: w})
		out = append(out, WeightedMinute{Minutes: minuteOfDay(*s.OutTime), Weight: w})
		durations = append(durations, s.OutTime.Sub(*s.InTime).Minutes())
		p.Samples++
	}
	if p.Samples == 0 {
		return p
	}
	p.InModes = CircularKDE(in, 60, 120)
	p.OutModes = CircularKDE(out, 60, 120)
	p.DurationMedian, p.DurationStdDev = medianStdDev(durations)
	p.DurationSamples = len(durations)
	return p
}

func minuteOfDay(t time.Time) float64 {
	return float64(t.Hour()*60 + t.Minute()) + float64(t.Second())/60
}

func medianStdDev(values []float64) (float64, float64) {
	if len(values) == 0 {
		return 0, 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	var median float64
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		median = (sorted[mid-1] + sorted[mid]) / 2
	} else {
		median = sorted[mid]
	}
	var sum float64
	for _, v := range sorted {
		d := v - median
		sum += d * d
	}
	return median, math.Sqrt(sum / float64(len(sorted)))
}
