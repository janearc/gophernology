package fit

import (
	"errors"
	"runtime"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// ErrOptions is wrapped by every refusal of an option: a setting outside
// what SciPy or pyPhenology accepts, a strategy not ported, a level
// outside 0 to 1, a split that leaves nothing on one side.
var ErrOptions = errors.New("fit: options refused")

// ErrBounds is wrapped when a bound is not finite or has Min above Max.
var ErrBounds = errors.New("fit: bounds refused")

// ErrNothingToFit is wrapped when every bound holds its parameter fixed,
// as pyPhenology refuses with "No parameters to estimate".
var ErrNothingToFit = errors.New("fit: no parameter to search")

// ErrObservations is wrapped when there are no observations, or one has
// no drivers for its site and season.
var ErrObservations = errors.New("fit: observations refused")

// ErrMembers is wrapped when an ensemble is given no members, a nil
// model, or weights that are negative or do not sum to 1.
var ErrMembers = errors.New("fit: ensemble members refused")

// Observation is one dated event, ready to fit.
type Observation struct {
	Species string
	Site    string
	Season  int // the year whose 1 January the season's days count from
	Event   season.Event
	Day     calendar.Date
}

// SiteSeason names the drivers an observation is predicted from.
type SiteSeason struct {
	Site   string
	Season int
}

// Method is how Fit searches, by pyPhenology's names for it.
type Method string

const (
	// DifferentialEvolution is SciPy's differential_evolution,
	// pyPhenology's "DE" and its default.
	DifferentialEvolution Method = "DE"
	// BruteForce is SciPy's brute over a grid, pyPhenology's "BF".
	BruteForce Method = "BF"
)

// Bound is the range one parameter is searched over. A bound whose Min and
// Max are equal holds its parameter at that value: it is not searched.
type Bound struct {
	Min, Max float64
}

// EvolutionOptions are differential evolution's settings. Each field is
// named in whole words; SciPy's name is in its comment.
type EvolutionOptions struct {
	Strategy          string  // strategy; only "best1bin" is ported
	MaxIterations     int     // maxiter: generations after the first
	PopulationSize    int     // popsize: members per searched parameter
	Tolerance         float64 // tol: relative, on the energies' spread
	AbsoluteTolerance float64 // atol
	// mutation: dither range; equal ends fix it
	Mutation      [2]float64
	Recombination float64 // recombination: the crossover chance
	Init          string  // init: "latinhypercube" or "random"
}

// Strategies and initialisations, by SciPy's names.
const (
	// Best1Bin is the only strategy ported: the best member plus one
	// scaled difference, with binomial crossover.
	Best1Bin = "best1bin"
	// LatinHypercube spreads the first population over every stratum of
	// every parameter.
	LatinHypercube = "latinhypercube"
	// RandomInit draws the first population uniformly.
	RandomInit = "random"
)

// BruteOptions are brute force's settings.
type BruteOptions struct {
	Points int // Ns: grid points per searched parameter, both ends included
}

// Result is what a search found.
type Result struct {
	X           []float64 // every parameter, the fixed ones at their value
	Loss        float64   // fun: the function at X
	Iterations  int       // nit: generations; 0 for brute force
	Evaluations int       // nfev
	Converged   bool      // the convergence test passed; brute force always
}

// FitOptions are Fit's settings.
type FitOptions struct {
	Method    Method
	Evolution EvolutionOptions
	Brute     BruteOptions
	Seed      uint64 // differential evolution's; ensembles derive theirs
	Workers   int    // goroutines predicting at once; at least 1
}

// Report says how a fit went.
type Report struct {
	Method      Method
	Loss        float64 // root mean square error in days at the fit
	Iterations  int
	Evaluations int
	Converged   bool
	Seed        uint64 // the seed the fit was given
}

// Member is one model of an ensemble and its weight.
type Member struct {
	Model  model.Model
	Weight float64
}

// Spread is an ensemble's answer for one season of drivers. Days are
// indexes into the drivers. A member that never crosses its threshold, or
// whose day falls outside the drivers, is counted in NonCrossing and
// ordered after every day, never dropped.
type Spread struct {
	Known       bool // false: members that never crossed hold over half
	Day         int  // the weighted mean day, or the median for Bootstrap
	Early, Late int  // the interval at Level
	// LateOpen says the interval's late end falls among members that never
	// crossed: the event is after the drivers end, if at all, and Late is
	// the index one past the last day.
	LateOpen    bool
	Level       float64
	Members     int // members asked
	NonCrossing int // members whose threshold was never met
}

// Forecaster is a fitted ensemble. Unlike a model.Model it answers with a
// spread, and it is not refitted through WithParameters.
type Forecaster interface {
	// Name is the ensemble's kind, as pyPhenology names it.
	Name() string
	// Members is a copy of the members and their weights.
	Members() []Member
	// Forecast is the day and its interval at a level between 0 and 1.
	Forecast(d model.Drivers, level float64) (Spread, error)
}

// Ensemble is several fitted models with equal weights.
type Ensemble struct {
	members []Member
}

// WeightedEnsemble is several fitted models with weights from stacking.
type WeightedEnsemble struct {
	members   []Member
	converged bool // every stacking solve settled; see Converged
}

// Bootstrap is one model fitted on many resamples of the observations.
type Bootstrap struct {
	members []Member
}

// StackOptions are WeightedEnsemble's fitting settings, with
// pyPhenology's names in the comments.
type StackOptions struct {
	Fit        FitOptions
	Iterations int     // iterations: held-out splits
	HeldOut    float64 // held_out_percent, as a fraction
}

// BootstrapOptions are Bootstrap's fitting settings.
type BootstrapOptions struct {
	Fit       FitOptions
	Resamples int // num_bootstraps
}

// pyPhenology's "practical" settings, its default for fit, and SciPy's
// defaults where pyPhenology sets none.
const (
	// practicalIterations is pyPhenology's practical maxiter.
	practicalIterations = 1000
	// practicalPopulation is pyPhenology's practical popsize.
	practicalPopulation = 50
	// scipyTolerance is SciPy's default tol.
	scipyTolerance = 0.01
	// practicalMutationLow and practicalMutationHigh are pyPhenology's
	// practical mutation, a dither range.
	practicalMutationLow, practicalMutationHigh = 0.5, 1
	// practicalRecombination is pyPhenology's practical recombination.
	practicalRecombination = 0.25
	// practicalPoints is pyPhenology's practical Ns for brute force.
	practicalPoints = 20
	// stackIterations is WeightedEnsemble.fit's default iterations.
	stackIterations = 10
	// stackHeldOut is WeightedEnsemble.fit's default held_out_percent.
	stackHeldOut = 0.2
)

// Practical is pyPhenology's "practical" differential evolution, its
// default for fit, with SciPy's defaults for what pyPhenology leaves.
func Practical() EvolutionOptions {
	return EvolutionOptions{
		Strategy:       Best1Bin,
		MaxIterations:  practicalIterations,
		PopulationSize: practicalPopulation,
		Tolerance:      scipyTolerance,
		Mutation: [2]float64{
			practicalMutationLow, practicalMutationHigh,
		},
		Recombination: practicalRecombination,
		Init:          LatinHypercube,
	}
}

// DefaultFitOptions is pyPhenology's default fit: differential evolution
// with its practical settings, seed 0, and one goroutine per processor.
func DefaultFitOptions() FitOptions {
	return FitOptions{
		Method:    DifferentialEvolution,
		Evolution: Practical(),
		Brute:     BruteOptions{Points: practicalPoints},
		Workers:   runtime.GOMAXPROCS(0),
	}
}

// DefaultStackOptions is pyPhenology's WeightedEnsemble.fit defaults: ten
// splits holding out a fifth each, on DefaultFitOptions.
func DefaultStackOptions() StackOptions {
	return StackOptions{Fit: DefaultFitOptions(),
		Iterations: stackIterations, HeldOut: stackHeldOut}
}
