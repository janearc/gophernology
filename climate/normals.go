package climate

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// NormalsSource names the product Normals reads.
const NormalsSource = "NOAA 1991-2020 U.S. Daily Climate Normals"

// Normals is the typical year at a place: the 1991-2020 daily normal mean
// temperature at the nearest station within its limits.
type Normals struct {
	limits   Limits
	stations []normalsStation
}

type normalsStation struct {
	Station
	version string
	mean    map[[2]int]float64 // (month, day) to °C; 29 February included
}

// LoadNormals reads every file matching pattern in fsys, each one
// station's file from NOAA's normals-daily 1991-2020 access directory.
// It refuses a file without a usable dly-tavg-normal (the daily mean
// temperature normal) for every day of the year, 29 February included.
func LoadNormals(
	fsys fs.FS, pattern string, limits Limits,
) (*Normals, error) {
	names, err := fs.Glob(fsys, pattern)
	if err != nil {
		return nil, fmt.Errorf(
			"climate: normals pattern %q: %w", pattern, err,
		)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf(
			"climate: no normals files match %q", pattern,
		)
	}
	n := &Normals{limits: limits}
	for _, name := range names {
		s, err := readNormals(fsys, name)
		if err != nil {
			return nil, err
		}
		n.stations = append(n.stations, s)
	}
	return n, nil
}

// normalsColumns are the columns a normals file must carry.
var normalsColumns = []string{
	"STATION", "DATE", "LATITUDE", "LONGITUDE", "ELEVATION", "NAME",
	"DLY-TAVG-NORMAL",
}

// readNormals reads one station's normals file into a normalsStation.
func readNormals(fsys fs.FS, name string) (normalsStation, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return normalsStation{}, fmt.Errorf(
			"climate: normals %s: %w", name, err,
		)
	}
	sum := sha256.Sum256(raw)
	r := csv.NewReader(strings.NewReader(string(raw)))
	header, err := r.Read()
	if err != nil {
		return normalsStation{}, fmt.Errorf(
			"climate: normals %s: header: %w", name, err,
		)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	for _, want := range normalsColumns {
		if _, ok := col[want]; !ok {
			return normalsStation{}, fmt.Errorf(
				"climate: normals %s: no %s column", name, want,
			)
		}
	}
	s := normalsStation{
		version: "sha256:" + hex.EncodeToString(sum[:]),
		mean:    map[[2]int]float64{},
	}
	for line := 2; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return normalsStation{}, fmt.Errorf(
				"climate: normals %s line %d: %w",
				name, line, err,
			)
		}
		field := func(c string) string {
			return strings.TrimSpace(rec[col[c]])
		}
		if s.ID == "" {
			s.ID, s.Name = field("STATION"), field("NAME")
			places := map[string]*float64{
				"LATITUDE":  &s.Latitude,
				"LONGITUDE": &s.Longitude,
				"ELEVATION": &s.Elevation,
			}
			for c, dst := range places {
				v, err := strconv.ParseFloat(field(c), 64)
				if err != nil {
					return normalsStation{}, fmt.Errorf(
						"climate: normals %s line %d: "+
							"%s: %w",
						name, line, c, err,
					)
				}
				*dst = v
			}
		}
		var month, day int
		_, err = fmt.Sscanf(field("DATE"), "%d-%d", &month, &day)
		if err != nil {
			return normalsStation{}, fmt.Errorf(
				"climate: normals %s line %d: date %q: %w",
				name, line, field("DATE"), err,
			)
		}
		f, err := strconv.ParseFloat(field("DLY-TAVG-NORMAL"), 64)
		if err != nil || !Usable(f) {
			return normalsStation{}, fmt.Errorf(
				"climate: normals %s line %d: %w: "+
					"mean %q is not a temperature",
				name, line, ErrNoClimate,
				field("DLY-TAVG-NORMAL"),
			)
		}
		s.mean[[2]int{month, day}] = (f - 32) * 5 / 9
	}
	first := calendar.Date{Year: 2024, Month: time.January, Day: 1}
	for d := first; d.Year == 2024; d = d.AddDays(1) {
		if _, ok := s.mean[[2]int{int(d.Month), d.Day}]; !ok {
			return normalsStation{}, fmt.Errorf(
				"climate: normals %s: %w: "+
					"no normal for %02d-%02d",
				name, ErrNoClimate, int(d.Month), d.Day,
			)
		}
	}
	return s, nil
}

// Stations lists the stations the normals hold.
func (n *Normals) Stations() []Station {
	out := make([]Station, len(n.stations))
	for i, s := range n.stations {
		out[i] = s.Station
	}
	return out
}

// Daily is the typical daily mean at the place, from the nearest station
// within the limits. It never falls back to a station beyond them.
func (n *Normals) Daily(
	ctx context.Context, at calendar.Place, first, last calendar.Date,
) ([]float64, Provenance, error) {
	if err := ctx.Err(); err != nil {
		return nil, Provenance{}, err
	}
	if err := checkSpan(first, last); err != nil {
		return nil, Provenance{}, err
	}
	var best *normalsStation
	var why []string
	for i := range n.stations {
		s := &n.stations[i]
		if err := n.limits.within(s.Station, at); err != nil {
			why = append(why, err.Error())
			continue
		}
		if best == nil || s.Distance(at) < best.Distance(at) {
			best = s
		}
	}
	if best == nil {
		return nil, Provenance{}, fmt.Errorf(
			"%w: no normals station within limits: %s",
			ErrNoClimate, strings.Join(why, "; "),
		)
	}
	out := make([]float64, 0, last.SubDays(first)+1)
	for d := first; !d.After(last); d = d.AddDays(1) {
		out = append(out, best.mean[[2]int{int(d.Month), d.Day}])
	}
	source := provenance(
		NormalsSource, best.version, best.Station, at, true,
	)
	return out, source, nil
}

// checkSpan refuses dates off the calendar and a span that runs backwards.
func checkSpan(first, last calendar.Date) error {
	if !first.Valid() || !last.Valid() {
		return fmt.Errorf(
			"climate: %v to %v: not calendar dates", first, last,
		)
	}
	if last.Before(first) {
		return fmt.Errorf("climate: %v is before %v", last, first)
	}
	return nil
}
