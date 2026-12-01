// Package gophernology tells you what a plant's foliage is doing on a
// given day at a given place: its leaf stage and flowering status, the
// events that bound them, and how sure it is of each.
//
// It treats a plant as one thing on a timeline and knows nothing of its
// shape. A renderer that knows how to draw a tree asks gophernology what
// state the foliage is in, then draws that state.
//
// The models are ported from pyPhenology (Taylor 2018); see the notice
// file at the module root. The design is doc/design.md.
package gophernology

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/climate"
	"github.com/janearc/gophernology/fit"
	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// The types a caller meets, from the packages that own them, by the
// design's names.
type (
	Date        = calendar.Date
	Place       = calendar.Place
	Climate     = climate.Climate
	Provenance  = climate.Provenance
	Event       = season.Event
	Estimate    = season.Estimate
	Season      = season.Season
	State       = season.State
	LeafStage   = season.LeafStage
	BloomStatus = season.BloomStatus
	Reason      = season.Reason
	Boundary    = season.Boundary
	Foliage     = season.Foliage
	Flowering   = season.Flowering
	Conflict    = season.Conflict
)

// The leaf stages by the design's names. The season package names three
// of them differently, BudBreaking, InFullLeaf and Falling, because its
// events share the package.
const (
	Dormant          = season.Dormant          // bare to bud-break
	BudBreak         = season.BudBreaking      // bud-break to first-leaf
	LeafOut          = season.LeafOut          // first-leaf to full-leaf
	FullLeaf         = season.InFullLeaf       // full-leaf to colour
	Colouring        = season.Colouring        // colour to leaf-fall
	LeafFall         = season.Falling          // leaf-fall to bare
	LeafStageUnknown = season.LeafStageUnknown // a bounding event unknown
)

// The bloom statuses.
const (
	PreBloom     = season.PreBloom     // before first-bloom
	InBloom      = season.InBloom      // first-bloom to end-bloom
	PostBloom    = season.PostBloom    // from end-bloom
	BloomUnknown = season.BloomUnknown // a bounding event unknown
)

// The reasons an event has no date.
const (
	NoModel         = season.NoModel         // no model for the event
	ThresholdNotMet = season.ThresholdNotMet // never crossed in the season
	MissingClimate  = season.MissingClimate  // no weather for the season
	OutOfRange      = season.OutOfRange      // outside the fit's range
)

// The events by the design's names; the season package names them without
// the Event prefix.
const (
	EventBudBreak   = season.BudBreak   // first leaf buds open
	EventFirstLeaf  = season.FirstLeaf  // first leaves unfold
	EventFullLeaf   = season.FullLeaf   // leaves reach full size
	EventColour     = season.Colour     // leaves begin to change colour
	EventLeafFall   = season.LeafFall   // leaves begin to drop
	EventBare       = season.Bare       // the last leaf is down
	EventFirstBloom = season.FirstBloom // first flowers open
	EventPeakBloom  = season.PeakBloom  // most flowers open
	EventEndBloom   = season.EndBloom   // last flowers fade
)

// Errors, each wrapped with its particulars; test them with errors.Is.
var (
	ErrUnknownSpecies = errors.New(
		"gophernology: species not in the catalogue",
	)
	ErrInvalidPlace = calendar.ErrInvalidPlace
	ErrInvalidDate  = season.ErrInvalidDate
	ErrNoClimate    = climate.ErrNoClimate
)

// Option changes how SeasonOf and What answer.
type Option func(*options)

type options struct {
	climate climate.Climate
	species map[string]Species
}

// WithClimate sets where the weather comes from. It is required until the
// normals data module exists; without it every answer is ErrNoClimate.
func WithClimate(c Climate) Option {
	return func(o *options) { o.climate = c }
}

// WithSpecies answers for a species of the caller's own, or replaces a
// catalogue entry of the same name for this call. The entry is checked as
// the catalogue's are.
func WithSpecies(s Species) Option {
	return func(o *options) { o.species[s.Name] = s.clone() }
}

// gather applies the options to a fresh set.
func gather(opts []Option) options {
	o := options{species: map[string]Species{}}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// find returns the named species, the caller's own before the catalogue's.
func (o options) find(name string) (Species, error) {
	if s, ok := o.species[name]; ok {
		if err := s.check(); err != nil {
			return Species{}, err
		}
		return s, nil
	}
	if s, ok := catalogue[name]; ok {
		return s.clone(), nil
	}
	return Species{}, fmt.Errorf("%w: %q", ErrUnknownSpecies, name)
}

// SeasonOf computes one season whole: every event the species has a fit
// for, at the place, in the given season year (see season.For).
func SeasonOf(
	ctx context.Context, species string, at Place, year int, opts ...Option,
) (Season, error) {
	o := gather(opts)
	s, err := o.find(species)
	if err != nil {
		return Season{}, err
	}
	return o.seasonOf(ctx, s, at, year)
}

// seasonOf computes one species' season at a place from the options.
func (o options) seasonOf(
	ctx context.Context, s Species, at Place, year int,
) (Season, error) {
	if err := at.Validate(); err != nil {
		return Season{}, err
	}
	if o.climate == nil {
		return Season{}, fmt.Errorf(
			"%w: no climate given (WithClimate)", ErrNoClimate,
		)
	}
	first, last := season.DriverWindow(at, year)
	temps, prov, err := o.climate.Daily(ctx, at, first, last)
	if err == nil {
		err = checkSeries(temps, first, last)
	}
	if err != nil {
		return Season{}, fmt.Errorf(
			"season %d at %+v: %w", year, at, err,
		)
	}
	drivers := model.Drivers{
		Start:       first,
		Temperature: temps,
		DayLength:   make([]float64, len(temps)),
		Latitude:    at.Latitude,
	}
	for i := range temps {
		drivers.DayLength[i] = model.DayLength(
			first.AddDays(i), at.Latitude,
		)
	}
	out := Season{
		Species:    s.Name,
		Place:      at,
		Year:       year,
		Events:     map[Event]Estimate{},
		Unknown:    map[Event]season.Reason{},
		Provenance: prov,
	}
	cites := map[string]bool{}
	events := append(
		slices.Clone(season.FoliageOrder), season.FloweringOrder...,
	)
	for _, event := range events {
		f, ok := s.Events[event]
		switch {
		case !ok:
			out.Unknown[event] = season.NoModel
			continue
		case !f.Range.Contains(at):
			out.Unknown[event] = season.OutOfRange
			continue
		}
		// The fit was applied, answering or not: cite it.
		if est, crossed := predict(f, drivers); crossed {
			out.Events[event] = est
		} else {
			out.Unknown[event] = season.ThresholdNotMet
		}
		for _, c := range f.Cites {
			cites[c] = true
		}
	}
	out.Cites = slices.Sorted(maps.Keys(cites))
	return out, nil
}

// checkSeries refuses what a Climate gave unless it is one temperature
// for each day from first to last: the wrong length, a value that is not
// finite, or a missing-value sentinel is ErrNoClimate, with the day and
// why. The root does not take a Climate's word for it.
func checkSeries(series []float64, first, last Date) error {
	days := last.SubDays(first) + 1
	if len(series) != days {
		return fmt.Errorf("%w: %d values for the %d days %v to %v",
			ErrNoClimate, len(series), days, first, last)
	}
	for i, v := range series {
		if climate.Usable(v) {
			continue
		}
		why := "a missing-value sentinel"
		if math.IsNaN(v) || math.IsInf(v, 0) {
			why = "not finite"
		}
		return fmt.Errorf("%w: %v is %g, %s",
			ErrNoClimate, first.AddDays(i), v, why)
	}
	return nil
}

// ensembleLevel is the coverage of an ensemble's or bootstrap's interval.
const ensembleLevel = 0.9

// predict runs a fit's model over the drivers, or asks fit for an
// ensemble's or bootstrap's answer. A day outside the drivers is not an
// event of this season: it has not crossed, as fit counts a member.
func predict(f Fitted, d model.Drivers) (Estimate, bool) {
	if len(f.Members) == 0 {
		// The entry was checked when it was read.
		m, _ := model.New(f.Model, f.Parameters)
		day, ok := m.Predict(d)
		if !ok || !d.Contains(day) {
			return Estimate{}, false
		}
		at := d.Start.AddDays(day)
		return Estimate{
			Day: at, Early: at, Late: at, By: f.Model, Members: 1,
		}, true
	}
	// Fit's own rule: known only when the median member crosses, the
	// interval from weighted quantiles, the day the weighted mean of the
	// members that crossed, or the median member's for a bootstrap. The
	// level is a constant inside (0, 1) and there are members.
	s, _ := forecaster(f).Forecast(d, ensembleLevel)
	if !s.Known {
		return Estimate{}, false
	}
	// An open late end has no day in the season; fit marks it one past
	// the drivers, which would be a date outside the window.
	late := d.Start.AddDays(s.Late)
	if s.LateOpen {
		late = d.Start.AddDays(len(d.Temperature) - 1)
	}
	return Estimate{
		Day:         d.Start.AddDays(s.Day),
		Early:       d.Start.AddDays(s.Early),
		Late:        late,
		LateOpen:    s.LateOpen,
		Level:       s.Level,
		By:          f.Model,
		Members:     s.Members,
		NonCrossing: s.NonCrossing,
	}, true
}

// forecaster is the fit ensemble a catalogue entry names: a bootstrap
// when its Model is fit's name for one, whose members weigh the same
// whatever weights the entry gives, and otherwise a weighted ensemble.
func forecaster(f Fitted) fit.Forecaster {
	members := make([]fit.Member, len(f.Members))
	models := make([]model.Model, len(f.Members))
	for i, m := range f.Members {
		// The entry was checked when it was read, weights included.
		built, _ := model.New(m.Model, m.Parameters)
		members[i] = fit.Member{Model: built, Weight: m.Weight}
		models[i] = built
	}
	if f.Model == (fit.Bootstrap{}).Name() {
		b, _ := fit.NewBootstrap(models...)
		return b
	}
	w, _ := fit.NewWeightedEnsemble(members)
	return w
}

// What answers for one date: it computes the date's season, and a
// neighbouring season only when a boundary crosses into it. A neighbour
// with no weather is left out, and the boundaries that need it are unknown
// for missing_climate.
func What(
	ctx context.Context, species string, at Place, on Date, opts ...Option,
) (State, error) {
	o := gather(opts)
	s, err := o.find(species)
	if err != nil {
		return State{}, err
	}
	if !on.Valid() {
		return State{}, fmt.Errorf("%w: %v", ErrInvalidDate, on)
	}
	if err := at.Validate(); err != nil {
		return State{}, err
	}
	year := season.For(at, on)
	this, err := o.seasonOf(ctx, s, at, year)
	if err != nil {
		return State{}, err
	}
	needPrev, needNext := season.Needs(this, on)
	neighbour := func(need bool, y int) (*Season, error) {
		if !need {
			return nil, nil
		}
		n, err := o.seasonOf(ctx, s, at, y)
		if errors.Is(err, ErrNoClimate) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &n, nil
	}
	prev, err := neighbour(needPrev, year-1)
	if err != nil {
		return State{}, err
	}
	next, err := neighbour(needNext, year+1)
	if err != nil {
		return State{}, err
	}
	return season.WhatInSeason(prev, &this, next, on)
}

// WhatInSeason answers for one date from seasons the caller has already
// computed with SeasonOf; see season.WhatInSeason.
func WhatInSeason(prev, this, next *Season, on Date) (State, error) {
	return season.WhatInSeason(prev, this, next, on)
}
