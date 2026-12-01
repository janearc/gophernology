// Package transform holds the arithmetic the phenology models share: the
// triangle and sigmoid responses, the forcing accumulator, the crossing
// day, the mean temperature of a window, and day length.
//
// It is ported from pyPhenology's models/utils/transforms.py (Taylor 2018,
// commit d82af2f); see the notice file at the module root.
//
// pyPhenology works on numpy arrays; this works on one site-year's series
// at a time. Where pyPhenology holds float32 (its sigmoids, and everything
// computed from them) so does this.
package transform

import "math"

// Number is the element type of a series: float32 where pyPhenology's
// series is float32, float64 otherwise.
type Number interface {
	~float32 | ~float64
}

const (
	// daysPerYear is what pyPhenology adds to a day-of-year below 1 before
	// it works out day length.
	daysPerYear = 365
	// solsticeShift moves a day of the year to a day counted from the
	// winter solstice, in pyPhenology's day length.
	solsticeShift = 11
	// halfYearDays is half the length of the year in days, 365.25 / 2.
	halfYearDays = 182.625
	// axialTilt is the earth's ecliptic angle in degrees.
	axialTilt = 23.439
	// degreesPerHalfTurn converts degrees to radians with pi.
	degreesPerHalfTurn = 180
	// hoursPerDay scales the lit fraction of the day to hours.
	hoursPerDay = 24
	// sunUpperLimit is the largest value m can take: above it the sun
	// never sets.
	sunUpperLimit = 2
)

// TriangleResponse is pyPhenology's triangle_response for one temperature:
// 0 at or below minimum and at or above maximum, rising in a straight line
// to 1 at optimum and falling to 0 at maximum. A temperature that is not a
// number comes back as it is, as numpy leaves it.
func TriangleResponse(temperature, minimum, optimum, maximum float64) float64 {
	switch {
	case temperature <= minimum || temperature >= maximum:
		return 0
	case temperature <= optimum:
		return (temperature - minimum) / (optimum - minimum)
	case temperature > optimum:
		return (temperature - maximum) / (optimum - maximum)
	}
	return temperature
}

// Excess is the forcing response R_f(T_i) = max(T_i - base, 0) that
// pyPhenology's docstrings give for ThermalTime, M1, Alternating and MSB:
// the degrees of temperature above base.
//
// pyPhenology's code does not compute it: it keeps the temperature itself
// on days at or above base. See doc/departures.md.
//
// A temperature that is not a number comes back as not a number, as the
// numpy sum would carry it.
func Excess(temperature, base float64) float64 {
	if temperature < base {
		return 0
	}
	return temperature - base
}

// Cooling is the response R_f(T_i) = max(limit - T_i, 0) that
// pyPhenology's docstring gives for FallCooling: the degrees of temperature
// below limit. A temperature that is not a number comes back as not a
// number.
func Cooling(temperature, limit float64) float64 {
	if temperature > limit {
		return 0
	}
	return limit - temperature
}

// Sigmoid2 is pyPhenology's sigmoid2 for one temperature, 1 / (1 +
// exp(b * (temperature - c))), in float32 as pyPhenology works it.
func Sigmoid2(temperature, b, c float64) float32 {
	shifted := float32(temperature) - float32(c)
	return expit(-float32(float32(b) * shifted))
}

// Sigmoid3 is pyPhenology's sigmoid3 for one temperature, 1 / (1 + exp(a *
// (temperature - c)^2 + b * (temperature - c))), in float32 as pyPhenology
// works it. Each product is rounded before it is added, so a processor that
// fuses multiply and add gives the same answer as one that does not.
func Sigmoid3(temperature, a, b, c float64) float32 {
	shifted := float32(temperature) - float32(c)
	square := float32(shifted * shifted)
	quadratic := float32(float32(a) * square)
	linear := float32(float32(b) * shifted)
	return expit(-(quadratic + linear))
}

// expit is the logistic function 1 / (1 + exp(-x)) of a float32.
func expit(x float32) float32 {
	return float32(1 / (1 + math.Exp(-float64(x))))
}

// Accumulate is pyPhenology's forcing_accumulator: the running sum of the
// series, in order, as a new series.
func Accumulate[T Number](series []T) []T {
	sums := make([]T, len(series))
	var sum T
	for i, value := range series {
		sum += value
		sums[i] = sum
	}
	return sums
}

// CrossingIndex is pyPhenology's doy_estimator for one series: the index of
// the first value that is at least the threshold. ok is false when none is,
// where pyPhenology answers its non_prediction value, 999. A value that is
// not a number never crosses.
func CrossingIndex[T Number](forcing []T, threshold T) (index int, ok bool) {
	for i, value := range forcing {
		if value >= threshold {
			return i, true
		}
	}
	return 0, false
}

// MeanTemperature is pyPhenology's mean_temperature: the mean of the days
// whose day of the year is from start to end, both ends included. The first
// day of the series has day of the year firstDay.
//
// It is NaN when no day falls in the window, and when start is after end,
// where pyPhenology raises an error.
func MeanTemperature(
	temperature []float64, firstDay int, start, end float64,
) float64 {
	var sum float64
	var count int
	for i, value := range temperature {
		day := float64(firstDay + i)
		if day >= start && day <= end {
			sum += value
			count++
		}
	}
	return sum / float64(count)
}

// DayLength is pyPhenology's daylength, in hours, from a day of the year
// and a latitude in degrees. A day below 1 is counted forward by 365, as
// pyPhenology does for the negative days it uses for the year before.
func DayLength(day int, latitude float64) float64 {
	if day < 1 {
		day += daysPerYear
	}
	radians := math.Pi / degreesPerHalfTurn
	phase := math.Pi / halfYearDays * float64(day+solsticeShift)
	declination := radians * axialTilt * math.Cos(phase)
	sun := math.Tan(radians*latitude) * math.Tan(declination)
	exposed := math.Min(math.Max(1-sun, 0), sunUpperLimit)
	return math.Acos(1-exposed) / math.Pi * hoursPerDay
}
