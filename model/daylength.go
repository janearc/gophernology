package model

import (
	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/model/internal/transform"
)

// DayLength is the hours of daylight on a date at a latitude in degrees,
// by pyPhenology's approximation (from the phenor package), which
// gophernology uses until it asks celestial for day length.
//
// pyPhenology takes a day of the year, and counts a negative one forward by
// 365 days; this takes the date itself, so the days before 1 January of a
// leap year are not a day out. The result is 0 where the sun does not rise
// and 24 where it does not set.
func DayLength(on calendar.Date, latitude float64) float64 {
	return transform.DayLength(on.DayOfYear(), latitude)
}
