package pyphen

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// data is the pyPhenology datasets carried in the module.
const data = "../../../testdata/pyphenology"

// day is a calendar date.
func day(year int, month time.Month, dayOfMonth int) calendar.Date {
	return calendar.Date{Year: year, Month: month, Day: dayOfMonth}
}

// lastDay is the date of the last day of a series.
func lastDay(s Series) calendar.Date {
	return s.Drivers.Start.AddDays(len(s.Drivers.Temperature) - 1)
}

// TestVacciniumCounts: the counts are those of the files, read with awk:
// 96 observations, 48 of phenophase 371 and 48 of 501, in 12 site-years
// of one site, 1990 to 2001.
func TestVacciniumCounts(t *testing.T) {
	all, err := Load(data, "vaccinium", AllPhenophases)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Observations) != 96 || all.Dropped != 0 {
		t.Errorf("all: %d observations, %d dropped",
			len(all.Observations), all.Dropped)
	}
	if len(all.Series) != 12 {
		t.Errorf("all: %d site-years, want 12", len(all.Series))
	}
	for phenophase, want := range map[int]int{
		Budburst: 48, Flowers: 48, ColouredLeaves: 0,
	} {
		got, err := Load(data, "vaccinium", phenophase)
		if err != nil || len(got.Observations) != want {
			t.Errorf("phenophase %d: %d observations, %v; want %d",
				phenophase, len(got.Observations), err, want)
		}
	}
}

// TestVacciniumFirstRows: the first rows of the files, by hand. The first
// temperature row is site 1, 1990, day -65, 13.1 degrees, day length 10.24;
// the next is day -64, 13.26 and 10.2. Day -65 of 1990 is 66 days before 1
// January 1990: 27 October 1989. Day 297 of 1990 is 24 October: 273 days to
// 30 September, 24 more. The first observation is site 1, 1991, day 100,
// phenophase 371, which is index 100 - (-65) = 165.
func TestVacciniumFirstRows(t *testing.T) {
	set, err := Load(data, "vaccinium", AllPhenophases)
	if err != nil {
		t.Fatal(err)
	}
	s := set.Series[SiteYear{"1", 1990}]
	d := s.Drivers
	if s.FirstDay != -65 || len(d.Temperature) != 363 {
		t.Fatalf("first day %d, %d days; want -65 and 363",
			s.FirstDay, len(d.Temperature))
	}
	if d.Temperature[0] != 13.1 || d.Temperature[1] != 13.26 {
		t.Errorf("temperatures: %v %v", d.Temperature[0], d.Temperature[1])
	}
	if d.DayLength[0] != 10.24 || d.DayLength[1] != 10.2 {
		t.Errorf("day lengths: %v %v", d.DayLength[0], d.DayLength[1])
	}
	if d.Latitude != 42.5429 {
		t.Errorf("latitude: %v", d.Latitude)
	}
	if d.Start != day(1989, time.October, 27) {
		t.Errorf("start: got %v, want 1989-10-27", d.Start)
	}
	if got := lastDay(s); got != day(1990, time.October, 24) {
		t.Errorf("last day: got %v, want 1990-10-24", got)
	}
	first := set.Observations[0]
	want := Observation{"vaccinium corymbosum", "1", 1991, 100, Budburst}
	if first != want {
		t.Errorf("first observation: %+v", first)
	}
	if got := set.ObservedIndex(first); got != 165 {
		t.Errorf("observed index: got %d, want 165", got)
	}
}

// TestAspen: 520 observations (289 of 371, 109 of 498, 122 of 501) in 232
// site-years of 431 days, day -65 to day 365 even in leap years: 2008 ends
// on 30 December, the 365th day. The first temperature row is site 1524,
// 2007, day -65, 4.32 degrees, day length 10.06, latitude 45.339485.
func TestAspen(t *testing.T) {
	set, err := Load(data, "aspen", AllPhenophases)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Observations)+set.Dropped != 520 || len(set.Series) != 232 {
		t.Errorf("%d observations and %d dropped of 520; %d site-years of 232",
			len(set.Observations), set.Dropped, len(set.Series))
	}
	leaves, _ := Load(data, "aspen", Budburst)
	if len(leaves.Observations)+leaves.Dropped != 289 {
		t.Errorf("budburst: %d", len(leaves.Observations)+leaves.Dropped)
	}
	s := set.Series[SiteYear{"1524", 2007}]
	d := s.Drivers
	if s.FirstDay != -65 || len(d.Temperature) != 431 {
		t.Errorf("first day %d, %d days", s.FirstDay, len(d.Temperature))
	}
	if d.Temperature[0] != 4.32 || d.DayLength[0] != 10.06 ||
		d.Latitude != 45.339485 {
		t.Errorf("first row: %v, %v, %v", d.Temperature[0], d.DayLength[0],
			d.Latitude)
	}
	if got := lastDay(s); got != day(2007, time.December, 31) {
		t.Errorf("2007 ends on %v, want 2007-12-31", got)
	}
	checkLeapYear(t, set)
}

// checkLeapYear finds a site-year of 2008, a leap year, and checks that it
// ends on 30 December.
func checkLeapYear(t *testing.T, set Dataset) {
	t.Helper()
	for key, series := range set.Series {
		if key.Year == 2008 {
			if got := lastDay(series); got != day(2008, time.December, 30) {
				t.Errorf("%v ends on %v, want 2008-12-30", key, got)
			}
			return
		}
	}
	t.Error("no site-year of 2008")
}

const (
	// obsHeader and tempHeader are the columns pyPhenology's files have.
	obsHeader  = "species,site_id,year,doy,phenophase\n"
	tempHeader = "site_id,temperature,year,doy,latitude,longitude,daylength\n"
	// goodObs is one observation, site 1, 2020, day 50.
	goodObs = obsHeader + "x,1,2020,50,371\n"
	// day0, day1 and day2 are days 0, 1 and 2 of 2020 at site 1, 40
	// degrees north, from 1.5 degrees to 3.5.
	day0 = "1,1.5,2020,0,40,-70,9\n"
	day1 = "1,2.5,2020,1,40,-70,9.1\n"
	day2 = "1,3.5,2020,2,40,-70,9.2\n"
	// goodTemp is those three days in order.
	goodTemp = tempHeader + day0 + day1 + day2
)

// put writes a file into a directory, or stops the test.
func put(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeSet writes a vaccinium observations file and temperature file into
// a new directory and returns it.
func writeSet(t *testing.T, observations, temperature string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "vaccinium_obs.csv", observations)
	put(t, dir, "vaccinium_temperature.csv", temperature)
	return dir
}

// TestSmallSet: day 0 of 2020 is 31 December 2019; rows in any order are
// put in order of day.
func TestSmallSet(t *testing.T) {
	for name, temperature := range map[string]string{
		"in order": goodTemp,
		"shuffled": tempHeader + day2 + day0 + day1,
	} {
		dir := writeSet(t, goodObs, temperature)
		set, err := Load(dir, "vaccinium", AllPhenophases)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		s := set.Series[SiteYear{"1", 2020}]
		d := s.Drivers
		if s.FirstDay != 0 || d.Start != day(2019, time.December, 31) {
			t.Errorf("%s: first day %d, start %v", name, s.FirstDay, d.Start)
		}
		if d.Temperature[0] != 1.5 || d.Temperature[2] != 3.5 ||
			d.DayLength[1] != 9.1 {
			t.Errorf("%s: got %+v", name, d)
		}
		if got := set.ObservedIndex(set.Observations[0]); got != 50 {
			t.Errorf("%s: observed index %d, want 50", name, got)
		}
	}
}

// TestDroppedObservations: an observation whose site-year has no
// temperatures is dropped and counted.
func TestDroppedObservations(t *testing.T) {
	obs := goodObs + "x,1,2021,50,371\n"
	dir := writeSet(t, obs, goodTemp)
	set, err := Load(dir, "vaccinium", AllPhenophases)
	if err != nil || len(set.Observations) != 1 || set.Dropped != 1 {
		t.Errorf("got %d observations, %d dropped, %v",
			len(set.Observations), set.Dropped, err)
	}
}

// TestRefusals: each of these is refused with ErrDataset.
func TestRefusals(t *testing.T) {
	cases := map[string][2]string{
		"no column in observations": {
			"species,site_id,year,doy\nx,1,2020,50\n", goodTemp},
		"no column in temperatures": {
			goodObs, "site_id,year,doy\n1,2020,0\n"},
		"observation year": {
			obsHeader + "x,1,abc,50,371\n", goodTemp},
		"temperature year": {
			goodObs, tempHeader + "1,1.5,abc,0,40,-70,9\n"},
		"temperature value": {
			goodObs, tempHeader + "1,hot,2020,0,40,-70,9\n"},
		"day length value": {
			goodObs, tempHeader + "1,1.5,2020,0,40,-70,long\n"},
		"empty observations": {"", goodTemp},
		"ragged rows": {
			goodObs, tempHeader + "1,1.5,2020,0,40,-70,9,extra\n"},
		"starts after 1 January": {
			goodObs, tempHeader + "1,1.5,2020,5,40,-70,9\n"},
		"missing day": {
			goodObs, tempHeader + day0 + day2},
		"two latitudes": {
			goodObs, tempHeader + day0 + "1,2.5,2020,1,41,-70,9\n"},
	}
	for name, c := range cases {
		dir := writeSet(t, c[0], c[1])
		if _, err := Load(dir, "vaccinium", AllPhenophases); !isDataset(err) {
			t.Errorf("%s: got %v, want ErrDataset", name, err)
		}
	}
}

// isDataset reports whether the error wraps ErrDataset.
func isDataset(err error) bool { return errors.Is(err, ErrDataset) }

// TestRefusedFiles: an unknown dataset name, a directory with no files,
// a .gz file that is not gzip, and an observations file with no
// temperature file beside it.
func TestRefusedFiles(t *testing.T) {
	if _, err := Load(data, "nope", AllPhenophases); !isDataset(err) {
		t.Errorf("unknown dataset: %v", err)
	}
	if _, err := Load(t.TempDir(), "aspen", AllPhenophases); !isDataset(err) {
		t.Errorf("no files: %v", err)
	}
	dir := t.TempDir()
	put(t, dir, "aspen_obs.csv", goodObs)
	put(t, dir, "aspen_temperature.csv.gz", "plain text, not gzip")
	if _, err := Load(dir, "aspen", AllPhenophases); !isDataset(err) {
		t.Errorf("not gzip: %v", err)
	}
	only := t.TempDir()
	put(t, only, "vaccinium_obs.csv", goodObs)
	if _, err := Load(only, "vaccinium", AllPhenophases); !isDataset(err) {
		t.Errorf("no temperature file: %v", err)
	}
}
