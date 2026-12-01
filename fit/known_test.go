package fit

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/janearc/gophernology/internal/pyphen"
	"github.com/janearc/gophernology/model"
)

// knownFit is one case of pyPhenology's test_known_parameter_values.py
// (commit d82af2f): a model, a dataset, the ranges it fits over, the
// values its int(estimate) is expected to give, and the full parameter
// set at those values where the model package's known case scores one.
type knownFit struct {
	name       string
	model      string
	dataset    string
	phenophase int
	ranges     map[string][2]float64
	expected   map[string]float64
	at         map[string]float64 // nil: no known score; bounded by the data
	// parity is false where implement the published equation and pyPhenology's
	// code departs from it, so pyPhenology's expected values were fitted to a
	// different model and are reported, not compared (doc/departures.md)
	parity bool
}

// knownFits are the nine cases, with the fitting_ranges each gives.
// Linear and Naive give none and fit over the model's default ranges.
var knownFits = []knownFit{
	{
		name: "ThermalTime vaccinium leaves", model: "ThermalTime",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		ranges: map[string][2]float64{
			"t1": {0, 0}, "T": {0, 0},
			"F": {0, 1000},
		},
		expected: map[string]float64{"F": 272},
		at:       map[string]float64{"t1": 0, "T": 0, "F": 272}, parity: true,
	},
	{
		name: "ThermalTime vaccinium flowers", model: "ThermalTime",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		ranges: map[string][2]float64{
			"t1": {0, 0}, "T": {0, 0},
			"F": {0, 1000},
		},
		expected: map[string]float64{"F": 448},
		at:       map[string]float64{"t1": 0, "T": 0, "F": 448}, parity: true,
	},
	{
		name: "Alternating vaccinium leaves", model: "Alternating",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		ranges: map[string][2]float64{
			"a": {600, 700}, "b": {-200, -100},
			"c": {0.009, 0.02}, "t1": {0, 0}, "threshold": {5, 5},
		},
		expected: map[string]float64{"a": 618, "b": -135, "c": 0},
	},
	{
		name: "Alternating vaccinium flowers", model: "Alternating",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		ranges: map[string][2]float64{
			"a": {1000, 1100}, "b": {-500, -400},
			"c": {0.001, 0.01}, "t1": {0, 0}, "threshold": {5, 5},
		},
		expected: map[string]float64{"a": 1010, "b": -463, "c": 0},
	},
	{
		name: "Uniforc vaccinium leaves", model: "Uniforc",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		ranges: map[string][2]float64{
			"t1": {50, 100}, "b": {-5, 5},
			"c": {0, 20}, "F": {0, 20},
		},
		expected: map[string]float64{"t1": 85, "b": 0, "c": 11, "F": 5},
		at:       map[string]float64{"t1": 85, "b": -0.5, "c": 11, "F": 5},
		parity:   true,
	},
	{
		name: "Uniforc vaccinium flowers", model: "Uniforc",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		ranges: map[string][2]float64{
			"t1": {25, 50}, "b": {-5, 5},
			"c": {0, 20}, "F": {10, 30},
		},
		expected: map[string]float64{"t1": 42, "b": 0, "c": 10, "F": 18},
		at:       map[string]float64{"t1": 42, "b": -0.5, "c": 10, "F": 18},
		parity:   true,
	},
	{
		name: "Unichill vaccinium flowers", model: "Unichill",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		ranges: map[string][2]float64{
			"t0": {-40, -10}, "C": {50, 100},
			"F": {5, 30}, "b_f": {-10, 10}, "c_f": {0, 20}, "a_c": {-10, 10},
			"b_c": {-20, 0}, "c_c": {-25, -5},
		},
		expected: map[string]float64{
			"t0": -30, "C": 81, "F": 17, "b_f": 0,
			"c_f": 13, "a_c": 0, "b_c": -14, "c_c": -21,
		},
		parity: true,
	},
	{
		name: "Linear aspen leaves", model: "Linear",
		dataset: "aspen", phenophase: pyphen.Budburst,
		ranges: map[string][2]float64{
			"intercept": {-67, 298},
			"slope":     {-25, 25},
		},
		expected: map[string]float64{
			"intercept": 118, "slope": 0,
			"time_start": 0, "time_length": 90,
		},
		at: map[string]float64{"intercept": 118, "slope": 0}, parity: true,
	},
	{
		name: "Naive aspen leaves", model: "Naive",
		dataset: "aspen", phenophase: pyphen.Budburst,
		ranges: map[string][2]float64{
			"intercept": {-67, 298},
			"slope":     {-25, 25},
		},
		expected: map[string]float64{"intercept": 156, "slope": 0},
		at:       map[string]float64{"intercept": 156, "slope": 0},
		parity:   true,
	},
}

// thorough is the test's thorough_DE_optimization: popsize 20, maxiter
// 100, mutation 1.5 and recombination 0.25, SciPy's defaults otherwise.
func thorough() FitOptions {
	o := DefaultFitOptions()
	o.Evolution.PopulationSize = 20
	o.Evolution.MaxIterations = 100
	o.Evolution.Mutation = [2]float64{1.5, 1.5}
	o.Evolution.Recombination = 0.25
	o.Seed = 1
	o.Workers = testWorkers
	return o
}

// observedSpread is the standard deviation of the observed days of the
// year: the RMSE of guessing their mean for every one.
func observedSpread(obs []Observation) float64 {
	var mean, sum float64
	for _, o := range obs {
		mean += float64(o.Day.DayOfYear())
	}
	mean /= float64(len(obs))
	for _, o := range obs {
		d := float64(o.Day.DayOfYear()) - mean
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(obs)))
}

// misses lists each expected parameter whose fitted value does not
// truncate to it, as the test's int(estimate) != expected.
func misses(m model.Model, expected map[string]float64) []string {
	var out []string
	for _, p := range m.Parameters() {
		want, ok := expected[p.Name]
		if ok && float64(int(p.Value)) != want {
			out = append(out, fmt.Sprintf("%s %.4g (expected %g)",
				p.Name, p.Value, want))
		}
	}
	return out
}

// values is the parameters as name=value, in the model's order.
func values(m model.Model) string {
	var parts []string
	for _, p := range m.Parameters() {
		parts = append(parts, fmt.Sprintf("%s=%.4g", p.Name, p.Value))
	}
	return strings.Join(parts, " ")
}

// unpredicted counts the observations a model gives no day for.
func unpredicted(m model.Model, samples []sample) int {
	n := 0
	for _, s := range samples {
		if _, ok := m.Predict(s.drivers); !ok {
			n++
		}
	}
	return n
}

// TestKnownParameterValues fits every case of pyPhenology's known-value
// test with its ranges and its differential evolution settings. Like that
// test it compares int(estimate) with the expected values, and like it
// only reports a miss. It holds the fit to the data instead: where the
// model's known case scores the expected values, the fitted RMSE is no
// worse than that score; Unichill's is at most the observed days'
// standard deviation (5.994). Where the equations depart from
// pyPhenology's code (Alternating) the expected values are reported
// beside the fit, the RMSE is at most that deviation, and every
// observation must be predicted.
func TestKnownParameterValues(t *testing.T) {
	for _, c := range knownFits {
		obs, drivers := load(t, c.dataset, c.phenophase)
		start := ranged(t, c.model, c.ranges, nil)
		m, report, err := Fit(context.Background(), start, obs, drivers,
			thorough())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		checkKnown(t, c, m, report, obs, drivers)
	}
}

// checkKnown logs one case's fit and holds it to its bound.
func checkKnown(t *testing.T, c knownFit, m model.Model, report Report,
	obs []Observation, drivers map[SiteSeason]model.Drivers,
) {
	t.Helper()
	samples, err := prepare(obs, drivers)
	if err != nil {
		t.Fatal(err)
	}
	deviation := observedSpread(obs)
	bound := deviation
	if c.at != nil {
		at, err := model.New(c.model, c.at)
		if err != nil {
			t.Fatal(err)
		}
		bound = scorer{samples: samples, workers: 1}.rmse(at)
	}
	missed := unpredicted(m, samples)
	t.Logf("%s (n=%d): fitted RMSE %.3f, bound %.3f, deviation %.3f, "+
		"%d unpredicted, %d generations, %d evaluations, converged %v\n"+
		"  fitted   %s\n  expected %v\n  misses   %v", c.name, len(obs),
		report.Loss, bound, deviation, missed, report.Iterations,
		report.Evaluations, report.Converged, values(m),
		sortedExpected(c.expected), misses(m, c.expected))
	if report.Loss > bound+1e-9 {
		t.Errorf("%s: fitted RMSE %.4f above its bound %.4f", c.name,
			report.Loss, bound)
	}
	if !c.parity && missed != 0 {
		t.Errorf("%s: %d observations unpredicted", c.name, missed)
	}
}

// sortedExpected is the expected values as name=value, sorted by name.
func sortedExpected(expected map[string]float64) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(expected)) {
		parts = append(parts, fmt.Sprintf("%s=%g", name, expected[name]))
	}
	return strings.Join(parts, " ")
}
