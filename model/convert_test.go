package model

import (
	"math"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// TestDayOfYearAt works each start by hand: the day of the year of index 0
// is 1 minus the days from Start to the first 1 January on or after it.
func TestDayOfYearAt(t *testing.T) {
	cases := []struct {
		name  string
		start calendar.Date
		want  int
	}{
		{"1 January is day 1", day(2027, time.January, 1), 1},
		// 31 December is one day before 1 January: 1 - 1
		{"31 December is day 0", day(2026, time.December, 31), 0},
		// 1 September to 1 January: 30 + 31 + 30 + 31 = 122 days
		{"northern season start", day(2026, time.September, 1), -121},
		{"northern start before a leap year",
			day(2027, time.September, 1), -121},
		// 1 March 2027 to 1 January 2028: 31 + 30 + 31 + 30 + 31 + 31 + 30 +
		// 31 + 30 + 31 = 306 days. A leap year's 29 February is before 1
		// March, so 1 March 2028 to 1 January 2029 is 306 days too.
		{"southern season start", day(2027, time.March, 1), -305},
		{"southern start in a leap year", day(2028, time.March, 1), -305},
		// 1 February 2027 to 1 January 2028 is 365 - 31 = 334 days; in 2028
		// it is 366 - 31 = 335
		{"February of a common year", day(2027, time.February, 1), -333},
		{"February of a leap year", day(2028, time.February, 1), -334},
		// 2 January 2027 to 1 January 2028 is 364 days; 2 January 2028 to
		// 1 January 2029 is 365
		{"2 January of a common year", day(2027, time.January, 2), -363},
		{"2 January of a leap year", day(2028, time.January, 2), -364},
	}
	for _, c := range cases {
		if got := dayOfYearAt(c.start); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// TestDayOfYearAtIsJanuaryFirst: for every start across three years, the
// index where the day of the year is 1 is a 1 January, within a year of
// Start. That is the definition, checked with the calendar and not with the
// subtraction dayOfYearAt makes.
func TestDayOfYearAtIsJanuaryFirst(t *testing.T) {
	const days = 1100
	start := day(2026, time.January, 1)
	for i := 0; i < days; i++ {
		s := start.AddDays(i)
		index := 1 - dayOfYearAt(s)
		reference := s.AddDays(index)
		if reference.Month != time.January || reference.Day != 1 {
			t.Fatalf("start %v: index %d is %v, not a 1 January",
				s, index, reference)
		}
		if index < 0 || index > calendar.DaysInYear(s.Year) {
			t.Fatalf("start %v: index %d is not within a year", s, index)
		}
	}
}

// TestIndexOfDay: a whole day-of-year coordinate as an index, the
// conversion fit uses for pyPhenology's day 999. Worked by hand from the
// days between Start and the first 1 January on or after it.
func TestIndexOfDay(t *testing.T) {
	cases := []struct {
		name  string
		start calendar.Date
		day   int
		want  int
	}{
		{"1 January from 1 January", day(2020, time.January, 1), 1, 0},
		// 999 - 1 = 998
		{"day 999 from 1 January", day(2020, time.January, 1), 999, 998},
		// 1 September 2026 is day -121: 1 - (-121) = 122
		{"1 January from 1 September", day(2026, time.September, 1), 1, 122},
		// 999 + 121 = 1120
		{"day 999 from 1 September", day(2026, time.September, 1), 999,
			1120},
		// 1 March 2027 is day -305: 1 + 305 = 306
		{"1 January from 1 March", day(2027, time.March, 1), 1, 306},
		// 31 December 2026 is day 0
		{"day 0 from 1 September", day(2026, time.September, 1), 0, 121},
	}
	for _, c := range cases {
		if got := IndexOfDay(c.start, c.day); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// TestIndexOf: the day of the year as a number, rounded to the nearest
// day with halves away from zero, then moved to an index.
func TestIndexOf(t *testing.T) {
	cases := []struct {
		name  string
		first int
		day   float64
		want  int
	}{
		// 93 - (-121) = 214
		{"whole day", -121, 93, 214},
		{"rounds down", 1, 2.4, 1},
		{"half rounds up", 1, 2.5, 2},
		{"negative half rounds away from zero", 1, -2.5, -4},
		{"before the series", 1, -10, -11},
	}
	for _, c := range cases {
		got, ok := indexOf(c.first, c.day)
		if !ok || got != c.want {
			t.Errorf("%s: got %d, %v; want %d", c.name, got, ok, c.want)
		}
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, ok := indexOf(1, bad); ok {
			t.Errorf("indexOf(1, %v) was ok", bad)
		}
	}
}

// TestDriversContains: an index is an event of the season only from 0 to
// one before the length of the drivers. Broken as a closed interval, the
// index one past the last day would be taken.
func TestDriversContains(t *testing.T) {
	d := Drivers{Start: day(2027, time.January, 1),
		Temperature: repeat(10, 3)}
	for index, want := range map[int]bool{
		-1: false, 0: true, 2: true, 3: false, 400: false} {
		if got := d.Contains(index); got != want {
			t.Errorf("Contains(%d) = %v, want %v", index, got, want)
		}
	}
}

// TestDayLengthOfADate: the date's own day of the year is used, so 1
// January is day 1 and 29 February of a leap year is day 60.
func TestDayLengthOfADate(t *testing.T) {
	const latitude = 45.0
	if got := DayLength(day(2028, time.February, 29), latitude); got !=
		DayLength(day(2027, time.March, 1), latitude) {
		// day 60 in both years: 29 February 2028 and 1 March 2027
		t.Errorf("29 February 2028 and 1 March 2027 are both day 60: got %v",
			got)
	}
	if got := DayLength(day(2027, time.June, 21), 0); math.Abs(got-12) > 1e-9 {
		t.Errorf("equator: got %v, want 12", got)
	}
	if got := DayLength(day(2027, time.June, 21), latitude); got < 15 {
		t.Errorf("June solstice at 45 degrees north: got %v, want over 15", got)
	}
}
