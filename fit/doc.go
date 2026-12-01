// Package fit fits phenology models to dated observations, and holds the
// three ensembles built from fitted models.
//
// Fit minimises the root mean square error in days between a model's
// predictions and the observed days.
//
// A prediction that never crosses its threshold counts as pyPhenology
// counts it: as day 999 of the season's year (models/base.py, commit
// d82af2f), so a fit is pushed away from parameters that never cross,
// never toward them.
//
// The search is differential evolution, ported from SciPy's
// differential_evolution (strategy best1bin, dithered mutation, binomial
// recombination, Latin hypercube initialisation, immediate updating, and
// its convergence test on the population's energies).
//
// The other search is brute force over a grid, as SciPy's brute. Both are
// deterministic: evolution for a seed, through math/rand/v2's PCG; the
// grid always. Parameters a fit holds fixed, a range of one value, are
// not searched.
//
// Predictions run in parallel across goroutines and are summed in one
// order, so the answer does not depend on how many goroutines there are.
//
// Ensemble averages several fitted models with equal weights.
//
// WeightedEnsemble finds its weights by stacking (Dormann et al. 2018):
// repeated held-out splits, the weights on each that minimise the held-out
// error, non-negative and summing to 1, averaged, and then every member
// refitted on the whole set.
//
// Bootstrap fits one model on many resamples with replacement. Each
// answers with a Spread: a day, an interval at a level, the members
// asked, and how many never crossed, counted and not dropped.
//
// Every departure from SciPy and pyPhenology is named where it is made.
package fit
