package engine

import (
	"math"
	"sort"
)

type StepKind int

const (
	StepNone StepKind = iota
	StepSingle
	StepPair
)

// Step is one decision over the chronological cluster list.
type Step struct {
	Kind    StepKind
	Cluster int
	Pair    PairCandidate
}

// Plan is the minimum-cost segmentation plus the cost of the best alternative
// and the relative margin between them.
type Plan struct {
	Steps      []Step
	Cost       float64
	SecondCost float64
	Margin     float64
}

// Optimize chooses the cheapest sequence of single taps and consecutive pairs.
// Ties keep the earlier decision: the forward pass only updates a cell on a
// strictly lower cost.
func Optimize(clusters []Cluster, candidates map[int][]PairCandidate, cfg Config) Plan {
	n := len(clusters)
	if n == 0 {
		return Plan{Margin: 1}
	}

	dp := make([]float64, n+1)
	for i := 1; i <= n; i++ {
		dp[i] = math.Inf(1)
	}
	choice := make([]Step, n+1)

	for i := 0; i < n; i++ {
		if math.IsInf(dp[i], 1) {
			continue
		}
		if c := dp[i] + cfg.UnmatchedPenalty; c < dp[i+1] {
			dp[i+1] = c
			choice[i+1] = Step{Kind: StepSingle, Cluster: i}
		}
		for _, cand := range candidates[i] {
			if cand.End != i+1 || i+2 > n {
				continue
			}
			if c := dp[i] + cand.Cost; c < dp[i+2] {
				dp[i+2] = c
				choice[i+2] = Step{Kind: StepPair, Cluster: i, Pair: cand}
			}
		}
	}

	steps := make([]Step, 0, n)
	for idx := n; idx > 0; {
		st := choice[idx]
		if st.Kind == StepNone {
			break
		}
		steps = append(steps, st)
		if st.Kind == StepPair {
			idx -= 2
		} else {
			idx--
		}
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}

	second := secondBestCost(clusters, candidates, cfg)
	margin := 1.0
	if !math.IsInf(second, 1) {
		margin = clamp((second-dp[n])/math.Max(dp[n], 0.1), 0, 1)
	}

	return Plan{Steps: steps, Cost: dp[n], SecondCost: second, Margin: margin}
}

// secondBestCost returns the cheapest path that differs from the best at some
// decision. The suffix recurrence is small enough (clusters per period) to run
// directly.
func secondBestCost(clusters []Cluster, candidates map[int][]PairCandidate, cfg Config) float64 {
	n := len(clusters)
	bestMemo := make([]float64, n+1)
	secondMemo := make([]float64, n+1)
	done := make([]bool, n+1)

	var compute func(i int) (float64, float64)
	compute = func(i int) (float64, float64) {
		if i >= n {
			return 0, math.Inf(1)
		}
		if done[i] {
			return bestMemo[i], secondMemo[i]
		}

		type option struct {
			local float64
			next  int
		}
		opts := []option{{local: cfg.UnmatchedPenalty, next: i + 1}}
		for _, c := range candidates[i] {
			if c.End == i+1 {
				opts = append(opts, option{local: c.Cost, next: i + 2})
			}
		}

		type scored struct {
			cost  float64
			local float64
			next  int
		}
		scoredOpts := make([]scored, 0, len(opts))
		for _, o := range opts {
			b, _ := compute(o.next)
			scoredOpts = append(scoredOpts, scored{cost: o.local + b, local: o.local, next: o.next})
		}
		sort.SliceStable(scoredOpts, func(a, b int) bool { return scoredOpts[a].cost < scoredOpts[b].cost })

		best := scoredOpts[0].cost
		_, tailSecond := compute(scoredOpts[0].next)
		second := scoredOpts[0].local + tailSecond
		for _, o := range scoredOpts[1:] {
			if o.cost < second {
				second = o.cost
			}
		}

		done[i] = true
		bestMemo[i] = best
		secondMemo[i] = second
		return best, second
	}

	_, second := compute(0)
	return second
}
