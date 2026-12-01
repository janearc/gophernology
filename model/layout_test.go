package model

import (
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// layout is a start date and the year whose 1 January is day 1 for it.
type layout struct {
	name   string
	start  calendar.Date
	year   int
	target int
}

// layouts cover the leap year ways to get the day of the year of index 0
// wrong. A start in February reaches 1 January 335 days on in a leap year
// and 334 in a common one; a northern season crosses 29 February or does not.
var layouts = []layout{
	// 1 February 2028 to 1 January 2029 is 335 days: day -334 at index 0
	{"February of a leap year", day(2028, time.February, 1), 2029, -300},
	// 1 February 2027 to 1 January 2028 is 334 days: day -333 at index 0
	{"February of a common year", day(2027, time.February, 1), 2028, -300},
	// day 61 of 2028 is 1 March, index 182 from 1 September 2027
	{"northern season over 29 February", day(2027, time.September, 1),
		2028, 61},
	// day 60 of 2027 is 1 March, index 181 from 1 September 2026
	{"northern season, no 29 February", day(2026, time.September, 1),
		2027, 60},
	// 1 March 2027 is day -305 of the year that ends with 1 January 2028
	{"southern season", day(2027, time.March, 1), 2028, -250},
}

// eventAt is parameters that put each model's event on the first day it
// can, which is the day of the year target. Every model is given 10 degrees
// on every day and 10 hours of daylight, so M1's factor is 1. ThermalTime
// and M1 accumulate an excess of 10 a day over T = 0 and need 1; FallCooling
// a cooling of 10 a day below T = 20 and needs 1; Uniforc and Unichill's
// sigmoids are 0.5 a day and need 0.5; Alternating's curve is 0 + 5 *
// exp(0) = 5 and its first excess over the threshold 5 is 5; Sequential's
// chill is 1 a day at the optimum, 10 degrees, and needs 1, then forcing
// 10 needs 10; Linear and Naive give the day target outright.
func eventAt(name string, target int) map[string]float64 {
	t := float64(target)
	flat := map[string]float64{"b_f": 0, "c_f": 0, "a_c": 0, "b_c": 0,
		"c_c": 0}
	flat["t0"], flat["C"], flat["F"] = t, 0.5, 0.5
	table := map[string]map[string]float64{
		"ThermalTime": {"t1": t, "T": 0, "F": 1},
		"M1":          {"t1": t, "T": 0, "F": 1, "k": 1},
		"FallCooling": {"t1": t, "T": 20, "F": 1},
		"Uniforc":     {"t1": t, "F": 0.5, "b": 0, "c": 0},
		"Unichill":    flat,
		"Alternating": {"t1": t, "a": 0, "b": 5, "c": 0},
		"MSB":         {"t1": t, "a": 0, "b": 5, "c": 0, "d": 0},
		"Sequential": {"t0": t, "c_t_min": 0, "c_t_opt": 10, "c_t_max": 30,
			"C": 1, "f_t": 0, "F": 10},
		"Linear": {"intercept": t, "slope": 0},
		"Naive":  {"intercept": t, "slope": 0},
	}
	return table[name]
}

// TestLayouts: for every model and every layout, the event lands on the
// calendar date of day target of the year, worked out with the calendar's
// own date arithmetic. A model that took February to have 28 days when it
// has 29, or that took the day of the year of index i to be i, would land a
// day out in some of these.
func TestLayouts(t *testing.T) {
	const days = 440
	for name := range pyPhenologyDefaults {
		for _, l := range layouts {
			drivers := Drivers{Start: l.start, Temperature: repeat(10, days),
				DayLength: repeat(10, days), Latitude: 40}
			index, ok := must(t, name, eventAt(name, l.target)).Predict(drivers)
			want := januaryFirst(l.year).AddDays(l.target - 1)
			if got := l.start.AddDays(index); !ok || got != want {
				t.Errorf("%s, %s: got %v (index %d, ok %v), want %v",
					name, l.name, got, index, ok, want)
			}
		}
	}
}
