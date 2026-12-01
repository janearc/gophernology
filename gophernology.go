// Package gophernology tells you what a plant's foliage is doing on a
// given day at a given place: its leaf stage and flowering status, the
// events that bound them, and how sure it is of each.
//
// It treats a plant as one thing on a timeline and knows nothing of its
// shape. A renderer that knows how to draw a tree asks gophernology what
// state the foliage is in, then draws that state.
//
// The models are ported from pyPhenology (Taylor 2018); see NOTICE. The
// design is doc/design.md.
package gophernology

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/climate"
	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// The types a caller meets, from the packages that own them.
type (
	Date       = calendar.Date
	Place      = calendar.Place
	Climate    = climate.Climate
	Provenance = climate.Provenance
	Event      = season.Event
	Estimate   = season.Estimate
	Season     = season.Season
	State      = season.State
)

// Errors, each wrapped with its particulars; test them with errors.Is.
var (
	ErrUnknownSpecies = errors.New("gophernology: species not in the catalogue")
	ErrInvalidPlace   = calendar.ErrInvalidPlace
	ErrInvalidDate    = season.ErrInvalidDate
	ErrNoClimate      = climate.ErrNoClimate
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

func gather(opts []Option) options {
	o := options{species: map[string]Species{}}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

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
func SeasonOf(ctx context.Context, species string, at Place, year int, opts ...Option) (Season, error) {
	o := gather(opts)
	s, err := o.find(species)
	if err != nil {
		return Season{}, err
	}
	return o.seasonOf(ctx, s, at, year)
}

func (o options) seasonOf(ctx context.Context, s Species, at Place, year int) (Season, error) {
	if err := at.Validate(); err != nil {
		return Season{}, err
	}
	if o.climate == nil {
		return Season{}, fmt.Errorf("%w: no climate given (WithClimate)", ErrNoClimate)
	}
	first, last := season.DriverWindow(at, year)
	temps, prov, err := o.climate.Daily(ctx, at, first, last)
	if err != nil {
		return Season{}, fmt.Errorf("season %d at %+v: %w", year, at, err)
	}
	drivers := model.Drivers{Start: first, Temperature: temps, DayLength: make([]float64, len(temps)), Latitude: at.Latitude}
	for i := range temps {
		drivers.DayLength[i] = model.DayLength(first.AddDays(i), at.Latitude)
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
	for _, event := range append(slices.Clone(season.FoliageOrder), season.FloweringOrder...) {
		f, ok := s.Events[event]
		switch {
		case !ok:
			out.Unknown[event] = season.NoModel
			continue
		case !f.Range.Contains(at):
			out.Unknown[event] = season.OutOfRange
		default:
			if est, crossed := predict(f, drivers); crossed {
				out.Events[event] = est
			} else {
				out.Unknown[event] = season.ThresholdNotMet
			}
		}
		for _, c := range f.Cites {
			cites[c] = true
		}
	}
	out.Cites = slices.Sorted(maps.Keys(cites))
	return out, nil
}

// predict runs a fit's model, or each of its members, over the drivers.
// An ensemble's day is the weighted mean of the members that crossed,
// rounded to a day, and its interval runs from the earliest to the latest
// of them. It has crossed when at least one member has.
func predict(f Fitted, d model.Drivers) (Estimate, bool) {
	if len(f.Members) == 0 {
		m, _ := model.New(f.Model, f.Parameters) // checked when the entry was read
		day, ok := m.Predict(d)
		if !ok {
			return Estimate{}, false
		}
		at := d.Start.AddDays(day)
		return Estimate{Day: at, Early: at, Late: at, By: f.Model, Members: 1}, true
	}
	var days []int
	var sum, weight float64
	missed := 0
	for _, member := range f.Members {
		m, _ := model.New(member.Model, member.Parameters) // checked when the entry was read
		day, ok := m.Predict(d)
		if !ok {
			missed++
			continue
		}
		days = append(days, day)
		sum += member.Weight * float64(day)
		weight += member.Weight
	}
	if len(days) == 0 || weight == 0 {
		return Estimate{}, false
	}
	sort.Ints(days)
	return Estimate{
		Day:         d.Start.AddDays(int(math.Round(sum / weight))),
		Early:       d.Start.AddDays(days[0]),
		Late:        d.Start.AddDays(days[len(days)-1]),
		Level:       1,
		By:          f.Model,
		Members:     len(f.Members),
		NonCrossing: missed,
	}, true
}

// What answers for one date: it computes the date's season, and a
// neighbouring season only when a boundary crosses into it. A neighbour
// with no weather is left out, and the boundaries that need it are unknown
// for missing_climate.
func What(ctx context.Context, species string, at Place, on Date, opts ...Option) (State, error) {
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
