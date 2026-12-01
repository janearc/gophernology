package model

import "testing"

// Sequential, from the docstring ("a triangular response for chilling, and
// growing degree days for forcing"):
//
//	chill = triangle_response(temperature, c_t_min, c_t_opt, c_t_max),
//	        zero before t0
//	forcing on a day where cumsum(chill) >= C: R_f = max(T_i - f_t, 0)
//	the event is the first day cumsum(forcing) >= F
//
// pyPhenology's code (sequential.py lines 64 to 67) adds the temperature
// itself on days at or above f_t, and its check of the triangle
// (lines 48 to 50) keeps only the last of three conditions.
//
// The triangle below is min 0, opt 10, max 30, so 0 gives 0, 5 gives 0.5,
// 10 gives 1 and 20 gives (20 - 30) / (10 - 30) = 0.5.

// TestSequential works each case by hand.
func TestSequential(t *testing.T) {
	triangle := func(t0, chill, warm, forcing float64) map[string]float64 {
		return map[string]float64{"t0": t0, "c_t_min": 0, "c_t_opt": 10,
			"c_t_max": 30, "C": chill, "f_t": warm, "F": forcing}
	}
	temps := []float64{0, 5, 10, 20, 20, 20}
	cases := []predictCase{
		// Chill units 0 0.5 1 0.5 0.5 0.5, sums 0 0.5 1.5 2 2.5 3. C = 2 is
		// met exactly on day 4, index 3, where the sum is 2 and 2 < 2 is
		// false. Days before are held back. R_f = max(T - 15, 0) is 5 on the
		// three days of 20: sums 0 0 0 5 10 15, and F = 10 is met exactly at
		// index 4. With > the answer would be index 5, and with <= on the
		// chill test index 5 too. The code as written adds the temperature,
		// 20, and answers index 3.
		{"chill then excess forcing", "Sequential", triangle(1, 2, 15, 10),
			from1January(temps), 4, true},
		// t0 = 3: chill is zero at indexes 0 and 1, sums 0 0 1 1.5 2 2.5, C
		// = 2 is met at index 4: R_f 5 at index 4 and 10 at index 5, so F =
		// 10 is met at index 5. If the day of the year of index i were i,
		// chill would start at index 3, sum 0 0 0 0.5 1 1.5, and C = 2 would
		// never be met.
		{"t0 is a day of the year", "Sequential", triangle(3, 2, 15, 10),
			from1January(temps), 5, true},
		// every temperature is below f_t = 25: no excess
		{"warming threshold", "Sequential", triangle(1, 2, 25, 10),
			from1January(temps), 0, false},
	}
	runCases(t, cases)
}

// TestSequentialTriangle: the triangle must be c_t_min < c_t_opt <
// c_t_max, and each condition is checked. pyPhenology overwrites its flag
// three times, so it refuses only c_t_opt >= c_t_max and calculates the
// rest. With 20 degrees a day, c_t_min 0, c_t_opt 5 and c_t_max 30 are a
// triangle: chill (20 - 30) / (5 - 30) = 0.4 a day, sums 0.4 0.8, C = 0.5
// is met on day 2, index 1, where R_f = 20 meets F = 20.
func TestSequentialTriangle(t *testing.T) {
	triangle := func(low, best, high float64) map[string]float64 {
		return map[string]float64{"t0": 1, "c_t_min": low, "c_t_opt": best,
			"c_t_max": high, "C": 0.5, "f_t": 0, "F": 20}
	}
	temps := from1January(repeat(20, 6))
	cases := []predictCase{
		{"a triangle", "Sequential", triangle(0, 5, 30), temps, 1, true},
		// c_t_min = c_t_opt: pyPhenology calculates it (index 1 here)
		{"minimum equals optimum", "Sequential", triangle(5, 5, 30),
			temps, 0, false},
		// c_t_min above c_t_opt: pyPhenology calculates it too
		{"minimum above optimum", "Sequential", triangle(10, 5, 30),
			temps, 0, false},
		// c_t_opt = c_t_max: pyPhenology refuses this one
		{"optimum equals maximum", "Sequential", triangle(0, 30, 30),
			temps, 0, false},
		{"optimum above maximum", "Sequential", triangle(0, 40, 30),
			temps, 0, false},
		// all three the wrong way round
		{"reversed", "Sequential", triangle(30, 10, 0), temps, 0, false},
	}
	runCases(t, cases)
}
