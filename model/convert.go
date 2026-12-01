package model

import (
	"math"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// Day-of-year coordinates.
//
// pyPhenology numbers a year's days from 1 on 1 January, and reaches into
// the year before with 0 for 31 December and negative days beyond. Its
// parameters (t1, t0, time_start) and its answers are in those coordinates.
// gophernology numbers a season's days from Drivers.Start, which is 0.
//
// The two are tied here and nowhere else: day-of-year 1 is the first 1
// January on or after Start.
//
// A northern season starting on 1 September of the year before has 1
// September at day -121 and 1 January at day 1; a southern season
// starting on 1 March has 1 March at day -305 and the following 1 January
// at day 1.
//
// The days are calendar days, so 366 is 1 January of the next year and a
// leap year's 29 February is one day in the count. A series that starts
// after 1 January is numbered from the 1 January after it, so the caller
// who wants 1 January of the same year must start on or before it.

// dayOfYearAt is the day-of-year coordinate of index 0, the day Start. The
// coordinate of index i is dayOfYearAt(Start) + i.
func dayOfYearAt(start calendar.Date) int {
	reference := januaryFirst(start.Year)
	if reference.Before(start) {
		reference = januaryFirst(start.Year + 1)
	}
	return 1 - reference.SubDays(start)
}

// IndexOfDay is the index, in drivers that start on start, of a whole
// day-of-year coordinate. It is exported so fit counts pyPhenology's day
// 999 by this conversion, not one of its own.
func IndexOfDay(start calendar.Date, dayOfYear int) int {
	return dayOfYear - dayOfYearAt(start)
}

// januaryFirst is 1 January of the year.
func januaryFirst(year int) calendar.Date {
	return calendar.Date{Year: year, Month: time.January, Day: 1}
}

// indexOf is the index of a day-of-year coordinate given as a number of
// days, rounded to the nearest day (halves away from zero). ok is false
// when the number is not finite. first is dayOfYearAt of the drivers.
func indexOf(first int, day float64) (index int, ok bool) {
	if !finite(day) {
		return 0, false
	}
	return int(math.Round(day)) - first, true
}
