package fit

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/internal/pyphen"
	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// testWorkers is the most goroutines a test predicts with: the machine is
// shared with a training run.
const testWorkers = 4

// dataDir is pyPhenology's datasets, copied into the module.
const dataDir = "../testdata/pyphenology"

// seasonDays is the length of every synthetic season, from 1 January.
const seasonDays = 365

// errRefused is what a refusing test model's WithParameters says.
var errRefused = errors.New("test model refuses every parameter list")

// januaryFirst is 1 January of the year.
func januaryFirst(year int) calendar.Date {
	return calendar.Date{Year: year, Month: time.January, Day: 1}
}

// shiftModel is a model made for tests. It predicts the day round(p) plus
// the drivers' latitude, read as a whole number of days, so each site can
// sit a known number of days from the others. Above limit it never
// crosses. When refuse is set it refuses every WithParameters.
type shiftModel struct {
	parameters []model.Parameter
	limit      float64
	refuse     bool
}

// shiftMax is the top of a shift model's range for p.
const shiftMax = 100

// newShift is a shift model at p, searchable from 0 to shiftMax.
func newShift(p, limit float64) shiftModel {
	return shiftModel{parameters: []model.Parameter{
		{Name: "p", Value: p, Min: 0, Max: shiftMax}}, limit: limit}
}

// Name is "Shift".
func (s shiftModel) Name() string { return "Shift" }

// Parameters is a copy of the parameter list.
func (s shiftModel) Parameters() []model.Parameter {
	return slices.Clone(s.parameters)
}

// WithParameters takes the list as given, or refuses it when told to.
func (s shiftModel) WithParameters(p []model.Parameter) (model.Model, error) {
	if s.refuse {
		return nil, errRefused
	}
	return shiftModel{parameters: slices.Clone(p), limit: s.limit}, nil
}

// Predict is round(p) plus the latitude, or no crossing above the limit.
func (s shiftModel) Predict(d model.Drivers) (int, bool) {
	p := s.parameters[0].Value
	if p > s.limit {
		return 0, false
	}
	return int(math.Round(p)) + int(d.Latitude), true
}

// shiftData is sites seasons of drivers from 1 January 2020, site i at
// latitude i, and an observation for each on day p + i.
func shiftData(sites int, p int) ([]Observation,
	map[SiteSeason]model.Drivers) {
	drivers := map[SiteSeason]model.Drivers{}
	var obs []Observation
	for i := range sites {
		key := SiteSeason{Site: fmt.Sprint("site", i), Season: 2020}
		start := januaryFirst(2020)
		drivers[key] = model.Drivers{Start: start,
			Temperature: make([]float64, seasonDays), Latitude: float64(i)}
		obs = append(obs, Observation{Species: "test", Site: key.Site,
			Season: 2020, Event: season.FirstBloom,
			Day: start.AddDays(p + i)})
	}
	return obs, drivers
}

// Synthetic weather: a ramp from coldest to warmest over the season, a
// whole-season offset for warm and cold years, and daily noise.
const (
	// rampLow is the temperature on 1 January, °C.
	rampLow = -10.0
	// rampSlope is the warming per day, °C.
	rampSlope = 0.15
	// yearSpread is the standard deviation of a season's offset, °C.
	yearSpread = 3.0
	// dailySpread is the standard deviation of a day's noise, °C.
	dailySpread = 2.0
)

// weather is one synthetic season from 1 January of the year.
func weather(random *rand.Rand, year int) model.Drivers {
	offset := random.NormFloat64() * yearSpread
	d := model.Drivers{Start: januaryFirst(year), Latitude: 40,
		Temperature: make([]float64, seasonDays),
		DayLength:   make([]float64, seasonDays)}
	for i := range d.Temperature {
		d.Temperature[i] = rampLow + rampSlope*float64(i) + offset +
			random.NormFloat64()*dailySpread
	}
	return d
}

// synthetic is seasons of synthetic weather at one site, and the day the
// truth gives in each, moved by rounded noise of the given standard
// deviation in days. A season where the truth never crosses is left out.
func synthetic(seed uint64, seasons int, truth model.Model,
	noise float64) ([]Observation, map[SiteSeason]model.Drivers) {
	random := rand.New(rand.NewPCG(seed, 0))
	drivers := map[SiteSeason]model.Drivers{}
	var obs []Observation
	for year := 1990; year < 1990+seasons; year++ {
		d := weather(random, year)
		day, ok := truth.Predict(d)
		jitter := int(math.Round(random.NormFloat64() * noise))
		if !ok {
			continue
		}
		key := SiteSeason{Site: "synthetic", Season: year}
		drivers[key] = d
		obs = append(obs, Observation{Species: "test", Site: key.Site,
			Season: year, Event: season.BudBreak,
			Day: d.Start.AddDays(day + jitter)})
	}
	return obs, drivers
}

// thermal is ThermalTime from day 1 at base temperature base, with the
// forcing F searchable from 0 to 1000 and the rest fixed.
func thermal(t *testing.T, base, forcing float64) model.Model {
	t.Helper()
	return ranged(t, "ThermalTime", map[string][2]float64{
		"t1": {1, 1}, "T": {base, base}, "F": {0, 1000}},
		map[string]float64{"F": forcing})
}

// ranged is the named model with each parameter's range set, and its
// value at the middle of the range unless values gives one.
func ranged(t *testing.T, name string, ranges map[string][2]float64,
	values map[string]float64) model.Model {
	t.Helper()
	start := map[string]float64{}
	for key, r := range ranges {
		start[key] = (r[0] + r[1]) / 2
		if v, ok := values[key]; ok {
			start[key] = v
		}
	}
	m, err := model.New(name, start)
	if err != nil {
		t.Fatal(err)
	}
	params := m.Parameters()
	for i, p := range params {
		if r, ok := ranges[p.Name]; ok {
			params[i].Min, params[i].Max = r[0], r[1]
		}
	}
	m, err = m.WithParameters(params)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// events maps pyPhenology's phenophases to gophernology's events.
var events = map[int]season.Event{
	pyphen.Budburst:       season.BudBreak,
	pyphen.Flowers:        season.FirstBloom,
	pyphen.ColouredLeaves: season.Colour,
}

// fromDataset turns a pyPhenology dataset into observations and the
// drivers they are predicted from. A season is the observation's year.
func fromDataset(set pyphen.Dataset) ([]Observation,
	map[SiteSeason]model.Drivers) {
	drivers := map[SiteSeason]model.Drivers{}
	for key, s := range set.Series {
		drivers[SiteSeason{Site: key.Site, Season: key.Year}] = s.Drivers
	}
	obs := make([]Observation, len(set.Observations))
	for i, o := range set.Observations {
		obs[i] = Observation{Species: o.Species, Site: o.Site,
			Season: o.Year, Event: events[o.Phenophase],
			Day: januaryFirst(o.Year).AddDays(o.DayOfYear - 1)}
	}
	return obs, drivers
}

// load reads one phenophase of a pyPhenology dataset, or stops the test.
func load(t *testing.T, name string, phenophase int) ([]Observation,
	map[SiteSeason]model.Drivers) {
	t.Helper()
	set, err := pyphen.Load(dataDir, name, phenophase)
	if err != nil {
		t.Fatal(err)
	}
	return fromDataset(set)
}

// quick is a small differential evolution for tests that fit many times.
func quick(seed uint64) FitOptions {
	o := DefaultFitOptions()
	o.Evolution.PopulationSize = 10
	o.Evolution.MaxIterations = 40
	o.Seed = seed
	o.Workers = testWorkers
	return o
}

// TestFromDataset: the observations keep their day of the year, as a date
// in their season, and their phenophase as an event.
func TestFromDataset(t *testing.T) {
	obs, drivers := load(t, "vaccinium", pyphen.Flowers)
	set, err := pyphen.Load(dataDir, "vaccinium", pyphen.Flowers)
	if err != nil {
		t.Fatal(err)
	}
	for i, o := range obs {
		want := set.Observations[i]
		d := drivers[SiteSeason{o.Site, o.Season}]
		if o.Day.DayOfYear() != want.DayOfYear ||
			o.Event != season.FirstBloom ||
			o.Day.SubDays(d.Start) != set.ObservedIndex(want) {
			t.Fatalf("observation %d: %+v from %+v", i, o, want)
		}
	}
}
