package season

// Unit tests and anti-tests for the rules, one rule to a test. Each says
// what breaking its rule would look like, and checks the negative case.

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// TestForNamesTheSeason checks which season a date belongs to. Broken by
// using the calendar year in the south, 1 January 2026 would belong to
// 2026; broken by shifting the north too, 30 June 2025 would be 2024.
func TestForNamesTheSeason(t *testing.T) {
	cases := []struct {
		at   calendar.Place
		on   calendar.Date
		want int
	}{
		{washington, day(2025, time.January, 1), 2025},
		{washington, day(2025, time.June, 30), 2025},
		{washington, day(2025, time.July, 1), 2025},
		{washington, day(2025, time.December, 31), 2025},
		{sydney, day(2025, time.June, 30), 2024},
		{sydney, day(2025, time.July, 1), 2025},
		{sydney, day(2025, time.December, 31), 2025},
		{sydney, day(2026, time.January, 1), 2025},
		{sydney, day(2026, time.June, 30), 2025},
	}
	for _, c := range cases {
		if got := For(c.at, c.on); got != c.want {
			t.Errorf("For(%v, %v) = %d, want %d", c.at, c.on, got, c.want)
		}
	}
}

// TestDriverWindowCountsTheWinter checks each season's weather window,
// leap years included. Broken, the window would start at the season's
// own start and miss the winter's chilling, or end before the season
// does.
func TestDriverWindowCountsTheWinter(t *testing.T) {
	cases := []struct {
		at          calendar.Place
		year        int
		first, last calendar.Date
	}{
		{washington, 2025,
			day(2024, time.September, 1), day(2025, time.December, 31)},
		{washington, 2024,
			day(2023, time.September, 1), day(2024, time.December, 31)},
		{sydney, 2025,
			day(2025, time.March, 1), day(2026, time.June, 30)},
		{sydney, 2027,
			day(2027, time.March, 1), day(2028, time.June, 30)},
	}
	for _, c := range cases {
		first, last := DriverWindow(c.at, c.year)
		if first != c.first || last != c.last {
			t.Errorf("DriverWindow(%v, %d) = %v to %v, want %v to %v",
				c.at, c.year, first, last, c.first, c.last)
		}
		days := everyDay(c.at, c.year)
		if days[0].Before(first) || days[len(days)-1].After(last) {
			t.Errorf("season %d runs outside its window", c.year)
		}
	}
}

// TestNeedsOnlyWhatCrosses checks when an answer needs a neighbour.
// Broken as always true, a July query would demand weather it does not
// use; broken as always false, dormancy would lose its start or end.
func TestNeedsOnlyWhatCrosses(t *testing.T) {
	_, s, _ := northern()
	colourless := without(s, Colour, NoModel)
	cases := []struct {
		season     *Season
		on         calendar.Date
		prev, next bool
	}{
		{s, day(2025, time.July, 15), false, false},
		{s, day(2025, time.February, 1), true, false},
		{s, day(2025, time.March, 20), false, false},
		{s, day(2025, time.November, 14), false, false},
		{s, day(2025, time.November, 15), false, true},
		{s, day(2025, time.December, 31), false, true},
		{colourless, day(2025, time.October, 1), false, false},
		{peakOnly(), day(2025, time.April, 1), true, true},
	}
	for _, c := range cases {
		prev, next := Needs(*c.season, c.on)
		if prev != c.prev || next != c.next {
			t.Errorf("Needs(%v) = %v, %v, want %v, %v",
				c.on, prev, next, c.prev, c.next)
		}
	}
}

// TestNeedsAgreesWithTheAnswer asks every day of a season with its
// neighbours, and again with only the neighbours Needs names. The two
// answers are the same; and where Needs names one, leaving it out
// changes the answer. Broken by naming too few, the first half fails;
// by naming too many, the second.
func TestNeedsAgreesWithTheAnswer(t *testing.T) {
	p, s, n := northern()
	variants := map[string]*Season{
		"whole":      s,
		"colourless": without(s, Colour, NoModel),
		"inverted":   moved(s, LeafFall, day(2025, time.September, 20)),
		"tied":       moved(s, Colour, day(2025, time.October, 18)),
		"peak only":  peakOnly(),
	}
	for name, v := range variants {
		for _, d := range everyDay(washington, 2025) {
			needPrev, needNext := Needs(*v, d)
			full := ask(t, p, v, n, d)
			prev, next := p, n
			if !needPrev {
				prev = nil
			}
			if !needNext {
				next = nil
			}
			if trimmed := ask(t, prev, v, next, d); !reflect.DeepEqual(
				full, trimmed) {
				t.Fatalf("%s %v: without unneeded seasons\n%+v\n%+v",
					name, d, trimmed, full)
			}
			if needPrev && reflect.DeepEqual(full, ask(t, nil, v, n, d)) {
				t.Fatalf("%s %v: prev named but unused", name, d)
			}
			if needNext && reflect.DeepEqual(full, ask(t, p, v, nil, d)) {
				t.Fatalf("%s %v: next named but unused", name, d)
			}
		}
	}
}

// TestEveryDayIsHalfOpen walks a whole season with every event known.
// Every day has a stage, and each known boundary satisfies from <= day <
// to. Broken as closed intervals, a transition day would sit before its
// from; broken as open starts, a day would sit on its to.
func TestEveryDayIsHalfOpen(t *testing.T) {
	p, s, n := northern()
	for _, d := range everyDay(washington, 2025) {
		state := ask(t, p, s, n, d)
		f, b := state.Foliage, state.Flowering
		if f.Stage == LeafStageUnknown || b.Status == BloomUnknown {
			t.Fatalf("%v: unknown with every event known: %+v", d, state)
		}
		if !f.From.Known || !f.To.Known || f.Possible != nil {
			t.Fatalf("%v: foliage boundaries %+v", d, f)
		}
		for _, from := range []Boundary{f.From, b.From} {
			if from.Known && from.Estimate.Day.After(d) {
				t.Errorf("%v: starts on %v, after", d, from.Estimate.Day)
			}
		}
		for _, to := range []Boundary{f.To, b.To} {
			if to.Known && !to.Estimate.Day.After(d) {
				t.Errorf("%v: ends on %v, not after", d, to.Estimate.Day)
			}
		}
	}
}

// TestNothingIsGuessed leaves colour with no model, and end-bloom with
// its threshold never met. On the days those events could fall, the
// stage is unknown with the known boundaries kept; on the days they
// cannot, it is known. Broken by guessing, 1 October would have a stage;
// broken by spreading the unknown, 14 May would lose its stage.
func TestNothingIsGuessed(t *testing.T) {
	p, s, n := northern()
	colourless := without(s, Colour, NoModel)
	colourless = without(colourless, EndBloom, ThresholdNotMet)
	run := []*Season{p, colourless, n}
	either := Foliage{Stage: LeafStageUnknown,
		Possible: []LeafStage{InFullLeaf, Colouring},
		From:     known(s, FullLeaf), To: known(s, LeafFall)}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.May, 14), Foliage{Stage: LeafOut,
			From: known(s, FirstLeaf), To: known(s, FullLeaf)}},
		{day(2025, time.May, 15), either},
		{day(2025, time.October, 1), either},
		{day(2025, time.October, 17), either},
		{day(2025, time.October, 18), Foliage{Stage: Falling,
			From: known(s, LeafFall), To: known(s, Bare)}},
	})
	neverEnds := unknown(EndBloom, ThresholdNotMet)
	inBloom := Flowering{
		Status: InBloom, From: known(s, FirstBloom), To: neverEnds}
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.March, 24),
			Flowering{Status: PreBloom, To: known(s, FirstBloom)}},
		{day(2025, time.March, 25), inBloom},
		{day(2025, time.April, 1), inBloom},
		{day(2025, time.April, 2), Flowering{Status: BloomUnknown,
			From: known(s, PeakBloom), To: neverEnds}},
	})
}

// TestPeakOnly has only peak-bloom modelled, the rest absent from both
// maps. The peak day is in bloom with both boundaries no_model; every
// other day is unknown. Broken by treating the peak as a boundary, the
// peak day would start from it; broken by dropping the rule, the peak
// day would be unknown; broken by spreading it, the day after would be
// in bloom. With no previous season, its bare is unknown and the foliage
// could be any stage, dormant last.
func TestPeakOnly(t *testing.T) {
	s := peakOnly()
	run := []*Season{s}
	peak := known(s, PeakBloom)
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.March, 31),
			Flowering{Status: BloomUnknown, To: peak}},
		{day(2025, time.April, 1), Flowering{Status: InBloom,
			From: unknown(FirstBloom, NoModel),
			To:   unknown(EndBloom, NoModel)}},
		{day(2025, time.April, 2), Flowering{Status: BloomUnknown,
			From: peak, To: unknown(EndBloom, NoModel)}},
	})
	anyStage := []LeafStage{
		BudBreaking, LeafOut, InFullLeaf, Colouring, Falling, Dormant}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.April, 1), Foliage{Stage: LeafStageUnknown,
			Possible: anyStage,
			From:     unknown(Bare, MissingClimate),
			To:       unknown(BudBreak, NoModel)}},
	})
}

// TestTheDayRuleHoldsOnlyForBareAndPeak checks that taking an unknown
// event as later than a known one, on the known one's own day, is kept
// to bare and peak-bloom. Broken by applying it to every event, the
// full-leaf day with colour unknown would be in full leaf, and the
// first-bloom day with end-bloom unknown would be in bloom.
func TestTheDayRuleHoldsOnlyForBareAndPeak(t *testing.T) {
	p, s, n := northern()
	colourless := without(s, Colour, NoModel)
	state := ask(t, p, colourless, n, day(2025, time.May, 15))
	if state.Foliage.Stage != LeafStageUnknown {
		t.Errorf("full-leaf day = %v, want unknown", state.Foliage.Stage)
	}
	firstOnly := without(s, PeakBloom, NoModel)
	firstOnly = without(firstOnly, EndBloom, NoModel)
	state = ask(t, p, firstOnly, n, day(2025, time.March, 25))
	if state.Flowering.Status != BloomUnknown {
		t.Errorf("first-bloom day = %v, want unknown",
			state.Flowering.Status)
	}
	state = ask(t, p, firstOnly, n, day(2025, time.March, 24))
	if state.Flowering.Status != PreBloom {
		t.Errorf("before first-bloom = %v", state.Flowering.Status)
	}
}

// TestInvertedFoliageAndOrder has leaf-fall fitted before colour, and
// end-bloom before first-bloom. The days the foliage pair disagrees on
// are unknown, with every stage they span possible, and the conflicts
// are named foliage first, each in canonical order. Broken by swapping,
// 22 September would be colouring; broken in order, the list would
// differ.
func TestInvertedFoliageAndOrder(t *testing.T) {
	p, s, n := northern()
	inverted := moved(s, LeafFall, day(2025, time.September, 20))
	inverted = moved(inverted, EndBloom, day(2025, time.March, 22))
	run := []*Season{p, inverted, n}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.September, 19), Foliage{Stage: InFullLeaf,
			From: known(s, FullLeaf), To: known(s, Colour)}},
		{day(2025, time.September, 22), Foliage{Stage: LeafStageUnknown,
			Possible: []LeafStage{InFullLeaf, Colouring, Falling},
			From:     known(s, Colour),
			To:       known(inverted, LeafFall)}},
		{day(2025, time.September, 25), Foliage{Stage: Falling,
			From: known(inverted, LeafFall), To: known(s, Bare)}},
	})
	want := []Conflict{
		{Earlier: Colour, Later: LeafFall},
		{Earlier: FirstBloom, Later: EndBloom},
		{Earlier: PeakBloom, Later: EndBloom},
	}
	got := ask(t, p, inverted, n, day(2025, time.July, 1)).Conflicts
	if !slices.Equal(got, want) {
		t.Errorf("conflicts = %v, want %v", got, want)
	}
}

// TestRefusals checks each error, and that the same call with the fault
// mended succeeds. Broken, a season from another plant, place or year
// would answer as if it were this one's.
func TestRefusals(t *testing.T) {
	p, s, n := northern()
	july := day(2025, time.July, 15)
	otherPlant := copySeason(p)
	otherPlant.Species = "another plant"
	otherPlace := copySeason(n)
	otherPlace.Place = sydney
	equator := copySeason(s)
	equator.Place.Latitude = 0
	cases := []struct {
		name             string
		prev, this, next *Season
		on               calendar.Date
		want             error
	}{
		{"no such day", p, s, n, day(2025, time.February, 29),
			ErrInvalidDate},
		{"no season", p, nil, n, july, ErrInvalidSeasons},
		{"another plant", otherPlant, s, n, july, ErrInvalidSeasons},
		{"another place", p, s, otherPlace, july, ErrInvalidSeasons},
		{"prev not before", n, s, nil, july, ErrInvalidSeasons},
		{"next not after", nil, s, p, july, ErrInvalidSeasons},
		{"another season's day", p, s, n, day(2026, time.January, 1),
			ErrInvalidSeasons},
		{"the equator", nil, equator, nil, july, calendar.ErrInvalidPlace},
	}
	for _, c := range cases {
		_, err := WhatInSeason(c.prev, c.this, c.next, c.on)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := WhatInSeason(p, s, n, july); err != nil {
		t.Errorf("mended: %v", err)
	}
}

// TestStateIsTheCallersOwn changes everything a State holds by reference
// and asks again. Broken by sharing, the season or the next answer would
// carry the change.
func TestStateIsTheCallersOwn(t *testing.T) {
	p, s, _ := northern()
	inverted := moved(s, EndBloom, day(2025, time.March, 22))
	december := day(2025, time.December, 1)
	state := ask(t, p, inverted, nil, december)
	state.Events[BudBreak] = Estimate{}
	delete(state.Events, Bare)
	state.Cites[0] = "changed"
	state.Foliage.Possible[0] = Falling
	state.Conflicts[0] = Conflict{}
	if inverted.Events[BudBreak].Day != day(2025, time.March, 20) {
		t.Errorf("season's events changed")
	}
	if _, ok := inverted.Events[Bare]; !ok || inverted.Cites[0] != "fixture" {
		t.Errorf("season's events or cites changed")
	}
	again := ask(t, p, inverted, nil, december)
	if again.Foliage.Possible[0] != Dormant || again.Cites[0] != "fixture" {
		t.Errorf("a second answer changed: %+v", again)
	}
	first := Conflict{Earlier: FirstBloom, Later: EndBloom}
	if again.Conflicts[0] != first || len(again.Events) != len(s.Events) {
		t.Errorf("a second answer changed: %+v", again)
	}
}
