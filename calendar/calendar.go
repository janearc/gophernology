// Package calendar holds the two things every part of gophernology
// agrees on: a calendar date with no time of day, and a place on the
// ground.
package calendar

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Date is a calendar date at a place, with no time of day and no zone.
// A plant has no time zone and no daylight saving, and a date carried as
// an instant can shift a day when it crosses a zone, so this is not a
// time.Time.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// New returns the date, or an error naming it when it is not on the
// calendar.
func New(year int, month time.Month, day int) (Date, error) {
	d := Date{Year: year, Month: month, Day: day}
	if !d.Valid() {
		return Date{}, fmt.Errorf(
			"calendar: %04d-%02d-%02d is not a calendar date",
			year, int(month), day,
		)
	}
	return d, nil
}

// Valid reports whether the date is on the calendar: 2027-02-29 is not.
func (d Date) Valid() bool {
	if d.Month < time.January || d.Month > time.December || d.Day < 1 {
		return false
	}
	return d.Day <= DaysIn(d.Year, d.Month)
}

// String is the date as YYYY-MM-DD.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Leap reports whether the year has a 29 February.
func Leap(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

// DaysIn is the number of days in the month of the year.
func DaysIn(year int, month time.Month) int {
	switch month {
	case time.February:
		if Leap(year) {
			return 29
		}
		return 28
	case time.April, time.June, time.September, time.November:
		return 30
	default:
		return 31
	}
}

// DaysInYear is 365, or 366 in a leap year.
func DaysInYear(year int) int {
	if Leap(year) {
		return 366
	}
	return 365
}

// DayOfYear is 1 on 1 January, and 365 or 366 on 31 December.
func (d Date) DayOfYear() int {
	first := Date{Year: d.Year, Month: time.January, Day: 1}
	return d.serial() - first.serial() + 1
}

// AddDays moves the date n days, across month and year ends.
func (d Date) AddDays(n int) Date {
	return fromSerial(d.serial() + n)
}

// SubDays is the number of days from e to d: d.SubDays(d.AddDays(-3)) is 3.
func (d Date) SubDays(e Date) int {
	return d.serial() - e.serial()
}

// Compare is -1 when d is before e, 0 when they are the same day, and 1
// when d is after e.
func (d Date) Compare(e Date) int {
	switch s, t := d.serial(), e.serial(); {
	case s < t:
		return -1
	case s > t:
		return 1
	default:
		return 0
	}
}

// Before reports whether d is earlier than e.
func (d Date) Before(e Date) bool { return d.Compare(e) < 0 }

// After reports whether d is later than e.
func (d Date) After(e Date) bool { return d.Compare(e) > 0 }

// serial counts days from 1970-01-01 in the proleptic Gregorian calendar
// (Howard Hinnant's days_from_civil).
func (d Date) serial() int {
	y, m := d.Year, int(d.Month)
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d.Day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// fromSerial is serial's inverse (Howard Hinnant's civil_from_days).
func fromSerial(z int) Date {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	day := doy - (153*mp+2)/5 + 1
	month := mp + 3
	if month > 12 {
		month -= 12
	}
	year := yoe + era*400
	if month <= 2 {
		year++
	}
	return Date{Year: year, Month: time.Month(month), Day: day}
}

// floorDiv divides a by b, rounding toward negative infinity.
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// Place is where a plant grows.
type Place struct {
	Latitude  float64 // degrees north; above 0 is north, below 0 is south
	Longitude float64 // degrees east, -180 to 180
	Elevation float64 // metres above sea level
}

// ErrInvalidPlace is the error Validate wraps.
var ErrInvalidPlace = errors.New(
	"calendar: not a place gophernology answers for",
)

// Validate refuses a latitude of exactly 0 (phenology on the equator is
// out of scope), coordinates out of range, and values that are not
// finite.
func (p Place) Validate() error {
	values := map[string]float64{
		"latitude":  p.Latitude,
		"longitude": p.Longitude,
		"elevation": p.Elevation,
	}
	for name, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf(
				"%w: %s is %v", ErrInvalidPlace, name, v,
			)
		}
	}
	switch {
	case p.Latitude == 0:
		return fmt.Errorf(
			"%w: latitude 0 is on the equator, which has no season",
			ErrInvalidPlace,
		)
	case p.Latitude < -90 || p.Latitude > 90:
		return fmt.Errorf(
			"%w: latitude %g is beyond a pole",
			ErrInvalidPlace, p.Latitude,
		)
	case p.Longitude < -180 || p.Longitude > 180:
		return fmt.Errorf(
			"%w: longitude %g is outside -180 to 180",
			ErrInvalidPlace, p.Longitude,
		)
	}
	return nil
}

// North reports whether the place is in the Northern Hemisphere.
func (p Place) North() bool { return p.Latitude > 0 }
