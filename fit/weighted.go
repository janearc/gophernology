package fit

import (
	"context"
	"fmt"
	"math"

	"github.com/janearc/gophernology/model"
)

// FitWeighted fits a weighted ensemble by stacking, as pyPhenology's
// WeightedEnsemble.fit does: for each of opts.Iterations repeats it holds
// out opts.HeldOut of the observations at random and fits every model on
// the rest.
//
// It finds the weights that minimise the held-out error, which are
// non-negative and sum to 1 (see stack). The weights are averaged over
// the repeats, and every model is then refitted on all the observations
// with opts.Fit as given. The reports are the final refit's.
//
// The ensemble's Converged says whether every repeat's stacking settled.
//
// A held-out prediction that never crosses counts as day 999, as in Fit.
// Repeat i's split and fit seed are derived from opts.Fit.Seed and i. The
// held-out count is HeldOut times the observations, rounded half to even
// as pandas' sample(frac) rounds, and must leave some on each side.
func FitWeighted(ctx context.Context, models []model.Model,
	obs []Observation, drivers map[SiteSeason]model.Drivers,
	opts StackOptions) (WeightedEnsemble, []Report, error) {
	if len(models) == 0 {
		return WeightedEnsemble{}, nil, fmt.Errorf("%w: none given",
			ErrMembers)
	}
	samples, err := prepare(obs, drivers)
	if err != nil {
		return WeightedEnsemble{}, nil, err
	}
	held, err := heldOutCount(len(obs), opts)
	if err != nil {
		return WeightedEnsemble{}, nil, err
	}
	s := stacking{models: models, obs: obs, samples: samples,
		drivers: drivers, options: opts, held: held}
	sums, settled, err := s.weights(ctx)
	if err != nil {
		return WeightedEnsemble{}, nil, err
	}
	fitted, reports, err := fitAll(ctx, models, obs, drivers, opts.Fit)
	if err != nil {
		return WeightedEnsemble{}, nil, err
	}
	w, err := NewWeightedEnsemble(weigh(fitted, sums))
	w.converged = settled
	return w, reports, err
}

// heldOutCount is how many observations each repeat holds out.
func heldOutCount(n int, opts StackOptions) (int, error) {
	held := int(math.RoundToEven(opts.HeldOut * float64(n)))
	if opts.Iterations < 1 || held < 1 || held >= n {
		return 0, fmt.Errorf("%w: %d iterations holding out %g of %d "+
			"observations; need a repeat, "+
			"and observations on both sides",
			ErrOptions, opts.Iterations, opts.HeldOut, n)
	}
	return held, nil
}

// stacking is one WeightedEnsemble fit in progress.
type stacking struct {
	models  []model.Model
	obs     []Observation
	samples []sample
	drivers map[SiteSeason]model.Drivers
	options StackOptions
	held    int
}

// weights is the sum over the repeats of each repeat's weights, and
// whether every repeat's stacking settled.
func (s stacking) weights(ctx context.Context) ([]float64, bool, error) {
	sums := make([]float64, len(s.models))
	settled := true
	for repeat := range s.options.Iterations {
		w, once, err := s.once(ctx, uint64(repeat))
		if err != nil {
			return nil, false, err
		}
		for j := range w {
			sums[j] += w[j]
		}
		settled = settled && once
	}
	return sums, settled, nil
}

// once is one repeat: split, fit on the training part, and stack on the
// held-out part.
func (s stacking) once(ctx context.Context, repeat uint64) ([]float64,
	bool, error) {
	seed := s.options.Fit.Seed
	order := generator(derive(seed, splitStream, repeat)).Perm(len(s.obs))
	training := make([]Observation, 0, len(s.obs)-s.held)
	for _, i := range order[s.held:] {
		training = append(training, s.obs[i])
	}
	o := s.options.Fit
	o.Seed = derive(seed, repeatStream, repeat)
	fitted, _, err := fitAll(ctx, s.models, training, s.drivers, o)
	if err != nil {
		return nil, false, err
	}
	misses := make([][]float64, s.held)
	for row, i := range order[:s.held] {
		misses[row] = make([]float64, len(fitted))
		for j, m := range fitted {
			misses[row][j] = s.samples[i].miss(m)
		}
	}
	w, settled := stack(misses, len(fitted))
	return w, settled, nil
}

// weigh pairs the models with the summed weights, divided by their total
// so the averaged weights sum to 1.
func weigh(models []model.Model, sums []float64) []Member {
	var total float64
	for _, v := range sums {
		total += v
	}
	members := make([]Member, len(models))
	for j, m := range models {
		members[j] = Member{Model: m, Weight: sums[j] / total}
	}
	return members
}
