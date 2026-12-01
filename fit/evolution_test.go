package fit

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
)

// rosenbrock is Rosenbrock's valley; its minimum is 0 at (1, ..., 1).
func rosenbrock(x []float64) float64 {
	var sum float64
	for i := range len(x) - 1 {
		a, b := 1-x[i], x[i+1]-x[i]*x[i]
		sum += a*a + 100*b*b
	}
	return sum
}

// rastrigin is Rastrigin's function, a minimum at every whole point and
// the lowest, 0, at the origin.
func rastrigin(x []float64) float64 {
	sum := 10 * float64(len(x))
	for _, v := range x {
		sum += v*v - 10*math.Cos(2*math.Pi*v)
	}
	return sum
}

// sphereCentre is where the shifted sphere's minimum is.
var sphereCentre = []float64{1.5, -2, 0.25, 3}

// shiftedSphere is the squared distance from sphereCentre; its minimum is
// 0 there.
func shiftedSphere(x []float64) float64 {
	var sum float64
	for i, v := range x {
		d := v - sphereCentre[i]
		sum += d * d
	}
	return sum
}

// box is n bounds from low to high.
func box(n int, low, high float64) []Bound {
	bounds := make([]Bound, n)
	for i := range bounds {
		bounds[i] = Bound{low, high}
	}
	return bounds
}

// scipyDefaults is SciPy's own defaults, for the test functions: popsize
// 15 and recombination 0.7. The tolerances are tightened so the search
// runs to the minimum and is not stopped by tol near an energy of 0.
func scipyDefaults() EvolutionOptions {
	o := Practical()
	o.PopulationSize = 15
	o.Recombination = 0.7
	o.Tolerance = 0
	o.AbsoluteTolerance = 1e-12
	return o
}

// TestEvolveAcceptsAnEqualTrial: a trial whose energy equals its
// member's replaces it, as SciPy's _accept_trial takes a trial on <=. On
// a flat function every trial ties, so after one generation no member is
// where it started. Broken as <, every member would stay.
func TestEvolveAcceptsAnEqualTrial(t *testing.T) {
	flat := func([]float64) float64 { return 1 }
	e := newEvolution(flat, box(3, -1, 1), []int{0, 1, 2},
		scipyDefaults(), 7)
	e.initialise()
	before := make([][]float64, len(e.population))
	for i, member := range e.population {
		before[i] = slices.Clone(member)
	}
	e.generation()
	for i := range before {
		if slices.Equal(e.population[i], before[i]) {
			t.Errorf("member %d kept its place against an equal trial", i)
		}
	}
}

// TestEvolveFindsKnownMinima: on functions with a known minimum, the
// search ends within xTolerance of it in every coordinate, at a value
// within lossTolerance of the minimum.
func TestEvolveFindsKnownMinima(t *testing.T) {
	const xTolerance, lossTolerance = 1e-4, 1e-8
	cases := []struct {
		name   string
		f      func([]float64) float64
		bounds []Bound
		want   []float64
	}{
		{"rosenbrock", rosenbrock, box(2, -5, 5), []float64{1, 1}},
		{"rastrigin", rastrigin, box(2, -5.12, 5.12), []float64{0, 0}},
		{"shifted sphere", shiftedSphere, box(4, -5, 5), sphereCentre},
	}
	for _, c := range cases {
		r, err := Evolve(context.Background(), c.f, c.bounds,
			scipyDefaults(), 1)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: x %v, loss %.3g, %d generations, %d evaluations",
			c.name, r.X, r.Loss, r.Iterations, r.Evaluations)
		for i := range c.want {
			if math.Abs(r.X[i]-c.want[i]) > xTolerance {
				t.Errorf("%s: x %v, want %v", c.name, r.X, c.want)
			}
		}
		if r.Loss > lossTolerance || !r.Converged {
			t.Errorf("%s: loss %g, converged %v", c.name, r.Loss, r.Converged)
		}
	}
}

// TestEvolveRandomInit: SciPy's "random" first population finds the
// sphere's minimum as well.
func TestEvolveRandomInit(t *testing.T) {
	o := scipyDefaults()
	o.Init = RandomInit
	r, err := Evolve(context.Background(), shiftedSphere, box(4, -5, 5), o, 3)
	if err != nil {
		t.Fatal(err)
	}
	if r.Loss > 1e-8 {
		t.Errorf("random init: loss %g at %v", r.Loss, r.X)
	}
}

// TestEvolveIsDeterministic: one seed gives one answer, to the bit, and
// another seed a different path.
func TestEvolveIsDeterministic(t *testing.T) {
	o := scipyDefaults()
	o.MaxIterations = 30
	run := func(seed uint64) Result {
		r, err := Evolve(context.Background(), rastrigin, box(3, -5, 5), o,
			seed)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first, again, other := run(7), run(7), run(8)
	if !reflect.DeepEqual(first, again) {
		t.Errorf("seed 7 twice: %+v and %+v", first, again)
	}
	if reflect.DeepEqual(first.X, other.X) {
		t.Errorf("seeds 7 and 8 gave the same x %v", first.X)
	}
}

// TestEvolveHoldsFixedBounds: a bound with Min equal to Max is never
// searched. Every point asked has it at its value, and the population is
// sized by the searched parameters alone: popsize 3 on one searched
// parameter is SciPy's floor of 5 members, so one generation is 10
// evaluations, where counting the fixed one would make 6 members and 12.
func TestEvolveHoldsFixedBounds(t *testing.T) {
	o := Practical()
	o.PopulationSize = 3
	o.MaxIterations = 1
	o.Tolerance = 0
	calls := 0
	f := func(x []float64) float64 {
		calls++
		if x[0] != 2 {
			t.Fatalf("fixed parameter at %v", x[0])
		}
		return (x[1] - 1) * (x[1] - 1)
	}
	r, err := Evolve(context.Background(), f, []Bound{{2, 2}, {-5, 5}}, o, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Evaluations != 10 || calls != 10 || r.X[0] != 2 {
		t.Errorf("%d evaluations, %d calls, x %v; want 10, 10, x[0] 2",
			r.Evaluations, calls, r.X)
	}
}

// TestEvolveStaysInBounds: with a mutation near SciPy's limit of 2, many
// trials leave the unit box; each is redrawn inside it, as SciPy's
// _ensure_constraint does, so no point asked is outside its bounds.
func TestEvolveStaysInBounds(t *testing.T) {
	o := Practical()
	o.Mutation = [2]float64{1.9, 1.9}
	o.MaxIterations = 20
	bounds := []Bound{{-1, 3}, {10, 11}}
	f := func(x []float64) float64 {
		for i, b := range bounds {
			if x[i] < b.Min-1e-12 || x[i] > b.Max+1e-12 {
				t.Fatalf("x %v outside %v", x, bounds)
			}
		}
		return x[0]*x[0] + x[1]
	}
	if _, err := Evolve(context.Background(), f, bounds, o, 2); err != nil {
		t.Fatal(err)
	}
}

// TestEvolveConvergence: a flat function converges on the first
// generation, its energies' spread being 0; a function that is infinite
// everywhere never does, as SciPy's converged() refuses any infinite
// energy, and runs to maxiter.
func TestEvolveConvergence(t *testing.T) {
	o := Practical()
	o.MaxIterations = 3
	flat := func([]float64) float64 { return 1 }
	r, err := Evolve(context.Background(), flat, box(2, 0, 1), o, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Converged || r.Iterations != 1 {
		t.Errorf("flat: converged %v after %d", r.Converged, r.Iterations)
	}
	infinite := func([]float64) float64 { return math.Inf(1) }
	r, err = Evolve(context.Background(), infinite, box(2, 0, 1), o, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Converged || r.Iterations != 3 {
		t.Errorf("infinite: converged %v after %d", r.Converged, r.Iterations)
	}
}

// TestEvolveReversedDither: a dither range given high to low is sorted,
// as SciPy sorts it.
func TestEvolveReversedDither(t *testing.T) {
	o := scipyDefaults()
	o.Mutation = [2]float64{1, 0.5}
	r, err := Evolve(context.Background(), shiftedSphere, box(4, -5, 5), o, 4)
	if err != nil {
		t.Fatal(err)
	}
	if r.Loss > 1e-8 {
		t.Errorf("reversed dither: loss %g", r.Loss)
	}
}

// TestEvolveRefuses: settings SciPy refuses, a strategy not ported, bounds
// that are not finite or turned round, and nothing to search.
func TestEvolveRefuses(t *testing.T) {
	change := func(edit func(*EvolutionOptions)) EvolutionOptions {
		o := Practical()
		edit(&o)
		return o
	}
	nan := math.NaN()
	cases := []struct {
		name    string
		options EvolutionOptions
		bounds  []Bound
		want    error
	}{
		{"strategy", change(func(o *EvolutionOptions) {
			o.Strategy = "rand1exp"
		}), box(1, 0, 1), ErrOptions},
		{"maxiter", change(func(o *EvolutionOptions) { o.MaxIterations = 0 }),
			box(1, 0, 1), ErrOptions},
		{"popsize", change(func(o *EvolutionOptions) { o.PopulationSize = 0 }),
			box(1, 0, 1), ErrOptions},
		{"tol", change(func(o *EvolutionOptions) { o.Tolerance = -1 }),
			box(1, 0, 1), ErrOptions},
		{"tol nan", change(func(o *EvolutionOptions) { o.Tolerance = nan }),
			box(1, 0, 1), ErrOptions},
		{"atol", change(func(o *EvolutionOptions) { o.AbsoluteTolerance = -1 }),
			box(1, 0, 1), ErrOptions},
		{"mutation 2", change(func(o *EvolutionOptions) {
			o.Mutation = [2]float64{0.5, 2}
		}), box(1, 0, 1), ErrOptions},
		{"mutation negative", change(func(o *EvolutionOptions) {
			o.Mutation = [2]float64{-0.1, 1}
		}), box(1, 0, 1), ErrOptions},
		{"mutation nan", change(func(o *EvolutionOptions) {
			o.Mutation = [2]float64{nan, 1}
		}), box(1, 0, 1), ErrOptions},
		{"recombination", change(func(o *EvolutionOptions) {
			o.Recombination = 1.5
		}), box(1, 0, 1), ErrOptions},
		{"recombination nan", change(func(o *EvolutionOptions) {
			o.Recombination = nan
		}), box(1, 0, 1), ErrOptions},
		{"init", change(func(o *EvolutionOptions) { o.Init = "sobol" }),
			box(1, 0, 1), ErrOptions},
		{"bound turned", Practical(), []Bound{{1, 0}}, ErrBounds},
		{"bound infinite", Practical(), []Bound{{0, math.Inf(1)}}, ErrBounds},
		{"no bounds", Practical(), nil, ErrNothingToFit},
		{"all fixed", Practical(), []Bound{{1, 1}, {2, 2}}, ErrNothingToFit},
	}
	for _, c := range cases {
		_, err := Evolve(context.Background(), shiftedSphere, c.bounds,
			c.options, 1)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// TestEvolveStopsOnCancel: a cancelled context stops the search before
// its first generation.
func TestEvolveStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Evolve(ctx, shiftedSphere, box(4, -5, 5), Practical(), 1)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}
