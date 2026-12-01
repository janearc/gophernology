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
var FoliageOrder = []Event{BudBreak, FirstLeaf, FullLeaf, Colour, LeafFall, Bare}

// FloweringOrder is the flowering track's canonical order.
var FloweringOrder = []Event{FirstBloom, PeakBloom, EndBloom}

// LeafStage is where the foliage is.
type LeafStage string

const (
	Dormant          LeafStage = "dormant"   // from the season before's bare to bud-break
	BudBreaking      LeafStage = "bud-break" // bud-break to first-leaf
	LeafOut          LeafStage = "leaf-out"  // first-leaf to full-leaf
	InFullLeaf       LeafStage = "full-leaf" // full-leaf to colour
	Colouring        LeafStage = "colouring" // colour to leaf-fall
	Falling          LeafStage = "leaf-fall" // leaf-fall to bare
	LeafStageUnknown LeafStage = "unknown"   // a bounding event has no answer
)

// BloomStatus is where the flowering is.
type BloomStatus string

const (
	PreBloom     BloomStatus = "pre-bloom"  // before first-bloom
	InBloom      BloomStatus = "in-bloom"   // first-bloom to end-bloom
	PostBloom    BloomStatus = "post-bloom" // from end-bloom
	BloomUnknown BloomStatus = "unknown"    // a bounding event has no answer
)

// Reason is why an event or a boundary has no date.
type Reason string

const (
	NoModel         Reason = "no_model"          // the species has no model for the event
	ThresholdNotMet Reason = "threshold_not_met" // the model never crossed its threshold
	MissingClimate  Reason = "missing_climate"   // no weather for the season the event falls in
	OutOfRange      Reason = "out_of_range"      // the place is outside the fit's range
)

// Estimate is a predicted date and its range.
type Estimate struct {
	Day         calendar.Date
	Early, Late calendar.Date // the interval; equal to Day for a single model
	Level       float64       // the interval's coverage, e.g. 0.9; 0 for a single model
	By          string        // the model or ensemble that made it
	Calibrated  bool          // false: model and parameter spread given this weather, unchecked against held-out observations
	Members     int           // ensemble or bootstrap members asked; 1 for a single model
	NonCrossing int           // members whose threshold was never met; counted, not dropped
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
	Stage    LeafStage
	Possible []LeafStage // when Stage is LeafStageUnknown: the stages it could be, in track order
	From, To Boundary
}

// Flowering is the bloom status on one day.
type Flowering struct {
	Status   BloomStatus
	From, To Boundary
}

// Conflict is two events whose estimates came out against canonical order.
type Conflict struct {
	Earlier, Later Event // in canonical order; Later's day falls before Earlier's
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
