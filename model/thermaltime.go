package model

import (
	"math"

	"github.com/janearc/gophernology/model/internal/transform"
)

// dayNormaliser is the 10 hours that divide the day length in M1's factor
// (L_i / 10 h)^k, Bluemel and Chmielewski 2012, Eq. (23).
const dayNormaliser = 10

// ThermalTime is pyPhenology's thermal time model (thermaltime.py): the
// classic growing degree day model. The event happens on the first day that
// the sum from day t1 of R_f(T_i) = max(T_i - T, 0) is at least F.
//
// pyPhenology's code sums the temperature itself on the days at or above T,
// not the excess over T, against its own docstring. gophernology sums the
// excess; see doc/departures.md. Its parameters are t1 (a day of the year,
// negative for the year before), T and F. Build one with New.
type ThermalTime struct{ base }

// M1 is pyPhenology's M1 model (thermaltime.py), the thermal time model
// with a day length correction, after Bluemel and Chmielewski 2012, Eq.
// (23): the forcing rate is scaled by the day length, R_f(T_i) = max(T_i -
// T, 0) * (L_i / 10)^k, with L_i the hours from sunrise to sunset on day i.
//
// The hours are in Drivers.DayLength. The event happens on the first day
// the sum of R_f from day t1 is at least F. The 10 hours only normalise F.
//
// pyPhenology's docstring puts (L_i / 24)^k on the threshold instead, which
// is not the paper, and its code works the factor out and never uses it; it
// also sums the temperature, not the excess. See doc/departures.md.
//
// With k = 0 the factor is 1 and M1 is ThermalTime. For k > 0 a longer day
// gives more forcing and an earlier event.
//
// M1 gives no prediction when DayLength is not the length of Temperature.
// Its parameters are t1, T, F and k. Build one with New.
type M1 struct{ base }

// FallCooling is pyPhenology's fall senescence model (thermaltime.py,
// simplified from Delpierre et al. 2009): the event happens on the first day
// that the sum from day t1 of R_f(T_i) = max(T - T_i, 0), the cooling below
// T, is at least F.
//
// pyPhenology's code sums the temperature itself on days at or below T, so a
// frost takes the sum down; gophernology sums the cooling, as the docstring
// says. See doc/departures.md. Its parameters are t1 (default range 182 to
// 365), T and F. Build one with New.
type FallCooling struct{ base }

// Predict returns the index of the day the thermal time sum reaches F.
func (m ThermalTime) Predict(d Drivers) (day int, ok bool) {
	return transform.CrossingIndex(transform.Accumulate(heat(m.base, d)),
		m.value("F"))
}

// heat is each day's thermal time unit, max(T_i - T, 0) from day t1 on.
func heat(p base, d Drivers) []float64 {
	limit := p.value("T")
	response := func(temperature float64) float64 {
		return transform.Excess(temperature, limit)
	}
	return forcingSeries(d, p.value("t1"), response)
}

// Predict returns the index of the first day the sum of the day length
// scaled forcing rate reaches F.
func (m M1) Predict(d Drivers) (day int, ok bool) {
	if len(d.DayLength) != len(d.Temperature) {
		return 0, false
	}
	rate := heat(m.base, d)
	power := m.value("k")
	for i, hours := range d.DayLength {
		rate[i] *= math.Pow(hours/dayNormaliser, power)
	}
	return transform.CrossingIndex(transform.Accumulate(rate), m.value("F"))
}

// Predict returns the index of the day the cooling sum reaches F.
func (m FallCooling) Predict(d Drivers) (day int, ok bool) {
	limit := m.value("T")
	cooling := forcingSeries(d, m.value("t1"),
		func(temperature float64) float64 {
			return transform.Cooling(temperature, limit)
		})
	return transform.CrossingIndex(transform.Accumulate(cooling),
		m.value("F"))
}

// forcingSeries is each day's forcing unit: the response to the day's
// temperature from day t1 on, and zero before it.
func forcingSeries(
	d Drivers, onset float64, response func(float64) float64,
) []float64 {
	first := dayOfYearAt(d.Start)
	forcing := make([]float64, len(d.Temperature))
	for i, temperature := range d.Temperature {
		if float64(first+i) >= onset {
			forcing[i] = response(temperature)
		}
	}
	return forcing
}
