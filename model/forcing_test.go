package model

import (
	"math"
	"testing"
	"time"
)

// The drivers in these tests start on 1 January 2027 unless they say
// otherwise, so the day of the year of index i is i + 1. The models follow
// pyPhenology's docstrings and the equations they cite, where its code
// departs from them (doc/departures.md): the forcing response of
// ThermalTime and M1 is R_f = max(T_i - T, 0), the excess over T, where
// thermaltime.py line 46 keeps the temperature itself.

// TestThermalTime works each case by hand.
func TestThermalTime(t *testing.T) {
	jan := func(temps ...float64) Drivers { return from1January(temps) }
	cases := []predictCase{
		// T = 10: the excess max(T_i - 10, 0) is 0 0 5 10 15 for 5 10 15 20
		// 25. Running sum 0 0 5 15 30. F = 15 is met exactly on day 4, index
		// 3, and >= counts it; with > it would be index 4. Under the code as
		// written (the temperature itself on days at or above T) the sums
		// are 0 10 25 45 70 and the answer is index 2.
		{"excess over T", "ThermalTime",
			map[string]float64{"t1": 1, "T": 10, "F": 15},
			jan(5, 10, 15, 20, 25), 3, true},
		// 10 10 10 10 with T = 0: excess 10 a day, sums 10 20 30 40, and 30
		// is met on day 3, index 2. With > it would be index 3.
		{"sum equal to F counts", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 30},
			jan(10, 10, 10, 10), 2, true},
		// t1 = 3: days 1 and 2 are zeroed, the sum is 0 0 10 20 ..., and 10
		// is reached on day 3, index 2. If the day of the year of index i
		// were i, day 3 would be index 3.
		{"t1 is a day of the year", "ThermalTime",
			map[string]float64{"t1": 3, "T": 0, "F": 10},
			jan(10, 10, 10, 10, 10, 10), 2, true},
		// t1 = 2.5 is a float: days 1 and 2 are below it, day 3 is not.
		{"t1 between days", "ThermalTime",
			map[string]float64{"t1": 2.5, "T": 0, "F": 10},
			jan(10, 10, 10, 10, 10), 2, true},
		{"never reached", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 100},
			jan(1, 1, 1), 0, false},
		// 12 12 with T = 10 is an excess of 2 2, sums 2 4: F = 4 is met on
		// day 2, index 1. The temperature itself, 12, would meet it on day
		// 1, index 0.
		{"excess not temperature", "ThermalTime",
			map[string]float64{"t1": 1, "T": 10, "F": 4},
			jan(12, 12), 1, true},
		// a negative T: -3 over -5 is an excess of 2, and 2 2 sums 2 4
		{"negative T", "ThermalTime",
			map[string]float64{"t1": 1, "T": -5, "F": 4},
			jan(-3, -3), 1, true},
		// F = 0: the sum 1 is at least 0 on the first day.
		{"zero forcing needed", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 0},
			jan(1, 2), 0, true},
		{"no days", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 0},
			jan(), 0, false},
		// a temperature that is not a number poisons the sum, as in numpy
		{"not a number", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 1},
			jan(math.NaN(), 5), 0, false},
	}
	runCases(t, cases)
}

// TestThermalTimeNorthernSeason starts on 1 September 2026, 122 days
// before 1 January 2027: index 0 is day -121, index 1 is day -120, index
// 122 is day 1.
func TestThermalTimeNorthernSeason(t *testing.T) {
	september := Drivers{Start: day(2026, time.September, 1),
		Temperature: repeat(5, 250)}
	cases := []predictCase{
		// t1 = -120 is index 1: -120 - (-121)
		{"day -120", "ThermalTime",
			map[string]float64{"t1": -120, "T": 0, "F": 5}, september, 1, true},
		// t1 = 1 is index 122: 1 - (-121)
		{"day 1", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0, "F": 5}, september, 122, true},
		// t1 = 60 is index 181, which is 1 March 2027
		{"day 60", "ThermalTime",
			map[string]float64{"t1": 60, "T": 0, "F": 5}, september, 181, true},
	}
	runCases(t, cases)
	if got := september.Start.AddDays(181); got != day(2027, time.March, 1) {
		t.Errorf("index 181 is %v, want 2027-03-01", got)
	}
}

// withHours is drivers from 1 January 2027 with a day length for each day.
func withHours(temperature, hours []float64) Drivers {
	drivers := from1January(temperature)
	drivers.DayLength = hours
	return drivers
}

// TestM1 works M1 from Bluemel and Chmielewski 2012, Eq. (23): the forcing
// rate of a day is max(T_i - T, 0) * (L_i / 10)^k, summed from t1, and the
// event is the first day the sum is at least F. Every case has ten degrees
// a day for eight days, T = 0 and F = 40. pyPhenology's code ignores k and
// the day length (thermaltime.py lines 144 to 151) and would answer index 3,
// the day the sum of 10 a day reaches 40, every time. The form its docstring
// gives, the threshold scaled by (L / 24)^k, would put L = 20, k = 1 at
// threshold 33.3 and index 3; Eq. (23) puts it at index 1.
func TestM1(t *testing.T) {
	temps := repeat(10, 8)
	params := func(k float64) map[string]float64 {
		return map[string]float64{"t1": 1, "T": 0, "F": 40, "k": k}
	}
	cases := []predictCase{
		// L = 10: the factor is 1, the rate is 10, sums 10 20 30 40: index 3
		{"ten hours, k = 1", "M1", params(1),
			withHours(temps, repeat(10, 8)), 3, true},
		// L = 20, k = 1: factor 2, rate 20, sums 20 40: index 1
		{"twenty hours, k = 1", "M1", params(1),
			withHours(temps, repeat(20, 8)), 1, true},
		// L = 15, k = 1: factor 1.5, rate 15, sums 15 30 45: index 2
		{"fifteen hours, k = 1", "M1", params(1),
			withHours(temps, repeat(15, 8)), 2, true},
		// L = 5, k = 1: factor 0.5, rate 5, sums 5 ... 40 on day 8, which
		// is exactly F: index 7
		{"five hours, k = 1", "M1", params(1),
			withHours(temps, repeat(5, 8)), 7, true},
		// L = 20, k = 2: factor 4, rate 40, met on day 1
		{"twenty hours, k = 2", "M1", params(2),
			withHours(temps, repeat(20, 8)), 0, true},
		// L = 20, k = 0: factor 1, sums 10 20 30 40, index 3
		{"twenty hours, k = 0", "M1", params(0),
			withHours(temps, repeat(20, 8)), 3, true},
		// the day length is the day's own: 10 10 20 20 ... gives rates 10 10
		// 20 20 ..., sums 10 20 40: index 2. The first day's length alone
		// would give rate 10 throughout and index 3.
		{"day length of the day", "M1", params(1),
			withHours(temps, []float64{10, 10, 20, 20, 20, 20, 20, 20}),
			2, true},
		// no daylight: 0^1 = 0, no forcing, nothing is met
		{"no daylight", "M1", params(1),
			withHours(temps, repeat(0, 8)), 0, false},
		// day lengths are required, one a day
		{"no day lengths", "M1", params(1), from1January(temps), 0, false},
		{"too few day lengths", "M1", params(1),
			withHours(temps, repeat(12, 7)), 0, false},
	}
	runCases(t, cases)
}

// TestM1ZeroKIsThermalTime: with k = 0 the factor (L / 10)^0 is 1 on every
// day, so M1 gives ThermalTime's answer, whatever the day lengths.
func TestM1ZeroKIsThermalTime(t *testing.T) {
	temps := []float64{5, 10, 15, 20, 25, 3, 30}
	for _, hours := range [][]float64{
		repeat(2, 7), repeat(23, 7), {8, 9, 10, 11, 12, 13, 14}, repeat(0, 7),
	} {
		for _, base := range []map[string]float64{
			{"t1": 1, "T": 10, "F": 15}, {"t1": 3, "T": 0, "F": 40},
			{"t1": 1, "T": 10, "F": 1000},
		} {
			m1 := map[string]float64{"k": 0}
			for name, value := range base {
				m1[name] = value
			}
			drivers := withHours(temps, hours)
			want, wantOK := must(t, "ThermalTime", base).Predict(drivers)
			got, ok := must(t, "M1", m1).Predict(drivers)
			if got != want || ok != wantOK {
				t.Errorf("%v, hours %v: M1 %d, %v; ThermalTime %d, %v",
					base, hours, got, ok, want, wantOK)
			}
		}
	}
}

// TestM1LongerDaysComeEarlier: for k > 0 the factor (L / 10)^k rises with
// the day length L, so a longer day gives more forcing and an earlier event.
// Ten degrees a day for eight days, T = 0 and F = 40: L = 5, 10, 15, 20 give
// rates 5, 10, 15, 20 and indexes 7, 3, 2, 1, falling as the days lengthen.
func TestM1LongerDaysComeEarlier(t *testing.T) {
	m := must(t, "M1", map[string]float64{"t1": 1, "T": 0, "F": 40, "k": 1})
	want := map[float64]int{5: 7, 10: 3, 15: 2, 20: 1}
	for hours, index := range want {
		got, ok := m.Predict(withHours(repeat(10, 8), repeat(hours, 8)))
		if !ok || got != index {
			t.Errorf("%v hours: got %d, %v; want %d", hours, got, ok, index)
		}
	}
}

// TestFallCooling works the cooling response R_f = max(T - T_i, 0). The
// code in thermaltime.py (lines 204 to 213) keeps the temperature itself on
// days at or below T, so a frost takes its sum down.
func TestFallCooling(t *testing.T) {
	cases := []predictCase{
		// T = 10: the cooling is 0 0 5 10 15 for 20 10 5 0 -5, sums 0 0 5 15
		// 30. F = 15 is met exactly on day 4, index 3; with > it would be
		// index 4. The code as written gives sums 0 10 15 15 10 and index 2.
		{"cooling below T", "FallCooling",
			map[string]float64{"t1": 1, "T": 10, "F": 15},
			from1January([]float64{20, 10, 5, 0, -5}), 3, true},
		{"sum equal to F counts", "FallCooling",
			map[string]float64{"t1": 1, "T": 10, "F": 30},
			from1January([]float64{20, 10, 5, 0, -5}), 4, true},
		// a day at T adds nothing: 10 10 5 is 0 0 5, F = 5 on day 3, index
		// 2. The code as written keeps the 10 and gives index 0.
		{"a day at T is no cooling", "FallCooling",
			map[string]float64{"t1": 1, "T": 10, "F": 5},
			from1January([]float64{10, 10, 5}), 2, true},
		// t1 = 3: days 1 and 2 are zeroed, 5 is reached on day 3, index 2
		{"t1 is a day of the year", "FallCooling",
			map[string]float64{"t1": 3, "T": 10, "F": 5},
			from1January(repeat(5, 6)), 2, true},
		{"never reached", "FallCooling",
			map[string]float64{"t1": 1, "T": 10, "F": 500},
			from1January(repeat(5, 6)), 0, false},
	}
	runCases(t, cases)
}

// TestFallCoolingLastDayOfALeapYear: 2028 has 366 days, so day 366 is the
// last index, 365, and 2027 has 365 days and no day 366. T = 10 and 5
// degrees is a cooling of 5 a day, F = 5.
func TestFallCoolingLastDayOfALeapYear(t *testing.T) {
	leap := Drivers{Start: day(2028, time.January, 1),
		Temperature: repeat(5, 366)}
	common := Drivers{Start: day(2027, time.January, 1),
		Temperature: repeat(5, 365)}
	cases := []predictCase{
		{"day 366 of a leap year", "FallCooling",
			map[string]float64{"t1": 366, "T": 10, "F": 5}, leap, 365, true},
		{"day 365 of a common year", "FallCooling",
			map[string]float64{"t1": 365, "T": 10, "F": 5}, common, 364, true},
		// there is no day 366 in the 365 days of 2027
		{"day 366 of a common year", "FallCooling",
			map[string]float64{"t1": 366, "T": 10, "F": 5}, common, 0, false},
	}
	runCases(t, cases)
	if got := leap.Start.AddDays(365); got != day(2028, time.December, 31) {
		t.Errorf("index 365 of 2028 is %v, want 2028-12-31", got)
	}
}

// TestPredictLeavesDriversAlone: predicting does not change the drivers it
// is given, as numpy's in-place masks would if they were not copied.
func TestPredictLeavesDriversAlone(t *testing.T) {
	temps := []float64{5, 10, 15, 20, 25}
	hours := []float64{9, 10, 11, 12, 13}
	drivers := withHours(append([]float64(nil), temps...),
		append([]float64(nil), hours...))
	for name, params := range map[string]map[string]float64{
		"ThermalTime": {"t1": 1, "T": 10, "F": 40},
		"M1":          {"t1": 1, "T": 10, "F": 40, "k": 1},
		"FallCooling": {"t1": 1, "T": 10, "F": 40},
	} {
		_, _ = must(t, name, params).Predict(drivers)
		for i := range temps {
			if drivers.Temperature[i] != temps[i] ||
				drivers.DayLength[i] != hours[i] {
				t.Fatalf("%s changed the drivers: %v %v", name,
					drivers.Temperature, drivers.DayLength)
			}
		}
	}
}
