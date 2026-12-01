// Package model holds the phenology models: each predicts the day an
// event happens from one place's season of weather. The models are ported
// from pyPhenology (Taylor 2018, doi 10.21105/joss.00827, commit d82af2f);
// see the notice file at the module root.
package model

import "github.com/janearc/gophernology/calendar"

// Drivers is one place's season of inputs. Index 0 of every series is
// Start, and the index of any date is date.SubDays(Start).
type Drivers struct {
	Start       calendar.Date
	Temperature []float64 // daily mean, °C
	DayLength   []float64 // hours
	Latitude    float64   // degrees north
}

// Contains reports whether an index is a day of the drivers, from 0 to
// one before their length. A prediction outside them is not an event of
// this season, whatever ok a model gave with it.
func (d Drivers) Contains(index int) bool {
	return index >= 0 && index < len(d.Temperature)
}

// Model predicts the index into Drivers of the day an event happens.
//
// Models are immutable: nothing a model does changes it, and one model is
// safe to call from many goroutines at once.
type Model interface {
	// Name is the model's name, as pyPhenology names it.
	Name() string
	// Parameters is a copy of the model's parameters, in a fixed order.
	Parameters() []Parameter
	// WithParameters returns a new model with these values; the receiver
	// is unchanged. It refuses a missing or unknown name, and a value
	// outside its parameter's range.
	WithParameters(p []Parameter) (Model, error)
	// Predict returns the index of the event's day. ok is false when the
	// model's threshold is never met within the drivers.
	Predict(d Drivers) (day int, ok bool)
}

// Parameter is one value and the range a fit may search for it.
type Parameter struct {
	Name     string
	Value    float64
	Min, Max float64
}
