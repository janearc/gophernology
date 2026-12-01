package fit

import (
	"context"
	"fmt"
	"math"
)

// minimumPoints is the fewest grid points per parameter: two, both ends.
const minimumPoints = 2

// Brute minimises f over a grid, as SciPy's brute does with pyPhenology's
// ranges: Points values per searched parameter from Min to Max, both
// included, every combination asked, the last parameter varying fastest,
// and the first lowest kept.
//
// A bound with Min equal to Max is not a grid axis. The grid is Points to
// the power of the searched parameters, so keep it to two or three, as
// pyPhenology warns. The context is checked before each evaluation.
//
// Departure: SciPy's brute finishes with a local search from the best
// point, fmin_bfgs in pyPhenology. A loss that moves in whole days has no
// gradient to follow, so there is none here.
func Brute(ctx context.Context, f func([]float64) float64, bounds []Bound,
	opts BruteOptions) (Result, error) {
	free, err := searched(bounds)
	if err != nil {
		return Result{}, err
	}
	if opts.Points < minimumPoints {
		return Result{}, fmt.Errorf("%w: Ns %d is below %d", ErrOptions,
			opts.Points, minimumPoints)
	}
	index := make([]int, len(free))
	best := Result{Loss: math.Inf(1), Converged: true}
	for {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		x := gridPoint(bounds, free, index, opts.Points)
		loss := f(x)
		best.Evaluations++
		if best.X == nil || loss < best.Loss {
			best.X, best.Loss = x, loss
		}
		if !advance(index, opts.Points) {
			return best, nil
		}
	}
}

// gridPoint is the point at these grid indexes, fixed parameters at
// their value.
func gridPoint(bounds []Bound, free, index []int, points int) []float64 {
	x := make([]float64, len(bounds))
	for i, b := range bounds {
		x[i] = b.Min
	}
	for j, i := range free {
		b := bounds[i]
		x[i] = b.Min + (b.Max-b.Min)*float64(index[j])/float64(points-1)
	}
	return x
}

// advance moves the indexes to the next grid point, the last fastest, and
// reports false when the grid is done.
func advance(index []int, points int) bool {
	for j := len(index) - 1; j >= 0; j-- {
		index[j]++
		if index[j] < points {
			return true
		}
		index[j] = 0
	}
	return false
}
