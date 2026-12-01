package gophernology

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	json "encoding/json/v2"

	"github.com/janearc/gophernology/model"
	"github.com/janearc/gophernology/season"
)

// Species is a plant the catalogue answers for: its name, and for each
// event it has a fit for, the model, parameters, range and citations.
type Species struct {
	// Name is binomial, e.g. "Prunus × yedoensis".
	Name string `json:"name"`
	// Common is e.g. "Yoshino cherry".
	Common string                  `json:"common"`
	Events map[season.Event]Fitted `json:"events"`
}

// Fitted is one event's fit. With members, it is answered by fit's rule
// at level 0.9: a bootstrap when Model is "BootstrapModel", its members
// weighing the same, and otherwise a weighted ensemble.
type Fitted struct {
	Model string `json:"model"`
	// Parameters is for a single model.
	Parameters map[string]float64 `json:"parameters,omitempty"`
	// Members is for an ensemble; empty for a single model.
	Members []Member `json:"members,omitempty"`
	Range   Range    `json:"range"`
	// Studies is the independent studies the fit draws on.
	Studies int      `json:"studies"`
	Cites   []string `json:"cites"`
}

// Member is one model in an ensemble, with its weight.
type Member struct {
	Model      string             `json:"model"`
	Parameters map[string]float64 `json:"parameters"`
	Weight     float64            `json:"weight"`
}

// Range is where a fit holds: where its observations came from.
type Range struct {
	// South is a latitude, in degrees.
	South float64 `json:"south"`
	North float64 `json:"north"`
	// West is a longitude, in degrees; West > East crosses the
	// antimeridian.
	West float64 `json:"west"`
	East float64 `json:"east"`
	// Low is an elevation, in metres.
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// Contains reports whether the place is inside the range.
func (r Range) Contains(at Place) bool {
	if at.Latitude < r.South || at.Latitude > r.North {
		return false
	}
	if at.Elevation < r.Low || at.Elevation > r.High {
		return false
	}
	if r.West <= r.East {
		return at.Longitude >= r.West && at.Longitude <= r.East
	}
	return at.Longitude >= r.West || at.Longitude <= r.East
}

// ErrCatalogue is wrapped by every refusal of a species entry.
var ErrCatalogue = errors.New("gophernology: species entry refused")

// check refuses an entry that could not be answered from: an unknown event
// or model, parameters a model refuses, a fit with no citation, or an
// ensemble whose weights are not a proper mixture.
func (s Species) check() error {
	if s.Name == "" {
		return fmt.Errorf("%w: no name", ErrCatalogue)
	}
	known := append(
		slices.Clone(season.FoliageOrder), season.FloweringOrder...,
	)
	for event, f := range s.Events {
		where := fmt.Sprintf("%s, %s", s.Name, event)
		if !slices.Contains(known, event) {
			return fmt.Errorf(
				"%w: %s: no such event", ErrCatalogue, where,
			)
		}
		if f.Studies < 1 || len(f.Cites) == 0 {
			return fmt.Errorf(
				"%w: %s: a fit must cite at least one study",
				ErrCatalogue, where,
			)
		}
		if f.Range.South > f.Range.North || f.Range.Low > f.Range.High {
			return fmt.Errorf(
				"%w: %s: range %+v is empty",
				ErrCatalogue, where, f.Range,
			)
		}
		if len(f.Members) == 0 {
			_, err := model.New(f.Model, f.Parameters)
			if err != nil {
				return fmt.Errorf(
					"%w: %s: %v", ErrCatalogue, where, err,
				)
			}
			continue
		}
		if f.Parameters != nil {
			return fmt.Errorf(
				"%w: %s: an ensemble's parameters belong "+
					"to its members",
				ErrCatalogue, where,
			)
		}
		var total float64
		for _, m := range f.Members {
			if m.Weight < 0 || math.IsNaN(m.Weight) {
				return fmt.Errorf(
					"%w: %s: member %s weighs %v",
					ErrCatalogue, where, m.Model, m.Weight,
				)
			}
			_, err := model.New(m.Model, m.Parameters)
			if err != nil {
				return fmt.Errorf(
					"%w: %s: member %s: %v",
					ErrCatalogue, where, m.Model, err,
				)
			}
			total += m.Weight
		}
		if math.Abs(total-1) > 1e-9 {
			return fmt.Errorf(
				"%w: %s: members' weights sum to %v, not 1",
				ErrCatalogue, where, total,
			)
		}
	}
	return nil
}

// clone is a deep copy, so no caller can change the catalogue.
func (s Species) clone() Species {
	out := s
	out.Events = make(map[season.Event]Fitted, len(s.Events))
	for e, f := range s.Events {
		f.Parameters = maps.Clone(f.Parameters)
		f.Cites = slices.Clone(f.Cites)
		members := make([]Member, len(f.Members))
		for i, m := range f.Members {
			m.Parameters = maps.Clone(m.Parameters)
			members[i] = m
		}
		if f.Members == nil {
			members = nil
		}
		f.Members = members
		out.Events[e] = f
	}
	return out
}

//go:embed catalogue.json
var catalogueJSON []byte

// catalogue is read once, when the package loads; a bad entry is a bug in
// the package, so it panics with the entry's name.
var catalogue = mustRead(catalogueJSON)

// mustRead reads the catalogue and panics when it is bad.
func mustRead(raw []byte) map[string]Species {
	all, err := readCatalogue(raw)
	if err != nil {
		panic(err)
	}
	return all
}

// readCatalogue reads and checks every species, by name.
func readCatalogue(raw []byte) (map[string]Species, error) {
	var list []Species
	err := json.Unmarshal(raw, &list, json.RejectUnknownMembers(true))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCatalogue, err)
	}
	all := make(map[string]Species, len(list))
	for _, s := range list {
		if err := s.check(); err != nil {
			return nil, err
		}
		if _, dup := all[s.Name]; dup {
			return nil, fmt.Errorf(
				"%w: %s is listed twice", ErrCatalogue, s.Name,
			)
		}
		all[s.Name] = s
	}
	return all, nil
}

// Catalogue lists the species gophernology answers for, by name, each a
// copy the caller may change.
func Catalogue() []Species {
	names := slices.Sorted(maps.Keys(catalogue))
	out := make([]Species, len(names))
	for i, n := range names {
		out[i] = catalogue[n].clone()
	}
	return out
}
