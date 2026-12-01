package season

// The rules that answer for one date from seasons already computed.
//
// For and DriverWindow say which season a date belongs to and which days
// of weather that season needs. Needs says whether an answer reaches into
// the neighbouring seasons, so a caller computes them only when it does.
// WhatInSeason reads the foliage and flowering tracks for one date.

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// ErrInvalidDate means the date asked about is not on the calendar.
var ErrInvalidDate = errors.New("season: not a calendar date")

// ErrInvalidSeasons means the seasons given cannot answer for the date:
// there is no season, a neighbour is another plant, place or year, or the
// date belongs to another season.
var ErrInvalidSeasons = errors.New("season: seasons that cannot answer")

const (
	// southernStart is the month a southern season begins.
	southernStart = time.July
	// southernEnd is the month, in the year after, a southern season's
	// drivers end.
	southernEnd = time.June
	// southernDriverStart is the month a southern season's drivers begin.
	southernDriverStart = time.March
	// northernDriverStart is the month, in the year before, a northern
	// season's drivers begin.
	northernDriverStart = time.September
	// firstOfMonth is the day a month begins.
	firstOfMonth = 1
	// yearBefore and yearAfter are a neighbouring season's year offset.
	yearBefore, yearAfter = -1, 1
)

// leafStagesAfter is the stage each foliage event begins, in FoliageOrder.
var leafStagesAfter = []LeafStage{
	BudBreaking, LeafOut, InFullLeaf, Colouring, Falling, Dormant}

// bloomStatuses is the flowering track's statuses, one between each pair
// of its marks: the season's start, its three events, the season's end.
var bloomStatuses = []BloomStatus{PreBloom, InBloom, InBloom, PostBloom}

// For is the season a date belongs to at a place. In the north it is the
// calendar year. In the south a season begins on 1 July, so a date before
// July belongs to the season of the year before.
func For(at calendar.Place, on calendar.Date) int {
	if at.North() || on.Month >= southernStart {
		return on.Year
	}
	return on.Year + yearBefore
}

// DriverWindow is the first and last day of weather a season needs,
// starting early enough to count the winter's chilling: in the north 1
// September of the year before to 31 December, in the south 1 March to 30
// June of the year after.
func DriverWindow(at calendar.Place, year int) (first, last calendar.Date) {
	if at.North() {
		first = monthStart(year+yearBefore, northernDriverStart)
		return first, monthEnd(year, time.December)
	}
	first = monthStart(year, southernDriverStart)
	return first, monthEnd(year+yearAfter, southernEnd)
}

// monthStart is the first day of a month.
func monthStart(year int, month time.Month) calendar.Date {
	return calendar.Date{Year: year, Month: month, Day: firstOfMonth}
}

// monthEnd is the last day of a month.
func monthEnd(year int, month time.Month) calendar.Date {
	last := calendar.DaysIn(year, month)
	return calendar.Date{Year: year, Month: month, Day: last}
}

// Needs reports whether answering for the date needs the previous season
// and the next. The previous one is needed when no foliage event of this
// season is known on or before the date, the next one when none is known
// after it. Flowering never reaches into a neighbour.
func Needs(this Season, on calendar.Date) (prev, next bool) {
	prev, next = true, true
	for _, e := range FoliageOrder {
		estimate, ok := this.Events[e]
		if !ok {
			continue
		}
		if estimate.Day.After(on) {
			next = false
		} else {
			prev = false
		}
	}
	return prev, next
}

// WhatInSeason answers for one date from seasons already computed. prev
// and next may be nil; a boundary that needs a missing one is unknown for
// missing_climate. Stages are half-open and ties follow canonical order.
//
// An unknown event leaves the stage unknown with the known boundaries
// kept. Events out of canonical order are named as conflicts, and the
// days they disagree on are unknown, bounded by the pair.
//
// Dormant runs from the previous season's bare to this season's
// bud-break, and from this season's bare to the next season's bud-break.
// It is known only from a known bare.
//
// On a known bare or peak-bloom day, an unknown event after it is taken
// to fall later. Pre-bloom begins and post-bloom ends at the season's
// edge, which is the zero Boundary. The State's maps and slices are its
// own.
func WhatInSeason(prev, this, next *Season, on calendar.Date) (State, error) {
	if err := check(prev, this, next, on); err != nil {
		return State{}, err
	}
	prev, next = trim(prev, this, next, on)
	return State{
		Species:    this.Species,
		Place:      this.Place,
		On:         on,
		Foliage:    foliageOn(prev, this, next, on),
		Flowering:  floweringOn(this, on),
		Events:     maps.Clone(this.Events),
		Conflicts:  conflicts(this),
		Provenance: this.Provenance,
		Cites:      slices.Clone(this.Cites),
	}, nil
}

// trim drops the neighbours an answer for the date does not need, so an
// answer never depends on a season Needs did not name.
func trim(prev, this, next *Season, on calendar.Date) (*Season, *Season) {
	needPrev, needNext := Needs(*this, on)
	if !needPrev {
		prev = nil
	}
	if !needNext {
		next = nil
	}
	return prev, next
}

// foliageOn is the foliage on the date. A From with no answer is the
// previous season's bare, the only mark a reading can start from without
// passing it. Dormancy is known only from a known bare, so then the stage
// is unknown, from that bare and its reason.
//
// It could be any stage from the previous season's last known foliage
// event onward: the same bracket as anywhere else, across the season line.
func foliageOn(prev, this, next *Season, on calendar.Date) Foliage {
	r := foliageTrack(prev, this, next).read(on, LeafStageUnknown)
	f := Foliage{
		Stage: r.stage, Possible: r.possible, From: r.from, To: r.to}
	if !f.From.Known {
		f.Stage = LeafStageUnknown
		since := sinceLastKnown(prev)
		f.Possible = unique(slices.Concat(since, f.Possible))
	}
	return f
}

// sinceLastKnown is the foliage stages from the previous season's last
// known foliage event to dormancy, in canonical order, dormant last. With
// no foliage event known, or no previous season, it is every stage.
func sinceLastKnown(prev *Season) []LeafStage {
	last := 0
	for i, e := range FoliageOrder {
		if boundaryOf(prev, e).Known {
			last = i
		}
	}
	return leafStagesAfter[last:]
}

// floweringOn is the flowering on the date.
func floweringOn(this *Season, on calendar.Date) Flowering {
	r := floweringTrack(this).read(on, BloomUnknown)
	return Flowering{Status: r.stage, From: r.from, To: r.to}
}

// check refuses a date not on the calendar, a missing season, a place
// gophernology does not answer for, a date in another season, and
// neighbours that are another plant, place or year.
func check(prev, this, next *Season, on calendar.Date) error {
	if !on.Valid() {
		return fmt.Errorf("%w: %v", ErrInvalidDate, on)
	}
	if this == nil {
		return fmt.Errorf(
			"%w: no season to answer from", ErrInvalidSeasons,
		)
	}
	if err := this.Place.Validate(); err != nil {
		return err
	}
	if year := For(this.Place, on); year != this.Year {
		return fmt.Errorf("%w: %v belongs to season %d, not %d",
			ErrInvalidSeasons, on, year, this.Year)
	}
	if err := neighbour(this, prev, yearBefore); err != nil {
		return err
	}
	return neighbour(this, next, yearAfter)
}

// neighbour refuses a season beside this one that is another plant,
// place or year. A missing neighbour is not refused.
func neighbour(this, other *Season, offset int) error {
	switch {
	case other == nil:
		return nil
	case other.Species != this.Species:
		return fmt.Errorf("%w: %q beside %q",
			ErrInvalidSeasons, other.Species, this.Species)
	case other.Place != this.Place:
		return fmt.Errorf("%w: a season at %+v beside one at %+v",
			ErrInvalidSeasons, other.Place, this.Place)
	case other.Year != this.Year+offset:
		return fmt.Errorf("%w: season %d beside season %d",
			ErrInvalidSeasons, other.Year, this.Year)
	}
	return nil
}

// conflicts is every pair of this season's known events, on either
// track, whose days run against canonical order: foliage first, each
// pair in canonical order. A tie is not a conflict.
func conflicts(this *Season) []Conflict {
	var found []Conflict
	for _, order := range [][]Event{FoliageOrder, FloweringOrder} {
		for i, earlier := range order {
			for _, later := range order[i+1:] {
				if inverted(this, earlier, later) {
					pair := Conflict{earlier, later}
					found = append(found, pair)
				}
			}
		}
	}
	return found
}

// inverted reports whether both events are known and the later one in
// canonical order falls on an earlier day.
func inverted(s *Season, earlier, later Event) bool {
	first, firstKnown := s.Events[earlier]
	second, secondKnown := s.Events[later]
	return firstKnown && secondKnown && second.Day.Before(first.Day)
}

// boundaryOf is the boundary one event of a season makes. A missing
// season gives missing_climate, and an event in neither of a season's
// maps gives no_model.
func boundaryOf(s *Season, e Event) Boundary {
	if s == nil {
		return Boundary{Event: e, Reason: MissingClimate}
	}
	if estimate, ok := s.Events[e]; ok {
		return Boundary{Event: e, Known: true, Estimate: estimate}
	}
	if reason, ok := s.Unknown[e]; ok {
		return Boundary{Event: e, Reason: reason}
	}
	return Boundary{Event: e, Reason: NoModel}
}

// mark is one boundary on a track.
type mark struct {
	boundary Boundary
	// holds is true for bare and peak-bloom: on the mark's own day, an
	// unknown mark after it is taken to fall later. Bud-break does not
	// follow bare on the same day, and a peak is in bloom.
	holds bool
}

// marksOf is the marks a season's events make, in the order given.
func marksOf(s *Season, order []Event) []mark {
	marks := make([]mark, 0, len(order))
	for _, e := range order {
		holds := e == Bare || e == PeakBloom
		marks = append(marks, mark{
			boundary: boundaryOf(s, e), holds: holds,
		})
	}
	return marks
}

// track is one track's marks in canonical order, and the stage between
// each pair: stage i runs from mark i to mark i + 1. The first mark is
// always passed and the last never is; they are the track's edges.
type track[S comparable] struct {
	marks  []mark
	stages []S
}

// foliageTrack runs from the previous season's bare, through this
// season's foliage events and the next season's, to an edge past them.
func foliageTrack(prev, this, next *Season) track[LeafStage] {
	marks := marksOf(prev, []Event{Bare})
	marks = append(marks, marksOf(this, FoliageOrder)...)
	marks = append(marks, marksOf(next, FoliageOrder)...)
	beyond := Boundary{Event: BudBreak, Reason: MissingClimate}
	marks = append(marks, mark{boundary: beyond})
	stages := slices.Concat(
		[]LeafStage{Dormant}, leafStagesAfter, leafStagesAfter)
	return track[LeafStage]{marks: marks, stages: stages}
}

// floweringTrack runs from the season's start, through its flowering
// events, to its end. The edges are the zero Boundary.
func floweringTrack(this *Season) track[BloomStatus] {
	marks := []mark{{}}
	marks = append(marks, marksOf(this, FloweringOrder)...)
	marks = append(marks, mark{})
	return track[BloomStatus]{marks: marks, stages: bloomStatuses}
}

// reading is where a date falls on a track: its stage, or the unknown
// stage and the stages it could be, and the boundaries around it.
type reading[S comparable] struct {
	stage    S
	possible []S
	from, to Boundary
}

// read is the date's place on the track. Between the last mark passed
// and the first not passed, one stage is the answer; several are
// unknown, between the known marks, or the first unresolved one; marks
// passed out of order are unknown, between the pair.
func (t track[S]) read(on calendar.Date, unknown S) reading[S] {
	low, high := t.bracket(on)
	if high < low {
		return reading[S]{stage: unknown, possible: t.span(high-1, low),
			from: t.marks[high].boundary, to: t.marks[low].boundary}
	}
	if first, last, ok := t.run(low, high-1); ok {
		return reading[S]{
			stage: t.stages[low],
			from:  t.marks[first].boundary,
			to:    t.marks[last+1].boundary,
		}
	}
	to := t.marks[high].boundary
	if !to.Known {
		to = t.marks[low+1].boundary
	}
	return reading[S]{stage: unknown, possible: t.span(low, high-1),
		from: t.marks[low].boundary, to: to}
}

// bracket is the last mark the date has passed and the first it has not,
// counting only marks with a known day between the edges. A date on a
// mark's day has passed it. On a holding mark's day, an unknown mark
// after it has not been passed.
func (t track[S]) bracket(on calendar.Date) (low, high int) {
	edge := len(t.marks) - 1
	high = edge
	for i := edge - 1; i > 0; i-- {
		b := t.marks[i].boundary
		switch {
		case !b.Known:
		case b.Estimate.Day.After(on):
			high = i
		case low == 0:
			low = i
		}
	}
	held := t.marks[low]
	if held.holds && held.boundary.Estimate.Day == on &&
		!t.marks[low+1].boundary.Known {
		high = min(high, low+1)
	}
	return low, high
}

// run reports whether the stages first to last are all one stage, and
// widens them to the whole run of that stage.
func (t track[S]) run(first, last int) (int, int, bool) {
	for _, s := range t.stages[first : last+1] {
		if s != t.stages[first] {
			return 0, 0, false
		}
	}
	for first > 0 && t.stages[first-1] == t.stages[first] {
		first--
	}
	for last+1 < len(t.stages) && t.stages[last+1] == t.stages[last] {
		last++
	}
	return first, last, true
}

// span is the stages first to last, each once, in track order.
func (t track[S]) span(first, last int) []S {
	return unique(t.stages[first : last+1])
}

// unique is the stages each once, in the order they are first met.
func unique[S comparable](stages []S) []S {
	var once []S
	for _, s := range stages {
		if !slices.Contains(once, s) {
			once = append(once, s)
		}
	}
	return once
}
