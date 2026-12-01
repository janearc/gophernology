package model

import "github.com/janearc/gophernology/model/internal/transform"

// Linear is pyPhenology's linear regression model (stat_models.py): the
// day of the year is intercept + slope * the mean temperature from day
// time_start to day time_start + time_length, both included. The defaults
// are the mean of days 0 to 90, which is 31 December to 31 March.
//
// pyPhenology gives the day as a number that is not whole; Predict rounds
// it to the nearest day, halves away from zero, and the index it returns
// can be outside the drivers.
//
// The prediction is not ok when no day falls in the window, and when the
// window ends before it starts, where pyPhenology raises an error. Its
// parameters are intercept, slope, time_start and time_length (fixed at 0
// and 90 unless given). Build one with New.
type Linear struct{ base }

// Naive is pyPhenology's naive model (stat_models.py): the day of the year
// is intercept + slope * the latitude, a spatially interpolated mean. It
// reads no temperature. Predict rounds the day as Linear does. Its
// parameters are intercept and slope. Build one with New.
type Naive struct{ base }

// Predict returns the index of the day intercept + slope * mean
// temperature falls on.
func (m Linear) Predict(d Drivers) (day int, ok bool) {
	first := dayOfYearAt(d.Start)
	start := m.value("time_start")
	mean := transform.MeanTemperature(d.Temperature, first, start,
		start+m.value("time_length"))
	// the product is rounded before it is added, as numpy does
	product := float64(mean * m.value("slope"))
	return indexOf(first, product+m.value("intercept"))
}

// Predict returns the index of the day intercept + slope * latitude falls
// on.
func (m Naive) Predict(d Drivers) (day int, ok bool) {
	return indexOf(dayOfYearAt(d.Start),
		m.value("intercept")+float64(m.value("slope")*d.Latitude))
}
