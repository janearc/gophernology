package model

import (
	"testing"
	"time"
)

// Alternating, from the docstring and Cannell and Smith 1983:
//
//	chill days = count of days from t1 with temperature < threshold
//	R_f = max(T_i - threshold, 0), summed from t1
//	the event is the first day sum(R_f) >= a + b * exp(c * chill days)
//
// pyPhenology's code (alternating.py lines 65 to 68) sums the temperature
// itself on days at or above threshold, not R_f. Drivers start 1 January
// 2027, so the day of the year of index i is i + 1.

// TestAlternating works each case by hand.
func TestAlternating(t *testing.T) {
	cases := []predictCase{
		// c = 0 makes the curve a + b = 20 on every day. Temperatures 0 0 10
		// 10 10 10 with threshold 5 have R_f 0 0 5 5 5 5 and sums 0 0 5 10 15
		// 20, so gdd - curve is -20 -20 -15 -10 -5 0: the first at least 0 is
		// exactly 0, on day 6, index 5. With > it would never be. The code
		// as written sums the temperature, 0 0 10 20 30 40, and answers
		// index 3.
		{"excess, and a difference of exactly zero counts", "Alternating",
			map[string]float64{"a": 5, "b": 15, "c": 0},
			from1January([]float64{0, 0, 10, 10, 10, 10}), 5, true},
		// t1 = 3, threshold 5, temperatures 0 0 0 10 10. Only the day-3
		// zero is counted as chilling (days 1 and 2 are before t1), so the
		// chill sums are 0 0 1 1 1. c = -1000 makes exp(c * chill) 1 for 0
		// chill days and 0 for 1 or more, so with a = 0, b = 10 the curve is
		// 10 10 0 0 0. The sums of R_f are 0 0 0 5 10. Differences: -10 -10
		// 0 5 10. The first is 0 at index 2. If the day of the year of
		// index i were i, chilling would start at index 3, the curve would
		// stay 10, and the answer would be index 3.
		{"t1 is a day of the year", "Alternating",
			map[string]float64{"a": 0, "b": 10, "c": -1000, "t1": 3},
			from1January([]float64{0, 0, 0, 10, 10}), 2, true},
		// 5 is not below the threshold 5, so it is a day with R_f = 0 and not
		// a chill day: temperatures 5 15 15 have chill sums 0 0 0, the curve
		// is 0 + 10 * 1 = 10, R_f sums 0 10 20, and 10 is met on day 2,
		// index 1. Counting 5 as chilling would make the curve 0 and the
		// answer index 0.
		{"temperature at threshold is not chilling", "Alternating",
			map[string]float64{"a": 0, "b": 10, "c": -1000},
			from1January([]float64{5, 15, 15}), 1, true},
		// threshold 8, temperatures 6 6 6: all three are chilling, sums 1 2
		// 3, the curve is 0 + 10 * exp(-1000) = 0 from day 1, the R_f sums
		// are 0, and 0 - 0 >= 0 on day 1, index 0. With the default
		// threshold 5, 6 has R_f = 1: the curve stays 10, the sums 1 2 3
		// never reach it, and nothing is met.
		{"threshold is a parameter", "Alternating",
			map[string]float64{"a": 0, "b": 10, "c": -1000, "threshold": 8},
			from1January([]float64{6, 6, 6}), 0, true},
		{"never reached", "Alternating",
			map[string]float64{"a": 100, "b": 0, "c": 0},
			from1January(repeat(0, 5)), 0, false},
	}
	runCases(t, cases)
	never := must(t, "Alternating",
		map[string]float64{"a": 0, "b": 10, "c": -1000})
	if index, ok := never.Predict(from1January([]float64{6, 6, 6})); ok {
		t.Errorf("default threshold: got %d, ok; want nothing met", index)
	}
}

// springFixture is 70 days from 1 January 2027 for MSB. Days 1 to 59 are 2
// degrees apart from the first, day 60 is 62 and days 61 to 70 are 10.
func springFixture(first float64) []float64 {
	temps := repeat(2, 70)
	temps[0] = first
	temps[59] = 62
	for i := 60; i < len(temps); i++ {
		temps[i] = 10
	}
	return temps
}

// MSB adds d * mean(temperature over days 1 to 60, both included) to the
// curve. With a = b = c = 0 the curve is d * mean. The threshold is 5, so
// day 60 at 62 degrees has R_f = 57 and days 61 on at 10 degrees have 5.

// TestMSB works each case by hand.
func TestMSB(t *testing.T) {
	params := map[string]float64{"a": 0, "b": 0, "c": 0, "d": 30}
	cases := []predictCase{
		// springFixture(2): days 1 to 59 are 2, day 60 is 62. Mean of days 1
		// to 60 is (59 * 2 + 62) / 60 = 3, curve 30 * 3 = 90. R_f sums: 0
		// to day 59, 57 on day 60 (index 59), then 62 67 72 77 82 87 92: 92
		// on day 67 (index 66) is the first at least 90. A window ending
		// at day 59 gives a mean of 2, curve 60, and index 60; one ending
		// at day 61 gives (180 + 10) / 61 = 3.11, curve 93.4, index 67; one
		// that is zero-based (indexes 1 to 60) gives 188 / 60, curve 94,
		// index 67.
		{"window includes day 60", "MSB", params,
			from1January(springFixture(2)), 66, true},
		// springFixture(-58): day 1 is -58. Mean of days 1 to 60 is
		// (-58 + 58 * 2 + 62) / 60 = 2, curve 60. R_f sums 57 on day 60,
		// 62 on day 61 (index 60): the first at least 60 is index 60. A
		// window starting at day 2 gives (116 + 62) / 59 = 3.02, curve 90.5,
		// and index 66.
		{"window includes day 1", "MSB", params,
			from1January(springFixture(-58)), 60, true},
		// d = 0 is Alternating: c = 0, curve a + b = 20, R_f sums 0 0 5 10
		// 15 20 25: index 5
		{"d zero is Alternating", "MSB",
			map[string]float64{"a": 5, "b": 15, "c": 0, "d": 0},
			from1January([]float64{0, 0, 10, 10, 10, 10, 10}), 5, true},
	}
	runCases(t, cases)
}

// TestMSBSpringOutsideTheDrivers: a southern season starting 1 March 2027
// is at day -305, and 100 days of it reach day -206: there are no days 1
// to 60, the mean is not a number, and nothing is met.
func TestMSBSpringOutsideTheDrivers(t *testing.T) {
	drivers := Drivers{Start: day(2027, time.March, 1),
		Temperature: repeat(10, 100)}
	m := must(t, "MSB", map[string]float64{"a": 0, "b": 0, "c": 0, "d": 1})
	if index, ok := m.Predict(drivers); ok {
		t.Errorf("got %d, ok; want not ok with no spring in the drivers", index)
	}
}
