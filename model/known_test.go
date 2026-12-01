package model_test

import (
	"maps"
	"math"
	"testing"

	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/model/internal/pyphen"
)

// dataDir is pyPhenology's datasets, copied into the module.
const dataDir = "../testdata/pyphenology"

// nonPrediction is the day pyPhenology answers when a model's threshold is
// never met. Its error is counted from this day, as pyPhenology's is.
const nonPrediction = 999

// load reads a dataset, or stops the test.
func load(t *testing.T, name string, phenophase int) pyphen.Dataset {
	t.Helper()
	set, err := pyphen.Load(dataDir, name, phenophase)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// score is the root mean square error in days of a model over a dataset,
// and the number of observations it gave no prediction for. A missing
// prediction counts as day 999, as pyPhenology's does.
func score(m model.Model, set pyphen.Dataset) (rmse float64, missed int) {
	var sum float64
	for _, o := range set.Observations {
		key := pyphen.SiteYear{Site: o.Site, Year: o.Year}
		index, ok := m.Predict(set.Series[key].Drivers)
		off := float64(index - set.ObservedIndex(o))
		if !ok {
			missed++
			off = float64(nonPrediction - o.DayOfYear)
		}
		sum += off * off
	}
	return math.Sqrt(sum / float64(len(set.Observations))), missed
}

// spread is the mean and the standard deviation of the observed days.
func spread(set pyphen.Dataset) (mean, deviation float64) {
	for _, o := range set.Observations {
		mean += float64(o.DayOfYear)
	}
	mean /= float64(len(set.Observations))
	for _, o := range set.Observations {
		off := float64(o.DayOfYear) - mean
		deviation += off * off
	}
	return mean, math.Sqrt(deviation / float64(len(set.Observations)))
}

// knownCase is one line of pyPhenology's test_known_parameter_values.py:
// a model, a dataset, and the parameters the test expects a fit to find.
//
// The test compares int(estimate) to the expected value, so an expected 0
// means the estimate is anywhere from -1 to 1, and an expected 5 means 5 to
// 6. Where that leaves a parameter free to change the answer, free lists
// the values it may have, the middle one first, and the case is scored at
// every combination. For Alternating's c the fit range in the test narrows
// the choice, and for the sigmoid slopes b and b_f the model's own
// documentation says they are below 0, so the values are in -1 to 0.
type knownCase struct {
	name       string
	model      string
	dataset    string
	phenophase int
	params     map[string]float64
	free       []freeParam
	constant   bool // the model gives one day for every observation
	// unbounded, when set, says why the case's RMSE is reported and not
	// held to the bound. The case must still predict every observation.
	unbounded string
}

// freeParam is a parameter the expected values do not pin down, and the
// values it is tried at.
type freeParam struct {
	name   string
	values []float64
}

// steps is n values from low in steps of step.
func steps(low, step float64, n int) []float64 {
	values := make([]float64, n)
	for i := range values {
		values[i] = low + step*float64(i)
	}
	return values
}

// sumsTemperature is why a case is not bounded: the expected values were
// fitted with pyPhenology's code, which sums the temperature itself where its
// docstring and the equation sum the excess over the threshold. gophernology
// implements the equation (doc/departures.md), so these values are not
// parity targets: the fit slice refits the model under the equation and
// holds it to the data. The RMSE is reported and every observation must
// still be predicted.
const sumsTemperature = "the expected values were fitted under pyPhenology's " +
	"code form, which sums the temperature, not the excess over the " +
	"threshold; gophernology implements the equation and the fit slice " +
	"refits it"

// knownCases are the cases in test_known_parameter_values.py that have
// expected values. Parameters its fitting_ranges fix are given here too.
var knownCases = []knownCase{
	{name: "ThermalTime vaccinium leaves", model: "ThermalTime",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		params: map[string]float64{"t1": 0, "T": 0, "F": 272}},
	{name: "ThermalTime vaccinium flowers", model: "ThermalTime",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		params: map[string]float64{"t1": 0, "T": 0, "F": 448}},
	{name: "Alternating vaccinium leaves", model: "Alternating",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		params: map[string]float64{"a": 618, "b": -135, "t1": 0,
			"threshold": 5},
		free: []freeParam{{"c", append([]float64{0.0145},
			steps(0.009, 0.0005, 23)...)}},
		unbounded: sumsTemperature},
	{name: "Alternating vaccinium flowers", model: "Alternating",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		params: map[string]float64{"a": 1010, "b": -463, "t1": 0,
			"threshold": 5},
		free: []freeParam{{"c", append([]float64{0.0055},
			steps(0.001, 0.0005, 19)...)}},
		unbounded: sumsTemperature},
	{name: "Uniforc vaccinium leaves", model: "Uniforc",
		dataset: "vaccinium", phenophase: pyphen.Budburst,
		params: map[string]float64{"t1": 85, "c": 11, "F": 5},
		free: []freeParam{{"b", append([]float64{-0.5},
			steps(-0.95, 0.1, 10)...)}}},
	{name: "Uniforc vaccinium flowers", model: "Uniforc",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		params: map[string]float64{"t1": 42, "c": 10, "F": 18},
		free: []freeParam{{"b", append([]float64{-0.5},
			steps(-0.95, 0.1, 10)...)}}},
	{name: "Unichill vaccinium flowers", model: "Unichill",
		dataset: "vaccinium", phenophase: pyphen.Flowers,
		params: map[string]float64{"t0": -30, "C": 81, "F": 17, "c_c": -21},
		free: []freeParam{
			{"b_f", []float64{-0.5, -0.1, -0.3, -0.7, -0.9}},
			{"c_f", []float64{13.5, 13, 13.9}},
			{"a_c", []float64{0.5, 0}},
			{"b_c", []float64{-14.5, -14}},
		},
		unbounded: "eight parameters each free within a whole unit is too " +
			"wide a space for a grid; the fit test holds Unichill to the " +
			"data instead"},
	{name: "Linear aspen leaves", model: "Linear",
		dataset: "aspen", phenophase: pyphen.Budburst,
		params: map[string]float64{"intercept": 118, "slope": 0,
			"time_start": 0, "time_length": 90},
		constant: true},
	{name: "Naive aspen leaves", model: "Naive",
		dataset: "aspen", phenophase: pyphen.Budburst,
		params:   map[string]float64{"intercept": 156, "slope": 0},
		constant: true},
}

// variants are the parameter sets to try: the expected values with every
// combination of the free parameters' values. The first has each free
// parameter at its first value.
func (c knownCase) variants() []map[string]float64 {
	all := []map[string]float64{maps.Clone(c.params)}
	for _, f := range c.free {
		var next []map[string]float64
		for _, params := range all {
			for _, value := range f.values {
				with := maps.Clone(params)
				with[f.name] = value
				next = append(next, with)
			}
		}
		all = next
	}
	return all
}

// scoreVariants scores every variant of a case: the RMSE of the first, the
// lowest RMSE and the parameters that gave it, and how many were tried.
func scoreVariants(t *testing.T, c knownCase, set pyphen.Dataset) (
	headline, best float64, bestParams map[string]float64, tried int,
) {
	t.Helper()
	best = math.Inf(1)
	for i, params := range c.variants() {
		m, err := model.New(c.model, params)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		rmse, _ := score(m, set)
		if i == 0 {
			headline = rmse
		}
		if rmse < best {
			best, bestParams = rmse, params
		}
		tried++
	}
	return headline, best, bestParams, tried
}

// TestKnownParameterValues predicts the day of every observation of the
// Vaccinium and aspen data with the parameters pyPhenology's test expects
// a fit to recover, and holds the root mean square error against the
// observed days to a bound.
//
// The bound is what the data say a model should beat. A model whose
// parameters were fitted to these observations does no worse than guessing
// the mean observed day for every one, whose RMSE is the standard
// deviation of the observed days. A model that gives one day c for every
// observation, such as Linear with slope 0, does exactly as well as
// guessing c, and its RMSE is sqrt(deviation^2 + (c - mean)^2), which is
// the bound and is also checked for equality.
//
// This is not bit-exact parity with a live pyPhenology run: nothing here
// runs pyPhenology. It shows that the ported models, at the parameters
// pyPhenology recovers, predict the observed days as well as the data
// allow, and that the doy conversion, which would show first as an
// offset, is right.
func TestKnownParameterValues(t *testing.T) {
	for _, c := range knownCases {
		set := load(t, c.dataset, c.phenophase)
		mean, deviation := spread(set)
		bound := deviation
		if c.constant {
			day := c.params["intercept"]
			bound = math.Sqrt(deviation*deviation + (day-mean)*(day-mean))
		}
		headline, best, bestParams, tried := scoreVariants(t, c, set)
		t.Logf("RMSE %-32s %7.3f days at the first values; best of %d "+
			"combinations %.3f at %v (n=%d, guess the mean %.3f, bound %.3f)",
			c.name, headline, tried, best, bestParams, len(set.Observations),
			deviation, bound)
		if c.unbounded != "" {
			m, err := model.New(c.model, bestParams)
			if err != nil {
				t.Fatal(err)
			}
			if _, missed := score(m, set); missed != 0 {
				t.Errorf("%s: %d observations with no prediction",
					c.name, missed)
			}
			t.Logf("%s: not bounded: %s", c.name, c.unbounded)
			continue
		}
		if best > bound+1e-9 {
			t.Errorf("%s: best RMSE %.3f is worse than the bound %.3f",
				c.name, best, bound)
		}
		if c.constant && math.Abs(headline-bound) > 1e-9 {
			t.Errorf("%s: RMSE %.9f, but a constant day must give %.9f",
				c.name, headline, bound)
		}
	}
}

// eq23 is Bluemel and Chmielewski 2012, Eq. (23), worked straight from the
// data's day of the year and day length, with no model code: the first day
// from t1 that the sum of max(T_i - base, 0) * (L_i / 10)^k is at least F.
func eq23(s pyphen.Series, t1, base, f, k float64) (int, bool) {
	var sum float64
	for i, temperature := range s.Drivers.Temperature {
		if float64(s.FirstDay+i) < t1 || temperature <= base {
			continue
		}
		hours := s.Drivers.DayLength[i]
		sum += (temperature - base) * math.Pow(hours/10, k)
		if sum >= f {
			return i, true
		}
	}
	return 0, false
}

// TestM1OnTheData: M1 gives Eq. (23)'s day, worked here from the data's own
// day of the year and day lengths, for every Vaccinium site-year; with k = 0
// it gives ThermalTime's; and with k = 3 it differs from ThermalTime's for
// at least one site-year.
func TestM1OnTheData(t *testing.T) {
	set := load(t, "vaccinium", pyphen.AllPhenophases)
	for _, f := range []float64{272, 448} {
		thermal, _ := model.New("ThermalTime",
			map[string]float64{"t1": 0, "T": 0, "F": f})
		differ := 0
		for _, k := range []float64{0, 1, 2.5, 3} {
			m1, _ := model.New("M1",
				map[string]float64{"t1": 0, "T": 0, "F": f, "k": k})
			for key, s := range set.Series {
				got, ok := m1.Predict(s.Drivers)
				want, wantOK := eq23(s, 0, 0, f, k)
				if got != want || ok != wantOK {
					t.Errorf("%v F=%v k=%v: M1 %d, %v; Eq. (23) %d, %v",
						key, f, k, got, ok, want, wantOK)
				}
				base, baseOK := thermal.Predict(s.Drivers)
				if k == 0 && (got != base || ok != baseOK) {
					t.Errorf("%v F=%v k=0: M1 %d, %v; ThermalTime %d, %v",
						key, f, got, ok, base, baseOK)
				}
				if k == 3 && got != base {
					differ++
				}
			}
		}
		if differ == 0 {
			t.Errorf("F=%v k=3: no site-year differs from ThermalTime", f)
		}
	}
}

// TestMSBWithZeroDIsAlternating: with d = 0 the spring correction is
// nothing, and MSB gives Alternating's day for every site-year.
func TestMSBWithZeroDIsAlternating(t *testing.T) {
	set := load(t, "vaccinium", pyphen.AllPhenophases)
	shared := map[string]float64{"a": 618, "b": -135, "c": 0.0145, "t1": 0,
		"threshold": 5}
	alternating, _ := model.New("Alternating", shared)
	shared["d"] = 0
	msb, _ := model.New("MSB", shared)
	for key, s := range set.Series {
		want, wantOK := alternating.Predict(s.Drivers)
		got, ok := msb.Predict(s.Drivers)
		if got != want || ok != wantOK {
			t.Errorf("%v: MSB %d, %v; Alternating %d, %v", key, got, ok,
				want, wantOK)
		}
	}
}

// TestMSBSpringMatters: with d not 0 the mean of days 1 to 60 moves the
// day, so the correction is not dropped. Moving d by 1 moves the curve by
// the spring mean, a few degrees, so the days are not all the same.
func TestMSBSpringMatters(t *testing.T) {
	set := load(t, "vaccinium", pyphen.Budburst)
	shared := map[string]float64{"a": 618, "b": -135, "c": 0.0145, "t1": 0,
		"threshold": 5, "d": 0}
	flat, _ := model.New("MSB", shared)
	shared["d"] = 20
	tilted, _ := model.New("MSB", shared)
	differ := 0
	for _, s := range set.Series {
		a, _ := flat.Predict(s.Drivers)
		b, _ := tilted.Predict(s.Drivers)
		if a != b {
			differ++
		}
	}
	if differ == 0 {
		t.Error("d = 20 gave the same day as d = 0 in every site-year")
	}
}
