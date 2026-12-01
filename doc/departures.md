# Where gophernology departs from pyPhenology's code

Rule (decided 2026-12-01): where pyPhenology's code at commit `d82af2f`
departs from its own documented equation, gophernology implements the
equation and says so here. Every entry has a test that fails under the
code-as-written form, with the working in a comment beside it.

"The equation" is the one in pyPhenology's docstring for the model, which
cites the paper named, except M1, where the paper itself (Bluemel and
Chmielewski 2012) was read and the docstring does not match it.

The other papers were not read for this: where this file says an equation
is a paper's, it is on the docstring's word.

Known values. pyPhenology's `test_known_parameter_values.py` expects values
fitted with pyPhenology's code. For every model whose form changed here
(ThermalTime with T other than 0, M1, FallCooling, Alternating, MSB,
Sequential) those values are not parity targets for gophernology.

The test reports their RMSE, requires every observation to be predicted,
and does not bound them (`unbounded` in `known_test.go`).

The fit slice refits each model under the equation and holds it to the
data. ThermalTime's known cases have T = 0, where the two forms agree, and
stay bounded.

Line numbers are in the Python source at `d82af2f`:
`pyPhenology/models/thermaltime.py`, `alternating.py`, `sequential.py`,
`stat_models.py`, `utils/transforms.py`.

How each departure moves pyPhenology's known parameter values is measured
with `TestKnownParameterValues` on the Vaccinium data (48 observations a
phenophase), in days of root mean square error.

"Before" is the port that followed the code, "after" is this. The bound is
the standard deviation of the observed days (7.017 for leaves, 5.994 for
flowers); it has not been loosened.

## ThermalTime

- Code, `thermaltime.py` line 46: `temperature[temperature < T] = 0`, then the
  temperatures are summed. A day at or above `T` adds its temperature.
- Equation, docstring lines 15 to 20 (the classic growing degree day model):
  the sum from `t1` of `R_f(T_i) = max(T_i - T, 0)` is at least `F`. A day
  adds the degrees above `T`.
- gophernology: sums `max(T_i - T, 0)` (`transform.Excess`).
- Test: `TestThermalTime` "excess over T" and "excess not temperature". With
  `T = 10`, temperatures 5 10 15 20 25 and `F = 15`, the equation gives sums 0
  0 5 15 30 and index 3; the code gives 0 10 25 45 70 and index 2.
- Known values: the expected values have `T = 0`, where the two forms are the
  same. Before and after: 5.664 and 3.295, no change.

## M1

- Code, `thermaltime.py` lines 135 to 151: the sum is the same as ThermalTime's
  (temperature, not excess). Line 144 works out `(daylength / 24) ** k` and
  line 147 tiles it, and `doy_estimator` is called at line 149 with
  `threshold=F`.

  The factor is never used, so `k` and the day length do nothing.
- Docstring, lines 62 to 69: the sum from `t1` of `R_f(T_i) = max(T_i - T, 0)`
  is at least `(L_i / 24)^k * F`: the day length scales the threshold, and the
  normaliser is 24 hours. This is not the paper's equation.
- Equation, Bluemel and Chmielewski 2012, Agricultural and Forest Meteorology
  164, 10-19, Eq. (23): the forcing rate is scaled,
  `R_f(T) = max(0, T - T_BF) * (daylength / 10 h)^EXPO`, summed from `t1`
  until it reaches `F*`.

  Daylength is the time between sunrise and sunset in hours. The 10 h "is
  for normalization and to adjust the magnitude of F* to values similar to
  the one used in the original Spring-Warming model".

  Eq. (23) is on journal page 14 of the PDF in the lodge's
  `gophernology-raw` (the page header "14" precedes it in the text; the
  coordinator's reading was page 13).
- gophernology: the first day where the sum from `t1` of
  `max(T_i - T, 0) * (L_i / 10)^k` is at least `F`, `L_i` from
  `Drivers.DayLength[i]`. M1 gives no prediction when `DayLength` is not the
  length of `Temperature`.

  With `k = 0` it is ThermalTime. For `k > 0` a longer day gives more
  forcing, so an earlier event.
- Tests: `TestM1` (hand-worked: with ten degrees a day, `T = 0`, `F = 40`,
  `k = 1`, `L` of 5, 10, 15, 20 give indexes 7, 3, 2, 1; the day's own `L` is
  used; no daylight; missing day lengths).

  Also `TestM1ZeroKIsThermalTime`, `TestM1LongerDaysComeEarlier`,
  `TestM1OnTheData` (every Vaccinium site-year against Eq. (23) worked from
  the data with no model code).

  Anti-tests: the code as written ignores `k` and answers index 3 for every
  `L`; the docstring's threshold form would answer index 3 for
  `L = 20, k = 1` (threshold 33.3), where Eq. (23) gives index 1.
- Known values: pyPhenology's test has none for M1.

## FallCooling

- Code, `thermaltime.py` line 204: `temperature[temperature > T] = 0`, then the
  temperatures are summed. A day at or below `T` adds its temperature, so a
  day below zero takes the sum down.
- Equation, docstring lines 163 to 168 (Delpierre et al. 2009, simplified as
  the docstring says): `R_f(T_i) = max(T - T_i, 0)`, the cooling below `T`.
- gophernology: sums `max(T - T_i, 0)` (`transform.Cooling`).
- Test: `TestFallCooling`. With `T = 10` and temperatures 20 10 5 0 -5 the
  cooling is 0 0 5 10 15, sums 0 0 5 15 30, `F = 15` is index 3; the code
  gives sums 0 10 15 15 10 and index 2. A day at `T` adds nothing.
- Known values: none in pyPhenology's test, so no RMSE to report. Any values
  fitted under the code form are not parity targets; the fit slice refits.

## Alternating

- Code, `alternating.py` lines 65 to 68: `gdd = temperature.copy()`,
  `gdd[gdd < threshold] = 0`, then the temperatures are summed. A day at or
  above `threshold` adds its temperature.
- Equation, docstring lines 15 to 20 (Cannell and Smith 1983): the sum from
  `t1` of `R_f(T_i) = max(T_i - threshold, 0)` is at least
  `a + b * exp(c * NCD)`, `NCD` the chill days so far (days below
  `threshold`).
- gophernology: sums `max(T_i - threshold, 0)`. Chill days, the `>=`, `t1`
  and the curve are as in the code.
- Test: `TestAlternating`. `a = 5, b = 15, c = 0` and temperatures 0 0 10 10
  10 10 with `threshold = 5` give `R_f` sums 0 0 5 10 15 20 against the curve
  20: the first day with sum minus curve at least 0 is exactly 0, at index 5;
  the code gives index 3.
- Known values (the test's expected `a`, `b`, and `c` anywhere in its fitting
  range; `threshold = 5`, `t1 = 0`), RMSE of the best `c` over the range:

  | case | before (code form) | after (equation) | bound |
  |---|---|---|---|
  | vaccinium leaves | 5.144 (c = 0.012) | 8.703 (c = 0.0145)* | 7.017 |
  | vaccinium flowers | 3.282 (c = 0.0035) | 5.089 (c = 0.006) | 5.994 |

  Both cases are Alternating. * The best of 24 values.

  Both known cases fit better under the code form, by 3.6 and 1.8 days. The
  known values are int-truncated, but the grid is the same in both forms, so
  the comparison is like for like. This is evidence the expected values were
  fitted under the code as written.

  They are therefore not parity targets: the test reports these numbers,
  requires every observation to be predicted, and does not bound them; the
  fit slice refits Alternating under the equation and holds it to the data.
  The bound was not loosened for other cases.

## MSB

- Code, `alternating.py` lines 142 to 145: the same sum of temperatures as
  Alternating.
- Equation, docstring lines 86 to 91 (Jeong et al. 2013): the sum of
  `R_f = max(T_i - threshold, 0)` from `t1` is at least
  `a + b * exp(c * NCD) + d * T_mean`, `T_mean` the mean of days 1 to 60.
- gophernology: sums the excess. The spring mean is as in the code (days 1
  to 60, both included, of the temperature itself, which is what the
  docstring says).
- Test: `TestMSB`; `springFixture` gives sums of `R_f` 57 62 67 ... against a
  curve of 90, index 66, with windows one day off giving 60 or 67.
- Known values: none in pyPhenology's test, so no RMSE to report; not a
  parity target (the fit slice refits). With `d = 0` MSB is Alternating
  (`TestMSBWithZeroDIsAlternating`).

## Sequential, forcing

- Code, `sequential.py` lines 64 to 67: temperatures are zeroed where the
  chilling sum is below `C`, and where the temperature is below `f_t`; the rest
  is summed. A day at or above `f_t` adds its temperature.
- Equation, docstring line 8 ("growing degree days for forcing") and line 30
  (`f_t`, "the threshold above which warming forcing accumulates"): the
  forcing is `R_f(T_i) = max(T_i - f_t, 0)`.
- gophernology: on the days the chilling sum is at least `C`, adds
  `max(T_i - f_t, 0)`.
- Test: `TestSequential`. Chill sums 0 0.5 1.5 2 2.5 3, `C = 2`, `f_t = 15` and
  temperatures 0 5 10 20 20 20 give `R_f` 5 on the last three days, sums 0 0 0
  5 10 15, `F = 10` is index 4; the code adds 20 from index 3 and answers 3.
- Known values: none in pyPhenology's test, so no RMSE to report; not a
  parity target (the fit slice refits).

## Sequential, the triangle

- Code, `sequential.py` lines 48 to 50: three lines each set `bad_values`,
  each overwriting the last, so only `c_t_opt >= c_t_max` takes effect. A
  triangle with `c_t_min >= c_t_opt` is calculated.
- Equation: the triangle response of `triangle_response` (0 at and below
  `c_t_min` and at and above `c_t_max`, 1 at `c_t_opt`) needs
  `c_t_min < c_t_opt < c_t_max`.
- gophernology: Predict gives no prediction (`ok` is false) unless
  `c_t_min < c_t_opt < c_t_max`. All three pairs are covered by those two
  conditions.
- Test: `TestSequentialTriangle`: equal minimum and optimum, minimum above
  optimum, equal optimum and maximum, optimum above maximum, and all reversed
  are each refused; a proper triangle gives index 1. The code calculates the
  first two.
- Known values: none in pyPhenology's test; see the forcing entry above.

## Checked, and no departure

- Uniforc (`chuine_models.py` lines 52 to 62): docstring `R_f = 1 / (1 +
  exp(b * (T_i - c)))`, summed from `t1`, at least `F`. `sigmoid2` is
  `expit(-(b * (T - c)))`, which is that. Matches.
- Unichill (lines 122 to 144): the docstring has "TODO: unichill equation".
  Chuine 2000 as the docstring cites: chilling `1 / (1 + exp(a_c * (T - c_c)^2 +
  b_c * (T - c_c)))` from `t0` until it sums to `C`, then forcing `1 / (1 +
  exp(b_f * (T - c_f)))` summed to `F`.

  The code does this; the forcing is zeroed while the chilling sum is
  below `C`, so the day it reaches `C` counts. Matches.
- `sigmoid3` (`transforms.py` line 109): counting the parentheses in
  `expit(-(a * ((t - c)**2) + b * (t - c)))`, the one opened by `-(` closes
  after the `b` term, so the whole of `a (t-c)^2 + b (t-c)` is negated. That is
  the docstring's formula and Chuine's.

  (A form with the parenthesis closed after the `a` term would be
  `-(a (t-c)^2) + b (t-c)`; it is not what the line says. `TestSigmoids`
  "sigmoid3" fails for that form.) Matches.
- `sigmoid2` (line 77) and `triangle_response` (lines 31 to 48):
  match their docstrings. `triangle_response` leaves a NaN as it is.
- `doy_estimator` (lines 160 to 205): the first value `>= threshold`, 999 when
  none. `>=` kept everywhere; it is the code's and agrees with the docstring
  equations (`\geq`). Alternating's prose says "greater than"; its
  equation says `\geq`, which is followed.
- `mean_temperature` (lines 5 to 28): days `start_doy <= doy <= end_doy`.
  Matches the use in MSB (1 to 60).
- `daylength` (lines 112 to 150): checked against the CSV day length column of
  both datasets, within its two-decimal rounding (see the report).
- Naive: `intercept + slope * latitude`. Matches.
- Linear: `mean(T) * slope + intercept`. Matches; see below for the window.

## Noted, not changed

- Linear's window. The docstring (`stat_models.py` lines 29 to 35) gives
  `time_start` a default of 1 (Jan 1) and `time_length` 90, "Jan. 1 - March
  31"; the code's default is `time_start = 0` (line 42), and both ends are
  included, so the window is days 0 to 90, 91 days from 31 December.

  The known-values test passes `time_start: 0` itself. A docstring default
  is not an equation, so the code's default is kept, and gophernology's
  `Linear` default is 0 and 90. Whether the intent is 1 to 90 is a question
  for the author.
- Quirks of the arithmetic that are not departures from an equation and are
  kept as ported: float32 sigmoids and their sums; a threshold above 1e6 (the
  code's argmax of an all-false array returns the first day; here it is no
  prediction).

## Where the algorithms depart from SciPy's and pyPhenology's

The entries above are equations. These are algorithms: places where
gophernology works out the same thing another way, so no run matches
SciPy's or pyPhenology's number for number. Each is deliberate, and is
named again in the code where it is made.

### Random numbers: PCG, not numpy's generator

- SciPy's `differential_evolution` draws from numpy's generator, seeded by
  `seed`.
- gophernology draws from Go's `math/rand/v2` PCG, seeded by
  `FitOptions.Seed` (`fit/evolution.go`, `generator`). The algorithm and
  its order of draws in each step are SciPy's; the numbers are not.
- Two smaller changes go with it: the two members a mutation takes are
  drawn directly, not by shuffling the population and keeping the first
  five, and a dither range with equal ends is a constant and draws nothing.
- So a run with SciPy's seed is not SciPy's run. "Fitting is faithful" in
  `design.md` is a tolerance on the loss and the held-out predictions, not
  the same population member for member.

### No final polish

- SciPy polishes the best member with L-BFGS-B by default (`polish=True`),
  and pyPhenology leaves it on.
- gophernology does not polish. A phenology model's loss moves in whole
  days, so its gradient is zero almost everywhere, and the polish would
  only spend evaluations (`fit/evolution.go`).

### Stacking solved, not searched

- pyPhenology's `WeightedEnsemble.fit` searches the weights by differential
  evolution, each from 1 to 10, then normalises them to sum to 1, so no
  weight can fall below 1/(1 + 10(n - 1)).
- gophernology minimises the held-out error directly. With weights that
  sum to 1, the weighted mean misses by the weighted sum of the members'
  misses, so the error is w'Gw, G the Gram matrix of the misses.
- It is minimised over weights that are non-negative and sum to 1, by
  projected gradient descent onto that simplex (`fit/stack.go`). A member
  can get no weight at all.
- The solve stops when no weight moves by 1e-13, or after 100,000 steps.
  `WeightedEnsemble.Converged` says whether every repeat settled: a member
  that never crosses, missing by hundreds of days, can slow it that far.
- Tests: `TestStackKeepsWeightsNonNegative` (members 2 and 4 days late
  give all the weight to the first, where free signs would take 2 and
  -1), `TestStackRecoversAMix`, `TestStackSaysWhenItStops`,
  `TestWeightedSaysWhetherStackingSettled`.

## Day length

- `design.md` asks celestial for day length. celestial has no sun yet
  (janearc/celestial#3).
- Until it has, gophernology uses pyPhenology's own approximation
  (`utils/transforms.py` lines 112 to 150, from the phenor package) as
  `model.DayLength`. It is checked against both datasets' day length
  column (`TestDayLengthMatchesTheData`).
- One change: pyPhenology takes a day of the year and counts a negative
  one forward by 365 days; `model.DayLength` takes the date itself, so the
  days before 1 January of a leap year are not a day out.
- The check against celestial's day lengths in `design.md`'s "Checking"
  waits for that issue.
