package fit

import (
	"context"
	"errors"
	"math"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/model"
)

// shiftFit is a quick differential evolution for the shift model.
func shiftFit() FitOptions {
	o := quick(1)
	o.Evolution.MaxIterations = 100
	return o
}

// TestFitRecoversTheShift: observations on day 30 plus each site's offset
// are fitted exactly, p within half a day of 30, and the report says how.
func TestFitRecoversTheShift(t *testing.T) {
	obs, drivers := shiftData(6, 30)
	m, report, err := Fit(context.Background(), newShift(50, shiftMax),
		obs, drivers, shiftFit())
	if err != nil {
		t.Fatal(err)
	}
	p := m.Parameters()[0].Value
	if math.Round(p) != 30 || report.Loss != 0 || report.Seed != 1 ||
		report.Method != DifferentialEvolution || report.Evaluations == 0 ||
		report.Iterations == 0 {
		t.Errorf("p %v, report %+v", p, report)
	}
}

// TestFitBruteForce: brute force over 101 points from 0 to 100 lands on
// p = 30 exactly.
func TestFitBruteForce(t *testing.T) {
	obs, drivers := shiftData(4, 30)
	o := shiftFit()
	o.Method, o.Brute.Points = BruteForce, shiftMax+1
	m, report, err := Fit(context.Background(), newShift(50, shiftMax),
		obs, drivers, o)
	if err != nil {
		t.Fatal(err)
	}
	if p := m.Parameters()[0].Value; p != 30 || report.Loss != 0 ||
		report.Evaluations != shiftMax+1 || report.Method != BruteForce {
		t.Errorf("p %v, report %+v", p, report)
	}
}

// TestLossCountsNonCrossing is an anti-test: a model that never crosses
// is scored from day 999 of the season's year, as pyPhenology scores it.
// Drivers from 1 January 2020 put day 999 at index 998, so observations
// on index 30 + i are each 968 - i days from it. A loss that skipped or
// zeroed the missing predictions would give 0 here.
// TestNonCrossingFromAnyStart: a model that never crosses misses by the
// days from the observation to day 999, by model's own conversion, also
// for drivers that start before 1 January. From 1 September 2026, 1
// January 2027 is index 122 and day 999 is index 1120: 998 days.
func TestNonCrossingFromAnyStart(t *testing.T) {
	start := calendar.Date{Year: 2026, Month: time.September, Day: 1}
	key := SiteSeason{Site: "north", Season: 2027}
	drivers := map[SiteSeason]model.Drivers{key: {Start: start,
		Temperature: make([]float64, seasonDays)}}
	obs := []Observation{{Site: key.Site, Season: key.Season,
		Day: calendar.Date{Year: 2027, Month: time.January, Day: 1}}}
	samples, err := prepare(obs, drivers)
	if err != nil {
		t.Fatal(err)
	}
	if got := (scorer{samples, 1}).rmse(newShift(50, -1)); got != 998 {
		t.Errorf("never crossing from 1 September: %v days, want 998", got)
	}
}

func TestLossCountsNonCrossing(t *testing.T) {
	obs, drivers := shiftData(3, 30)
	samples, err := prepare(obs, drivers)
	if err != nil {
		t.Fatal(err)
	}
	never := newShift(60, 50)
	got := scorer{samples: samples, workers: 2}.rmse(never)
	want := math.Sqrt((968*968 + 967*967 + 966*966) / 3.0)
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("rmse %v, want %v", got, want)
	}
}

// TestFitAvoidsNonCrossing is an anti-test at the level of a fit: the
// observations are on day 80, but the model cannot cross above p = 50.
// Counting a missing prediction from day 999 makes p = 50 the best fit;
// a loss that ignored missing predictions would prefer p above 50.
func TestFitAvoidsNonCrossing(t *testing.T) {
	obs, drivers := shiftData(1, 80)
	m, report, err := Fit(context.Background(), newShift(25, 50),
		obs, drivers, shiftFit())
	if err != nil {
		t.Fatal(err)
	}
	if p := m.Parameters()[0].Value; p > 50 || math.Round(p) != 50 ||
		report.Loss != 30 {
		t.Errorf("p %v, loss %v; want 50 and 30", p, report.Loss)
	}
}

// TestFitIsTheSameOnAnyNumberOfGoroutines: under the race detector, a fit
// predicting on four goroutines gives the same parameters and report as
// one, for the same seed.
func TestFitIsTheSameOnAnyNumberOfGoroutines(t *testing.T) {
	truth := thermal(t, 5, 150)
	obs, drivers := synthetic(11, 20, truth, 2)
	start := ranged(t, "ThermalTime", map[string][2]float64{
		"t1": {-10, 60}, "T": {0, 10}, "F": {0, 500}}, nil)
	answers := make([][]model.Parameter, 0, 2)
	reports := make([]Report, 0, 2)
	for _, workers := range []int{1, testWorkers} {
		o := quick(5)
		o.Workers = workers
		m, report, err := Fit(context.Background(), start, obs, drivers, o)
		if err != nil {
			t.Fatal(err)
		}
		answers = append(answers, m.Parameters())
		reports = append(reports, report)
	}
	if !reflect.DeepEqual(answers[0], answers[1]) ||
		reports[0] != reports[1] {
		t.Errorf("one goroutine %v %+v; four %v %+v",
			answers[0], reports[0], answers[1], reports[1])
	}
}

// TestFitRefuses: no observations, an observation with no drivers, a bad
// worker count or method, a model with nothing to search, a model that
// refuses its fitted values, and a cancelled context.
func TestFitRefuses(t *testing.T) {
	obs, drivers := shiftData(2, 30)
	ctx := context.Background()
	o := shiftFit()
	check := func(name string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	_, _, err := Fit(ctx, newShift(1, shiftMax), nil, drivers, o)
	check("no observations", err, ErrObservations)
	_, _, err = Fit(ctx, newShift(1, shiftMax), obs, nil, o)
	check("no drivers", err, ErrObservations)
	bad := o
	bad.Workers = 0
	_, _, err = Fit(ctx, newShift(1, shiftMax), obs, drivers, bad)
	check("no workers", err, ErrOptions)
	bad = o
	bad.Method = "SA"
	_, _, err = Fit(ctx, newShift(1, shiftMax), obs, drivers, bad)
	check("method", err, ErrOptions)
	fixed := newShift(1, shiftMax)
	fixed.parameters[0].Min, fixed.parameters[0].Max = 1, 1
	_, _, err = Fit(ctx, fixed, obs, drivers, o)
	check("all fixed", err, ErrNothingToFit)
	refusing := newShift(1, shiftMax)
	refusing.refuse = true
	o.Evolution.MaxIterations = 2
	_, _, err = Fit(ctx, refusing, obs, drivers, o)
	check("refusing model", err, errRefused)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, _, err = Fit(cancelled, newShift(1, shiftMax), obs, drivers, o)
	check("cancelled", err, context.Canceled)
}

// TestDefaults: the defaults are pyPhenology's practical settings, with
// SciPy's for the rest, and the stacking defaults are WeightedEnsemble's.
func TestDefaults(t *testing.T) {
	o := DefaultFitOptions()
	want := EvolutionOptions{Strategy: "best1bin", MaxIterations: 1000,
		PopulationSize: 50, Tolerance: 0.01, Mutation: [2]float64{0.5, 1},
		Recombination: 0.25, Init: "latinhypercube"}
	if o.Method != "DE" || o.Evolution != want || o.Brute.Points != 20 ||
		o.Workers != runtime.GOMAXPROCS(0) || o.Seed != 0 {
		t.Errorf("fit defaults %+v", o)
	}
	s := DefaultStackOptions()
	if s.Iterations != 10 || s.HeldOut != 0.2 || s.Fit != o {
		t.Errorf("stack defaults %+v", s)
	}
}
