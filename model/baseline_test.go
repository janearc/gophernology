package model

import (
	"math"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// ramp is a series whose value on index i is i.
func ramp(n int) []float64 {
	series := make([]float64, n)
	for i := range series {
		series[i] = float64(i)
	}
	return series
}

// Linear in stat_models.py: the day is mean(temperature over time_start to
// time_start + time_length, both included) * slope + intercept, a number
// of days that is not rounded. gophernology rounds it to the nearest day.
//
// The drivers below start on 1 September 2026, so day 0 is index 121 and
// day 90 is index 211, and the temperature on index i is i.

// TestLinear works each case by hand.
func TestLinear(t *testing.T) {
	september := Drivers{Start: day(2026, time.September, 1),
		Temperature: ramp(220)}
	cases := []predictCase{
		// default window days 0 to 90: indexes 121 to 211, 91 values, mean
		// 166. 166 * 2 - 100 = 232 is day 232, index 232 + 121 = 353. Not
		// including day 90 gives mean 165.5, day 231; not including day 0
		// gives 166.5, day 233; a zero-based window (indexes 0 to 90) gives
		// mean 45, day -10.
		{"window holds both ends", "Linear",
			map[string]float64{"intercept": -100, "slope": 2},
			september, 353, true},
		// 230.5 rounds to 231, the nearest day with halves away from zero:
		// index 231 + 121 = 352
		{"half a day rounds up", "Linear",
			map[string]float64{"intercept": -101.5, "slope": 2},
			september, 352, true},
		// days 30 to 40: indexes 151 to 161, mean 156; slope 1, intercept 0
		// is day 156, index 277
		{"another window", "Linear",
			map[string]float64{"intercept": 0, "slope": 1,
				"time_start": 30, "time_length": 10},
			september, 277, true},
		// days 100 to 190 are not in 10 days from 1 January: no mean
		{"no days in the window", "Linear",
			map[string]float64{"intercept": 0, "slope": 1, "time_start": 100},
			from1January(ramp(10)), 0, false},
		// a window that ends before it starts: pyPhenology raises an error
		{"window turned round", "Linear",
			map[string]float64{"intercept": 0, "slope": 1, "time_length": -1},
			september, 0, false},
	}
	runCases(t, cases)
	m := must(t, "Linear", map[string]float64{"intercept": -100, "slope": 2})
	index, _ := m.Predict(september)
	want := day(2027, time.August, 20)
	if got := september.Start.AddDays(index); got != want {
		t.Errorf("day 232 of 2027 is 20 August: got %v", got)
	}
}

// TestLinearUnrounded: the number of days before rounding is the one
// pyPhenology gives.
func TestLinearUnrounded(t *testing.T) {
	m := must(t, "Linear", map[string]float64{"intercept": 1, "slope": 0.5})
	// days 1 to 4 of ramp(4) + 1 January: values 0 1 2 3, mean 1.5;
	// 1.5 * 0.5 + 1 = 1.75, which rounds to day 2, index 1
	index, ok := m.Predict(from1January(ramp(4)))
	if !ok || index != 1 {
		t.Errorf("got %d, %v; want 1", index, ok)
	}
}

// TestNaive works each case by hand: day = intercept + slope * latitude.
func TestNaive(t *testing.T) {
	at := func(year int, latitude float64) Drivers {
		return Drivers{Start: day(year, time.January, 1), Latitude: latitude}
	}
	cases := []predictCase{
		// 156 - 1 * 40 = 116, index 115, which is 26 April 2027
		{"north", "Naive", map[string]float64{"intercept": 156, "slope": -1},
			at(2027, 40), 115, true},
		// 100 + 1 * -35 = 65, index 64
		{"south", "Naive", map[string]float64{"intercept": 100, "slope": 1},
			at(2027, -35), 64, true},
		// day 61 is 1 March in a leap year: index 60
		{"day 61 of a leap year", "Naive",
			map[string]float64{"intercept": 61, "slope": 0},
			at(2028, 40), 60, true},
		// day 60 is 1 March in a common year: index 59
		{"day 60 of a common year", "Naive",
			map[string]float64{"intercept": 60, "slope": 0},
			at(2027, 40), 59, true},
		{"latitude not a number", "Naive",
			map[string]float64{"intercept": 60, "slope": 1},
			at(2027, math.NaN()), 0, false},
	}
	runCases(t, cases)
	dates := []struct {
		year, index int
		want        calendar.Date
	}{
		{2027, 115, day(2027, time.April, 26)},
		{2028, 60, day(2028, time.March, 1)},
		{2027, 59, day(2027, time.March, 1)},
	}
	for _, c := range dates {
		if got := at(c.year, 40).Start.AddDays(c.index); got != c.want {
			t.Errorf("index %d of %d is %v, want %v",
				c.index, c.year, got, c.want)
		}
	}
}
