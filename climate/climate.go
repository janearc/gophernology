// Package climate is where gophernology's weather comes from: daily mean
// temperature at a place, and a record of which station gave it.
package climate

import (
	"context"
	"errors"

	"github.com/janearc/gophernology/calendar"
)

// Climate gives daily mean temperature at a place.
type Climate interface {
	// Daily returns one value per day from first to last inclusive, in °C,
	// and where they came from. It returns ErrNoClimate, wrapped with the
	// particulars, rather than a series with holes.
	Daily(
		ctx context.Context, at calendar.Place,
		first, last calendar.Date,
	) ([]float64, Provenance, error)
}

// Provenance says where the weather came from.
type Provenance struct {
	// Source is e.g. "NOAA 1991-2020 U.S. Daily Climate Normals".
	Source string
	// Version is the product's version or the file's checksum.
	Version string
	// Station is the station identifier.
	Station string
	// Distance is in metres from the place.
	Distance float64
	// ElevationDelta is in metres, station minus place.
	ElevationDelta float64
	// Typical is true for normals: a typical year, not a historical one.
	Typical bool
}

// ErrNoClimate means there is no complete weather for the place and days
// asked: no station near enough, days missing, or values refused.
var ErrNoClimate = errors.New(
	"climate: no climate data for this place and season",
)
