package climate

import (
	"fmt"
	"math"

	"github.com/janearc/gophernology/calendar"
)

// Station is a weather station: where it is, and what it is called.
type Station struct {
	ID        string
	Name      string
	Latitude  float64 // degrees north
	Longitude float64 // degrees east
	Elevation float64 // metres above sea level
}

// earthRadius is the IUGG mean radius of the Earth, in metres.
const earthRadius = 6371008.8

// Distance is the great-circle distance from the station to the place, in
// metres, on a sphere of the Earth's mean radius.
func (s Station) Distance(at calendar.Place) float64 {
	rad := math.Pi / 180
	φ1, φ2 := s.Latitude*rad, at.Latitude*rad
	dφ := (at.Latitude - s.Latitude) * rad
	dλ := (at.Longitude - s.Longitude) * rad
	h := math.Sin(dφ/2)*math.Sin(dφ/2) +
		math.Cos(φ1)*math.Cos(φ2)*math.Sin(dλ/2)*math.Sin(dλ/2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(h)))
}

// Limits is how far a station may be from a place and still speak for it.
type Limits struct {
	// Distance is in metres.
	Distance float64
	// ElevationDelta is in metres, either way.
	ElevationDelta float64
}

// within reports whether the station may speak for the place, and why not.
func (l Limits) within(s Station, at calendar.Place) error {
	if d := s.Distance(at); d > l.Distance {
		return fmt.Errorf(
			"station %s is %.0f m from the place, beyond %.0f m",
			s.ID, d, l.Distance,
		)
	}
	if e := math.Abs(s.Elevation - at.Elevation); e > l.ElevationDelta {
		return fmt.Errorf(
			"station %s is %.0f m above or below the place, "+
				"beyond %.0f m",
			s.ID, e, l.ElevationDelta,
		)
	}
	return nil
}

// provenance is the record of a station speaking for a place.
func provenance(
	source, version string, s Station, at calendar.Place, typical bool,
) Provenance {
	return Provenance{
		Source:         source,
		Version:        version,
		Station:        s.ID,
		Distance:       s.Distance(at),
		ElevationDelta: s.Elevation - at.Elevation,
		Typical:        typical,
	}
}

// Usable refuses a value that is not a temperature: not finite, or one of
// the sentinels NOAA files use for a missing value.
func Usable(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	switch v {
	case -9999, -7777, -6666, -5555, -4444:
		return false
	}
	return true
}
