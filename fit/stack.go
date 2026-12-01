package fit

import (
	"math"
	"slices"
)

// Stacking's weights.
//
// The weighted mean of the members' days misses an observation by the
// weighted sum of their misses, since the weights sum to 1.
//
// The weights that minimise the held-out root mean square error
// therefore minimise w'Gw, where G is the Gram matrix of the members'
// misses, over weights that are non-negative and sum to 1.
//
// That is a convex problem, solved here by projected gradient descent
// onto that simplex.
//
// Departure: pyPhenology searches weights by differential evolution over
// 1 to 10 for each member, normalised to sum to 1, so no weight can fall
// below 1/(1 + 10(n - 1)). The design asks for non-negative weights; this
// solves for them exactly, and a member can get none.

// stackSteps is the most projected-gradient steps one solve takes.
const stackSteps = 100000

// stackSettled is the change in every weight below which a solve stops.
const stackSettled = 1e-13

// stack returns the non-negative weights summing to 1 that minimise the
// sum over rows of the squared weighted miss. Each row is one held-out
// observation's misses, one per member. When every miss is 0 any weights
// do, and they stay equal.
//
// settled is false when the solve reached its step limit with the weights
// still moving: they are on the simplex, but not yet its minimum. A member
// that never crosses, missing by hundreds of days, can slow it that much.
func stack(misses [][]float64, members int) (weights []float64,
	settled bool) {
	gram := gramOf(misses, members)
	weights = make([]float64, members)
	var trace float64
	for j := range members {
		weights[j] = 1 / float64(members)
		trace += gram[j][j]
	}
	if trace == 0 {
		return weights, true
	}
	// The trace bounds the largest eigenvalue of the Gram matrix, so a
	// step of 1/(2 trace) never overshoots the gradient of w'Gw.
	step := 1 / (2 * trace)
	for range stackSteps {
		next := project(descend(gram, weights, step))
		change := largestChange(weights, next)
		weights = next
		if change < stackSettled {
			return weights, true
		}
	}
	return weights, false
}

// gramOf is the members' Gram matrix: entry j, k is the sum over rows of
// member j's miss times member k's.
func gramOf(misses [][]float64, members int) [][]float64 {
	gram := make([][]float64, members)
	for j := range gram {
		gram[j] = make([]float64, members)
		for k := range gram[j] {
			for _, row := range misses {
				gram[j][k] += row[j] * row[k]
			}
		}
	}
	return gram
}

// descend is one gradient step on w'Gw, whose gradient is 2Gw.
func descend(gram [][]float64, weights []float64, step float64) []float64 {
	next := make([]float64, len(weights))
	for j := range weights {
		var gradient float64
		for k, w := range weights {
			gradient += 2 * gram[j][k] * w
		}
		next[j] = weights[j] - step*gradient
	}
	return next
}

// project is the nearest point to v whose entries are non-negative and
// sum to 1 (Duchi et al. 2008): subtract the one threshold that makes the
// positive parts sum to 1, and clip at 0.
func project(v []float64) []float64 {
	sorted := slices.Clone(v)
	slices.Sort(sorted)
	slices.Reverse(sorted)
	var cumulative, threshold float64
	for j, value := range sorted {
		cumulative += value
		if t := (cumulative - 1) / float64(j+1); value > t {
			threshold = t
		}
	}
	out := make([]float64, len(v))
	for i, value := range v {
		out[i] = max(value-threshold, 0)
	}
	return out
}

// largestChange is the largest difference between matching entries.
func largestChange(a, b []float64) float64 {
	var largest float64
	for i := range a {
		largest = max(largest, math.Abs(a[i]-b[i]))
	}
	return largest
}
