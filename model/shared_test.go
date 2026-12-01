package model_test

import (
	"math"
	"sync"
	"testing"

	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/model/internal/pyphen"
	"github.com/janearc/gophernology/model/internal/transform"
)

// csvRounding is the most the day length column of pyPhenology's data can
// differ from its formula: the column is rounded to two decimals, so half
// of 0.01, with a little for the arithmetic.
const csvRounding = 0.0051

// oneDayShift is the most day length changes between one day and the next
// at the latitudes in the data, with a margin. It bounds the difference
// between pyPhenology's day length, which counts a negative day forward by
// 365, and the same day found by date when the year before is a leap year.
const oneDayShift = 0.1

// TestDayLengthMatchesTheData: the day length column of both datasets was
// made by pyPhenology's formula, so transform.DayLength of each row's day
// of the year and latitude matches it to its rounding. DayLength by date
// matches it exactly from 1 January, and within a day's change before it,
// where pyPhenology counts a negative day forward by 365 and the date does
// not when the year before is a leap year.
func TestDayLengthMatchesTheData(t *testing.T) {
	var worstFormula, worstDated, worstAfterJanuary float64
	for _, name := range []string{"vaccinium", "aspen"} {
		set := load(t, name, pyphen.AllPhenophases)
		for key, s := range set.Series {
			d := s.Drivers
			for i, hours := range d.DayLength {
				doy := s.FirstDay + i
				byDay := transform.DayLength(doy, d.Latitude)
				byDate := model.DayLength(d.Start.AddDays(i), d.Latitude)
				formula, dated := math.Abs(byDay-hours), math.Abs(byDate-hours)
				worstFormula = math.Max(worstFormula, formula)
				worstDated = math.Max(worstDated, dated)
				if doy >= 1 {
					worstAfterJanuary = math.Max(worstAfterJanuary, dated)
				}
				if formula > csvRounding {
					t.Fatalf("%v day %d: formula %v, data %v",
						key, doy, byDay, hours)
				}
			}
		}
	}
	t.Logf("day length against the data: formula worst %.4f h, by date "+
		"worst %.4f h, by date from 1 January worst %.4f h",
		worstFormula, worstDated, worstAfterJanuary)
	if worstAfterJanuary > csvRounding {
		t.Errorf("by date from 1 January: worst %.4f h, over the rounding %v",
			worstAfterJanuary, csvRounding)
	}
	if worstDated > oneDayShift {
		t.Errorf("by date: worst %.4f h, over a day's change %v",
			worstDated, oneDayShift)
	}
}

// answer is what Predict gave for one site-year.
type answer struct {
	index int
	ok    bool
}

// predictAll is a model's answer for every site-year of a dataset.
func predictAll(m model.Model, set pyphen.Dataset) map[pyphen.SiteYear]answer {
	answers := make(map[pyphen.SiteYear]answer, len(set.Series))
	for key, s := range set.Series {
		index, ok := m.Predict(s.Drivers)
		answers[key] = answer{index, ok}
	}
	return answers
}

// everyModel is each of the ten models at parameters worth predicting
// with: the known values where there are some, the middle of the default
// ranges otherwise.
func everyModel(t *testing.T) []model.Model {
	t.Helper()
	known := map[string]map[string]float64{
		"ThermalTime": {"t1": 0, "T": 0, "F": 272},
		"Alternating": {"a": 618, "b": -135, "c": 0.0145, "t1": 0,
			"threshold": 5},
		"Uniforc": {"t1": 85, "b": -0.5, "c": 11, "F": 5},
		"Unichill": {"t0": -30, "C": 81, "F": 17, "b_f": -0.5, "c_f": 13,
			"a_c": 0, "b_c": -14, "c_c": -21},
	}
	var models []model.Model
	for _, name := range []string{"ThermalTime", "M1", "FallCooling",
		"Uniforc", "Unichill", "Alternating", "MSB", "Sequential", "Linear",
		"Naive"} {
		params := known[name]
		if params == nil {
			defaults, err := model.DefaultParameters(name)
			if err != nil {
				t.Fatal(err)
			}
			params = map[string]float64{}
			for _, p := range defaults {
				params[p.Name] = p.Value
			}
		}
		m, err := model.New(name, params)
		if err != nil {
			t.Fatal(err)
		}
		models = append(models, m)
	}
	return models
}

// TestSharedModelsAreSafe: one model of each kind, shared by many
// goroutines predicting every site-year and reading and rebuilding its
// parameters at the same time, gives each goroutine the answers it gives
// alone. Run it with -race: a model that kept scratch space between calls
// would be a data race here.
func TestSharedModelsAreSafe(t *testing.T) {
	const goroutines = 16
	set := load(t, "vaccinium", pyphen.AllPhenophases)
	for _, m := range everyModel(t) {
		alone := predictAll(m, set)
		var group sync.WaitGroup
		results := make([]map[pyphen.SiteYear]answer, goroutines)
		for g := range results {
			group.Add(1)
			go func() {
				defer group.Done()
				results[g] = predictAll(m, set)
				if _, err := m.WithParameters(m.Parameters()); err != nil {
					t.Errorf("%s: WithParameters: %v", m.Name(), err)
				}
			}()
		}
		group.Wait()
		for g, got := range results {
			for key, want := range alone {
				if got[key] != want {
					t.Errorf("%s, goroutine %d, %v: got %v, alone %v",
						m.Name(), g, key, got[key], want)
				}
			}
		}
	}
}
