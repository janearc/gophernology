// Package season holds a plant's growing year at a place, and the rules
// that turn its dated events into the plant's state on any one day.
//
// Foliage and flowering are two tracks, each in its own canonical order.
// Stages are half-open, [from, to). Nothing is guessed: a stage bounded
// by an event with no answer is unknown, and says why.
package season

import (
	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/climate"
)

// Event is a dated transition in a plant's year.
type Event string

const (
	BudBreak   Event = "bud-break"   // first leaf buds open
	FirstLeaf  Event = "first-leaf"  // first leaves unfold
	FullLeaf   Event = "full-leaf"   // leaves reach full size
	Colour     Event = "colour"      // leaves begin to change colour
	LeafFall   Event = "leaf-fall"   // leaves begin to drop
	Bare       Event = "bare"        // the last leaf is down
	FirstBloom Event = "first-bloom" // first flowers open
	PeakBloom  Event = "peak-bloom"  // most flowers open
	EndBloom   Event = "end-bloom"   // last flowers fade
)

// FoliageOrder is the foliage track's canonical order.
var FoliageOrder = []Event{
	BudBreak, FirstLeaf, FullLeaf, Colour, LeafFall, Bare,
}

// FloweringOrder is the flowering track's canonical order.
var FloweringOrder = []Event{FirstBloom, PeakBloom, EndBloom}

// LeafStage is where the foliage is.
type LeafStage string

const (
	// Dormant runs from the season before's bare to bud-break.
	Dormant LeafStage = "dormant"
	// BudBreaking runs from bud-break to first-leaf.
	BudBreaking LeafStage = "bud-break"
	// LeafOut runs from first-leaf to full-leaf.
	LeafOut LeafStage = "leaf-out"
	// InFullLeaf runs from full-leaf to colour.
	InFullLeaf LeafStage = "full-leaf"
	// Colouring runs from colour to leaf-fall.
	Colouring LeafStage = "colouring"
	// Falling runs from leaf-fall to bare.
	Falling LeafStage = "leaf-fall"
	// LeafStageUnknown is when a bounding event has no answer.
	LeafStageUnknown LeafStage = "unknown"
)

// BloomStatus is where the flowering is.
type BloomStatus string

const (
	// PreBloom is before first-bloom.
	PreBloom BloomStatus = "pre-bloom"
	// InBloom runs from first-bloom to end-bloom.
	InBloom BloomStatus = "in-bloom"
	// PostBloom is from end-bloom.
	PostBloom BloomStatus = "post-bloom"
	// BloomUnknown is when a bounding event has no answer.
	BloomUnknown BloomStatus = "unknown"
)

// Reason is why an event or a boundary has no date.
type Reason string

const (
	// NoModel is when the species has no model for the event.
	NoModel Reason = "no_model"
	// ThresholdNotMet is when the model never crossed its threshold, or
	// its day falls outside the season's drivers.
	ThresholdNotMet Reason = "threshold_not_met"
	// MissingClimate is when there is no weather for the season the event
	// falls in.
	MissingClimate Reason = "missing_climate"
	// OutOfRange is when the place is outside the fit's range.
	OutOfRange Reason = "out_of_range"
)

// Estimate is a predicted date and its range.
type Estimate struct {
	Day calendar.Date
	// Early and Late are the interval; equal to Day for a single model.
	Early, Late calendar.Date
	// LateOpen is true when the interval has no upper bound within the
	// season: enough members never cross that the late quantile is one
	// of them. Late is then the season's last driver day, not a bound.
	LateOpen bool
	// Level is the interval's coverage, e.g. 0.9; 0 for a single model.
	Level float64
	// By is the model or ensemble that made it.
	By string
	// Calibrated is false when the interval is model and parameter spread
	// given this weather, unchecked against held-out observations.
	Calibrated bool
	// Members is the ensemble or bootstrap members asked; 1 for a single
	// model.
	Members int
	// NonCrossing is the members whose threshold was never met; counted,
	// not dropped.
	NonCrossing int
}

// Boundary is one end of a stage.
type Boundary struct {
	Event    Event
	Known    bool
	Estimate Estimate // when Known
	Reason   Reason   // when not Known
}

// Foliage is the leaf stage on one day.
type Foliage struct {
	Stage LeafStage
	// Possible is, when Stage is LeafStageUnknown, the stages it could be,
	// in track order.
	Possible []LeafStage
	From, To Boundary
}

// Flowering is the bloom status on one day.
type Flowering struct {
	Status   BloomStatus
	From, To Boundary
}

// Conflict is two events whose estimates came out against canonical order.
type Conflict struct {
	// Earlier and Later are in canonical order; Later's day falls before
	// Earlier's.
	Earlier, Later Event
}

// Season is one plant's growing year at one place.
//
// In the north, season Y is calendar year Y. In the south, season Y runs
// from 1 July of Y to 30 June of Y + 1.
type Season struct {
	Species    string
	Place      calendar.Place
	Year       int
	Events     map[Event]Estimate // events with an answer
	Unknown    map[Event]Reason   // events without one, and why
	Provenance climate.Provenance
	Cites      []string
}

// State is the answer for one date.
type State struct {
	Species    string
	Place      calendar.Place
	On         calendar.Date
	Foliage    Foliage
	Flowering  Flowering
	Events     map[Event]Estimate // from the seasons the answer used
	Conflicts  []Conflict
	Provenance climate.Provenance
	Cites      []string
}
