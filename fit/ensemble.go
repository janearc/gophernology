package fit

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/janearc/gophernology/model"
)

// The ensembles answer with a Spread. Members are sorted by day, those
// that never crossed after every day, and weighted quantiles are read off
// that order: the first member whose running weight reaches the quantile.
//
// A member that never crossed is counted, never dropped. The answer is
// Known when the median member crossed.
//
// Ensemble and WeightedEnsemble give the weighted mean day of the members
// that crossed, pyPhenology's "mean" aggregation; Bootstrap gives the
// median member's day. The interval is the spread of the members, not
// checked against held-out observations.

// Seed streams: each ensemble draws its splits, resamples and fit seeds
// from its options' seed through these labels, so one seed fixes them all.
const (
	// splitStream labels the held-out split of each stacking repeat.
	splitStream = 1
	// repeatStream labels the fit seed of each stacking repeat.
	repeatStream = 2
	// resampleStream labels each bootstrap resample.
	resampleStream = 3
	// resampleFitStream labels the fit seed of each bootstrap resample.
	resampleFitStream = 4
)

// weightTolerance is how far weights may sum from 1; pyPhenology checks
// the sum to five decimals.
const weightTolerance = 1e-6

// quantileSlack is the relative shortfall a running weight may have and
// still reach a quantile, for sums of weights like thirds.
const quantileSlack = 1e-9

// median is the quantile of the day an ensemble's answer rests on.
const median = 0.5

// centre is how an ensemble picks its day.
type centre int

const (
	// byMean is the weighted mean of the members that crossed.
	byMean centre = iota
	// byMedian is the median member's day.
	byMedian
)

// Each ensemble is a Forecaster.
var (
	_ Forecaster = Ensemble{}
	_ Forecaster = WeightedEnsemble{}
	_ Forecaster = Bootstrap{}
)

// NewEnsemble is an ensemble of fitted models with equal weights.
func NewEnsemble(models ...model.Model) (Ensemble, error) {
	members, err := equally(models)
	return Ensemble{members: members}, err
}

// NewBootstrap is a bootstrap of fitted models, one per resample.
func NewBootstrap(models ...model.Model) (Bootstrap, error) {
	members, err := equally(models)
	return Bootstrap{members: members}, err
}

// NewWeightedEnsemble is an ensemble of fitted models with these weights,
// which must be non-negative and sum to 1.
func NewWeightedEnsemble(members []Member) (WeightedEnsemble, error) {
	if len(members) == 0 {
		return WeightedEnsemble{}, fmt.Errorf(
			"%w: none given", ErrMembers,
		)
	}
	var sum float64
	for i, m := range members {
		bad := m.Model == nil || !(m.Weight >= 0) ||
			math.IsInf(m.Weight, 0)
		if bad {
			return WeightedEnsemble{}, fmt.Errorf(
				"%w: member %d has model %v and weight %g",
				ErrMembers, i, m.Model, m.Weight,
			)
		}
		sum += m.Weight
	}
	if math.Abs(sum-1) > weightTolerance {
		return WeightedEnsemble{}, fmt.Errorf(
			"%w: weights sum to %g, not 1", ErrMembers, sum,
		)
	}
	return WeightedEnsemble{
		members: slices.Clone(members), converged: true}, nil
}

// Converged reports whether stacking settled on its weights in every
// repeat, rather than stopping at its step limit with them still moving.
// Weights given to NewWeightedEnsemble were not solved for, and it is
// true.
func (w WeightedEnsemble) Converged() bool { return w.converged }

// equally gives each model the same weight.
func equally(models []model.Model) ([]Member, error) {
	if len(models) == 0 {
		return nil, fmt.Errorf("%w: none given", ErrMembers)
	}
	members := make([]Member, len(models))
	for i, m := range models {
		if m == nil {
			return nil, fmt.Errorf(
				"%w: member %d is nil", ErrMembers, i,
			)
		}
		members[i] = Member{Model: m, Weight: 1 / float64(len(models))}
	}
	return members, nil
}

// Name is "Ensemble".
func (e Ensemble) Name() string { return "Ensemble" }

// Name is "WeightedEnsemble".
func (w WeightedEnsemble) Name() string { return "WeightedEnsemble" }

// Name is "BootstrapModel", pyPhenology's name.
func (b Bootstrap) Name() string { return "BootstrapModel" }

// Members is a copy of the members, each weighted equally.
func (e Ensemble) Members() []Member { return slices.Clone(e.members) }

// Members is a copy of the members and their stacking weights.
func (w WeightedEnsemble) Members() []Member { return slices.Clone(w.members) }

// Members is a copy of the members, one per resample.
func (b Bootstrap) Members() []Member { return slices.Clone(b.members) }

// Forecast is the members' mean day and their interval at the level.
func (e Ensemble) Forecast(d model.Drivers, level float64) (Spread, error) {
	return spreadOf(gather(e.members, d), level, byMean, len(d.Temperature))
}

// Forecast is the members' weighted mean day and their weighted interval.
func (w WeightedEnsemble) Forecast(d model.Drivers,
	level float64) (Spread, error) {
	return spreadOf(gather(w.members, d), level, byMean, len(d.Temperature))
}

// Forecast is the resamples' median day and their interval at the level.
func (b Bootstrap) Forecast(d model.Drivers, level float64) (Spread, error) {
	return spreadOf(gather(b.members, d), level, byMedian,
		len(d.Temperature))
}

// vote is one member's prediction.
type vote struct {
	day     int
	crossed bool
	weight  float64
}

// gather asks every member. A day outside the drivers did not cross in
// this season.
func gather(members []Member, d model.Drivers) []vote {
	votes := make([]vote, len(members))
	for i, m := range members {
		day, ok := m.Model.Predict(d)
		crossed := ok && d.Contains(day)
		votes[i] = vote{day: day, crossed: crossed, weight: m.Weight}
	}
	return votes
}

// spreadOf reads the answer off the votes. end is the index one past the
// drivers' last day, the late end when it falls among non-crossing votes.
// No votes, from an ensemble made without its constructor, is refused.
func spreadOf(votes []vote, level float64, how centre,
	end int) (Spread, error) {
	if !(level > 0 && level < 1) {
		return Spread{}, fmt.Errorf(
			"%w: level %g is not between 0 and 1",
			ErrOptions, level,
		)
	}
	if len(votes) == 0 {
		return Spread{}, fmt.Errorf("%w: no members to forecast from; "+
			"make an ensemble with its constructor", ErrMembers)
	}
	slices.SortStableFunc(votes, earlier)
	s := Spread{Level: level, Members: len(votes)}
	for _, v := range votes {
		if !v.crossed {
			s.NonCrossing++
		}
	}
	middle := quantile(votes, median)
	if !middle.crossed {
		return s, nil
	}
	s.Known, s.Day = true, middle.day
	if how == byMean {
		s.Day = weightedMean(votes)
	}
	s.Early = quantile(votes, (1-level)/2).day
	late := quantile(votes, (1+level)/2)
	s.Late, s.LateOpen = late.day, !late.crossed
	if s.LateOpen {
		s.Late = end
	}
	return s, nil
}

// earlier orders votes by day, those that never crossed last.
func earlier(a, b vote) int {
	if a.crossed != b.crossed {
		if a.crossed {
			return -1
		}
		return 1
	}
	if !a.crossed {
		return 0
	}
	return cmp.Compare(a.day, b.day)
}

// quantile is the first vote, in order, whose running weight reaches q of
// the whole weight, or the last vote.
func quantile(votes []vote, q float64) vote {
	var total float64
	for _, v := range votes {
		total += v.weight
	}
	target := q * total * (1 - quantileSlack)
	var running float64
	for _, v := range votes[:len(votes)-1] {
		running += v.weight
		if running >= target {
			return v
		}
	}
	return votes[len(votes)-1]
}

// weightedMean is the weighted mean day of the votes that crossed,
// rounded to the nearest day, halves away from zero.
func weightedMean(votes []vote) int {
	var sum, weight float64
	for _, v := range votes {
		if v.crossed {
			sum += v.weight * float64(v.day)
			weight += v.weight
		}
	}
	return int(math.Round(sum / weight))
}

// derive is a seed drawn from the seed through each label in turn.
func derive(seed uint64, labels ...uint64) uint64 {
	for _, label := range labels {
		seed = rand.New(rand.NewPCG(seed, label)).Uint64()
	}
	return seed
}

// FitEnsemble fits every model on all the observations with the same
// options, and returns them as an equally weighted ensemble with a report
// for each.
func FitEnsemble(ctx context.Context, models []model.Model,
	obs []Observation, drivers map[SiteSeason]model.Drivers,
	opts FitOptions) (Ensemble, []Report, error) {
	fitted, reports, err := fitAll(ctx, models, obs, drivers, opts)
	if err != nil {
		return Ensemble{}, nil, err
	}
	e, err := NewEnsemble(fitted...)
	return e, reports, err
}

// fitAll fits each model in turn.
func fitAll(ctx context.Context, models []model.Model, obs []Observation,
	drivers map[SiteSeason]model.Drivers, opts FitOptions) (
	[]model.Model, []Report, error) {
	fitted := make([]model.Model, len(models))
	reports := make([]Report, len(models))
	for i, m := range models {
		f, report, err := Fit(ctx, m, obs, drivers, opts)
		if err != nil {
			return nil, nil, fmt.Errorf("fit: member %d, %s: %w", i,
				m.Name(), err)
		}
		fitted[i], reports[i] = f, report
	}
	return fitted, reports, nil
}

// FitBootstrap fits the model on opts.Resamples resamples of the
// observations, each drawn with replacement and as large as the whole,
// and returns the fitted models with a report for each. Resample r and
// its fit seed are derived from opts.Fit.Seed and r.
func FitBootstrap(ctx context.Context, m model.Model, obs []Observation,
	drivers map[SiteSeason]model.Drivers, opts BootstrapOptions) (
	Bootstrap, []Report, error) {
	fitted := make([]model.Model, 0, max(opts.Resamples, 0))
	reports := make([]Report, 0, max(opts.Resamples, 0))
	for r := range opts.Resamples {
		resample := resampled(obs,
			derive(opts.Fit.Seed, resampleStream, uint64(r)))
		o := opts.Fit
		o.Seed = derive(opts.Fit.Seed, resampleFitStream, uint64(r))
		f, report, err := Fit(ctx, m, resample, drivers, o)
		if err != nil {
			return Bootstrap{}, nil, fmt.Errorf(
				"fit: resample %d: %w", r, err,
			)
		}
		fitted, reports = append(fitted, f), append(reports, report)
	}
	b, err := NewBootstrap(fitted...)
	return b, reports, err
}

// resampled is as many observations as given, drawn with replacement.
func resampled(obs []Observation, seed uint64) []Observation {
	random := generator(seed)
	out := make([]Observation, len(obs))
	for i := range out {
		out[i] = obs[random.IntN(len(obs))]
	}
	return out
}
