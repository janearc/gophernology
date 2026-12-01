package climate

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/janearc/gophernology/calendar"
)

var (
	testdata = os.DirFS("../testdata")
	// The Tidal Basin, at the Jefferson Memorial's steps.
	basin = calendar.Place{Latitude: 38.8814, Longitude: -77.0365, Elevation: 2}
	// Reagan National, as its normals file gives it.
	reagan = Station{ID: "USW00013743", Name: "WASHINGTON REAGAN AP, VA US", Latitude: 38.8483, Longitude: -77.0342, Elevation: 3}
	near   = Limits{Distance: 25_000, ElevationDelta: 100}
)

func day(y int, m time.Month, d int) calendar.Date { return calendar.Date{Year: y, Month: m, Day: d} }

func TestDistanceAgreesWithKnownMeasures(t *testing.T) {
	// Reagan National to the Tidal Basin: 0.0331° of latitude, about 3.7 km.
	if d := reagan.Distance(basin); d < 3600 || d > 3800 {
		t.Fatalf("Reagan to the basin = %.0f m, want about 3,700", d)
	}
	// A quarter of the way round the equator.
	eq := Station{Latitude: 0, Longitude: 0}
	if d := eq.Distance(calendar.Place{Latitude: 0, Longitude: 90}); math.Abs(d-earthRadius*math.Pi/2) > 1e-6 {
		t.Fatalf("a quarter turn = %f m", d)
	}
	if d := reagan.Distance(calendar.Place{Latitude: reagan.Latitude, Longitude: reagan.Longitude}); d != 0 {
		t.Fatalf("a station from itself = %f m", d)
	}
}

func TestNormalsReadReaganNational(t *testing.T) {
	n, err := LoadNormals(testdata, "noaa/normals-*.csv", near)
	if err != nil {
		t.Fatal(err)
	}
	if s := n.Stations(); len(s) != 1 || s[0].ID != "USW00013743" || s[0].Latitude != 38.8483 || s[0].Elevation != 3 {
		t.Fatalf("stations = %+v", s)
	}
	// 2024 is a leap year: 366 values, 29 February read from its own row.
	v, prov, err := n.Daily(context.Background(), basin, day(2024, time.January, 1), day(2024, time.December, 31))
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 366 {
		t.Fatalf("%d days in 2024", len(v))
	}
	// The file's 1 January is 38.5 °F and 29 February 43.0 °F.
	if math.Abs(v[0]-(38.5-32)*5/9) > 1e-9 || math.Abs(v[59]-(43.0-32)*5/9) > 1e-9 {
		t.Fatalf("1 January %.4f °C, 29 February %.4f °C", v[0], v[59])
	}
	if !prov.Typical || prov.Source != NormalsSource || prov.Station != "USW00013743" ||
		!strings.HasPrefix(prov.Version, "sha256:") || prov.ElevationDelta != 1 || prov.Distance < 3600 || prov.Distance > 3800 {
		t.Fatalf("provenance = %+v", prov)
	}
	// 2027 is not: 365 values, and 1 March follows 28 February.
	w, _, err := n.Daily(context.Background(), basin, day(2027, time.February, 28), day(2027, time.March, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(w) != 2 || w[1] != v[60] {
		t.Fatalf("2027 28 Feb to 1 Mar = %v; 1 March in 2024 = %v", w, v[60])
	}
}

func TestNormalsNeverFallBackToADistantStation(t *testing.T) {
	n, err := LoadNormals(testdata, "noaa/normals-*.csv", near)
	if err != nil {
		t.Fatal(err)
	}
	sydney := calendar.Place{Latitude: -33.87, Longitude: 151.21}
	if _, _, err := n.Daily(context.Background(), sydney, day(2027, time.January, 1), day(2027, time.January, 2)); !errors.Is(err, ErrNoClimate) {
		t.Fatalf("Sydney from Reagan National: %v", err)
	}
	// Close by but far above: a ridge 400 m up is not the airport.
	ridge := basin
	ridge.Elevation = 400
	if _, _, err := n.Daily(context.Background(), ridge, day(2027, time.January, 1), day(2027, time.January, 1)); !errors.Is(err, ErrNoClimate) {
		t.Fatalf("a ridge 400 m up: %v", err)
	}
}

func TestNormalsChooseTheNearestStation(t *testing.T) {
	far := normalsFile("USX00000002", 38.95, -77.0342, 3, 50.0, nil)
	close := normalsFile("USX00000001", 38.87, -77.0342, 3, 60.0, nil)
	fsys := fstest.MapFS{"a.csv": {Data: []byte(far)}, "b.csv": {Data: []byte(close)}}
	n, err := LoadNormals(fsys, "*.csv", near)
	if err != nil {
		t.Fatal(err)
	}
	v, prov, err := n.Daily(context.Background(), basin, day(2027, time.June, 1), day(2027, time.June, 1))
	if err != nil {
		t.Fatal(err)
	}
	if prov.Station != "USX00000001" || math.Abs(v[0]-(60.0-32)*5/9) > 1e-9 {
		t.Fatalf("chose %s at %.3f °C", prov.Station, v[0])
	}
}

func TestNormalsRefuseBrokenFiles(t *testing.T) {
	full := normalsFile("USX00000001", 38.87, -77.0342, 3, 60.0, nil)
	if _, err := LoadNormals(fstest.MapFS{"s.csv": {Data: []byte(full)}}, "*.csv", near); err != nil {
		t.Fatalf("the unbroken file does not load, so the cases below prove nothing: %v", err)
	}
	cases := map[string]string{
		"sentinel": normalsFile("USX00000001", 38.87, -77.0342, 3, 60.0, func(m, d int) (string, bool) {
			if m == 6 && d == 1 {
				return "-7777", true
			}
			return "60.0", true
		}),
		"no leap day": normalsFile("USX00000001", 38.87, -77.0342, 3, 60.0, func(m, d int) (string, bool) {
			return "60.0", !(m == 2 && d == 29)
		}),
		"not a number": normalsFile("USX00000001", 38.87, -77.0342, 3, 60.0, func(m, d int) (string, bool) {
			if m == 6 && d == 1 {
				return "warm", true
			}
			return "60.0", true
		}),
		"no column": strings.Replace(full, "DLY-TAVG-NORMAL", "DLY-TMAX-NORMAL", 1),
		"bad date":  strings.Replace(full, `"06-01"`, `"June"`, 1),
		"bad place": strings.Replace(full, `"38.87"`, `"north"`, 1),
		"empty":     "",
		"ragged":    full + "\n\"x\"",
	}
	for name, body := range cases {
		if _, err := LoadNormals(fstest.MapFS{"s.csv": {Data: []byte(body)}}, "*.csv", near); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	if _, err := LoadNormals(fstest.MapFS{}, "*.csv", near); err == nil {
		t.Error("no files: loaded")
	}
	if _, err := LoadNormals(fstest.MapFS{}, "[", near); err == nil {
		t.Error("a bad pattern: loaded")
	}
	if _, err := LoadNormals(fstest.MapFS{"s.csv": {Mode: fs.ModeDir}}, "*.csv", near); err == nil {
		t.Error("an unreadable file: loaded")
	}
}

func TestDailyRefusesBackwardsSpansBadDatesAndCancelledContexts(t *testing.T) {
	n, err := LoadNormals(testdata, "noaa/normals-*.csv", near)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, err := n.Daily(ctx, basin, day(2027, time.March, 2), day(2027, time.March, 1)); err == nil {
		t.Error("a backwards span")
	}
	if _, _, err := n.Daily(ctx, basin, day(2027, time.February, 29), day(2027, time.March, 1)); err == nil {
		t.Error("2027-02-29")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := n.Daily(cancelled, basin, day(2027, time.March, 1), day(2027, time.March, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled context: %v", err)
	}
	r := record(t)
	if _, _, err := r.Daily(cancelled, basin, day(2020, time.March, 1), day(2020, time.March, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("record, a cancelled context: %v", err)
	}
	if _, _, err := r.Daily(ctx, basin, day(2020, time.March, 2), day(2020, time.March, 1)); err == nil {
		t.Error("record, a backwards span")
	}
}

func record(t *testing.T) *Record {
	t.Helper()
	r, err := LoadRecord(testdata, "noaa/ghcnd-USW00013743.csv.gz", reagan, near)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRecordReadsReaganNational(t *testing.T) {
	r := record(t)
	if r.Station().ID != "USW00013743" {
		t.Fatal(r.Station())
	}
	// 1942-01-01: TMAX 117 and TMIN 33 tenths, so a mean of 7.5 °C;
	// 1942-01-02: 150 and 6, so 7.8 °C.
	v, prov, err := r.Daily(context.Background(), basin, day(1942, time.January, 1), day(1942, time.January, 2))
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 || v[0] != 7.5 || v[1] != 7.8 {
		t.Fatalf("1942-01-01 to 02 = %v", v)
	}
	// Every season from 1942 to 2025 is complete, the drivers' whole window
	// from 1 September before.
	for y := 1943; y <= 2025; y++ {
		if _, _, err := r.Daily(context.Background(), basin, day(y-1, time.September, 1), day(y, time.December, 31)); err != nil {
			t.Fatalf("season %d: %v", y, err)
		}
	}
	if prov.Typical || prov.Source != RecordSource || prov.Station != "USW00013743" {
		t.Fatalf("provenance = %+v", prov)
	}
}

func TestRecordRefusesGapsAndFlaggedDays(t *testing.T) {
	r := record(t)
	// TMAX and TMIN begin in 1941; 1936's TAVG is not used.
	_, _, err := r.Daily(context.Background(), basin, day(1936, time.September, 1), day(1936, time.September, 3))
	if !errors.Is(err, ErrNoClimate) || !strings.Contains(err.Error(), "1936-09-01") {
		t.Fatalf("a TAVG-only day: %v", err)
	}
	// Far from the airport, it does not speak.
	if _, _, err := r.Daily(context.Background(), calendar.Place{Latitude: 40.7, Longitude: -74}, day(2020, time.March, 1), day(2020, time.March, 1)); !errors.Is(err, ErrNoClimate) {
		t.Fatalf("New York from Reagan: %v", err)
	}
}

func TestRecordReadsPlainFilesAndRefusesBrokenOnes(t *testing.T) {
	good := strings.Join([]string{
		"USW1,20200301,TAVG,999,,,S,", // never used
		"USW1,20200301,TMAX,150,,,S,",
		"USW1,20200301,TMIN,50,,,S,",
		"USW1,20200302,TMAX,-9999,,,S,", // a sentinel: no mean on 2 March
		"USW1,20200302,TMIN,50,,,S,",
		"USW1,20200303,TMAX,150,,G,S,", // a flagged maximum: no mean on 3 March
		"USW1,20200303,TMIN,50,,,S,",
		"USW1,20200304,TMIN,50,,,S,", // a minimum alone: no mean on 4 March
	}, "\n") + "\n"
	st := Station{ID: "USW1", Latitude: 38.85, Longitude: -77.03}
	r, err := LoadRecord(fstest.MapFS{"r.csv": {Data: []byte(good)}}, "r.csv", st, near)
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := r.Daily(context.Background(), basin, day(2020, time.March, 1), day(2020, time.March, 1))
	if err != nil || len(v) != 1 || v[0] != 10 {
		t.Fatalf("plain file: %v %v", v, err)
	}
	for _, d := range []int{2, 3, 4} {
		if _, _, err := r.Daily(context.Background(), basin, day(2020, time.March, d), day(2020, time.March, d)); !errors.Is(err, ErrNoClimate) {
			t.Fatalf("2020-03-%02d: %v", d, err)
		}
	}
	broken := map[string]string{
		"short line":    "USW1,20200301,TMAX\n",
		"other station": "USW2,20200301,TMAX,100,,,S,\n",
		"bad date":      "USW1,2020031,TMAX,100,,,S,\n",
		"not a date":    "USW1,20200230,TMIN,100,,,S,\n",
		"letters":       "USW1,2020ab01,TMAX,100,,,S,\n",
		"bad value":     "USW1,20200301,TMIN,warm,,,S,\n",
	}
	for name, body := range broken {
		if _, err := LoadRecord(fstest.MapFS{"r.csv": {Data: []byte(body)}}, "r.csv", st, near); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	if _, err := LoadRecord(fstest.MapFS{"r.csv.gz": {Data: []byte("not gzip")}}, "r.csv.gz", st, near); err == nil {
		t.Error("a bad gzip: loaded")
	}
	if _, err := LoadRecord(fstest.MapFS{}, "missing.csv", st, near); err == nil {
		t.Error("a missing file: loaded")
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write([]byte("USW1,20200301,TAVG,100,,,S,\n" + strings.Repeat("x", 70000) + "\n"))
	z.Close()
	if _, err := LoadRecord(fstest.MapFS{"r.csv.gz": {Data: buf.Bytes()}}, "r.csv.gz", st, near); err == nil {
		t.Error("a line too long for the scanner: loaded")
	}
}

func TestUsableRefusesSentinelsAndNonFinite(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -9999, -7777, -6666, -5555, -4444} {
		if Usable(v) {
			t.Errorf("Usable(%v)", v)
		}
	}
	for _, v := range []float64{0, -40, 43.0, -9998} {
		if !Usable(v) {
			t.Errorf("!Usable(%v)", v)
		}
	}
}

// normalsFile writes a station's normals with the same mean every day of a
// leap year. value, when not nil, may replace a day's mean, or drop the
// day by returning false.
func normalsFile(id string, lat, lon, elev, mean float64, value func(month, day int) (string, bool)) string {
	var b strings.Builder
	b.WriteString(`"STATION","DATE","LATITUDE","LONGITUDE","ELEVATION","NAME","month","day","hour","DLY-TAVG-NORMAL"`)
	for d := day(2024, time.January, 1); d.Year == 2024; d = d.AddDays(1) {
		v, keep := fmt.Sprintf("%.1f", mean), true
		if value != nil {
			if s, ok := value(int(d.Month), d.Day); ok {
				v = s
			} else {
				keep = false
			}
		}
		if keep {
			fmt.Fprintf(&b, "\n\"%s\",\"%02d-%02d\",\"%g\",\"%g\",\"%g\",\"TEST\",\"%02d\",\"%02d\",\"99\",\"%s\"",
				id, int(d.Month), d.Day, lat, lon, elev, int(d.Month), d.Day, v)
		}
	}
	return b.String()
}
