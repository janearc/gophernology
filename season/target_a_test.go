package season

// Acceptance target A: a synthetic season, every event present, from the
// previous season's bare in late 2024 through 2025. Each test says what
// breaking its rule would look like, and checks the negative case beside
// the positive one.

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

// TestTargetAFoliageOnEveryTransition checks the foliage stage on every
// transition day and the day before it. Stages are half-open: a stage is
// in force on its first day and not on the day the next begins. Broken
// as closed intervals, each transition day would answer the stage
// before; broken as open starts, each day before would answer the stage
// after. Both kinds of row are here.
func TestTargetAFoliageOnEveryTransition(t *testing.T) {
	p, s, n := northern()
	run := []*Season{p, s, n}
	dormantBefore := Foliage{
		Stage: Dormant, From: known(p, Bare), To: known(s, BudBreak)}
	dormantAfter := Foliage{
		Stage: Dormant, From: known(s, Bare), To: known(n, BudBreak)}
	budBreaking := Foliage{
		Stage: BudBreaking, From: known(s, BudBreak), To: known(s, FirstLeaf)}
	leafOut := Foliage{
		Stage: LeafOut, From: known(s, FirstLeaf), To: known(s, FullLeaf)}
	fullLeaf := Foliage{
		Stage: InFullLeaf, From: known(s, FullLeaf), To: known(s, Colour)}
	colouring := Foliage{
		Stage: Colouring, From: known(s, Colour), To: known(s, LeafFall)}
	falling := Foliage{
		Stage: Falling, From: known(s, LeafFall), To: known(s, Bare)}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.March, 19), dormantBefore},
		{day(2025, time.March, 20), budBreaking},
		{day(2025, time.April, 1), budBreaking},
		{day(2025, time.April, 2), leafOut},
		{day(2025, time.May, 14), leafOut},
		{day(2025, time.May, 15), fullLeaf},
		{day(2025, time.September, 24), fullLeaf},
		{day(2025, time.September, 25), colouring},
		{day(2025, time.October, 17), colouring},
		{day(2025, time.October, 18), falling},
		{day(2025, time.November, 14), falling},
		{day(2025, time.November, 15), dormantAfter},
		{day(2026, time.March, 21), dormantAfter},
		{day(2026, time.March, 22), Foliage{Stage: BudBreaking,
			From: known(n, BudBreak), To: known(n, FirstLeaf)}},
	})
}

// TestTargetAFloweringOnEveryTransition checks the bloom status on every
// flowering transition day and the day before it. Peak bloom is inside
// the bloom, not a boundary of it: broken, the peak day would answer
// From peak-bloom. Pre-bloom starts and post-bloom ends at the season's
// edge.
func TestTargetAFloweringOnEveryTransition(t *testing.T) {
	p, s, n := northern()
	run := []*Season{p, s, n}
	inBloom := Flowering{
		Status: InBloom, From: known(s, FirstBloom), To: known(s, EndBloom)}
	postBloom := Flowering{Status: PostBloom, From: known(s, EndBloom)}
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.January, 1),
			Flowering{Status: PreBloom, To: known(s, FirstBloom)}},
		{day(2025, time.March, 24),
			Flowering{Status: PreBloom, To: known(s, FirstBloom)}},
		{day(2025, time.March, 25), inBloom},
		{day(2025, time.March, 31), inBloom},
		{day(2025, time.April, 1), inBloom},
		{day(2025, time.April, 9), inBloom},
		{day(2025, time.April, 10), postBloom},
		{day(2025, time.December, 31), postBloom},
		{day(2026, time.January, 1),
			Flowering{Status: PreBloom, To: known(n, FirstBloom)}},
	})
}

// TestTargetADormancyAcrossTheNewYear checks that dormancy runs from the
// previous season's bare, across 1 January, to this season's bud-break,
// with the same boundaries whichever season is asked. Broken, the days
// after the new year would lose their start (unknown, or this season's
// own bare), and the day before bare or the bud-break day would read as
// dormant.
func TestTargetADormancyAcrossTheNewYear(t *testing.T) {
	p, s, n := northern()
	run := []*Season{p, s, n}
	dormant := Foliage{
		Stage: Dormant, From: known(p, Bare), To: known(s, BudBreak)}
	checkFoliage(t, run, []foliageCase{
		{day(2024, time.November, 19), Foliage{Stage: Falling,
			From: known(p, LeafFall), To: known(p, Bare)}},
		{day(2024, time.November, 20), dormant},
		{day(2024, time.December, 31), dormant},
		{day(2025, time.January, 1), dormant},
		{day(2025, time.March, 19), dormant},
		{day(2025, time.March, 20), Foliage{Stage: BudBreaking,
			From: known(s, BudBreak), To: known(s, FirstLeaf)}},
	})
}

// TestTargetATwoTransitionsOnOneDay puts colour and leaf-fall on one day,
// and peak and end of bloom on another. Ties resolve in canonical order,
// so the stage between them is never in force. Broken in reverse order,
// 18 October would answer colouring; broken as a conflict, the state
// would name one.
func TestTargetATwoTransitionsOnOneDay(t *testing.T) {
	p, s, n := northern()
	tied := moved(s, Colour, day(2025, time.October, 18))
	tied = moved(tied, PeakBloom, day(2025, time.April, 10))
	run := []*Season{p, tied, n}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.October, 17), Foliage{Stage: InFullLeaf,
			From: known(tied, FullLeaf), To: known(tied, Colour)}},
		{day(2025, time.October, 18), Foliage{Stage: Falling,
			From: known(tied, LeafFall), To: known(tied, Bare)}},
	})
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.April, 9), Flowering{Status: InBloom,
			From: known(tied, FirstBloom), To: known(tied, EndBloom)}},
		{day(2025, time.April, 10), Flowering{Status: PostBloom,
			From: known(tied, EndBloom)}},
	})
	for _, d := range everyDay(washington, 2025) {
		state := ask(t, p, tied, n, d)
		if state.Foliage.Stage == Colouring {
			t.Errorf("%v: colouring is in force, between a tie", d)
		}
		if state.Conflicts != nil {
			t.Fatalf("%v: a tie named as conflicts %v", d, state.Conflicts)
		}
	}
}

// TestTargetAInvertedPair has end-bloom fitted three days before
// first-bloom. The conflict is named, the raw dates stay, and the days
// the two disagree on are unknown, bounded by the pair. Broken by
// swapping, 22 March would be in bloom; broken by ignoring, the state
// would name no conflict; broken by guessing, the days between would
// have a status. Outside the pair's disagreement the status is known.
func TestTargetAInvertedPair(t *testing.T) {
	p, s, n := northern()
	inverted := without(s, PeakBloom, NoModel)
	inverted = moved(inverted, EndBloom, day(2025, time.March, 22))
	run := []*Season{p, inverted, n}
	disputed := Flowering{Status: BloomUnknown,
		From: known(inverted, FirstBloom), To: known(inverted, EndBloom)}
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.March, 21), Flowering{Status: PreBloom,
			To: known(inverted, FirstBloom)}},
		{day(2025, time.March, 22), disputed},
		{day(2025, time.March, 24), disputed},
		{day(2025, time.March, 25), Flowering{Status: PostBloom,
			From: known(inverted, EndBloom)}},
	})
	want := []Conflict{{Earlier: FirstBloom, Later: EndBloom}}
	for _, d := range []int{22, 25} {
		state := ask(t, p, inverted, n, day(2025, time.March, d))
		if !slices.Equal(state.Conflicts, want) {
			t.Errorf("conflicts = %v, want %v", state.Conflicts, want)
		}
		end, first := state.Events[EndBloom], state.Events[FirstBloom]
		if end.Day != day(2025, time.March, 22) ||
			first.Day != day(2025, time.March, 25) {
			t.Errorf("raw estimates changed: end %v, first %v",
				end.Day, first.Day)
		}
	}
	whole := ask(t, p, s, n, day(2025, time.March, 22))
	if whole.Conflicts != nil {
		t.Errorf("a season in order names conflicts %v", whole.Conflicts)
	}
}

// TestTargetAJulyWithoutNeighbours asks about July with neither
// neighbouring season. Every summer event is known, so the answer needs
// neither, and it is the answer the full run gives. Broken, the query
// would fail or name missing_climate.
func TestTargetAJulyWithoutNeighbours(t *testing.T) {
	p, s, n := northern()
	july := day(2025, time.July, 15)
	alone := ask(t, nil, s, nil, july)
	want := Foliage{
		Stage: InFullLeaf, From: known(s, FullLeaf), To: known(s, Colour)}
	if !foliageEqual(alone.Foliage, want) {
		t.Errorf("foliage = %+v, want %+v", alone.Foliage, want)
	}
	bloom := Flowering{Status: PostBloom, From: known(s, EndBloom)}
	if alone.Flowering != bloom {
		t.Errorf("flowering = %+v, want %+v", alone.Flowering, bloom)
	}
	if full := ask(t, p, s, n, july); !reflect.DeepEqual(alone, full) {
		t.Errorf("alone %+v\n full %+v", alone, full)
	}
	if prev, next := Needs(*s, july); prev || next {
		t.Errorf("Needs = %v, %v, want false, false", prev, next)
	}
}

// TestTargetAMissingNextSeason asks after bare with no next season. On
// the bare day the plant is dormant, its end unknown for missing_climate.
// After it, bud-break could have happened, so the stage is unknown and
// bare stays. Broken, the bare day would be unknown, or the day after
// dormant with no end; with the next season given, the day after is
// dormant to its bud-break.
func TestTargetAMissingNextSeason(t *testing.T) {
	p, s, n := northern()
	noWeather := unknown(BudBreak, MissingClimate)
	bareDay := ask(t, p, s, nil, day(2025, time.November, 15))
	want := Foliage{Stage: Dormant, From: known(s, Bare), To: noWeather}
	if !foliageEqual(bareDay.Foliage, want) {
		t.Errorf("bare day: %+v, want %+v", bareDay.Foliage, want)
	}
	anyStage := []LeafStage{
		Dormant, BudBreaking, LeafOut, InFullLeaf, Colouring, Falling}
	want = Foliage{Stage: LeafStageUnknown, Possible: anyStage,
		From: known(s, Bare), To: noWeather}
	for _, d := range []int{16, 30} {
		after := ask(t, p, s, nil, day(2025, time.November, d))
		if !foliageEqual(after.Foliage, want) {
			t.Errorf("after bare: %+v, want %+v", after.Foliage, want)
		}
		if _, ok := after.Events[Bare]; !ok {
			t.Errorf("bare is gone from the state's events")
		}
	}
	given := ask(t, p, s, n, day(2025, time.November, 16))
	want = Foliage{Stage: Dormant, From: known(s, Bare), To: known(n, BudBreak)}
	if !foliageEqual(given.Foliage, want) {
		t.Errorf("next given: %+v, want %+v", given.Foliage, want)
	}
}

// TestTargetAMissingPreviousSeason asks before bud-break with the
// previous season's bare unknown, for each reason, and with no previous
// season at all. Dormancy is known only from a known bare, so the stage
// is unknown from that bare and its reason.
//
// It could be any stage from the previous season's last known foliage
// event (leaf-fall here, or the start of the track when none is known)
// to bud-break, dormant last. Broken, it would answer dormant with an
// unknown start; with the bare known, it is dormant.
func TestTargetAMissingPreviousSeason(t *testing.T) {
	p, s, n := northern()
	february := day(2025, time.February, 1)
	every := []LeafStage{
		BudBreaking, LeafOut, InFullLeaf, Colouring, Falling, Dormant}
	sinceLeafFall := []LeafStage{Falling, Dormant}
	unknownFrom := func(possible []LeafStage, r Reason) Foliage {
		return Foliage{Stage: LeafStageUnknown, Possible: possible,
			From: unknown(Bare, r), To: known(s, BudBreak)}
	}
	type previousCase struct {
		name string
		prev *Season
		want Foliage
	}
	cases := []previousCase{
		{"no previous season", nil, unknownFrom(every, MissingClimate)}}
	for _, r := range []Reason{
		MissingClimate, ThresholdNotMet, NoModel, OutOfRange} {
		nothing := build(washington, 2024, schedule{}, r)
		cases = append(cases,
			previousCase{string(r) + ", leaf-fall known",
				without(p, Bare, r), unknownFrom(sinceLeafFall, r)},
			previousCase{string(r) + ", nothing known", nothing,
				unknownFrom(every, r)})
	}
	for _, c := range cases {
		got := ask(t, c.prev, s, n, february).Foliage
		if !foliageEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	given := ask(t, p, s, n, february)
	want := Foliage{Stage: Dormant, From: known(p, Bare), To: known(s, BudBreak)}
	if !foliageEqual(given.Foliage, want) {
		t.Errorf("prev given: %+v, want %+v", given.Foliage, want)
	}
}

// TestTargetASouthernSeason checks a season built from southern dates:
// 1 July 2025 to 30 June 2026, leaves out in September, down in May.
// Broken by a northern rule, 1 January 2026 would belong to season 2026
// and 30 June 2025 to season 2025.
func TestTargetASouthernSeason(t *testing.T) {
	p, s, n := southern()
	run := []*Season{p, s, n}
	dormantBefore := Foliage{
		Stage: Dormant, From: known(p, Bare), To: known(s, BudBreak)}
	dormantAfter := Foliage{
		Stage: Dormant, From: known(s, Bare), To: known(n, BudBreak)}
	fullLeaf := Foliage{
		Stage: InFullLeaf, From: known(s, FullLeaf), To: known(s, Colour)}
	checkFoliage(t, run, []foliageCase{
		{day(2025, time.May, 24), Foliage{Stage: Falling,
			From: known(p, LeafFall), To: known(p, Bare)}},
		{day(2025, time.June, 30), dormantBefore},
		{day(2025, time.July, 1), dormantBefore},
		{day(2025, time.September, 9), dormantBefore},
		{day(2025, time.September, 10), Foliage{Stage: BudBreaking,
			From: known(s, BudBreak), To: known(s, FirstLeaf)}},
		{day(2025, time.October, 25), fullLeaf},
		{day(2025, time.December, 31), fullLeaf},
		{day(2026, time.January, 1), fullLeaf},
		{day(2026, time.March, 19), fullLeaf},
		{day(2026, time.March, 20), Foliage{Stage: Colouring,
			From: known(s, Colour), To: known(s, LeafFall)}},
		{day(2026, time.May, 19), Foliage{Stage: Falling,
			From: known(s, LeafFall), To: known(s, Bare)}},
		{day(2026, time.May, 20), dormantAfter},
		{day(2026, time.June, 30), dormantAfter},
	})
	checkFlowering(t, run, []floweringCase{
		{day(2025, time.July, 1),
			Flowering{Status: PreBloom, To: known(s, FirstBloom)}},
		{day(2025, time.September, 14),
			Flowering{Status: PreBloom, To: known(s, FirstBloom)}},
		{day(2025, time.September, 15), Flowering{Status: InBloom,
			From: known(s, FirstBloom), To: known(s, EndBloom)}},
		{day(2025, time.October, 1),
			Flowering{Status: PostBloom, From: known(s, EndBloom)}},
		{day(2026, time.June, 30),
			Flowering{Status: PostBloom, From: known(s, EndBloom)}},
	})
	_, err := WhatInSeason(nil, s, nil, day(2025, time.June, 30))
	if !errors.Is(err, ErrInvalidSeasons) {
		t.Errorf("30 June 2025 of season 2025: %v", err)
	}
	for _, season := range run {
		first, last := DriverWindow(sydney, season.Year)
		for e, estimate := range season.Events {
			if estimate.Day.Before(first) || estimate.Day.After(last) {
				t.Errorf("season %d: %s on %v is outside %v to %v",
					season.Year, e, estimate.Day, first, last)
			}
		}
	}
}
