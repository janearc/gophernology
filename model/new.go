package model

import (
	"fmt"
	"maps"
	"slices"
)

// New builds the model of that name with these values, by pyPhenology's
// parameter names.
//
// It refuses an unknown model name and an unknown parameter name. A
// parameter with no value given and no fixed default (see
// DefaultParameters) is refused, as pyPhenology refuses to predict until
// every parameter is set.
//
// A value outside the parameter's default range is accepted and widens
// that parameter's range to hold it, because pyPhenology takes a fixed
// value anywhere; WithParameters is the strict way to set a value inside
// a range of your own.
//
// A parameter pyPhenology fixes by default, given another value, is fixed
// at that value, Min and Max equal to it, so a fit does not search it.
func New(name string, params map[string]float64) (Model, error) {
	def, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownModel, name)
	}
	list, err := def.fill(params)
	if err != nil {
		return nil, err
	}
	next, err := def.assemble(list)
	if err != nil {
		return nil, err
	}
	return def.build(next), nil
}

// DefaultParameters returns the model's parameters with pyPhenology's
// default search ranges. A parameter pyPhenology fixes by default has its
// fixed value and Min and Max equal to it.
//
// Every other parameter has its Value at the middle of its range, which
// is a place to start and not a pyPhenology default: pyPhenology has no
// value there until a fit sets one.
func DefaultParameters(name string) ([]Parameter, error) {
	def, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownModel, name)
	}
	return slices.Clone(def.parameters), nil
}

// fill turns values by name into a full parameter list in the model's
// order. A value outside the default range widens the range, and a value
// for a fixed default fixes it there; a parameter with no value and no
// fixed default is an error.
func (d definition) fill(values map[string]float64) ([]Parameter, error) {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if d.position(name) < 0 {
			return nil, fmt.Errorf("%w: %s has no parameter %q",
				ErrParameter, d.name, name)
		}
	}
	list := make([]Parameter, len(d.parameters))
	for i, p := range d.parameters {
		value, given := values[p.Name]
		if !given && p.Min < p.Max {
			return nil, fmt.Errorf("%w: %s needs a value for %q",
				ErrParameter, d.name, p.Name)
		}
		switch {
		case given && p.Min == p.Max:
			p.Value, p.Min, p.Max = value, value, value
		case given:
			p = Parameter{Name: p.Name, Value: value,
				Min: min(p.Min, value), Max: max(p.Max, value)}
		}
		list[i] = p
	}
	return list, nil
}

// position is the index of the named parameter, or -1.
func (d definition) position(name string) int {
	return slices.IndexFunc(d.parameters, func(p Parameter) bool {
		return p.Name == name
	})
}

// assemble checks a full parameter list and returns the base it makes,
// with the parameters put in the model's order.
func (d definition) assemble(p []Parameter) (base, error) {
	if len(p) != len(d.parameters) {
		return base{}, fmt.Errorf("%w: %s takes %d parameters, got %d",
			ErrParameter, d.name, len(d.parameters), len(p))
	}
	ordered := make([]Parameter, len(p))
	filled := make([]bool, len(p))
	for _, given := range p {
		i := d.position(given.Name)
		if err := d.accept(given, i, filled); err != nil {
			return base{}, err
		}
		ordered[i], filled[i] = given, true
	}
	values := make(map[string]float64, len(ordered))
	for _, q := range ordered {
		values[q.Name] = q.Value
	}
	return base{name: d.name, parameters: ordered, values: values}, nil
}

// accept refuses one given parameter, found at position i of the model's
// list (-1 when the model has no such name), or returns nil.
func (d definition) accept(given Parameter, i int, filled []bool) error {
	switch {
	case i < 0:
		return fmt.Errorf("%w: %s has no parameter %q",
			ErrParameter, d.name, given.Name)
	case filled[i]:
		return fmt.Errorf(
			"%w: %q is given twice", ErrParameter, given.Name,
		)
	case !finite(given.Value, given.Min, given.Max):
		return fmt.Errorf(
			"%w: %q has a value or range that is not finite",
			ErrParameter, given.Name,
		)
	case given.Min > given.Max:
		return fmt.Errorf(
			"%w: %q has its range the wrong way round: %g > %g",
			ErrParameter, given.Name, given.Min, given.Max,
		)
	case given.Value < given.Min || given.Value > given.Max:
		return fmt.Errorf(
			"%w: %q is %g, outside its range %g to %g",
			ErrParameter, given.Name, given.Value,
			given.Min, given.Max,
		)
	}
	return nil
}
