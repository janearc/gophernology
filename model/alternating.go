package model

import (
	"math"

	"github.com/janearc/gophernology/model/internal/transform"
)

// springStart and springEnd are the days of the year MSB takes its spring
// mean temperature over, both included: 1 January to 1 March, as in Jeong
// et al. 2013.
const (
	springStart = 1
	springEnd   = 60
)

// Alternating is pyPhenology's Alternating model (alternating.py, after
// Cannell and Smith 1983). From day t1 on, a day below threshold is a chill
// day and a day at or above it adds R_f = max(T_i - threshold, 0) to the
// growing degree sum.
//
// The event happens on the first day the sum is at least a + b * exp(c *
// chill days so far). pyPhenology's code adds the temperature itself, not
// the excess; see doc/departures.md.
//
// Its parameters are threshold and t1 (fixed at 5 and 1 unless given), a,
// b and c. Build one with New.
type Alternating struct{ base }

// MSB is pyPhenology's Macroscale Species-specific Budburst model
// (alternating.py, after Jeong et al. 2013): Alternating with d times the
// mean temperature of days 1 to 60 added to the curve.
//
// Its parameters are threshold and t1 (fixed at 5 and 1 unless given), d,
// a, b and c. Build one with New.
type MSB struct{ base }

// Predict returns the index of the day the growing degree sum meets the
// chill day curve.
func (m Alternating) Predict(d Drivers) (day int, ok bool) {
	return alternate(m.base, d, 0)
}

// Predict returns the index of the day the growing degree sum meets the
// chill day curve, raised by d times the spring mean temperature.
func (m MSB) Predict(d Drivers) (day int, ok bool) {
	spring := transform.MeanTemperature(d.Temperature, dayOfYearAt(d.Start),
		springStart, springEnd)
	return alternate(m.base, d, m.value("d")*spring)
}

// alternate is the first day the growing degree sum is at least the chill
// day curve plus shift. A shift of 0 leaves the curve as it is.
func alternate(p base, d Drivers, shift float64) (int, bool) {
	chill, warmth := sums(p, d)
	a, scale, rate := p.value("a"), p.value("b"), p.value("c")
	gap := make([]float64, len(warmth))
	for i := range warmth {
		// the product is rounded before it is added, as numpy does
		curve := a + float64(scale*math.Exp(rate*chill[i])) + shift
		gap[i] = warmth[i] - curve
	}
	return transform.CrossingIndex(gap, 0)
}

// sums is the running count of chill days and the running growing degree
// sum, one value a day. Days before day t1 add nothing; a day below
// threshold is a chill day; any other day adds its excess over threshold,
// R_f = max(T_i - threshold, 0).
//
// pyPhenology's code adds the temperature itself (alternating.py lines 65
// to 68): see doc/departures.md.
func sums(p base, d Drivers) (chill, warmth []float64) {
	first := dayOfYearAt(d.Start)
	threshold, onset := p.value("threshold"), p.value("t1")
	chill = make([]float64, len(d.Temperature))
	warmth = make([]float64, len(d.Temperature))
	for i, temperature := range d.Temperature {
		switch {
		case float64(first+i) < onset:
		case temperature < threshold:
			chill[i] = 1
		default:
			warmth[i] = transform.Excess(temperature, threshold)
		}
	}
	return transform.Accumulate(chill), transform.Accumulate(warmth)
}
