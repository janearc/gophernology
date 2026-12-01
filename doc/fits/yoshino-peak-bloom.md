# Yoshino cherry, peak bloom, Tidal Basin

The catalogue's only fitted event so far. The test that makes it is
`TestYoshinoPeakBloomFit` in yoshino_test.go; it fails if the catalogue
and the fit part.

## What was fitted

- **Event:** peak bloom, as the National Park Service defines it: 70% of
  the Yoshino blossoms around the Tidal Basin open.
- **Observations:** the Park Service's dates, 1942 to 2024, from the EPA's
  republication (testdata/nps; see testdata/SOURCES.md).
- **Weather:** Washington Reagan National Airport, 3.7 km from the basin,
  daily mean taken as (TMAX + TMIN) / 2, NOAA GHCN-Daily. Each season's
  drivers run from 1 September of the year before to 31 December.
- **Model:** Unichill (Chuine 2000): chilling by a three-parameter sigmoid
  from day t0, then forcing by a two-parameter sigmoid once the chilling
  sum reaches C, until the forcing sum reaches F.
- **Fit:** differential evolution, pyPhenology's practical settings, seed
  20261201, four goroutines (the answer does not depend on how many),
  minimising RMSE in days over 1942 to 2007, 66 seasons.

## How well

Measured on 2026-12-01:

| | RMSE, days | seasons | no bloom predicted |
|---|---|---|---|
| training, 1942-2007 | 2.94 | 66 | 0 |
| held out, 2008-2024 | 3.07 | 17 | 0 |
| guessing the training mean | 9.24 | 17 | |

The search ran its 1,000 generations (400,400 evaluations) without
meeting its convergence test. A longer search may find slightly better
parameters; these are the ones the seed gives at pyPhenology's settings.

## What it is not

- **One site.** Every observation is from the Tidal Basin, so the fit's
  range is drawn tight around it; anywhere else the event is out of range.
- **One event.** Peak bloom only. Every other Yoshino event, leaf and
  flower, is no_model.
- **Uncalibrated intervals.** The estimate is a single model's day; its
  interval is the day itself. A bootstrap interval is the next step.
- **The parameters are not physiology.** Eight free parameters fitted to
  66 dates find a curve that predicts well; t0 = 37 and C = 9.1 should not
  be read as when the trees begin counting cold or how much they need.
