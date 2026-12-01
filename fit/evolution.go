package fit

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// This file is SciPy's differential_evolution (scipy/optimize/
// _differentialevolution.py), ported for strategy best1bin and immediate
// updating, SciPy's default and the only mode pyPhenology uses.
//
// The population lives in the unit box, one column per searched
// parameter, and is scaled to the bounds only to be evaluated, as SciPy
// does.
//
// Departures from SciPy, each deliberate:
//   - The random numbers are math/rand/v2's PCG, not numpy's, so no run
//     matches SciPy's draw for draw; the algorithm and its order of draws
//     per step are SciPy's.
//   - The two population members a mutation takes are drawn directly, not
//     by shuffling the whole population and keeping the first five.
//   - A dither range with equal ends is a constant, and draws nothing.
//   - No final polish. SciPy polishes with L-BFGS-B by default and
//     pyPhenology leaves it on, but a phenology model's loss moves in
//     whole days, so its gradient is zero almost everywhere and the polish
//     only spends evaluations.
//   - maxfun, x0, constraints, integrality, vectorized and workers are
//     not ported; Fit predicts in parallel inside one evaluation instead.

// minimumPopulation is SciPy's floor on the population size: it is the
// larger of this and popsize times the number of searched parameters.
const minimumPopulation = 5

// mutationLimit is SciPy's ceiling on mutation: each end is in [0, 2).
const mutationLimit = 2

// generatorStream is the second word of every PCG seeded in this package:
// one stream per seed, so a seed alone says which numbers are drawn.
const generatorStream = 0

// Evolve minimises f over the bounds by differential evolution and
// returns the best point found. It is deterministic for a seed.
//
// A bound with Min equal to Max holds its parameter fixed: f always sees
// that value, and the population is sized by the searched parameters
// alone, as pyPhenology passes SciPy only the parameters it estimates.
//
// f is called from one goroutine at a time. The context is checked before
// each generation.
func Evolve(ctx context.Context, f func([]float64) float64, bounds []Bound,
	opts EvolutionOptions, seed uint64) (Result, error) {
	free, err := searched(bounds)
	if err != nil {
		return Result{}, err
	}
	if err := opts.check(); err != nil {
		return Result{}, err
	}
	e := newEvolution(f, bounds, free, opts, seed)
	e.initialise()
	for generation := 1; generation <= opts.MaxIterations; generation++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		e.generation()
		if e.converged() {
			return e.result(generation, true), nil
		}
	}
	return e.result(opts.MaxIterations, false), nil
}

// searched checks the bounds and returns the indexes of those searched.
func searched(bounds []Bound) ([]int, error) {
	var free []int
	for i, b := range bounds {
		if !finite(b.Min, b.Max) || b.Min > b.Max {
			return nil, fmt.Errorf(
				"%w: parameter %d runs from %g to %g",
				ErrBounds, i, b.Min, b.Max,
			)
		}
		if b.Min < b.Max {
			free = append(free, i)
		}
	}
	if len(free) == 0 {
		return nil, fmt.Errorf(
			"%w: %d bounds, none with Min below Max",
			ErrNothingToFit, len(bounds),
		)
	}
	return free, nil
}

// finite reports whether none of the numbers is NaN or infinite.
func finite(numbers ...float64) bool {
	for _, n := range numbers {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return false
		}
	}
	return true
}

// check refuses what SciPy refuses, and a strategy or init not ported.
func (o EvolutionOptions) check() error {
	low, high := o.Mutation[0], o.Mutation[1]
	problems := []struct {
		bad  bool
		what string
	}{
		{o.Strategy != Best1Bin, fmt.Sprintf(
			"strategy %q is not ported; only %q is",
			o.Strategy, Best1Bin)},
		{o.MaxIterations < 1, fmt.Sprintf(
			"maxiter %d", o.MaxIterations)},
		{o.PopulationSize < 1, fmt.Sprintf(
			"popsize %d", o.PopulationSize)},
		{!(o.Tolerance >= 0 && o.AbsoluteTolerance >= 0), fmt.Sprintf(
			"tol %g and atol %g must not be negative", o.Tolerance,
			o.AbsoluteTolerance)},
		{!(low >= 0 && low < mutationLimit && high >= 0 &&
			high < mutationLimit), fmt.Sprintf(
			"mutation %v must be in [0, 2)", o.Mutation)},
		{!(o.Recombination >= 0 && o.Recombination <= 1), fmt.Sprintf(
			"recombination %g must be in [0, 1]", o.Recombination)},
		{o.Init != LatinHypercube && o.Init != RandomInit, fmt.Sprintf(
			"init %q is not ported", o.Init)},
	}
	for _, p := range problems {
		if p.bad {
			return fmt.Errorf("%w: %s", ErrOptions, p.what)
		}
	}
	return nil
}

// generator is a PCG generator for the seed.
func generator(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, generatorStream))
}

// evolution is one search in progress. population[0] is always the best
// member, as SciPy keeps it.
type evolution struct {
	f           func([]float64) float64
	bounds      []Bound
	free        []int // the searched bounds, one population column each
	options     EvolutionOptions
	random      *rand.Rand
	population  [][]float64 // in the unit box
	energies    []float64
	evaluations int
	scale       float64 // this generation's mutation
}

// newEvolution sizes the population as SciPy does.
func newEvolution(f func([]float64) float64, bounds []Bound, free []int,
	opts EvolutionOptions, seed uint64) *evolution {
	size := max(minimumPopulation, opts.PopulationSize*len(free))
	return &evolution{f: f, bounds: bounds, free: free, options: opts,
		random: generator(seed), population: make([][]float64, size),
		energies: make([]float64, size)}
}

// initialise draws the first population, evaluates every member, and
// puts the best first.
func (e *evolution) initialise() {
	if e.options.Init == LatinHypercube {
		e.latinHypercube()
	} else {
		e.uniform()
	}
	for i, member := range e.population {
		e.energies[i] = e.energy(member)
	}
	e.promote()
}

// latinHypercube is SciPy's init_population_lhs: member i of a column is
// drawn from the i-th of n equal strata, then each column is shuffled.
func (e *evolution) latinHypercube() {
	n, k := len(e.population), len(e.free)
	segment := 1 / float64(n)
	samples := make([][]float64, n)
	for i := range samples {
		samples[i] = make([]float64, k)
		for j := range samples[i] {
			samples[i][j] = segment*e.random.Float64() +
				float64(i)*segment
		}
	}
	for i := range e.population {
		e.population[i] = make([]float64, k)
	}
	for j := range k {
		order := e.random.Perm(n)
		for i := range n {
			e.population[i][j] = samples[order[i]][j]
		}
	}
}

// uniform is SciPy's init_population_random.
func (e *evolution) uniform() {
	for i := range e.population {
		e.population[i] = make([]float64, len(e.free))
		for j := range e.population[i] {
			e.population[i][j] = e.random.Float64()
		}
	}
}

// point scales a member from the unit box to the bounds, as SciPy's
// _scale_parameters, with every fixed parameter at its value.
func (e *evolution) point(unit []float64) []float64 {
	x := make([]float64, len(e.bounds))
	for i, b := range e.bounds {
		x[i] = b.Min
	}
	for j, i := range e.free {
		b := e.bounds[i]
		x[i] = 0.5*(b.Min+b.Max) + (unit[j]-0.5)*(b.Max-b.Min)
	}
	return x
}

// energy evaluates a member and counts the evaluation.
func (e *evolution) energy(unit []float64) float64 {
	e.evaluations++
	return e.f(e.point(unit))
}

// generation is one pass of SciPy's __next__ with immediate updating: a
// trial for each member in turn, kept when it is no worse, and promoted
// to first when it is no worse than the best.
func (e *evolution) generation() {
	e.scale = e.mutation()
	for candidate := range e.population {
		trial := e.mutate(candidate)
		e.ensure(trial)
		energy := e.energy(trial)
		// SciPy's _accept_trial takes a trial on <= (scipy/
		// optimize/_differentialevolution.py, line 1593 of main
		// on 2026-12-01), for both steps here, the replace and the
		// promote (lines 1664 to 1679). A tie replaces its member.
		if energy <= e.energies[candidate] {
			e.population[candidate] = trial
			e.energies[candidate] = energy
			if energy <= e.energies[0] {
				e.promote()
			}
		}
	}
}

// mutation is this generation's scale: drawn from the dither range, or
// the constant when its ends are equal.
func (e *evolution) mutation() float64 {
	low := min(e.options.Mutation[0], e.options.Mutation[1])
	high := max(e.options.Mutation[0], e.options.Mutation[1])
	if low == high {
		return low
	}
	return low + (high-low)*e.random.Float64()
}

// mutate is SciPy's _mutate for best1bin: the best member plus the scaled
// difference of two others, crossed with the candidate binomially, with
// one random column always taken from the mutant.
func (e *evolution) mutate(candidate int) []float64 {
	fill := e.random.IntN(len(e.free))
	first := e.other(candidate, candidate)
	second := e.other(candidate, first)
	best, a, b := e.population[0], e.population[first], e.population[second]
	trial := slices.Clone(e.population[candidate])
	for j := range trial {
		crossed := e.random.Float64() < e.options.Recombination
		if crossed || j == fill {
			trial[j] = best[j] + e.scale*(a[j]-b[j])
		}
	}
	return trial
}

// other is a random member that is neither of the two given.
func (e *evolution) other(not, nor int) int {
	for {
		r := e.random.IntN(len(e.population))
		if r != not && r != nor {
			return r
		}
	}
}

// ensure is SciPy's _ensure_constraint: a column outside the unit box is
// drawn again uniformly inside it.
func (e *evolution) ensure(trial []float64) {
	for j, v := range trial {
		if v < 0 || v > 1 {
			trial[j] = e.random.Float64()
		}
	}
}

// promote is SciPy's _promote_lowest_energy: the first member of lowest
// energy is swapped to the front.
func (e *evolution) promote() {
	best := 0
	for i, energy := range e.energies {
		if energy < e.energies[best] {
			best = i
		}
	}
	e.energies[0], e.energies[best] = e.energies[best], e.energies[0]
	e.population[0], e.population[best] =
		e.population[best], e.population[0]
}

// converged is SciPy's test: no energy infinite, and the energies'
// standard deviation at most atol plus tol times their mean's magnitude.
func (e *evolution) converged() bool {
	var sum float64
	for _, energy := range e.energies {
		if math.IsInf(energy, 0) {
			return false
		}
		sum += energy
	}
	n := float64(len(e.energies))
	mean := sum / n
	var squares float64
	for _, energy := range e.energies {
		squares += (energy - mean) * (energy - mean)
	}
	return math.Sqrt(squares/n) <=
		e.options.AbsoluteTolerance+e.options.Tolerance*math.Abs(mean)
}

// result is the best member found.
func (e *evolution) result(iterations int, converged bool) Result {
	return Result{X: e.point(e.population[0]), Loss: e.energies[0],
		Iterations: iterations, Evaluations: e.evaluations,
		Converged: converged}
}
