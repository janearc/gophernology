package season

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/climate"
)

// plant is the synthetic species every fixture season belongs to.
const plant = "Synthetic plant"

// washington and sydney are the fixture places, one in each hemisphere.
var (
	washington = calendar.Place{Latitude: 38.88, Longitude: -77.04, Elevation: 2}
	sydney     = calendar.Place{Latitude: -33.87, Longitude: 151.21, Elevation: 40}
)

// edge is the zero Boundary: the season's own start or end.
var edge = Boundary{}

// day is a calendar date.
func day(year int, month time.Month, d int) calendar.Date {
	return calendar.Date{Year: year, Month: month, Day: d}
}

// estimateOn is a single-model estimate for a day.
func estimateOn(d calendar.Date) Estimate {
	return Estimate{Day: d, Early: d, Late: d, By: "fixture", Members: 1}
}

// schedule is a season's known events by date.
type schedule map[Event]calendar.Date

// build is a season at a place from a schedule. Every event in the
// schedule is known; every other event is unknown for the reason given.
func build(
	at calendar.Place, year int, events schedule, missing Reason,
) *Season {
	s := &Season{
		Species:    plant,
		Place:      at,
		Year:       year,
		Events:     map[Event]Estimate{},
		Unknown:    map[Event]Reason{},
		Provenance: climate.Provenance{Source: "fixture", Typical: true},
		Cites:      []string{"fixture"},
	}
	for _, e := range slices.Concat(FoliageOrder, FloweringOrder) {
		if d, ok := events[e]; ok {
			s.Events[e] = estimateOn(d)
			continue
		}
		s.Unknown[e] = missing
	}
	return s
}

// copySeason is a season with maps and slices of its own.
func copySeason(s *Season) *Season {
	c := *s
	c.Events = maps.Clone(s.Events)
	c.Unknown = maps.Clone(s.Unknown)
	c.Cites = slices.Clone(s.Cites)
	return &c
}

// moved is the season with one event known on another day.
func moved(s *Season, e Event, d calendar.Date) *Season {
	c := copySeason(s)
	c.Events[e] = estimateOn(d)
	delete(c.Unknown, e)
	return c
}

// without is the season with one event unknown for a reason.
func without(s *Season, e Event, r Reason) *Season {
	c := copySeason(s)
	delete(c.Events, e)
	c.Unknown[e] = r
	return c
}

// known is the boundary a season's known event makes.
func known(s *Season, e Event) Boundary {
	return Boundary{Event: e, Known: true, Estimate: s.Events[e]}
}

// unknown is a boundary with no date, and why.
func unknown(e Event, r Reason) Boundary {
	return Boundary{Event: e, Reason: r}
}

// northern is three northern seasons in a row, 2024 to 2026, every event
// present. 2025 is the season under test; 2024 gives its dormancy's
// start and 2026 its end.
func northern() (prev, this, next *Season) {
	prev = build(washington, 2024, schedule{
		BudBreak:   day(2024, time.March, 25),
		FirstLeaf:  day(2024, time.April, 5),
		FullLeaf:   day(2024, time.May, 10),
		Colour:     day(2024, time.October, 1),
		LeafFall:   day(2024, time.October, 20),
		Bare:       day(2024, time.November, 20),
		FirstBloom: day(2024, time.March, 28),
		PeakBloom:  day(2024, time.April, 2),
		EndBloom:   day(2024, time.April, 12),
	}, NoModel)
	this = build(washington, 2025, schedule{
		BudBreak:   day(2025, time.March, 20),
		FirstLeaf:  day(2025, time.April, 2),
		FullLeaf:   day(2025, time.May, 15),
		Colour:     day(2025, time.September, 25),
		LeafFall:   day(2025, time.October, 18),
		Bare:       day(2025, time.November, 15),
		FirstBloom: day(2025, time.March, 25),
		PeakBloom:  day(2025, time.April, 1),
		EndBloom:   day(2025, time.April, 10),
	}, NoModel)
	next = build(washington, 2026, schedule{
		BudBreak:   day(2026, time.March, 22),
		FirstLeaf:  day(2026, time.April, 4),
		FullLeaf:   day(2026, time.May, 12),
		Colour:     day(2026, time.September, 28),
		LeafFall:   day(2026, time.October, 16),
		Bare:       day(2026, time.November, 18),
		FirstBloom: day(2026, time.March, 27),
		PeakBloom:  day(2026, time.April, 3),
		EndBloom:   day(2026, time.April, 11),
	}, NoModel)
	return prev, this, next
}

// southern is three southern seasons in a row, 2024 to 2026, built from
// southern dates: each runs from 1 July to 30 June, leaves in spring
// (September) and drops them in autumn (April and May).
func southern() (prev, this, next *Season) {
	prev = build(sydney, 2024, schedule{
		BudBreak:   day(2024, time.September, 12),
		FirstLeaf:  day(2024, time.September, 25),
		FullLeaf:   day(2024, time.October, 28),
		Colour:     day(2025, time.March, 18),
		LeafFall:   day(2025, time.April, 12),
		Bare:       day(2025, time.May, 25),
		FirstBloom: day(2024, time.September, 16),
		PeakBloom:  day(2024, time.September, 22),
		EndBloom:   day(2024, time.October, 3),
	}, NoModel)
	this = build(sydney, 2025, schedule{
		BudBreak:   day(2025, time.September, 10),
		FirstLeaf:  day(2025, time.September, 22),
		FullLeaf:   day(2025, time.October, 25),
		Colour:     day(2026, time.March, 20),
		LeafFall:   day(2026, time.April, 15),
		Bare:       day(2026, time.May, 20),
		FirstBloom: day(2025, time.September, 15),
		PeakBloom:  day(2025, time.September, 20),
		EndBloom:   day(2025, time.October, 1),
	}, NoModel)
	next = build(sydney, 2026, schedule{
		BudBreak:   day(2026, time.September, 8),
		FirstLeaf:  day(2026, time.September, 20),
		FullLeaf:   day(2026, time.October, 22),
		Colour:     day(2027, time.March, 22),
		LeafFall:   day(2027, time.April, 18),
		Bare:       day(2027, time.May, 22),
		FirstBloom: day(2026, time.September, 13),
		PeakBloom:  day(2026, time.September, 19),
		EndBloom:   day(2026, time.September, 30),
	}, NoModel)
	return prev, this, next
}

// peakOnly is a northern 2025 season with only peak-bloom modelled, as
// for Yoshino cherry. The other events are absent from both maps, which
// reads as no_model.
func peakOnly() *Season {
	return &Season{
		Species: plant,
		Place:   washington,
		Year:    2025,
		Events: map[Event]Estimate{
			PeakBloom: estimateOn(day(2025, time.April, 1)),
		},
	}
}

// around is the three seasons around the one a date belongs to, from a
// run of consecutive seasons. A season outside the run is nil.
func around(run []*Season, date calendar.Date) (prev, this, next *Season) {
	year := For(run[0].Place, date)
	pick := func(y int) *Season {
		for _, s := range run {
			if s.Year == y {
				return s
			}
		}
		return nil
	}
	return pick(year - 1), pick(year), pick(year + 1)
}

// ask is WhatInSeason, failing the test on an error.
func ask(t *testing.T, prev, this, next *Season, date calendar.Date) State {
	t.Helper()
	state, err := WhatInSeason(prev, this, next, date)
	if err != nil {
		t.Fatalf("WhatInSeason(%v) = %v", date, err)
	}
	return state
}

// everyDay is each day of a season at a place, first to last.
func everyDay(at calendar.Place, year int) []calendar.Date {
	first := day(year, time.January, 1)
	if !at.North() {
		first = day(year, time.July, 1)
	}
	var days []calendar.Date
	for d := first; For(at, d) == year; d = d.AddDays(1) {
		days = append(days, d)
	}
	return days
}

// foliageCase is a date and the foliage expected on it.
type foliageCase struct {
	on   calendar.Date
	want Foliage
}

// floweringCase is a date and the flowering expected on it.
type floweringCase struct {
	on   calendar.Date
	want Flowering
}

// checkFoliage compares each case's foliage, asking of the seasons
// around its date in the run.
func checkFoliage(t *testing.T, run []*Season, cases []foliageCase) {
	t.Helper()
	for _, c := range cases {
		prev, this, next := around(run, c.on)
		got := ask(t, prev, this, next, c.on).Foliage
		if !foliageEqual(got, c.want) {
			t.Errorf("%v: foliage\n got %+v\nwant %+v", c.on, got, c.want)
		}
	}
}

// checkFlowering compares each case's flowering, asking of the seasons
// around its date in the run.
func checkFlowering(t *testing.T, run []*Season, cases []floweringCase) {
	t.Helper()
	for _, c := range cases {
		prev, this, next := around(run, c.on)
		got := ask(t, prev, this, next, c.on).Flowering
		if got != c.want {
			t.Errorf("%v: flowering\n got %+v\nwant %+v", c.on, got, c.want)
		}
	}
}

// foliageEqual compares two foliage answers field by field.
func foliageEqual(a, b Foliage) bool {
	return a.Stage == b.Stage && a.From == b.From && a.To == b.To &&
		slices.Equal(a.Possible, b.Possible)
}
