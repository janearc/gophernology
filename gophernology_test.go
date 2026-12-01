package gophernology

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/climate"
	"github.com/janearc/gophernology/mocks"
	"github.com/janearc/gophernology/season"
)

var (
	basin  = Place{Latitude: 38.8814, Longitude: -77.0365, Elevation: 2}
	reagan = climate.Station{ID: "USW00013743", Name: "WASHINGTON REAGAN AP, VA US", Latitude: 38.8483, Longitude: -77.0342, Elevation: 3}
	near   = climate.Limits{Distance: 25_000, ElevationDelta: 100}
	world  = Range{South: -90, North: 90, West: -180, East: 180, Low: -500, High: 9000}
)

func day(y int, m time.Month, d int) Date { return calendar.Date{Year: y, Month: m, Day: d} }

func normals(t *testing.T) Climate {
	t.Helper()
	n, err := climate.LoadNormals(os.DirFS("testdata"), "noaa/normals-*.csv", near)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func record(t *testing.T) Climate {
	t.Helper()
	r, err := climate.LoadRecord(os.DirFS("testdata"), "noaa/ghcnd-USW00013743.csv.gz", reagan, near)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func thermal(f float64) Fitted {
	return Fitted{Model: "ThermalTime", Parameters: map[string]float64{"t1": 1, "T": 0, "F": f},
		Range: world, Studies: 1, Cites: []string{"a made-up fit for tests"}}
}

// testus is a made-up species whose leaf-out and bloom follow warmth.
func testus() Species {
	return Species{Name: "Testus phenologicus", Common: "test tree", Events: map[season.Event]Fitted{
		season.BudBreak:   thermal(300),
		season.FirstLeaf:  thermal(400),
		season.FullLeaf:   thermal(900),
		season.FirstBloom: thermal(350),
		season.PeakBloom:  thermal(450),
		season.EndBloom:   thermal(600),
		// A made-up autumn: warmth keeps adding up through the year, so a
		// large enough sum falls in October and November.
		season.Colour:   thermal(4300),
		season.LeafFall: thermal(4500),
		season.Bare:     thermal(4700),
	}}
}

func TestTheCatalogueReadsAndHoldsTheGopherToTheHydrangea(t *testing.T) {
	all := Catalogue()
	names := map[string]Species{}
	for _, s := range all {
		names[s.Name] = s
	}
	for _, want := range []string{"Prunus × yedoensis", "Platanus × acerifolia", "Acer palmatum", "Hydrangea macrophylla", "Thomomys bottae"} {
		if _, ok := names[want]; !ok {
			t.Errorf("%s is not in the catalogue", want)
		}
	}
	h, g := names["Hydrangea macrophylla"], names["Thomomys bottae"]
	if len(h.Events) != len(g.Events) {
		t.Fatalf("hydrangea has %d events, the gopher %d", len(h.Events), len(g.Events))
	}
	for e, f := range h.Events {
		gf, ok := g.Events[e]
		if !ok || gf.Model != f.Model || len(gf.Parameters) != len(f.Parameters) {
			t.Fatalf("%s: the gopher's foliage does not respond as the hydrangea's", e)
		}
		for k, v := range f.Parameters {
			if gf.Parameters[k] != v {
				t.Fatalf("%s %s: hydrangea %v, gopher %v", e, k, v, gf.Parameters[k])
			}
		}
	}
	// The two give identical seasons wherever they are asked.
	hs, herr := SeasonOf(context.Background(), "Hydrangea macrophylla", basin, 2027, WithClimate(normals(t)))
	gs, gerr := SeasonOf(context.Background(), "Thomomys bottae", basin, 2027, WithClimate(normals(t)))
	if herr != nil || gerr != nil {
		t.Fatal(herr, gerr)
	}
	if len(hs.Events) != len(gs.Events) || len(hs.Unknown) != len(gs.Unknown) {
		t.Fatalf("hydrangea %v %v, gopher %v %v", hs.Events, hs.Unknown, gs.Events, gs.Unknown)
	}
	for e, r := range hs.Unknown {
		if gs.Unknown[e] != r {
			t.Fatalf("%s: hydrangea %s, gopher %s", e, r, gs.Unknown[e])
		}
	}
	for e, est := range hs.Events {
		if gs.Events[e] != est {
			t.Fatalf("%s: hydrangea %v, gopher %v", e, est, gs.Events[e])
		}
	}
}

func TestCatalogueGivesCopies(t *testing.T) {
	s := testus()
	s.Events[season.BudBreak].Parameters["F"] = 300
	all := Catalogue()
	all[0].Name = "changed"
	all[0].Events = nil
	if Catalogue()[0].Name == "changed" || Catalogue()[0].Events == nil {
		t.Fatal("changing a returned species changed the catalogue")
	}
	ens := Species{Name: "x", Events: map[season.Event]Fitted{season.PeakBloom: {
		Model: "mean", Members: []Member{{Model: "ThermalTime", Parameters: map[string]float64{"F": 1}, Weight: 1}},
		Range: world, Studies: 1, Cites: []string{"c"}}}}
	c := ens.clone()
	c.Events[season.PeakBloom].Members[0].Parameters["F"] = 2
	if ens.Events[season.PeakBloom].Members[0].Parameters["F"] != 1 {
		t.Fatal("clone shares a member's parameters")
	}
}

func TestReadCatalogueRefusesBadEntries(t *testing.T) {
	cite := `"range":{"south":-90,"north":90,"west":-180,"east":180,"low":-500,"high":9000},"studies":1,"cites":["c"]`
	good := `[{"name":"a","common":"","events":{"peak-bloom":{"model":"ThermalTime","parameters":{"t1":1,"T":0,"F":10},` + cite + `}}}]`
	if _, err := readCatalogue([]byte(good)); err != nil {
		t.Fatalf("the good entry is refused, so the cases below prove nothing: %v", err)
	}
	bad := map[string]string{
		"not json":        `[{`,
		"unknown field":   `[{"name":"a","colour":"red","events":{}}]`,
		"listed twice":    `[{"name":"a","events":{}},{"name":"a","events":{}}]`,
		"no name":         `[{"name":"","events":{}}]`,
		"no such event":   strings.Replace(good, "peak-bloom", "fruiting", 1),
		"no citation":     strings.Replace(good, `"cites":["c"]`, `"cites":[]`, 1),
		"no study":        strings.Replace(good, `"studies":1`, `"studies":0`, 1),
		"empty range":     strings.Replace(good, `"south":-90`, `"south":91`, 1),
		"no such model":   strings.Replace(good, "ThermalTime", "Guesswork", 1),
		"bad parameter":   strings.Replace(good, `"F":10`, `"Q":10`, 1),
		"ensemble params": `[{"name":"a","events":{"peak-bloom":{"model":"mean","parameters":{"F":1},"members":[{"model":"ThermalTime","parameters":{"F":1},"weight":1}],` + cite + `}}}]`,
		"negative weight": `[{"name":"a","events":{"peak-bloom":{"model":"mean","members":[{"model":"ThermalTime","parameters":{"F":1},"weight":-1},{"model":"ThermalTime","parameters":{"F":1},"weight":2}],` + cite + `}}}]`,
		"weights not 1":   `[{"name":"a","events":{"peak-bloom":{"model":"mean","members":[{"model":"ThermalTime","parameters":{"t1":1,"T":0,"F":1},"weight":0.5}],` + cite + `}}}]`,
		"bad member":      `[{"name":"a","events":{"peak-bloom":{"model":"mean","members":[{"model":"Guesswork","parameters":{},"weight":1}],` + cite + `}}}]`,
	}
	for name, raw := range bad {
		if _, err := readCatalogue([]byte(raw)); !errors.Is(err, ErrCatalogue) {
			t.Errorf("%s: %v", name, err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("mustRead took a bad catalogue without panicking")
		}
	}()
	mustRead([]byte(`[{`))
}

func TestRangeContains(t *testing.T) {
	r := Range{South: 30, North: 45, West: -80, East: -70, Low: 0, High: 100}
	if !r.Contains(basin) {
		t.Error("the basin is not in the eastern United States")
	}
	for _, p := range []Place{{Latitude: 29, Longitude: -77}, {Latitude: 46, Longitude: -77}, {Latitude: 38, Longitude: -81}, {Latitude: 38, Longitude: -69}, {Latitude: 38, Longitude: -77, Elevation: 101}, {Latitude: 38, Longitude: -77, Elevation: -1}} {
		if r.Contains(p) {
			t.Errorf("%+v is inside %+v", p, r)
		}
	}
	pacific := Range{South: -50, North: 50, West: 170, East: -170, Low: 0, High: 100}
	if !pacific.Contains(Place{Latitude: 1, Longitude: 175}) || !pacific.Contains(Place{Latitude: 1, Longitude: -175}) || pacific.Contains(Place{Latitude: 1, Longitude: 0}) {
		t.Error("a range across the antimeridian")
	}
}

func TestSeasonOfComputesEveryEventOrSaysWhyNot(t *testing.T) {
	s := testus()
	far := thermal(500)
	far.Range = Range{South: -40, North: -30, West: 140, East: 155, Low: 0, High: 500}
	s.Events[season.Colour] = far
	s.Events[season.LeafFall] = thermal(1e9)
	delete(s.Events, season.Bare)
	got, err := SeasonOf(context.Background(), s.Name, basin, 2027, WithClimate(normals(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []season.Event{season.BudBreak, season.FirstLeaf, season.FullLeaf, season.FirstBloom, season.PeakBloom, season.EndBloom} {
		est, ok := got.Events[e]
		if !ok || est.By != "ThermalTime" || est.Members != 1 || est.Early != est.Day || est.Late != est.Day || est.Day.Year != 2027 {
			t.Errorf("%s: %+v %v", e, est, ok)
		}
	}
	if !got.Events[season.BudBreak].Day.Before(got.Events[season.FirstLeaf].Day) ||
		!got.Events[season.FirstLeaf].Day.Before(got.Events[season.FullLeaf].Day) {
		t.Errorf("more warmth needed came out earlier: %v", got.Events)
	}
	want := map[season.Event]season.Reason{season.Colour: season.OutOfRange, season.LeafFall: season.ThresholdNotMet, season.Bare: season.NoModel}
	for e, r := range want {
		if got.Unknown[e] != r {
			t.Errorf("%s: %q, want %q", e, got.Unknown[e], r)
		}
	}
	if got.Provenance.Station != "USW00013743" || !got.Provenance.Typical || len(got.Cites) != 1 {
		t.Errorf("provenance %+v, cites %v", got.Provenance, got.Cites)
	}
}

func TestEnsemblesTakeTheWeightedMeanAndCountMembersThatNeverCross(t *testing.T) {
	member := func(f, w float64) Member {
		return Member{Model: "ThermalTime", Parameters: map[string]float64{"t1": 1, "T": 0, "F": f}, Weight: w}
	}
	ens := Fitted{Model: "WeightedEnsemble", Members: []Member{member(300, 0.5), member(500, 0.25), member(1e9, 0.25)}, Range: world, Studies: 1, Cites: []string{"c"}}
	s := Species{Name: "Ensemblus", Events: map[season.Event]Fitted{season.PeakBloom: ens}}
	got, err := SeasonOf(context.Background(), s.Name, basin, 2027, WithClimate(normals(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	est := got.Events[season.PeakBloom]
	if est.Members != 3 || est.NonCrossing != 1 || est.Level != 1 || est.Calibrated || !est.Early.Before(est.Late) ||
		est.Day.Before(est.Early) || est.Day.After(est.Late) {
		t.Fatalf("%+v", est)
	}
	// Two thirds of the crossing weight is on the early member, so the day
	// sits a third of the way from Early to Late.
	span := est.Late.SubDays(est.Early)
	if d := est.Day.SubDays(est.Early); d < span/3-1 || d > span/3+1 {
		t.Fatalf("day %v is %d of %d days after Early", est.Day, d, span)
	}
	none := Fitted{Model: "WeightedEnsemble", Members: []Member{member(1e9, 1)}, Range: world, Studies: 1, Cites: []string{"c"}}
	s.Events[season.PeakBloom] = none
	got, err = SeasonOf(context.Background(), s.Name, basin, 2027, WithClimate(normals(t)), WithSpecies(s))
	if err != nil || got.Unknown[season.PeakBloom] != season.ThresholdNotMet {
		t.Fatalf("no member crosses: %+v %v", got, err)
	}
}

func TestSeasonOfRefuses(t *testing.T) {
	ctx := context.Background()
	if _, err := SeasonOf(ctx, "Quercus imaginaria", basin, 2027, WithClimate(normals(t))); !errors.Is(err, ErrUnknownSpecies) {
		t.Errorf("unknown species: %v", err)
	}
	if _, err := SeasonOf(ctx, "Acer palmatum", Place{Latitude: 0, Longitude: 10}, 2027, WithClimate(normals(t))); !errors.Is(err, ErrInvalidPlace) {
		t.Errorf("the equator: %v", err)
	}
	if _, err := SeasonOf(ctx, "Acer palmatum", basin, 2027); !errors.Is(err, ErrNoClimate) {
		t.Errorf("no climate: %v", err)
	}
	if _, err := SeasonOf(ctx, "Acer palmatum", basin, 2040, WithClimate(record(t))); !errors.Is(err, ErrNoClimate) {
		t.Errorf("a year the record does not reach: %v", err)
	}
	bad := testus()
	bad.Events[season.BudBreak] = Fitted{Model: "Guesswork", Range: world, Studies: 1, Cites: []string{"c"}}
	if _, err := SeasonOf(ctx, bad.Name, basin, 2027, WithClimate(normals(t)), WithSpecies(bad)); !errors.Is(err, ErrCatalogue) {
		t.Errorf("a caller's bad species: %v", err)
	}
}

func TestWhatReadsTheSeasonItNeeds(t *testing.T) {
	ctx := context.Background()
	s := testus()
	this, err := SeasonOf(ctx, s.Name, basin, 2020, WithClimate(record(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	full := this.Events[season.FullLeaf].Day
	state, err := What(ctx, s.Name, basin, full, WithClimate(record(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	if state.Foliage.Stage != season.InFullLeaf || !state.Foliage.From.Known || state.Foliage.From.Event != season.FullLeaf ||
		!state.Foliage.To.Known || state.Foliage.To.Event != season.Colour {
		t.Fatalf("on full leaf: %+v", state.Foliage)
	}
	peak := this.Events[season.PeakBloom].Day
	state, err = What(ctx, s.Name, basin, peak, WithClimate(record(t)), WithSpecies(s))
	if err != nil || state.Flowering.Status != season.InBloom {
		t.Fatalf("on peak bloom: %+v %v", state.Flowering, err)
	}
	same, err := WhatInSeason(nil, &this, nil, peak)
	if err != nil || same.Flowering.Status != state.Flowering.Status {
		t.Fatalf("WhatInSeason disagrees with What: %+v %v", same.Flowering, err)
	}
	// In January the dormancy began with the season before's bare, which the
	// record has, so the stage is dormant with both ends known.
	jan, err := What(ctx, s.Name, basin, day(2020, time.January, 15), WithClimate(record(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	if jan.Foliage.Stage != season.Dormant || !jan.Foliage.From.Known || jan.Foliage.From.Estimate.Day.Year != 2019 || !jan.Foliage.To.Known {
		t.Fatalf("15 January 2020: %+v", jan.Foliage)
	}
	// The record's first complete season is 1942, its drivers from
	// September 1941; 1941's would start in September 1940, before TMAX and
	// TMIN begin. So in January 1942 the season before has no weather: the
	// boundary that needs it is unknown for missing_climate, and What still
	// answers.
	early, err := What(ctx, s.Name, basin, day(1942, time.January, 15), WithClimate(record(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	if early.Foliage.Stage != season.Dormant || early.Foliage.From.Known || early.Foliage.From.Reason != season.MissingClimate {
		t.Fatalf("15 January 1942 with no 1941 season: %+v", early.Foliage)
	}
}

func TestWhatRefuses(t *testing.T) {
	ctx := context.Background()
	c := WithClimate(normals(t))
	if _, err := What(ctx, "Quercus imaginaria", basin, day(2027, time.May, 1), c); !errors.Is(err, ErrUnknownSpecies) {
		t.Errorf("unknown species: %v", err)
	}
	if _, err := What(ctx, "Acer palmatum", basin, day(2027, time.February, 29), c); !errors.Is(err, ErrInvalidDate) {
		t.Errorf("2027-02-29: %v", err)
	}
	if _, err := What(ctx, "Acer palmatum", Place{Latitude: 0}, day(2027, time.May, 1), c); !errors.Is(err, ErrInvalidPlace) {
		t.Errorf("the equator: %v", err)
	}
	if _, err := What(ctx, "Acer palmatum", basin, day(2027, time.May, 1)); !errors.Is(err, ErrNoClimate) {
		t.Errorf("no climate: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := What(cancelled, "Acer palmatum", basin, day(2027, time.May, 1), c); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// TestWhatPassesOnANeighboursFailure: a neighbouring season with no weather
// is left out, but any other failure of the climate, for the season before
// or the season after, is the caller's to see.
func TestWhatPassesOnANeighboursFailure(t *testing.T) {
	ctx := context.Background()
	s := testus()
	real := normals(t)
	broken := errors.New("the station's disk is on fire")
	for _, tc := range []struct {
		name   string
		on     Date
		failed int // the season year whose weather fails
	}{
		{"the season before", day(2027, time.January, 15), 2026},
		{"the season after", day(2027, time.December, 30), 2028},
	} {
		ctrl := gomock.NewController(t)
		c := mocks.NewMockClimate(ctrl)
		c.EXPECT().Daily(gomock.Any(), basin, gomock.Any(), gomock.Any()).DoAndReturn(
			func(ctx context.Context, at Place, first, last Date) ([]float64, Provenance, error) {
				if last.Year == tc.failed {
					return nil, Provenance{}, broken
				}
				return real.Daily(ctx, at, first, last)
			}).AnyTimes()
		if _, err := What(ctx, s.Name, basin, tc.on, WithClimate(c), WithSpecies(s)); !errors.Is(err, broken) {
			t.Errorf("%s: %v", tc.name, err)
		}
		ctrl.Finish()
	}
}
