package model

import "github.com/janearc/gophernology/model/internal/transform"

// Sequential is pyPhenology's sequential model (sequential.py): chilling by
// a triangle response and growing degree days for forcing. From day t0 on,
// each day adds the triangle response of its temperature (0 outside
// c_t_min to c_t_max, 1 at c_t_opt) to the chilling sum.
//
// On the days the chilling sum is at least C, a day adds R_f = max(T_i -
// f_t, 0) to the forcing sum, and the event happens when that sum is at
// least F.
//
// The triangle needs c_t_min < c_t_opt < c_t_max, and Predict gives no
// prediction when it does not hold. pyPhenology sets a flag for each of
// the three pairs and overwrites it each time, so only c_t_opt >= c_t_max is
// refused (sequential.py lines 48 to 50).
//
// pyPhenology's code also adds the temperature itself on days at or above
// f_t, not the excess over it. Both are departures; see doc/departures.md.
// Its parameters are t0, c_t_min, c_t_opt, c_t_max, C, f_t and F. Build one
// with New.
type Sequential struct{ base }

// Predict returns the index of the day the forcing sum reaches F, or no
// day when the triangle is not c_t_min < c_t_opt < c_t_max.
func (m Sequential) Predict(d Drivers) (day int, ok bool) {
	low, best, high := m.value("c_t_min"), m.value("c_t_opt"),
		m.value("c_t_max")
	if !(low < best && best < high) {
		return 0, false
	}
	chilled := transform.Accumulate(m.chilling(d))
	required, warm := m.value("C"), m.value("f_t")
	forcing := make([]float64, len(d.Temperature))
	for i, temperature := range d.Temperature {
		if chilled[i] < required {
			continue
		}
		forcing[i] = transform.Excess(temperature, warm)
	}
	return transform.CrossingIndex(transform.Accumulate(forcing),
		m.value("F"))
}

// chilling is each day's chilling unit: the triangle response of the
// temperature from day t0 on, and zero before it.
func (m Sequential) chilling(d Drivers) []float64 {
	first := dayOfYearAt(d.Start)
	onset := m.value("t0")
	low, best, high := m.value("c_t_min"), m.value("c_t_opt"),
		m.value("c_t_max")
	units := make([]float64, len(d.Temperature))
	for i, temperature := range d.Temperature {
		if float64(first+i) >= onset {
			units[i] = transform.TriangleResponse(
				temperature, low, best, high,
			)
		}
	}
	return units
}
