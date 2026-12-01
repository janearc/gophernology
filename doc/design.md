# gophernology: design

Decided 2026-12-01, after two reviews, and amended the same day after
the first code review to say what is true. This is the contract the
first slices are built to; a change to it is a change to this file first.

## What it does

gophernology tells you what a plant's foliage is doing on a given day at a
given place. You name a species, a place and a date. It answers with the
plant's leaf stage and flowering status on that date, the events that bound
them, and how sure it is of each.

Phenology is the timing of recurring events in a plant's year: buds
breaking, leaves opening, flowering, leaves colouring, leaves falling.
These events follow the weather more than the calendar.

A Yoshino cherry needs enough winter cold and then enough spring warmth
before it blooms, which is why its peak bloom moves by weeks from year to
year.

gophernology treats a plant as one thing on a timeline. It knows nothing of
a plant's shape. A renderer that knows how to draw a tree asks gophernology
what state the foliage is in, then draws that state. The state is the only
thing that passes between them.

It is written in Go. Day length at a latitude and date is pyPhenology's
approximation, `model.DayLength`, until celestial
(`github.com/janearc/celestial`) has a sun (janearc/celestial#3); then it
comes from celestial.

## Where it comes from

The models, their fitting, and the ensembles are a port of pyPhenology
(Taylor 2018, *Journal of Open Source Software*, doi 10.21105/joss.00827),
MIT-licensed, pinned at commit `d82af2f`. Ported code keeps pyPhenology's
copyright notice and licence text in `NOTICE`.

pyPhenology computes day length itself with an approximation, and so
does gophernology until celestial has a sun. Everything else ports as
written, save what `departures.md` lists, and the port is held to
pyPhenology's own answers (see "Checking").

What gophernology adds: answering for a date rather than an event, carrying
uncertainty and its reasons through to the answer, seasons in both
hemispheres, and a species catalogue so a caller names a plant instead of
supplying parameters.

## Places and dates

```go
// Place is where the plant grows.
type Place struct {
	Latitude  float64 // degrees north; above 0 is north, below 0 is south
	Longitude float64 // degrees east, -180 to 180
	Elevation float64 // metres above sea level
}

// Validate refuses a latitude of exactly 0, out-of-range coordinates, and
// values that are not finite. Phenology on the equator is out of scope.
func (p Place) Validate() error

// Date is a calendar date at the place, with no time of day and no zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func (d Date) Valid() bool        // false for 2027-02-29 and the like
func (d Date) DayOfYear() int     // 1 to 365, or 366 in a leap year
func (d Date) AddDays(n int) Date // across month and year ends, leap years included
func (d Date) SubDays(e Date) int // days from e to d; d.SubDays(d.AddDays(-3)) == 3
func (d Date) Compare(e Date) int // -1, 0 or 1
func (d Date) Before(e Date) bool
func (d Date) After(e Date) bool
```

A date is a day on the calendar where the plant grows. It is not a
`time.Time`: a plant has no time zone and no daylight saving, and a
calendar date carried as an instant can shift a day when it crosses a zone.

## Seasons

A season is one growing year at one place. Which season a date belongs to
depends on the hemisphere:

- **North:** season *Y* is calendar year *Y*.
- **South:** season *Y* runs from 1 July of *Y* to 30 June of *Y* + 1. A
  date in July or later belongs to season `on.Year`; a date before July to
  season `on.Year - 1`.

Each season's drivers start early enough to count the winter's chilling:

- **North:** 1 September of *Y* - 1 to 31 December of *Y*.
- **South:** 1 March of *Y* to 30 June of *Y* + 1.

Driver index 0 is `Drivers.Start`, and the index of any date is
`date.SubDays(drivers.Start)`.

pyPhenology's day-of-year coordinates, with negative days reaching into
the previous year, are converted at each ported model's boundary and
nowhere else, with 365- and 366-day years counted correctly.

A query looks at its own season first. A neighbouring season is computed
only when a boundary crosses into it: dormancy from the previous season's
`bare`, or into the next season's `bud-break`.

A July query in the north with that year's weather succeeds even when the
years either side have no climate data.

## Events and tracks

```go
// Event is a dated transition in the plant's year.
type Event string

const (
	EventBudBreak   Event = "bud-break"   // first leaf buds open
	EventFirstLeaf  Event = "first-leaf"  // first leaves unfold
	EventFullLeaf   Event = "full-leaf"   // leaves reach full size
	EventColour     Event = "colour"      // leaves begin to change colour
	EventLeafFall   Event = "leaf-fall"   // leaves begin to drop
	EventBare       Event = "bare"        // the last leaf is down
	EventFirstBloom Event = "first-bloom" // first flowers open
	EventPeakBloom  Event = "peak-bloom"  // most flowers open
	EventEndBloom   Event = "end-bloom"   // last flowers fade
)
```

Foliage and flowering are two tracks, ordered separately, so a species
that blooms before it leafs out is ordinary.

**Foliage**, in canonical order: `bud-break`, `first-leaf`, `full-leaf`,
`colour`, `leaf-fall`, `bare`.

| Stage       | From                         | To           |
|-------------|------------------------------|--------------|
| `Dormant`   | `bare`, of the season before | `bud-break`  |
| `BudBreak`  | `bud-break`                  | `first-leaf` |
| `LeafOut`   | `first-leaf`                 | `full-leaf`  |
| `FullLeaf`  | `full-leaf`                  | `colour`     |
| `Colouring` | `colour`                     | `leaf-fall`  |
| `LeafFall`  | `leaf-fall`                  | `bare`       |

**Flowering**, in canonical order: `first-bloom`, `peak-bloom`,
`end-bloom`. Its statuses are `PreBloom` (before `first-bloom`), `InBloom`
(from `first-bloom` to `end-bloom`), and `PostBloom` (from `end-bloom`).

Rules that hold on both tracks:

- **Intervals are half-open,** `[from, to)`: a stage is in force on its
  first day and not on the day the next begins.
- **Ties follow canonical order.** Two transitions on the same day resolve
  in track order; the stage between them is `[d, d)` and is never in force.
- **Nothing is guessed.** When an event bounding the query date has no
  answer, the known boundaries are kept and the stage is unknown:
  `LeafStageUnknown` with the stages it could be, or `BloomUnknown`.

  Example: full leaf on 20 May, leaf fall on 20 October, no model for
  colour; on 1 October the stage is `LeafStageUnknown`, possibly `FullLeaf`
  or `Colouring`.
- **Peak only.** A species with only `peak-bloom` modelled is `InBloom` on
  its peak day, with both boundaries unknown for `no_model`. On any other
  day it is `BloomUnknown`.
- **Inverted fits are reported, not repaired.** If separately fitted events
  come out of order (`end-bloom` before `first-bloom`), the raw estimates
  stay in the season, the conflict is named on the state, and the span
  they bound is unknown. Dates are never swapped.
- **Missing next-season weather.** On a known `bare` day the stage is
  `Dormant`, its start known and its end unknown for `missing_climate`.

  On every later date of the season the stage is `LeafStageUnknown`:
  nothing bounds the earliest `bud-break`. `bare` stays in the season,
  and the unresolved boundary carries `missing_climate`.
- **Dormancy is known only from a known `bare`.** Before this season's
  `bud-break`, with the season before's `bare` unknown for any reason,
  the stage is `LeafStageUnknown`, and `From` is that `bare` with its
  reason.

  It could be any stage from the season before's last known foliage
  event, or from the start of the track when there is none, to
  `bud-break`, in canonical order with `Dormant` last: the same bracket
  as anywhere else, across the season line.

## The answer

```go
type LeafStage string

const (
	Dormant          LeafStage = "dormant"
	BudBreak         LeafStage = "bud-break"
	LeafOut          LeafStage = "leaf-out"
	FullLeaf         LeafStage = "full-leaf"
	Colouring        LeafStage = "colouring"
	LeafFall         LeafStage = "leaf-fall"
	LeafStageUnknown LeafStage = "unknown"
)

type BloomStatus string

const (
	PreBloom     BloomStatus = "pre-bloom"
	InBloom      BloomStatus = "in-bloom"
	PostBloom    BloomStatus = "post-bloom"
	BloomUnknown BloomStatus = "unknown"
)

// Reason is why a boundary has no date.
type Reason string

const (
	NoModel         Reason = "no_model"          // the species has no model for the event
	ThresholdNotMet Reason = "threshold_not_met" // the model never crossed (too mild a winter, too cool a summer)
	MissingClimate  Reason = "missing_climate"   // no weather for the season the event falls in
	OutOfRange      Reason = "out_of_range"      // the place is outside the fit's range
)
```

`threshold_not_met` also covers a prediction outside the season's
window: a day before the first of the season's drivers or after the last
is not an event of this season.

```go

// Boundary is one end of a stage.
type Boundary struct {
	Event    Event
	Known    bool
	Estimate Estimate // when Known
	Reason   Reason   // when not Known
}

type Foliage struct {
	Stage    LeafStage
	Possible []LeafStage // when Stage is LeafStageUnknown
	From, To Boundary
}

type Flowering struct {
	Status   BloomStatus
	From, To Boundary
}

// Estimate is a predicted date and its range.
type Estimate struct {
	Day         Date
	Early, Late Date    // the interval
	Level       float64 // its coverage, e.g. 0.9
	By          string  // the model or ensemble that made it
	Calibrated  bool    // false: the spread of models and parameters given this weather,
	                    // not checked against held-out observations
	Members     int     // ensemble or bootstrap members asked
	NonCrossing int     // members whose threshold was never met; not dropped from the count
}

// Provenance says where the weather came from.
type Provenance struct {
	Source         string  // e.g. "NOAA 1991-2020 U.S. Daily Climate Normals"
	Version        string
	Station        string  // station identifier
	Distance       float64 // metres from the place
	ElevationDelta float64 // metres, station minus place
	Typical        bool    // true for normals: a typical year, not a historical one
}

// Conflict is two events fitted out of order.
type Conflict struct {
	Earlier, Later Event // in canonical order
}

// Season is one plant's growing year at one place.
type Season struct {
	Species    string
	Place      Place
	Year       int
	Events     map[Event]Estimate // events with an answer
	Unknown    map[Event]Reason   // events without one, and why
	Provenance Provenance
	Cites      []string // the fits applied: answered or threshold_not_met
}

// State is the answer for one date.
type State struct {
	Species    string
	Place      Place
	On         Date
	Foliage    Foliage
	Flowering  Flowering
	Events     map[Event]Estimate // from the season the date belongs to
	Conflicts  []Conflict
	Provenance Provenance // the date's own season's
	Cites      []string   // the date's own season's
}

// SeasonOf computes one season whole.
func SeasonOf(ctx context.Context, species string, at Place, year int, opts ...Option) (Season, error)

// WhatInSeason answers for one date from seasons already computed. prev and
// next may be nil; a boundary that needs a missing one is unknown for
// missing_climate.
func WhatInSeason(prev, this, next *Season, on Date) (State, error)

// What computes the seasons it needs and answers for one date.
func What(ctx context.Context, species string, at Place, on Date, opts ...Option) (State, error)
```

These are the root package's names, aliases of the `season` package's
own. `season` names three stages differently, `BudBreaking`,
`InFullLeaf` and `Falling`, and its events have no `Event` prefix,
because there events and stages share one package.

`What` is `SeasonOf` and `WhatInSeason` together; both paths apply the same
rules. There is no cache inside the package.

A `State`'s `Events`, `Provenance` and `Cites` come from the season the
date belongs to. A neighbouring season's events appear only in the
boundaries they bound.

A caller asking about many dates computes the season once with
`SeasonOf` and asks `WhatInSeason` for each date. Every map and slice in
a returned `Season` or `State` is the caller's own copy.

Errors, wrapped with their particulars and tested with `errors.Is`:

```go
var (
	ErrUnknownSpecies = errors.New("gophernology: species not in the catalogue")
	ErrInvalidPlace   = calendar.ErrInvalidPlace // "calendar: not a place gophernology answers for"
	ErrInvalidDate    = season.ErrInvalidDate    // "season: not a calendar date"
	ErrNoClimate      = climate.ErrNoClimate     // "climate: no climate data for this place and season"
)
```

Each error keeps the prefix of the package that owns it. `errors.Is` is
the contract, not the text.

A place outside a species' fitted range is not an error: the events are
unknown for `out_of_range`, so a caller still gets what is known.

## Climate

```go
// Climate gives daily mean temperature at a place.
type Climate interface {
	// Daily returns one value per day from first to last inclusive, in °C.
	Daily(ctx context.Context, at Place, first, last Date) ([]float64, Provenance, error)
}

func WithClimate(c Climate) Option
```

Daily mean only; minimum and maximum are not drivers in this design. Every
`Climate` refuses values that are `NaN`, infinite, or a sentinel such as
`-9999`, and returns `ErrNoClimate` rather than a series with holes.

The root does not take a `Climate`'s word for it. A series whose length
is not one value a day from first to last, or holding such a value, is
`ErrNoClimate`, naming the day and why.

There is no default `Climate` until the normals data module exists:
`WithClimate` is required, and without it every answer is
`ErrNoClimate`.

Then the default is `Normals`, built on NOAA's 1991-2020 U.S. Daily
Climate Normals, 29 February included. They give the typical year at a
place, and their `Provenance` says `Typical`.

`Normals` uses the nearest station within a maximum distance and
elevation difference, says which one, and returns `ErrNoClimate` where
there is none. It never falls back to a distant station.

The normals are data, kept in their own module (`gophernology-data`) the
way celestial-data keeps celestial's catalogues, so the library does not
carry every station in the country.

## Models

```go
// Drivers is one place's season of inputs. Index 0 is Start.
type Drivers struct {
	Start       Date
	Temperature []float64 // daily mean, °C
	DayLength   []float64 // hours, model.DayLength until celestial has a sun
	Latitude    float64
}

// Model predicts the index of the day an event happens. Models are
// immutable: nothing a model does changes it, and one model is safe to
// call from many goroutines.
type Model interface {
	Name() string
	Parameters() []Parameter                     // a copy
	WithParameters(p []Parameter) (Model, error) // a new model; the receiver is unchanged
	Predict(d Drivers) (day int, ok bool)        // ok is false when the threshold is never met
}

// Parameter is one fitted value and the range a fit may search.
type Parameter struct {
	Name     string
	Value    float64
	Min, Max float64
}
```

Ported from pyPhenology, with its names: `ThermalTime`, `M1`, `Uniforc`,
`Unichill`, `Alternating`, `MSB`, `Sequential`, `FallCooling`, and the
baselines `Linear` and `Naive`.

The shared arithmetic (triangle and sigmoid responses, the forcing
accumulator, the crossing day) is one internal package.

## Fitting and ensembles

```go
// Observation is one dated event, ready to fit.
type Observation struct {
	Species string
	Site    string
	Season  int
	Event   Event
	Day     Date
}

func Fit(ctx context.Context, m Model, obs []Observation, drivers map[SiteSeason]Drivers, opts FitOptions) (Model, Report, error)
```

`Fit` minimises root mean square error in days with differential
evolution, ported, not borrowed, and compared with SciPy's run single
process with a fixed seed. Basin hopping and brute force follow.

Where the port departs from SciPy's and pyPhenology's algorithms (PCG
for numpy's generator, no L-BFGS-B polish, stacking solved rather than
searched) is in `departures.md`.

- `Ensemble`: several models, equal weights.
- `WeightedEnsemble`: weights by stacking (Dormann et al. 2018) over
  repeated held-out splits, solved on the simplex, then every member
  refitted on the whole training set with those weights.
- `Bootstrap`: one model fitted on many resamples; its spread is an
  `Estimate`'s interval. A member that never crosses its threshold is
  counted in `NonCrossing`, not dropped.

An ensemble or bootstrap answers by one rule, fit's, wherever it is
asked: known only when its median member crosses, the interval from
weighted quantiles at level 0.9, and the day the weighted mean of the
members that crossed, or for a `Bootstrap` the median member's.

When the late quantile falls on a member that never crossed, the
interval has no upper bound within the season. The estimate says so
with `LateOpen`, and its `Late` is the season's last driver day, never
a date outside the window.

Observations reach `Fit` as dated events. Exact-date records, such as the
National Park Service's peak bloom dates, pass through as they are.

Turning status records (a plant seen without open buds on one visit, with
them on the next) into dated events is its own step, written when the
first such dataset is chosen.

It is grouped by individual plant and episode, never pooled across
plants, with a bracket-width limit, and the midpoint of the admissible
days as the target.

## Species

```go
type Species struct {
	Name   string // binomial, e.g. "Prunus × yedoensis"
	Common string
	Events map[Event]Fitted
}

type Fitted struct {
	Model      string
	Parameters map[string]float64 // a single model
	Members    []Member           // an ensemble or bootstrap; empty for a single model
	Range      Range
	Studies    int                // independent studies the fit draws on
	Cites      []string
}

type Member struct {
	Model      string
	Parameters map[string]float64
	Weight     float64
}

// Range is where a fit holds: where its observations came from.
type Range struct {
	South, North float64 // latitude, degrees
	West, East   float64 // longitude, degrees; West > East crosses the antimeridian
	Low, High    float64 // elevation, metres
}

func (r Range) Contains(at Place) bool

func Catalogue() []Species
```

Every entry cites its studies and the range they were fitted over. A
species resting on one study says so in `Studies` and in its citation; its
interval comes from the bootstrap on the observations that exist and is
not widened by a guessed amount.

An event enters the catalogue only with a fit; anything else is
`no_model`.

The catalogue starts with Yoshino cherry (*Prunus × yedoensis*), London
plane (*Platanus × acerifolia*), Japanese maple (*Acer palmatum*), bigleaf
hydrangea (*Hydrangea macrophylla*), and Botta's pocket gopher (*Thomomys
bottae*).

The last two share a foliage response and are tested as giving identical
seasons.

## Checking

- **The port is faithful.** On pyPhenology's Vaccinium and aspen data, each
  model with known parameters predicts the days pyPhenology predicts,
  with pyPhenology's day lengths. The same check with celestial's, the
  difference reported, waits for janearc/celestial#3.
- **Fitting is faithful.** Differential evolution's loss and held-out
  predictions land within a stated tolerance of SciPy's, pinned version,
  `workers=1`, fixed seed.
- **The answers are right.** Predictions are scored against observations
  the fit never saw, split by year, and the error reported per species and
  event. Until that is recorded a species' entry is marked pending.
- **Models are safe to share,** under the race detector.

Two acceptance targets close the first slices.

**A, a synthetic season.** A made-up temperature series and a known event
schedule from late *Y* - 1 through *Y*, every event present.

The tests check membership on every transition day, including dormancy
across the new year; ties; an inverted pair reported.

They also check a July query with the neighbouring years' weather
withheld; both missing-next-season cases; and a Southern Hemisphere
season built from its own southern drivers, not a northern one shifted
half a year.

**B, Yoshino peak bloom.** `Unichill` fitted to the Park Service's Tidal
Basin peak-bloom dates (peak is when 70% of the Yoshino blossoms are open)
against daily mean temperature at one pinned Washington station, over a
fixed range of years, the later years held out.

Every other Yoshino event is `no_model`. The tests check that the season
gives a peak-bloom estimate with its model, citation and provenance; that
the peak day is `InBloom` with both boundaries `no_model` and the foliage
`LeafStageUnknown`; and that a day before the peak is `BloomUnknown`.

## Not in scope

- A plant's shape, or anything that varies across one plant.
- Drawing, or turning a stage into leaf amounts or colours.
- Flower colour.
- Fetching weather from the network.
- Minimum and maximum temperature as drivers.
- The equator, evergreens' needle turnover, and tropical wet-dry seasons.

## Open questions

1. Normals: the distance and elevation limits for a station, and what to
   use outside the United States.
2. Where each first species' parameters beyond Yoshino's peak bloom come
   from, and which events have published observations at all.
3. Whether the season windows suit every species in the catalogue, or
   should be set per species.
