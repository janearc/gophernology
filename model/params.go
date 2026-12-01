package model

import (
	"errors"
	"math"
)

// This file, defaults.go and new.go are the plan for the models in this
// package, in the order asked for : the types, then the function
// signatures, then the tests, then the bodies.
//
// Ten models are ported from pyPhenology: ThermalTime, M1, FallCooling,
// Uniforc, Unichill, Alternating, MSB, Sequential, Linear and Naive. Each is
// an immutable value built by New.
//
// Each answers in indexes into Drivers, and converts to and from
// pyPhenology's day-of-year coordinates inside Predict and nowhere else
// (see dayOfYearAt in convert.go).

// ErrUnknownModel is wrapped by New and DefaultParameters when no model has
// the name.
var ErrUnknownModel = errors.New("model: no model of that name")

// ErrParameter is wrapped by every refusal of a parameter list: a missing,
// unknown or repeated name, a value that is not finite, a range turned
// round, or a value outside its range.
var ErrParameter = errors.New("model: parameters refused")

// base is what every model holds: its name and its parameters, in the order
// pyPhenology lists them. It is never changed after it is built, so a model
// is safe to share between goroutines.
type base struct {
	name       string
	parameters []Parameter
	values     map[string]float64
}

// definition describes one model before it has values: its name, its
// parameters with their default search ranges, and how to wrap a base in
// the model type.
type definition struct {
	name       string
	parameters []Parameter
	build      func(base) Model
}

// Name is the model's name, as pyPhenology names it.
func (b base) Name() string { return b.name }

// Parameters is a copy of the model's parameters, in pyPhenology's order.
func (b base) Parameters() []Parameter {
	return append([]Parameter(nil), b.parameters...)
}

// WithParameters returns a new model of the same kind with these values.
// The receiver is unchanged. Every parameter must be given once, with a
// finite value inside its own Min and Max; the Min and Max given replace
// the model's range for that parameter.
func (b base) WithParameters(p []Parameter) (Model, error) {
	def := registry[b.name]
	next, err := def.assemble(p)
	if err != nil {
		return nil, err
	}
	return def.build(next), nil
}

// value is the value of the named parameter.
func (b base) value(name string) float64 { return b.values[name] }

// finite reports whether none of the numbers is NaN or infinite.
func finite(numbers ...float64) bool {
	for _, n := range numbers {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return false
		}
	}
	return true
}
