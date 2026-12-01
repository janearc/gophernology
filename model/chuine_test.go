package model

import "testing"

// Uniforc._apply_model in chuine_models.py:
//
//	temperature = sigmoid2(temperature, b, c)   # float32
//	temperature[doy_series < t1] = 0
//	forcing = cumsum(temperature)
//	doy = first doy where forcing >= F, else 999
//
// With b = 0 the sigmoid is expit(-0) = 0.5 whatever the temperature, which
// is exact in float32, so the sums are exact too. Drivers start 1 January
// 2027, so the day of the year of index i is i + 1.

// TestUniforc works each case by hand.
func TestUniforc(t *testing.T) {
	cases := []predictCase{
		// t1 = 3: indexes 0 and 1 are zeroed. 0.5 a day from index 2: sums
		// 0.5 1.0 1.5 2.0 at indexes 2 3 4 5. F = 2 is met exactly at index
		// 5. With > it would be index 6; with the day of the year of index i
		// taken as i, the zeroing would reach index 2 and the answer be 6.
		{"half a unit a day", "Uniforc",
			map[string]float64{"t1": 3, "F": 2, "b": 0, "c": 0},
			from1January(repeat(0, 10)), 5, true},
		// 11 degrees, b = -1, c = 10: expit(-(-1 * (11 - 10))) = expit(1) =
		// 0.7310586. Sums 0.731 1.462: 1.4 is first met on day 2, index 1.
		{"warm days", "Uniforc",
			map[string]float64{"t1": 1, "F": 1.4, "b": -1, "c": 10},
			from1January(repeat(11, 5)), 1, true},
		// 9 degrees: expit(-1) = 0.2689414. Sums 0.2689 0.5379 0.8068 1.0758:
		// 1 is first met on day 4, index 3.
		{"cool days", "Uniforc",
			map[string]float64{"t1": 1, "F": 1, "b": -1, "c": 10},
			from1January(repeat(9, 6)), 3, true},
		{"never reached", "Uniforc",
			map[string]float64{"t1": 1, "F": 100, "b": 0, "c": 0},
			from1January(repeat(0, 6)), 0, false},
	}
	runCases(t, cases)
}

// Unichill._apply_model:
//
//	chilling = sigmoid3(temperature, a_c, b_c, c_c); zero before t0
//	forcing  = sigmoid2(temperature, b_f, c_f)
//	forcing[cumsum(chilling) < C] = 0
//	doy = first doy where cumsum(forcing) >= F, else 999
//
// With a_c = b_c = c_c = 0 and b_f = c_f = 0 both responses are 0.5 a day.

// TestUnichill works each case by hand.
func TestUnichill(t *testing.T) {
	flat := func(t0, chill, forcing float64) map[string]float64 {
		return map[string]float64{"t0": t0, "C": chill, "F": forcing,
			"b_f": 0, "c_f": 0, "a_c": 0, "b_c": 0, "c_c": 0}
	}
	cases := []predictCase{
		// Chilling sums 0.5 1.0 1.5 ...; C = 1 is met on the second day, so
		// forcing is let through from index 1 (1.0 < 1 is false). Forcing
		// sums 0 0.5 1.0 at indexes 0 1 2: F = 1 is met at index 2. If the
		// chilling test were <= the forcing would start at index 2 and the
		// answer would be 3; with > for the crossing it would be 3 too.
		{"chilling then forcing", "Unichill", flat(1, 1, 1),
			from1January(repeat(0, 6)), 2, true},
		// t0 = 3: chilling is zero at indexes 0 and 1, and sums 0 0 0.5 1.0
		// 1.5 2.0: C = 1 is met at index 3. Forcing then sums 0.5 at index
		// 3 and 1.0 at index 4. If t0 were taken as a zero-based index the
		// chilling would start at index 3 and the answer would be 5.
		{"t0 is a day of the year", "Unichill", flat(3, 1, 1),
			from1January(repeat(0, 6)), 4, true},
		// C = 0: nothing is held back, 0 < 0 is false. Forcing sums 0.5 1.0:
		// index 1.
		{"no chilling needed", "Unichill", flat(1, 0, 1),
			from1January(repeat(0, 6)), 1, true},
		// forcing sums 0 0.5 1.0 1.5: F = 1.5 is met exactly at index 3
		{"forcing equal to F counts", "Unichill", flat(1, 1, 1.5),
			from1January(repeat(0, 6)), 3, true},
		{"never reached", "Unichill", flat(1, 1, 100),
			from1January(repeat(0, 6)), 0, false},
		// a_c = 0, b_c = -1, c_c = 0: chilling is expit(-(-1 * t)) =
		// expit(t), which is 1 at 100 degrees. Sums 1 2 3 4: C = 2 is met
		// at index 1. Forcing b_f = 0 is 0.5: 0 at index 0, 0.5 at index 1,
		// and F = 0.5 is met there.
		{"chilling by temperature", "Unichill",
			map[string]float64{"t0": 1, "C": 2, "F": 0.5, "b_f": 0, "c_f": 0,
				"a_c": 0, "b_c": -1, "c_c": 0},
			from1January(repeat(100, 6)), 1, true},
		// the same chilling, and forcing b_f = -1, c_f = 0 is expit(t) = 1
		// at 100 degrees: forcing 0 1 1 1 from index 1, sums 0 1 2 3, and
		// F = 3 is met at index 3
		{"forcing by temperature", "Unichill",
			map[string]float64{"t0": 1, "C": 2, "F": 3, "b_f": -1, "c_f": 0,
				"a_c": 0, "b_c": -1, "c_c": 0},
			from1January(repeat(100, 6)), 3, true},
	}
	runCases(t, cases)
}
