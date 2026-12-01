package calendar

import (
	"errors"
	"math"
	"testing"
	"time"
)

func date(y int, m time.Month, d int) Date { return Date{Year: y, Month: m, Day: d} }

func TestValidKnowsTheCalendar(t *testing.T) {
	cases := []struct {
		d    Date
		want bool
	}{
		{date(2024, time.February, 29), true},
		{date(2027, time.February, 29), false},
		{date(1900, time.February, 29), false},
		{date(2000, time.February, 29), true},
		{date(2027, time.April, 31), false},
		{date(2027, time.December, 31), true},
		{date(2027, 13, 1), false},
		{date(2027, time.January, 0), false},
	}
	for _, c := range cases {
		if got := c.d.Valid(); got != c.want {
			t.Errorf("%v.Valid() = %v, want %v", c.d, got, c.want)
		}
	}
}

func TestNewRefusesWhatIsNotADate(t *testing.T) {
	if _, err := New(2027, time.February, 29); err == nil {
		t.Fatal("New(2027-02-29) gave no error")
	}
	if d, err := New(2024, time.February, 29); err != nil || d != date(2024, time.February, 29) {
		t.Fatalf("New(2024-02-29) = %v, %v", d, err)
	}
}

func TestDayOfYearCountsLeapDays(t *testing.T) {
	cases := []struct {
		d    Date
		want int
	}{
		{date(2023, time.January, 1), 1},
		{date(2023, time.March, 23), 82},
		{date(2024, time.March, 17), 77},
		{date(2023, time.December, 31), 365},
		{date(2024, time.December, 31), 366},
	}
	for _, c := range cases {
		if got := c.d.DayOfYear(); got != c.want {
			t.Errorf("%v.DayOfYear() = %d, want %d", c.d, got, c.want)
		}
	}
}

func TestAddDaysCrossesMonthsYearsAndLeapDays(t *testing.T) {
	cases := []struct {
		from Date
		n    int
		want Date
	}{
		{date(2024, time.February, 28), 1, date(2024, time.February, 29)},
		{date(2023, time.February, 28), 1, date(2023, time.March, 1)},
		{date(2026, time.December, 31), 1, date(2027, time.January, 1)},
		{date(2027, time.January, 1), -1, date(2026, time.December, 31)},
		{date(2026, time.September, 1), 365, date(2027, time.September, 1)},
		{date(1600, time.March, 1), -1, date(1600, time.February, 29)},
		{date(-1, time.December, 31), 1, date(0, time.January, 1)},
	}
	for _, c := range cases {
		if got := c.from.AddDays(c.n); got != c.want {
			t.Errorf("%v.AddDays(%d) = %v, want %v", c.from, c.n, got, c.want)
		}
	}
}

func TestSubDaysUndoesAddDays(t *testing.T) {
	start := date(1899, time.January, 1)
	for n := -800; n <= 800000; n += 997 {
		d := start.AddDays(n)
		if !d.Valid() {
			t.Fatalf("%v.AddDays(%d) = %v, not a date", start, n, d)
		}
		if got := d.SubDays(start); got != n {
			t.Fatalf("%v.SubDays(%v) = %d, want %d", d, start, got, n)
		}
	}
}

func TestSerialAgreesWithTimeForEveryDayOfFourCenturies(t *testing.T) {
	at := time.Date(1800, time.January, 1, 12, 0, 0, 0, time.UTC)
	d := date(1800, time.January, 1)
	for range 146097 {
		want := date(at.Year(), at.Month(), at.Day())
		if d != want {
			t.Fatalf("walking by AddDays reached %v, time reached %v", d, want)
		}
		if d.DayOfYear() != at.YearDay() {
			t.Fatalf("%v.DayOfYear() = %d, time says %d", d, d.DayOfYear(), at.YearDay())
		}
		d, at = d.AddDays(1), at.AddDate(0, 0, 1)
	}
}

func TestCompareBeforeAfter(t *testing.T) {
	a, b := date(2026, time.December, 31), date(2027, time.January, 1)
	if a.Compare(b) != -1 || b.Compare(a) != 1 || a.Compare(a) != 0 {
		t.Fatalf("Compare: %d %d %d", a.Compare(b), b.Compare(a), a.Compare(a))
	}
	if !a.Before(b) || a.After(b) || !b.After(a) || a.Before(a) || a.After(a) {
		t.Fatal("Before and After disagree with the calendar")
	}
}

func TestDaysInYear(t *testing.T) {
	if DaysInYear(2024) != 366 || DaysInYear(2027) != 365 || DaysInYear(2100) != 365 || DaysInYear(2000) != 366 {
		t.Fatal("DaysInYear miscounts a leap year")
	}
}

func TestStringPadsTheDate(t *testing.T) {
	if got := date(2027, time.April, 4).String(); got != "2027-04-04" {
		t.Fatalf("String() = %q", got)
	}
}

func TestValidateRefusesTheEquatorPolesAndNonsense(t *testing.T) {
	bad := []Place{
		{Latitude: 0, Longitude: -77},
		{Latitude: 91, Longitude: 0},
		{Latitude: -91, Longitude: 0},
		{Latitude: 38, Longitude: 181},
		{Latitude: 38, Longitude: -181},
		{Latitude: math.NaN(), Longitude: 0},
		{Latitude: 38, Longitude: math.Inf(1)},
		{Latitude: 38, Longitude: -77, Elevation: math.NaN()},
	}
	for _, p := range bad {
		if err := p.Validate(); !errors.Is(err, ErrInvalidPlace) {
			t.Errorf("%+v.Validate() = %v, want ErrInvalidPlace", p, err)
		}
	}
	good := []Place{
		{Latitude: 38.8483, Longitude: -77.0342, Elevation: 3},
		{Latitude: -33.87, Longitude: 151.21},
		{Latitude: 90, Longitude: 180},
		{Latitude: -90, Longitude: -180},
	}
	for _, p := range good {
		if err := p.Validate(); err != nil {
			t.Errorf("%+v.Validate() = %v", p, err)
		}
	}
}

func TestNorthIsTheSignOfLatitude(t *testing.T) {
	if !(Place{Latitude: 1}).North() || (Place{Latitude: -1}).North() {
		t.Fatal("North() misreads the hemisphere")
	}
}
