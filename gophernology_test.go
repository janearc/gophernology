package gophernology

import (
	"context"
	"errors"
	"math"
	"os"
	"slices"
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

// TestTheDesignsNames: the root gives the design's names for stages,
// statuses, reasons and events, each season's own value under it, and
// season's types. Broken, a caller would write season.BudBreaking where
// the design says BudBreak.
func TestTheDesignsNames(t *testing.T) {
	stages := map[LeafStage]season.LeafStage{
		Dormant: season.Dormant, BudBreak: season.BudBreaking,
		LeafOut: season.LeafOut, FullLeaf: season.InFullLeaf,
		Colouring: season.Colouring, LeafFall: season.Falling,
		LeafStageUnknown: season.LeafStageUnknown}
	blooms := map[BloomStatus]season.BloomStatus{
		PreBloom: season.PreBloom, InBloom: season.InBloom,
		PostBloom: season.PostBloom, BloomUnknown: season.BloomUnknown}
	reasons := map[Reason]season.Reason{
		NoModel: season.NoModel, ThresholdNotMet: season.ThresholdNotMet,
		MissingClimate: season.MissingClimate, OutOfRange: season.OutOfRange}
	events := map[Event]season.Event{
		EventBudBreak: season.BudBreak, EventFirstLeaf: season.FirstLeaf,
		EventFullLeaf: season.FullLeaf, EventColour: season.Colour,
		EventLeafFall: season.LeafFall, EventBare: season.Bare,
		EventFirstBloom: season.FirstBloom, EventPeakBloom: season.PeakBloom,
		EventEndBloom: season.EndBloom}
	for root, own := range stages {
		if root != own {
			t.Errorf("stage %q is season's %q", root, own)
		}
	}
	for root, own := range blooms {
		if root != own {
			t.Errorf("status %q is season's %q", root, own)
		}
	}
	for root, own := range reasons {
		if root != own {
			t.Errorf("reason %q is season's %q", root, own)
		}
	}
	for root, own := range events {
		if root != own {
			t.Errorf("event %q is season's %q", root, own)
		}
	}
	if len(stages) != 7 || len(blooms) != 4 || len(reasons) != 4 ||
		len(events) != 9 {
		t.Errorf("two names share a value")
	}
	var foliage season.Foliage = Foliage{From: Boundary{Event: EventBare}}
	var flowering season.Flowering = Flowering{Status: InBloom}
	var conflict season.Conflict = Conflict{Earlier: EventFirstBloom}
	if foliage.From.Event != season.Bare || flowering.Status !=
		season.InBloom || conflict.Earlier != season.FirstBloom {
		t.Errorf("the types are not season's")
	}
}

// daily is the shape of Climate.Daily, for a mock's DoAndReturn.
type daily func(context.Context, Place, Date, Date) (
	[]float64, Provenance, error)

// steady is a Daily giving the same temperature on every day asked for.
func steady(degrees float64) daily {
	return func(_ context.Context, _ Place, first, last Date) (
		[]float64, Provenance, error) {
		series := make([]float64, last.SubDays(first)+1)
		for i := range series {
			series[i] = degrees
		}
		return series, Provenance{Source: "steady"}, nil
	}
}

// flat is the generated Climate mock giving the same temperature on every
// day it is asked for.
func flat(t *testing.T, degrees float64) Climate {
	t.Helper()
	c := mocks.NewMockClimate(gomock.NewController(t))
	c.EXPECT().Daily(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).DoAndReturn(steady(degrees)).AnyTimes()
	return c
}

// TestIndexToDateByHand pins the root's turn from a model's index to a
// date, through the generated Climate mock, which expects each season's
// window exactly. At a flat 10 °C, ThermalTime with t1 = 1 and T = 0 sums
// 10 a day from 1 January.
//
// F = 100 is met on day 10, 10 January; F = 600 on day 60, which is 1
// March in a common year (31 + 28 + 1) and 29 February in a leap year
// (31 + 29).
//
// The north's season Y runs its drivers from 1 September of the year
// before, 122 days (30 + 31 + 30 + 31) before 1 January: 10 January is
// index 131.
//
// The south's season Y runs its drivers from 1 March of Y, 306 days (31 +
// 30 + 31 + 30 + 31 + 31 + 30 + 31 + 30 + 31) before 1 January of Y + 1,
// the first 1 January in them: 10 January of Y + 1 is index 315.
func TestIndexToDateByHand(t *testing.T) {
	sydney := Place{Latitude: -33.87, Longitude: 151.21, Elevation: 40}
	s := Species{Name: "By hand", Events: map[season.Event]Fitted{
		season.BudBreak: thermal(100), season.FirstLeaf: thermal(600)}}
	cases := []struct {
		name             string
		at               Place
		year             int
		first, last      Date
		january10, day60 Date
	}{
		{"north, a common year", basin, 2027,
			day(2026, time.September, 1), day(2027, time.December, 31),
			day(2027, time.January, 10), day(2027, time.March, 1)},
		{"north, a leap year", basin, 2028,
			day(2027, time.September, 1), day(2028, time.December, 31),
			day(2028, time.January, 10), day(2028, time.February, 29)},
		{"south, into a common year", sydney, 2026,
			day(2026, time.March, 1), day(2027, time.June, 30),
			day(2027, time.January, 10), day(2027, time.March, 1)},
		{"south, into a leap year", sydney, 2027,
			day(2027, time.March, 1), day(2028, time.June, 30),
			day(2028, time.January, 10), day(2028, time.February, 29)},
	}
	for _, c := range cases {
		mock := mocks.NewMockClimate(gomock.NewController(t))
		mock.EXPECT().Daily(gomock.Any(), c.at, c.first, c.last).
			DoAndReturn(steady(10)).Times(1)
		got, err := SeasonOf(context.Background(), s.Name, c.at, c.year,
			WithClimate(mock), WithSpecies(s))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		bud := got.Events[season.BudBreak].Day
		leaf := got.Events[season.FirstLeaf].Day
		if bud != c.january10 || leaf != c.day60 {
			t.Errorf("%s: %v and %v, want %v and %v",
				c.name, bud, leaf, c.january10, c.day60)
		}
	}
}

// member is ThermalTime from 1 January, base 0 °C, forcing f, weighing w.
func member(f, w float64) Member {
	return Member{Model: "ThermalTime", Weight: w,
		Parameters: map[string]float64{"t1": 1, "T": 0, "F": f}}
}

// ensembleOf is a species whose peak bloom is an ensemble or bootstrap.
func ensembleOf(name string, members ...Member) Species {
	return Species{Name: "Ensemblus", Events: map[season.Event]Fitted{
		season.PeakBloom: {Model: name, Members: members, Range: world,
			Studies: 1, Cites: []string{"c"}}}}
}

// TestEnsemblesFollowFitsRule: the root answers an ensemble or a
// bootstrap by fit's rule, at level 0.9: known only when the median
// member crosses, weighted quantiles for the interval, and the median
// member's day for a bootstrap.
//
// At a flat 10 °C summed from 1 January, forcing F is met on day F/10 of
// 2027: 300 on 30 January, 400 on 9 February, 450 on 14 February, 500
// on 19 February, 900 on 31 March. 1e9 is never met.
func TestEnsemblesFollowFitsRule(t *testing.T) {
	ctx := context.Background()
	peakOf := func(s Species) (Estimate, season.Reason) {
		t.Helper()
		got, err := SeasonOf(ctx, s.Name, basin, 2027,
			WithClimate(flat(t, 10)), WithSpecies(s))
		if err != nil {
			t.Fatal(err)
		}
		peak := season.PeakBloom
		return got.Events[peak], got.Unknown[peak]
	}
	// The weighted mean is 0.04 x 30 + 0.48 x 40 + 0.44 x 45 + 0.04 x 50 =
	// 42.2, day 42, 11 February. Running weights in day order are 0.04,
	// 0.52, 0.96, 1: the 5% quantile is the first to reach 0.05, 9
	// February; the 95% the first to reach 0.95, 14 February.
	weighted, _ := peakOf(ensembleOf("WeightedEnsemble", member(300, 0.04),
		member(400, 0.48), member(450, 0.44), member(500, 0.04)))
	want := Estimate{Day: day(2027, time.February, 11),
		Early: day(2027, time.February, 9),
		Late:  day(2027, time.February, 14),
		Level: 0.9, By: "WeightedEnsemble", Members: 4}
	if weighted != want {
		t.Errorf("weighted:\n got %+v\nwant %+v", weighted, want)
	}
	// A bootstrap's day is its median member's, 9 February, not the mean
	// day 53.3, 22 February. Thirds reach 0.05 at the first member and
	// 0.95 only at the last.
	third := 1.0 / 3
	boot, _ := peakOf(ensembleOf("BootstrapModel", member(300, third),
		member(400, third), member(900, third)))
	want = Estimate{Day: day(2027, time.February, 9),
		Early: day(2027, time.January, 30),
		Late:  day(2027, time.March, 31),
		Level: 0.9, By: "BootstrapModel", Members: 3}
	if boot != want {
		t.Errorf("bootstrap:\n got %+v\nwant %+v", boot, want)
	}
	// A member that never crosses is counted and sorts after every day:
	// running quarters reach 0.5 at 9 February, so the answer is known,
	// the mean of 30, 40 and 50 is day 40, and the late end is open: no
	// bound within the season, flagged, Late the window's last day and
	// never a date outside it.
	open, _ := peakOf(ensembleOf("WeightedEnsemble", member(300, 0.25),
		member(400, 0.25), member(500, 0.25), member(1e9, 0.25)))
	want = Estimate{Day: day(2027, time.February, 9),
		Early: day(2027, time.January, 30),
		Late:  day(2027, time.December, 31), LateOpen: true,
		Level: 0.9, By: "WeightedEnsemble", Members: 4, NonCrossing: 1}
	if open != want {
		t.Errorf("one never crosses:\n got %+v\nwant %+v", open, want)
	}
	// The median member never crosses, so the event is unknown, though
	// one member crossed.
	_, why := peakOf(ensembleOf("WeightedEnsemble", member(300, 0.3),
		member(1e9, 0.35), member(1e9, 0.35)))
	if why != season.ThresholdNotMet {
		t.Errorf("median never crosses: %q, want threshold_not_met", why)
	}
}

// TestPredictionsOutsideTheDrivers: an index outside the drivers is not
// an event of this season, and is unknown for threshold_not_met. Naive
// with slope 0 answers its intercept as the day of the year.
//
// The 2027 drivers run from 1 September 2026, day -121, to 31 December
// 2027, day 365: indexes 0 to 486. Day -200 is index -79 and day 500 is
// index 621, both outside; day 100, 10 April 2027, is inside.
func TestPredictionsOutsideTheDrivers(t *testing.T) {
	naive := func(intercept float64) map[string]float64 {
		return map[string]float64{"intercept": intercept, "slope": 0}
	}
	single := func(intercept float64) Fitted {
		return Fitted{Model: "Naive", Parameters: naive(intercept),
			Range: world, Studies: 1, Cites: []string{"c"}}
	}
	both := Fitted{Model: "WeightedEnsemble", Members: []Member{
		{Model: "Naive", Parameters: naive(-200), Weight: 0.5},
		{Model: "Naive", Parameters: naive(500), Weight: 0.5}},
		Range: world, Studies: 1, Cites: []string{"c"}}
	s := Species{Name: "Outlier", Events: map[season.Event]Fitted{
		season.FirstBloom: single(-200), season.PeakBloom: single(100),
		season.EndBloom: single(500), season.BudBreak: both}}
	got, err := SeasonOf(context.Background(), s.Name, basin, 2027,
		WithClimate(flat(t, 10)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	outside := []season.Event{
		season.FirstBloom, season.EndBloom, season.BudBreak}
	for _, e := range outside {
		if got.Unknown[e] != season.ThresholdNotMet {
			t.Errorf("%s: %q, %+v; want threshold_not_met",
				e, got.Unknown[e], got.Events[e])
		}
	}
	peak := got.Events[season.PeakBloom].Day
	if peak != day(2027, time.April, 10) {
		t.Errorf("peak bloom inside the drivers: %v, want 2027-04-10", peak)
	}
}

// TestSeasonCitesOnlyTheFitsItApplied: a season cites a fit only when the
// fit was applied, answering or never crossing. A fit whose range does
// not hold the place cites nothing, nor does an event with no model.
//
// Broken, the far fit's study is cited for a season it had no part in.
func TestSeasonCitesOnlyTheFitsItApplied(t *testing.T) {
	answered, never, far := thermal(100), thermal(1e9), thermal(100)
	answered.Cites = []string{"answered study"}
	never.Cites = []string{"never met study"}
	far.Cites = []string{"far study"}
	far.Range = Range{South: -40, North: -30, West: 140, East: 155,
		Low: 0, High: 500}
	s := Species{Name: "Citus", Events: map[season.Event]Fitted{
		season.BudBreak: answered, season.FirstLeaf: never,
		season.FullLeaf: far}}
	got, err := SeasonOf(context.Background(), s.Name, basin, 2027,
		WithClimate(flat(t, 10)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	if got.Unknown[season.FirstLeaf] != season.ThresholdNotMet ||
		got.Unknown[season.FullLeaf] != season.OutOfRange {
		t.Fatalf("the fits did not apply as set up: %v", got.Unknown)
	}
	want := []string{"answered study", "never met study"}
	if !slices.Equal(got.Cites, want) {
		t.Errorf("cites %q, want %q", got.Cites, want)
	}
}

// defective is the generated Climate mock giving a flat 10 °C season,
// spoiled by edit.
func defective(t *testing.T, edit func([]float64) []float64) Climate {
	t.Helper()
	c := mocks.NewMockClimate(gomock.NewController(t))
	c.EXPECT().Daily(gomock.Any(), gomock.Any(), gomock.Any(),
		gomock.Any()).DoAndReturn(func(ctx context.Context, at Place,
		first, last Date) ([]float64, Provenance, error) {
		series, provenance, err := steady(10)(ctx, at, first, last)
		return edit(series), provenance, err
	}).AnyTimes()
	return c
}

// TestSeasonOfRefusesABadSeries: the root does not trust the Climate. A
// series of the wrong length, or holding a value that is not finite or
// is a missing-value sentinel, is ErrNoClimate, naming the day and why.
//
// The 2027 drivers are 487 days, 1 September 2026 (index 0) to 31
// December 2027 (index 486). Index 10 is 11 September 2026; 122 is 1
// January 2027; 200 is 20 March 2027, 78 days after it.
func TestSeasonOfRefusesABadSeries(t *testing.T) {
	set := func(i int, v float64) func([]float64) []float64 {
		return func(s []float64) []float64 {
			s[i] = v
			return s
		}
	}
	cases := []struct {
		name string
		edit func([]float64) []float64
		want []string
	}{
		{"a day short", func(s []float64) []float64 { return s[:len(s)-1] },
			[]string{"486 values", "487 days"}},
		{"a day over", func(s []float64) []float64 { return append(s, 10) },
			[]string{"488 values", "487 days"}},
		{"not a number", set(10, math.NaN()),
			[]string{"2026-09-11", "not finite"}},
		{"infinite", set(200, math.Inf(1)),
			[]string{"2027-03-20", "not finite"}},
		{"minus infinite", set(0, math.Inf(-1)),
			[]string{"2026-09-01", "not finite"}},
		{"-9999", set(486, -9999), []string{"2027-12-31", "sentinel"}},
		{"-4444", set(122, -4444), []string{"2027-01-01", "sentinel"}},
	}
	s := testus()
	for _, c := range cases {
		_, err := SeasonOf(context.Background(), s.Name, basin, 2027,
			WithClimate(defective(t, c.edit)), WithSpecies(s))
		if !errors.Is(err, ErrNoClimate) {
			t.Errorf("%s: %v, want ErrNoClimate", c.name, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q does not say %q", c.name, err, w)
			}
		}
	}
	if _, err := SeasonOf(context.Background(), s.Name, basin, 2027,
		WithClimate(defective(t, set(0, 10))), WithSpecies(s)); err != nil {
		t.Errorf("a sound series: %v", err)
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
	// TMIN begin. So in January 1942 the season before has no weather, and
	// What still answers. Dormancy is known only from a known bare, so the
	// stage is unknown from bare, for missing_climate, and could be any
	// stage, dormant last, up to the known bud-break.
	early, err := What(ctx, s.Name, basin, day(1942, time.January, 15),
		WithClimate(record(t)), WithSpecies(s))
	if err != nil {
		t.Fatal(err)
	}
	every := []season.LeafStage{season.BudBreaking, season.LeafOut,
		season.InFullLeaf, season.Colouring, season.Falling, season.Dormant}
	from := early.Foliage.From
	if early.Foliage.Stage != season.LeafStageUnknown ||
		!slices.Equal(early.Foliage.Possible, every) ||
		from.Event != season.Bare || from.Known ||
		from.Reason != season.MissingClimate ||
		early.Foliage.To.Event != season.BudBreak || !early.Foliage.To.Known {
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
