package fit

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/janearc/gophernology/model"
)

// nonCrossingDay is the day of the year pyPhenology answers when a model
// never crosses its threshold; its error is counted from this day.
const nonCrossingDay = 999

// Fit returns the model with the parameters that minimise the root mean
// square error, in days, between its predictions and the observations,
// and a report of the search. Each observation is predicted from the
// drivers of its site and season.
//
// A prediction that never crosses counts as day 999 of the year, as
// pyPhenology's does.
//
// The model's own parameter ranges are the search bounds; a parameter
// whose Min and Max are equal is held fixed. Predictions run on
// opts.Workers goroutines and are summed in observation order, so the
// answer is the same on any number of them.
func Fit(ctx context.Context, m model.Model, obs []Observation,
	drivers map[SiteSeason]model.Drivers, opts FitOptions) (
	model.Model, Report, error) {
	if opts.Workers < 1 {
		return nil, Report{}, fmt.Errorf("%w: %d workers; at least 1",
			ErrOptions, opts.Workers)
	}
	samples, err := prepare(obs, drivers)
	if err != nil {
		return nil, Report{}, err
	}
	params := m.Parameters()
	loss := objective(m, params, scorer{samples, opts.Workers})
	result, err := search(ctx, loss, boundsOf(params), opts)
	if err != nil {
		return nil, Report{}, err
	}
	fitted, err := m.WithParameters(withValues(params, result.X))
	if err != nil {
		return nil, Report{}, fmt.Errorf("fit: %s refused its fitted "+
			"values: %w", m.Name(), err)
	}
	return fitted, Report{Method: opts.Method, Loss: result.Loss,
		Iterations: result.Iterations, Evaluations: result.Evaluations,
		Converged: result.Converged, Seed: opts.Seed}, nil
}

// search runs the method the options name.
func search(ctx context.Context, f func([]float64) float64, bounds []Bound,
	opts FitOptions) (Result, error) {
	switch opts.Method {
	case DifferentialEvolution:
		return Evolve(ctx, f, bounds, opts.Evolution, opts.Seed)
	case BruteForce:
		return Brute(ctx, f, bounds, opts.Brute)
	}
	return Result{}, fmt.Errorf("%w: method %q; %q and %q are ported",
		ErrOptions, opts.Method, DifferentialEvolution, BruteForce)
}

// objective is the loss of the model at a point: the error of the model
// with those values, or infinity when the model refuses them.
func objective(m model.Model, params []model.Parameter,
	s scorer) func([]float64) float64 {
	return func(x []float64) float64 {
		candidate, err := m.WithParameters(withValues(params, x))
		if err != nil {
			return math.Inf(1)
		}
		return s.rmse(candidate)
	}
}

// boundsOf is each parameter's range.
func boundsOf(params []model.Parameter) []Bound {
	bounds := make([]Bound, len(params))
	for i, p := range params {
		bounds[i] = Bound{Min: p.Min, Max: p.Max}
	}
	return bounds
}

// withValues is the parameters with these values, each held inside its
// range: scaling to the bounds can land a rounding error outside them.
func withValues(params []model.Parameter, x []float64) []model.Parameter {
	out := make([]model.Parameter, len(params))
	for i, p := range params {
		p.Value = min(max(x[i], p.Min), p.Max)
		out[i] = p
	}
	return out
}

// sample is one observation ready to score: its drivers, the index of
// the day it was seen, and the index day 999 falls on.
type sample struct {
	drivers  model.Drivers
	observed int
	never    int
}

// prepare pairs each observation with its drivers.
func prepare(obs []Observation,
	drivers map[SiteSeason]model.Drivers) ([]sample, error) {
	if len(obs) == 0 {
		return nil, fmt.Errorf("%w: none given", ErrObservations)
	}
	samples := make([]sample, len(obs))
	for i, o := range obs {
		d, ok := drivers[SiteSeason{Site: o.Site, Season: o.Season}]
		if !ok {
			return nil, fmt.Errorf(
				"%w: no drivers for site %q season %d",
				ErrObservations, o.Site, o.Season,
			)
		}
		samples[i] = sample{
			drivers:  d,
			observed: o.Day.SubDays(d.Start),
			never:    model.IndexOfDay(d.Start, nonCrossingDay),
		}
	}
	return samples, nil
}

// miss is the model's error on the sample in days, late positive.
func (s sample) miss(m model.Model) float64 {
	day, ok := m.Predict(s.drivers)
	if !ok {
		day = s.never
	}
	return float64(day - s.observed)
}

// scorer scores a model on samples with a number of goroutines.
type scorer struct {
	samples []sample
	workers int
}

// rmse is the root mean square error in days. Each goroutine predicts a
// run of samples into its own places; the squares are summed in order.
func (s scorer) rmse(m model.Model) float64 {
	n := len(s.samples)
	squares := make([]float64, n)
	chunk := (n + s.workers - 1) / s.workers
	var group sync.WaitGroup
	for start := 0; start < n; start += chunk {
		end := min(start+chunk, n)
		group.Go(func() {
			for i := start; i < end; i++ {
				d := s.samples[i].miss(m)
				squares[i] = d * d
			}
		})
	}
	group.Wait()
	var sum float64
	for _, square := range squares {
		sum += square
	}
	return math.Sqrt(sum / float64(n))
}
