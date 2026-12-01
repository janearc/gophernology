package fit

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/janearc/gophernology/model"
)

// column is n rows of one value.
func column(n int, value float64) []float64 {
	c := make([]float64, n)
	for i := range c {
		c[i] = value
	}
	return c
}

// rows turns columns, one per member, into rows, one per observation.
func rows(columns ...[]float64) [][]float64 {
	out := make([][]float64, len(columns[0]))
	for i := range out {
		for _, c := range columns {
			out[i] = append(out[i], c[i])
		}
	}
	return out
}

// TestStackKeepsWeightsNonNegative is an anti-test. Two members are 2 and
// 4 days late on every held-out observation. Weights summing to 1 but free
// in sign would take 2 of the first and -1 of the second, for no error at
// all; held to be non-negative, all the weight goes to the first.
func TestStackKeepsWeightsNonNegative(t *testing.T) {
	w, settled := stack(rows(column(8, 2), column(8, 4)), 2)
	if w[1] < 0 || math.Abs(w[0]-1) > 1e-9 || math.Abs(w[1]) > 1e-9 ||
		!settled {
		t.Errorf("weights %v, settled %v; want [1 0], true", w, settled)
	}
}

// TestStackRecoversAMix: one member 3 days late and one 1 day early cancel
// at a quarter and three quarters, inside the simplex.
func TestStackRecoversAMix(t *testing.T) {
	w, settled := stack(rows(column(5, 3), column(5, -1)), 2)
	if math.Abs(w[0]-0.25) > 1e-6 || math.Abs(w[1]-0.75) > 1e-6 ||
		!settled {
		t.Errorf("weights %v, settled %v; want [0.25 0.75], true",
			w, settled)
	}
}

// TestStackWithPerfectMembers: when every member is exact on the held-out
// observations, any weights do, and stacking keeps them equal.
func TestStackWithPerfectMembers(t *testing.T) {
	w, settled := stack(rows(column(4, 0), column(4, 0), column(4, 0)), 3)
	for _, v := range w {
		if math.Abs(v-1.0/3) > 1e-12 || !settled {
			t.Errorf("weights %v, settled %v; want thirds", w, settled)
		}
	}
}

// TestStackSaysWhenItStops is an anti-test: a member that never crosses
// misses by about 900 days, day 999 against a spring day. Its square sets
// the step, so the two members 3 days late and 1 day early approach their
// mix a hundred thousand times too slowly to settle before the step
// limit. The weights are still on the simplex, and the result says so.
func TestStackSaysWhenItStops(t *testing.T) {
	w, settled := stack(rows(column(8, 900), column(8, 3), column(8, -1)), 3)
	if settled {
		t.Errorf("weights %v settled with a never-crossing member", w)
	}
	if w[0] < 0 || w[1] < 0 || w[2] < 0 ||
		math.Abs(w[0]+w[1]+w[2]-1) > 1e-9 {
		t.Errorf("weights %v are off the simplex", w)
	}
}

// bounded is a shift model searchable only from low to high.
func bounded(low, high float64) shiftModel {
	return shiftModel{parameters: []model.Parameter{{Name: "p",
		Value: (low + high) / 2, Min: low, Max: high}}, limit: shiftMax}
}

// TestWeightedSaysWhetherStackingSettled: observations on day 30 plus
// the site, one member held to 40 or later and one to 29 or earlier, so
// the best mix, 1/11 and 10/11 for misses of 10 and -1, is inside. On their
// own, stacking settles.
//
// With a member that never crosses beside them it does not: missing by
// about 960 days, it sets the step, and the pair's mix is approached far
// too slowly. The ensemble says so rather than stopping silently.
func TestWeightedSaysWhetherStackingSettled(t *testing.T) {
	obs, drivers := shiftData(10, 30)
	late, early := bounded(40, shiftMax), bounded(0, 29)
	never := newShift(50, -1)
	two, _, err := FitWeighted(context.Background(),
		[]model.Model{late, early}, obs, drivers, stackQuick(5))
	if err != nil || !two.Converged() {
		t.Errorf("two members: converged %v, %v", two.Converged(), err)
	}
	three, _, err := FitWeighted(context.Background(),
		[]model.Model{late, early, never}, obs, drivers, stackQuick(5))
	if err != nil || three.Converged() {
		t.Errorf("with a never-crossing member: converged %v, %v",
			three.Converged(), err)
	}
	given, _ := NewWeightedEnsemble([]Member{{late, 1}})
	if !given.Converged() {
		t.Errorf("weights given, nothing solved: not converged")
	}
}

// stackQuick is a small stacking run for tests.
func stackQuick(seed uint64) StackOptions {
	return StackOptions{Fit: quick(seed), Iterations: 4, HeldOut: 0.2}
}

// TestWeightedFavoursTheTrueModel: on synthetic seasons made by
// ThermalTime with base 5 °C, a member with that base gets most of the
// weight against one with base -5 °C. The weights are non-negative and sum
// to 1.
func TestWeightedFavoursTheTrueModel(t *testing.T) {
	truth := thermal(t, 5, 150)
	obs, drivers := synthetic(21, 30, truth, 1)
	members := []model.Model{thermal(t, 5, 500), thermal(t, -5, 500)}
	w, reports, err := FitWeighted(context.Background(), members, obs,
		drivers, stackQuick(3))
	if err != nil {
		t.Fatal(err)
	}
	got := w.Members()
	t.Logf("weights: true %.4f, other %.4f", got[0].Weight, got[1].Weight)
	if got[0].Weight <= 0.5 || got[1].Weight < 0 || len(reports) != 2 ||
		math.Abs(got[0].Weight+got[1].Weight-1) > 1e-9 {
		t.Errorf("weights %v, %d reports", got, len(reports))
	}
}

// TestWeightedRefitsOnTheWholeSet is an anti-test: every member of a
// weighted ensemble has the parameters a fit on all the observations
// gives, with the ensemble's own fit options. Members kept from the last
// held-out split were fitted on four fifths of them and differ.
func TestWeightedRefitsOnTheWholeSet(t *testing.T) {
	truth := thermal(t, 5, 150)
	obs, drivers := synthetic(31, 25, truth, 4)
	members := []model.Model{thermal(t, 5, 500), thermal(t, 0, 500)}
	options := stackQuick(9)
	w, _, err := FitWeighted(context.Background(), members, obs, drivers,
		options)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range members {
		whole, _, err := Fit(context.Background(), m, obs, drivers,
			options.Fit)
		if err != nil {
			t.Fatal(err)
		}
		got := w.Members()[i].Model.Parameters()
		if !reflect.DeepEqual(got, whole.Parameters()) {
			t.Errorf("member %d: %v, a whole-set fit gives %v", i, got,
				whole.Parameters())
		}
	}
}

// countdown is a context that says it is cancelled from its limit-th
// call to Err on, or never when limit is 0, and counts the calls.
type countdown struct {
	context.Context
	limit, calls int
}

// Err is context.Canceled from the limit-th call.
func (c *countdown) Err() error {
	c.calls++
	if c.limit > 0 && c.calls >= c.limit {
		return context.Canceled
	}
	return nil
}

// TestWeightedStopsInTheFinalRefit: the fits run one after another, so a
// whole run asks the context a fixed number of times, and the last ask is
// in the final refit. Cancelling there stops FitWeighted with the error.
func TestWeightedStopsInTheFinalRefit(t *testing.T) {
	obs, drivers := shiftData(10, 30)
	members := []model.Model{newShift(50, shiftMax)}
	counter := &countdown{Context: context.Background()}
	if _, _, err := FitWeighted(counter, members, obs, drivers,
		stackQuick(1)); err != nil {
		t.Fatal(err)
	}
	stopper := &countdown{Context: context.Background(), limit: counter.calls}
	_, _, err := FitWeighted(stopper, members, obs, drivers, stackQuick(1))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled in the final refit: %v", err)
	}
}

// TestFitWeightedRefuses: no members, no splits, a split with nothing held
// out or nothing left, no observations, and a member that cannot be fitted.
func TestFitWeightedRefuses(t *testing.T) {
	obs, drivers := shiftData(5, 30)
	ctx := context.Background()
	shift := []model.Model{newShift(50, shiftMax)}
	check := func(name string, members []model.Model, obs []Observation,
		edit func(*StackOptions), want error) {
		t.Helper()
		o := stackQuick(1)
		edit(&o)
		if _, _, err := FitWeighted(ctx, members, obs, drivers, o); !errors.Is(
			err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	none := func(*StackOptions) {}
	check("no members", nil, obs, none, ErrMembers)
	check("no splits", shift, obs, func(o *StackOptions) {
		o.Iterations = 0
	}, ErrOptions)
	check("nothing held out", shift, obs, func(o *StackOptions) {
		o.HeldOut = 0.01
	}, ErrOptions)
	check("nothing left", shift, obs, func(o *StackOptions) {
		o.HeldOut = 0.99
	}, ErrOptions)
	check("no observations", shift, nil, none, ErrObservations)
	refusing := newShift(50, shiftMax)
	refusing.refuse = true
	check("refusing member", []model.Model{refusing}, obs, func(
		o *StackOptions) {
		o.Fit.Evolution.MaxIterations = 2
	}, errRefused)
}

// TestBootstrapCoversTheTrueDay: over many synthetic seeds, Bootstrap's
// 80% interval for a season it never saw covers the day the true model
// gives there about 80% of the time. Each seed fits ThermalTime's forcing
// on twelve seasons observed with six days of noise.
func TestBootstrapCoversTheTrueDay(t *testing.T) {
	const seeds, level = 30, 0.8
	truth := thermal(t, 5, 150)
	covered := 0
	for seed := range uint64(seeds) {
		obs, drivers := synthetic(100+seed, 12, truth, 6)
		o := BootstrapOptions{Fit: quick(seed), Resamples: 40}
		o.Fit.Workers = 1
		b, reports, err := FitBootstrap(context.Background(),
			thermal(t, 5, 500), obs, drivers, o)
		if err != nil {
			t.Fatal(err)
		}
		fresh := weather(rand.New(rand.NewPCG(seed, 1)), 2050)
		day, _ := truth.Predict(fresh)
		s, err := b.Forecast(fresh, level)
		if err != nil || len(reports) != 40 || s.Members != 40 {
			t.Fatalf("seed %d: %v, %d reports, %+v", seed, err,
				len(reports), s)
		}
		if s.Known && s.Early <= day && day <= s.Late {
			covered++
		}
	}
	coverage := float64(covered) / seeds
	t.Logf("bootstrap 80%% interval covered the true day in %d of %d "+
		"seeds (%.2f)", covered, seeds, coverage)
	if coverage < 0.6 || coverage > 0.97 {
		t.Errorf("coverage %.2f, want about %.2f", coverage, level)
	}
}

// TestFitBootstrapRefuses: no resamples, and a model that cannot be
// fitted.
func TestFitBootstrapRefuses(t *testing.T) {
	obs, drivers := shiftData(5, 30)
	o := BootstrapOptions{Fit: quick(1)}
	_, _, err := FitBootstrap(context.Background(), newShift(50, shiftMax),
		obs, drivers, o)
	if !errors.Is(err, ErrMembers) {
		t.Errorf("no resamples: %v", err)
	}
	refusing := newShift(50, shiftMax)
	refusing.refuse = true
	o.Resamples, o.Fit.Evolution.MaxIterations = 2, 2
	_, _, err = FitBootstrap(context.Background(), refusing, obs, drivers, o)
	if !errors.Is(err, errRefused) {
		t.Errorf("refusing model: %v", err)
	}
}

// TestFitEnsemble: each member is fitted on the whole set, with a report
// each, and a member that cannot be fitted stops it.
func TestFitEnsemble(t *testing.T) {
	obs, drivers := shiftData(5, 30)
	members := []model.Model{newShift(50, shiftMax), newShift(90, shiftMax)}
	e, reports, err := FitEnsemble(context.Background(), members, obs,
		drivers, quick(2))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range e.Members() {
		if math.Round(m.Model.Parameters()[0].Value) != 30 ||
			m.Weight != 0.5 {
			t.Errorf("member %v", m)
		}
	}
	if len(reports) != 2 {
		t.Errorf("%d reports", len(reports))
	}
	refusing := newShift(50, shiftMax)
	refusing.refuse = true
	o := quick(2)
	o.Evolution.MaxIterations = 2
	_, _, err = FitEnsemble(context.Background(), []model.Model{refusing},
		obs, drivers, o)
	if !errors.Is(err, errRefused) {
		t.Errorf("refusing member: %v", err)
	}
}

// flatDrivers is one season of drivers at offset 0, seasonDays long.
func flatDrivers() model.Drivers {
	return model.Drivers{Start: januaryFirst(2020),
		Temperature: make([]float64, seasonDays)}
}

// TestForecastCountsNonCrossing is an anti-test: a member that never
// crosses is counted in Members and NonCrossing, and sorts after every
// day, so here it is the interval's late end and leaves it open. Dropping
// it would make two members, none non-crossing, and a late end of 30.
func TestForecastCountsNonCrossing(t *testing.T) {
	e, err := NewEnsemble(newShift(10, shiftMax), newShift(20, 15),
		newShift(30, shiftMax))
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Forecast(flatDrivers(), 0.9)
	want := Spread{Known: true, Day: 20, Early: 10, Late: seasonDays,
		LateOpen: true, Level: 0.9, Members: 3, NonCrossing: 1}
	if err != nil || s != want {
		t.Errorf("got %+v, %v; want %+v", s, err, want)
	}
	mostly, _ := NewEnsemble(newShift(10, shiftMax), newShift(20, 15),
		newShift(30, 15))
	s, _ = mostly.Forecast(flatDrivers(), 0.9)
	want = Spread{Level: 0.9, Members: 3, NonCrossing: 2}
	if s != want {
		t.Errorf("mostly non-crossing: got %+v, want %+v", s, want)
	}
}

// TestForecastOutsideTheDrivers is an anti-test: a member whose day falls
// outside the drivers, before the first or from one past the last, did
// not cross in this season and is counted so. Taken as days, -5, 10 and
// 365 would be known, with a mean day of 123. Day 364 is the last inside.
func TestForecastOutsideTheDrivers(t *testing.T) {
	e, err := NewEnsemble(newShift(-5, shiftMax), newShift(10, shiftMax),
		newShift(seasonDays, seasonDays))
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Forecast(flatDrivers(), 0.9)
	want := Spread{Level: 0.9, Members: 3, NonCrossing: 2}
	if err != nil || s != want {
		t.Errorf("got %+v, %v; want %+v", s, err, want)
	}
	inside, _ := NewEnsemble(newShift(10, shiftMax), newShift(20, shiftMax),
		newShift(seasonDays-1, seasonDays))
	s, _ = inside.Forecast(flatDrivers(), 0.9)
	want = Spread{Known: true, Day: 131, Early: 10, Late: seasonDays - 1,
		Level: 0.9, Members: 3}
	if s != want {
		t.Errorf("last day inside: got %+v, want %+v", s, want)
	}
}

// TestWeightedForecast: the day is the weighted mean of the members that
// crossed, the interval the weighted quantiles, and a member of weight 0
// that never crossed is counted without moving the interval.
func TestWeightedForecast(t *testing.T) {
	w, err := NewWeightedEnsemble([]Member{
		{newShift(10, shiftMax), 0.7}, {newShift(30, shiftMax), 0.3},
		{newShift(20, 15), 0}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.Forecast(flatDrivers(), 0.9)
	want := Spread{Known: true, Day: 16, Early: 10, Late: 30, Level: 0.9,
		Members: 3, NonCrossing: 1}
	if err != nil || s != want {
		t.Errorf("got %+v, %v; want %+v", s, err, want)
	}
}

// TestBootstrapForecast: Bootstrap's day is the median member, not the
// mean.
func TestBootstrapForecast(t *testing.T) {
	b, err := NewBootstrap(newShift(10, shiftMax), newShift(12, shiftMax),
		newShift(40, shiftMax), newShift(20, 15))
	if err != nil {
		t.Fatal(err)
	}
	s, err := b.Forecast(flatDrivers(), 0.9)
	want := Spread{Known: true, Day: 12, Early: 10, Late: seasonDays,
		LateOpen: true, Level: 0.9, Members: 4, NonCrossing: 1}
	if err != nil || s != want {
		t.Errorf("got %+v, %v; want %+v", s, err, want)
	}
}

// TestForecastRefusesLevel: a level must be strictly between 0 and 1.
func TestForecastRefusesLevel(t *testing.T) {
	e, _ := NewEnsemble(newShift(10, shiftMax))
	for _, level := range []float64{0, 1, -0.5, math.NaN()} {
		if _, err := e.Forecast(flatDrivers(), level); !errors.Is(err,
			ErrOptions) {
			t.Errorf("level %v: %v", level, err)
		}
	}
}

// TestForecastRefusesZeroEnsembles: an ensemble made without its
// constructor has no members. Forecast refuses it with ErrMembers; broken,
// it panics reading the median of no votes.
func TestForecastRefusesZeroEnsembles(t *testing.T) {
	for _, f := range []Forecaster{
		Ensemble{}, WeightedEnsemble{}, Bootstrap{}} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panicked: %v", f.Name(), r)
				}
			}()
			s, err := f.Forecast(flatDrivers(), 0.9)
			if !errors.Is(err, ErrMembers) || s != (Spread{}) {
				t.Errorf("%s: %+v, %v; want ErrMembers", f.Name(), s, err)
			}
		}()
	}
}

// TestNamesAndMembers: each ensemble has pyPhenology's class name, and
// Members is a copy.
func TestNamesAndMembers(t *testing.T) {
	e, _ := NewEnsemble(newShift(10, shiftMax), newShift(20, shiftMax))
	w, _ := NewWeightedEnsemble([]Member{{newShift(10, shiftMax), 1}})
	b, _ := NewBootstrap(newShift(10, shiftMax))
	cases := []struct {
		f    Forecaster
		want string
	}{{e, "Ensemble"}, {w, "WeightedEnsemble"}, {b, "BootstrapModel"}}
	for _, c := range cases {
		f, want := c.f, c.want
		if f.Name() != want {
			t.Errorf("name %q, want %q", f.Name(), want)
		}
		got := f.Members()
		got[0].Weight = -1
		if f.Members()[0].Weight == -1 {
			t.Errorf("%s: Members is not a copy", want)
		}
	}
}

// TestNewRefuses: no members, a nil model, and weights that are negative,
// not finite, or do not sum to 1.
func TestNewRefuses(t *testing.T) {
	shift := newShift(10, shiftMax)
	_, err1 := NewEnsemble()
	_, err2 := NewEnsemble(nil)
	_, err3 := NewBootstrap()
	_, err4 := NewWeightedEnsemble(nil)
	_, err5 := NewWeightedEnsemble([]Member{{shift, 1.5}, {shift, -0.5}})
	_, err6 := NewWeightedEnsemble([]Member{{shift, 0.5}})
	_, err7 := NewWeightedEnsemble([]Member{{shift, math.NaN()}})
	_, err8 := NewWeightedEnsemble([]Member{{nil, 1}})
	for i, err := range []error{err1, err2, err3, err4, err5, err6, err7,
		err8} {
		if !errors.Is(err, ErrMembers) {
			t.Errorf("case %d: %v", i+1, err)
		}
	}
}
