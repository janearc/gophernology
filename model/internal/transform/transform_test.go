package transform

import (
	"math"
	"testing"
)

// near reports whether two numbers are within a tolerance.
func near(got, want, tolerance float64) bool {
	return math.Abs(got-want) <= tolerance
}

// TestTriangleResponse works each case from pyPhenology's masks: outside
// (t <= min or t >= max) gives 0, left (min < t <= opt) gives
// (t - min) / (opt - min), right (opt < t < max) gives
// (t - max) / (opt - max). The triangle used is min 0, opt 10, max 30.
func TestTriangleResponse(t *testing.T) {
	cases := []struct {
		name                             string
		temperature, min, opt, max, want float64
	}{
		{"at the minimum is outside", 0, 0, 10, 30, 0},
		{"below the minimum", -3, 0, 10, 30, 0},
		// left side: (5 - 0) / (10 - 0) = 0.5
		{"left side", 5, 0, 10, 30, 0.5},
		// the optimum is on the left side: (10 - 0) / (10 - 0) = 1
		{"at the optimum", 10, 0, 10, 30, 1},
		// right side: (20 - 30) / (10 - 30) = -10 / -20 = 0.5
		{"right side", 20, 0, 10, 30, 0.5},
		{"at the maximum is outside", 30, 0, 10, 30, 0},
		{"above the maximum", 35, 0, 10, 30, 0},
		// min == opt: no temperature is on the left side, so the
		// division by zero is never made; 5 is right: (5-30)/(0-30)
		{"minimum equals optimum", 5, 0, 0, 30, 25.0 / 30.0},
		// min > opt: left is empty; 20 is right: (20-30)/(5-30) = 0.4
		{"minimum above optimum", 20, 10, 5, 30, 0.4},
		// opt == max: right is empty; 20 is left: (20-0)/(30-0)
		{"optimum equals maximum", 20, 0, 30, 30, 20.0 / 30.0},
	}
	for _, c := range cases {
		got := TriangleResponse(c.temperature, c.min, c.opt, c.max)
		if !near(got, c.want, 1e-12) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestTriangleResponseNotANumber: numpy's masks are all false for NaN, so
// the value is left alone.
func TestTriangleResponseNotANumber(t *testing.T) {
	if got := TriangleResponse(math.NaN(), 0, 10, 30); !math.IsNaN(got) {
		t.Errorf("got %v, want NaN", got)
	}
}

// TestExcessAndCooling work max(T - base, 0) and max(limit - T, 0). The
// code in pyPhenology keeps the temperature itself on a warm day: Excess(12,
// 10) is 2 here and 12 there.
func TestExcessAndCooling(t *testing.T) {
	cases := []struct {
		name      string
		got, want float64
	}{
		{"excess above", Excess(12, 10), 2},
		{"excess at the base", Excess(10, 10), 0},
		{"excess below", Excess(3, 10), 0},
		{"excess over a cold base", Excess(-3, -5), 2},
		{"cooling below", Cooling(4, 10), 6},
		{"cooling at the limit", Cooling(10, 10), 0},
		{"cooling above", Cooling(15, 10), 0},
		{"cooling of a frost", Cooling(-3, 10), 13},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
	nan := math.NaN()
	if !math.IsNaN(Excess(nan, 0)) || !math.IsNaN(Cooling(nan, 0)) {
		t.Error("a temperature that is not a number should stay so")
	}
}

// TestSigmoids works each value from the logistic function. expit(1) is
// 0.7310585786300049, expit(-1) is 0.2689414213699951 and expit(-4) is
// 0.01798620996209156; float32 holds them to about 1e-7.
func TestSigmoids(t *testing.T) {
	const tolerance = 1e-6
	cases := []struct {
		name string
		got  float32
		want float64
	}{
		// b = 0: expit(-0) = 0.5 whatever the temperature
		{"sigmoid2 b zero", Sigmoid2(7, 0, 3), 0.5},
		// temperature equals c: expit(-(b * 0)) = 0.5
		{"sigmoid2 at c", Sigmoid2(10, -2, 10), 0.5},
		// -(b * (t - c)) = -(-1 * 1) = 1
		{"sigmoid2 warm", Sigmoid2(11, -1, 10), 0.7310585786300049},
		// -(-1 * -1) = -1
		{"sigmoid2 cool", Sigmoid2(9, -1, 10), 0.2689414213699951},
		// -(-0.5 * 2) = 1
		{"sigmoid2 half slope", Sigmoid2(12, -0.5, 10), 0.7310585786300049},
		// t - c = 2: -(0.5 * 4 + 1 * 2) = -4. This is Chuine 2000's form,
		// pyPhenology's docstring, and pyPhenology's code at d82af2f
		// (transforms.py line 109): counting its parentheses, the one
		// opened by "-(" closes after "+ b * (t - c)", so the whole sum is
		// negated. A form with the parenthesis closed early,
		// -(a * (t-c)**2) + b * (t-c), would give expit(-2 + 2) = 0.5
		// here; this case fails for that form.
		{"sigmoid3", Sigmoid3(12, 0.5, 1, 10), 0.01798620996209156},
		// t - c = 1: -(1 * 1 + -1 * 1) = 0
		{"sigmoid3 cancels", Sigmoid3(11, 1, -1, 10), 0.5},
		// t - c = 0: -(5 * 0 + 5 * 0) = 0
		{"sigmoid3 at c", Sigmoid3(10, 5, 5, 10), 0.5},
		// a = b = 0: expit(-0) = 0.5
		{"sigmoid3 flat", Sigmoid3(-8, 0, 0, 0), 0.5},
	}
	for _, c := range cases {
		if !near(float64(c.got), c.want, tolerance) {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestSigmoidSaturates: a large exponent gives exactly 0 or 1 in float32,
// without a NaN.
func TestSigmoidSaturates(t *testing.T) {
	if got := Sigmoid2(1000, 1, 0); got != 0 {
		t.Errorf("exp(1000) overflow: got %v, want 0", got)
	}
	if got := Sigmoid2(1000, -1, 0); got != 1 {
		t.Errorf("exp(-1000) underflow: got %v, want 1", got)
	}
}

// TestAccumulate: running sums by hand; and the float32 case, where
// 16777216 + 1 is 16777216, because float32 has 24 bits of mantissa. That
// is the sum pyPhenology's float32 series makes.
func TestAccumulate(t *testing.T) {
	got := Accumulate([]float64{1, 2, 3.5, -1})
	want := []float64{1, 3, 6.5, 5.5}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("float64: got %v, want %v", got, want)
		}
	}
	const bits24 = 16777216
	wide := Accumulate([]float32{bits24, 1, 1})
	if wide[2] != bits24 {
		t.Errorf("float32 sum: got %v, want %v", wide[2], float32(bits24))
	}
	if narrow := Accumulate([]float64{bits24, 1, 1}); narrow[2] != bits24+2 {
		t.Errorf("float64 sum: got %v, want %v", narrow[2], bits24+2)
	}
	if got := Accumulate([]float64(nil)); len(got) != 0 {
		t.Errorf("empty series: got %v", got)
	}
}

// TestAccumulateLeavesInput: the series passed in is not changed.
func TestAccumulateLeavesInput(t *testing.T) {
	in := []float64{1, 2, 3}
	Accumulate(in)
	if in[0] != 1 || in[1] != 2 || in[2] != 3 {
		t.Errorf("input changed: %v", in)
	}
}

// TestCrossingIndex: the first value that is at least the threshold, with
// the comparison >= as numpy's forcing >= threshold has it.
func TestCrossingIndex(t *testing.T) {
	cases := []struct {
		name      string
		forcing   []float64
		threshold float64
		index     int
		ok        bool
	}{
		// 0, 10, 25, 45: first at least 40 is the fourth
		{"first at or above", []float64{0, 10, 25, 45}, 40, 3, true},
		// 10, 20, 30, 40: 30 is equal to the threshold and counts
		{"equal counts", []float64{10, 20, 30, 40}, 30, 2, true},
		{"never", []float64{1, 2, 3}, 100, 0, false},
		{"empty", nil, 0, 0, false},
		// a threshold of 0 is met by the first day
		{"zero threshold", []float64{0, 0}, 0, 0, true},
		// NaN is not at least anything
		{"not a number", []float64{math.NaN(), 5}, 5, 1, true},
		{"only not a number", []float64{math.NaN()}, 0, 0, false},
	}
	for _, c := range cases {
		index, ok := CrossingIndex(c.forcing, c.threshold)
		if index != c.index || ok != c.ok {
			t.Errorf("%s: got %d, %v; want %d, %v",
				c.name, index, ok, c.index, c.ok)
		}
	}
	if index, ok := CrossingIndex([]float32{0.5, 1}, 1); index != 1 || !ok {
		t.Errorf("float32: got %d, %v", index, ok)
	}
}

// TestMeanTemperature: the window holds both its ends. The series 1 to 6
// starts at day 1.
func TestMeanTemperature(t *testing.T) {
	series := []float64{1, 2, 3, 4, 5, 6}
	cases := []struct {
		name       string
		first      int
		start, end float64
		want       float64
	}{
		// days 2, 3, 4: (2 + 3 + 4) / 3
		{"inside", 1, 2, 4, 3},
		// all six days: 21 / 6
		{"whole", 1, 1, 6, 3.5},
		// the first end is a day: day 1 only
		{"one day", 1, 1, 1, 1},
		// days 0 and 1: only day 1 is in the series
		{"window reaches before the series", 1, 0, 1, 1},
		// the series starts at day -2: days -2 to 3; window 0 to 1 holds
		// the third and fourth values, 3 and 4
		{"negative first day", -2, 0, 1, 3.5},
		// fractional ends: 1.5 to 3.5 holds days 2 and 3
		{"fractional ends", 1, 1.5, 3.5, 2.5},
	}
	for _, c := range cases {
		got := MeanTemperature(series, c.first, c.start, c.end)
		if !near(got, c.want, 1e-12) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	for name, window := range map[string][2]float64{
		"empty window": {10, 20},
		"inverted":     {4, 2},
	} {
		got := MeanTemperature(series, 1, window[0], window[1])
		if !math.IsNaN(got) {
			t.Errorf("%s: got %v, want NaN", name, got)
		}
	}
}

// TestDayLength works the cases from the formula. At latitude 0 the tan of
// the latitude is 0, so m is 1 and acos(0) / pi * 24 is 12 on every day. At
// 89.9 degrees tan is 573: on day 172 tan(declination) is about -0.434, so
// m is clamped to 2 and the day is 24 hours; on day 355 m is clamped to 0
// and the day is 0 hours. Southern latitudes turn those round.
func TestDayLength(t *testing.T) {
	cases := []struct {
		name     string
		day      int
		latitude float64
		want     float64
	}{
		{"equator, new year", 1, 0, 12},
		{"equator, midsummer", 172, 0, 12},
		{"north polar day", 172, 89.9, 24},
		{"north polar night", 355, 89.9, 0},
		{"south polar night in June", 172, -89.9, 0},
		{"south polar day in December", 355, -89.9, 24},
	}
	for _, c := range cases {
		if got := DayLength(c.day, c.latitude); !near(got, c.want, 1e-9) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDayLengthPythonTest repeats pyPhenology's test_daylength_util, which
// checked the numbers against solartopo.com: days 30, 90 and 180 at
// latitudes 20, 30 and 40 are 11.1, 12.3 and 14.8 hours to one decimal.
// Day 30 at 20 degrees by hand: day + 11 = 41, cos(pi * 41 / 182.625) =
// 0.7624, tan(23.439 degrees * 0.7624) = 0.3225, m = 1 - 0.3640 * 0.3225 =
// 0.8826, acos(1 - 0.8826) / pi * 24 = 11.10.
func TestDayLengthPythonTest(t *testing.T) {
	days := []int{30, 90, 180}
	latitudes := []float64{20, 30, 40}
	want := []float64{11.1, 12.3, 14.8}
	for i := range days {
		got := math.Round(DayLength(days[i], latitudes[i])*10) / 10
		if got != want[i] {
			t.Errorf("day %d at %v: got %v, want %v",
				days[i], latitudes[i], got, want[i])
		}
	}
}

// TestDayLengthBeforeTheYear: a day below 1 is counted forward by 365, so
// day 0 is day 365 and day -65 is day 300.
func TestDayLengthBeforeTheYear(t *testing.T) {
	const latitude = 42.5429
	if DayLength(0, latitude) != DayLength(365, latitude) {
		t.Error("day 0 is not day 365")
	}
	if DayLength(-65, latitude) != DayLength(300, latitude) {
		t.Error("day -65 is not day 300")
	}
	if DayLength(1, latitude) == DayLength(0, latitude) {
		t.Error("day 1 and day 0 are 1 January and 31 December: they differ")
	}
}
