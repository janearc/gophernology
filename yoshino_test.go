package gophernology

import (
	"bufio"
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/janearc/gophernology/fit"
	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// Target B: Yoshino cherry peak bloom at the Tidal Basin.
//
// Unichill is fitted to the National Park Service's peak bloom dates (70%
// of the Yoshino blossoms open) against daily mean temperature at Reagan
// National, (TMAX + TMIN) / 2, for the seasons 1942 to 2007, and scored on
// 2008 to 2024, which the fit never sees. The catalogue's entry for the
// Yoshino's peak bloom is the parameters this fit finds; the test fails if
// the two part.

const (
	yoshino      = "Prunus × yedoensis"
	trainFirst   = 1942
	trainLast    = 2007
	heldOutFirst = 2008
	heldOutLast  = 2024
	yoshinoSeed  = 20261201
)

// peakBloom reads the Park Service's series: year and day of year.
func peakBloom(t *testing.T) map[int]Date {
	t.Helper()
	f, err := os.Open("testdata/nps/peak-bloom-1921-2024.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[int]Date{}
	scan := bufio.NewScanner(f)
	header := false
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "Year,") {
			header = true
			continue
		}
		if !header {
			continue
		}
		field := strings.Split(line, ",")
		year, err1 := strconv.Atoi(field[0])
		doy, err2 := strconv.Atoi(field[1])
		if err1 != nil || err2 != nil {
			t.Fatalf("peak bloom line %q", line)
		}
		out[year] = Date{Year: year, Month: time.January, Day: 1}.AddDays(doy - 1)
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// yoshinoSeasons builds the observations and drivers for the years given.
func yoshinoSeasons(t *testing.T, first, last int) ([]fit.Observation, map[fit.SiteSeason]model.Drivers) {
	t.Helper()
	bloom := peakBloom(t)
	rec := record(t)
	var obs []fit.Observation
	drivers := map[fit.SiteSeason]model.Drivers{}
	for y := first; y <= last; y++ {
		day, ok := bloom[y]
		if !ok {
			t.Fatalf("no peak bloom for %d", y)
		}
		from, to := season.DriverWindow(basin, y)
		temps, _, err := rec.Daily(context.Background(), basin, from, to)
		if err != nil {
			t.Fatalf("season %d: %v", y, err)
		}
		d := model.Drivers{Start: from, Temperature: temps, DayLength: make([]float64, len(temps)), Latitude: basin.Latitude}
		for i := range temps {
			d.DayLength[i] = model.DayLength(from.AddDays(i), basin.Latitude)
		}
		key := fit.SiteSeason{Site: "tidal-basin", Season: y}
		drivers[key] = d
		obs = append(obs, fit.Observation{Species: yoshino, Site: key.Site, Season: y, Event: season.PeakBloom, Day: day})
	}
	return obs, drivers
}

// rmse is the error in days of a model over observations; a season it
// never crosses in counts as the whole season, so it cannot hide.
func rmse(t *testing.T, m model.Model, obs []fit.Observation, drivers map[fit.SiteSeason]model.Drivers) (float64, int) {
	t.Helper()
	var sum float64
	missed := 0
	for _, o := range obs {
		d := drivers[fit.SiteSeason{Site: o.Site, Season: o.Season}]
		day, ok := m.Predict(d)
		off := float64(len(d.Temperature))
		if ok {
			off = float64(d.Start.AddDays(day).SubDays(o.Day))
		} else {
			missed++
		}
		sum += off * off
	}
	return math.Sqrt(sum / float64(len(obs))), missed
}

// TestYoshinoAnswers is Target B's answers, from the catalogue: a season
// with a peak bloom and its provenance; on the peak day, in bloom with
// both ends of the bloom unknown for no_model and the foliage unknown; on
// any other day, the bloom unknown, because a peak alone cannot say when
// flowering began or ended.
func TestYoshinoAnswers(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		climate Climate
		year    int
	}{
		{"2015, as it was", record(t), 2015},
		{"a typical year", normals(t), 2027},
	} {
		s, err := SeasonOf(ctx, yoshino, basin, c.year, WithClimate(c.climate))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		peak, ok := s.Events[season.PeakBloom]
		if !ok || peak.By != "Unichill" || peak.Day.Year != c.year || peak.Day.Month < time.March || peak.Day.Month > time.April {
			t.Fatalf("%s: peak bloom %+v %v", c.name, peak, ok)
		}
		if s.Provenance.Station != "USW00013743" || len(s.Cites) < 3 {
			t.Fatalf("%s: provenance %+v, cites %v", c.name, s.Provenance, s.Cites)
		}
		for _, e := range []season.Event{season.BudBreak, season.FirstLeaf, season.FullLeaf, season.Colour, season.LeafFall, season.Bare, season.FirstBloom, season.EndBloom} {
			if s.Unknown[e] != season.NoModel {
				t.Errorf("%s: %s is %q, want no_model", c.name, e, s.Unknown[e])
			}
		}
		on, err := What(ctx, yoshino, basin, peak.Day, WithClimate(c.climate))
		if err != nil {
			t.Fatal(err)
		}
		if on.Flowering.Status != season.InBloom || on.Flowering.From.Known || on.Flowering.From.Reason != season.NoModel ||
			on.Flowering.To.Known || on.Flowering.To.Reason != season.NoModel || on.Foliage.Stage != season.LeafStageUnknown {
			t.Errorf("%s: on the peak, %+v and %+v", c.name, on.Flowering, on.Foliage)
		}
		before, err := What(ctx, yoshino, basin, peak.Day.AddDays(-1), WithClimate(c.climate))
		if err != nil {
			t.Fatal(err)
		}
		if before.Flowering.Status != season.BloomUnknown {
			t.Errorf("%s: the day before the peak, %+v", c.name, before.Flowering)
		}
	}
	// 2015's peak bloom was 10 April (day 100); the fit never saw it.
	s, err := SeasonOf(ctx, yoshino, basin, 2015, WithClimate(record(t)))
	if err != nil {
		t.Fatal(err)
	}
	if off := s.Events[season.PeakBloom].Day.SubDays(peakBloom(t)[2015]); off < -7 || off > 7 {
		t.Errorf("2015: predicted %v, observed %v", s.Events[season.PeakBloom].Day, peakBloom(t)[2015])
	}
	// Away from the basin the fit does not hold.
	sydney := Place{Latitude: -33.87, Longitude: 151.21}
	far, err := SeasonOf(ctx, yoshino, sydney, 2027, WithClimate(normals(t)))
	if err == nil && far.Unknown[season.PeakBloom] != season.OutOfRange {
		t.Errorf("Sydney: %+v", far)
	}
}

func TestYoshinoPeakBloomFit(t *testing.T) {
	if testing.Short() {
		t.Skip("the Yoshino fit takes about four minutes; run without -short")
	}
	train, trainDrivers := yoshinoSeasons(t, trainFirst, trainLast)
	held, heldDrivers := yoshinoSeasons(t, heldOutFirst, heldOutLast)

	defaults, err := model.DefaultParameters("Unichill")
	if err != nil {
		t.Fatal(err)
	}
	start := map[string]float64{}
	for _, p := range defaults {
		start[p.Name] = p.Value
	}
	m, err := model.New("Unichill", start)
	if err != nil {
		t.Fatal(err)
	}
	opts := fit.DefaultFitOptions()
	opts.Seed = yoshinoSeed
	opts.Workers = 4
	fitted, report, err := fit.Fit(context.Background(), m, train, trainDrivers, opts)
	if err != nil {
		t.Fatal(err)
	}

	trainError, trainMissed := rmse(t, fitted, train, trainDrivers)
	heldError, heldMissed := rmse(t, fitted, held, heldDrivers)

	// The baseline a model must beat: guess the training years' mean day
	// of the year for every held-out year.
	var mean float64
	for _, o := range train {
		mean += float64(o.Day.DayOfYear())
	}
	mean /= float64(len(train))
	var base float64
	for _, o := range held {
		off := float64(o.Day.DayOfYear()) - mean
		base += off * off
	}
	base = math.Sqrt(base / float64(len(held)))

	params := map[string]float64{}
	for _, p := range fitted.Parameters() {
		params[p.Name] = p.Value
	}
	t.Logf("fit: loss %.3f days over %d seasons, %d iterations, %d evaluations, converged %v",
		report.Loss, len(train), report.Iterations, report.Evaluations, report.Converged)
	t.Logf("training RMSE %.3f days (%d missed); held-out %d-%d RMSE %.3f days (%d missed); guessing the mean %.3f days",
		trainError, trainMissed, heldOutFirst, heldOutLast, heldError, heldMissed, base)
	t.Logf("parameters: %v", params)

	if trainMissed+heldMissed > 0 {
		t.Errorf("%d seasons with no predicted bloom", trainMissed+heldMissed)
	}
	if heldError >= base {
		t.Errorf("held-out RMSE %.3f is no better than guessing the mean, %.3f", heldError, base)
	}

	// The catalogue carries exactly this fit.
	entry, ok := catalogue[yoshino].Events[season.PeakBloom]
	if !ok {
		t.Fatalf("the catalogue has no Yoshino peak bloom; the fit found %v", params)
	}
	if entry.Model != "Unichill" || len(entry.Parameters) != len(params) {
		t.Fatalf("catalogue %s %v, fit Unichill %v", entry.Model, entry.Parameters, params)
	}
	for k, v := range params {
		if math.Abs(entry.Parameters[k]-v) > 1e-9*math.Max(1, math.Abs(v)) {
			t.Errorf("catalogue %s = %v, the fit found %v", k, entry.Parameters[k], v)
		}
	}
}
