package climate

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// RecordSource names the product Record reads, and how its mean is made.
const RecordSource = "NOAA GHCN-Daily, mean of TMAX and TMIN"

// Record is one station's historical daily mean temperature, from
// GHCN-Daily's by-station file. It speaks for places within its limits.
//
// The daily mean is (TMAX + TMIN) / 2, which is how NOAA's daily normals
// define their mean, so a fit on the record and a prediction on the
// normals measure the same thing.
//
// GHCN-Daily's own TAVG is not used: at most stations it covers only
// some years, and where it exists it is a mean of hourly readings, which
// differs from the normals' definition.
type Record struct {
	station Station
	limits  Limits
	version string
	// mean is in °C, only days with both extremes unflagged.
	mean map[calendar.Date]float64
}

// LoadRecord reads one GHCN-Daily by-station file, plain or gzipped (by
// the .gz suffix). The by-station file does not carry the station's
// position, so the caller gives it.
//
// A day has a mean when it has both a TMAX and a TMIN without a quality
// flag; a value with a flag is treated as missing.
func LoadRecord(
	fsys fs.FS, name string, station Station, limits Limits,
) (*Record, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf(
			"climate: record %s: %w", name, err,
		)
	}
	sum := sha256.Sum256(raw)
	var src io.Reader = strings.NewReader(string(raw))
	if strings.HasSuffix(name, ".gz") {
		z, err := gzip.NewReader(src)
		if err != nil {
			return nil, fmt.Errorf(
				"climate: record %s: %w", name, err,
			)
		}
		defer z.Close()
		src = z
	}
	r := &Record{
		station: station,
		limits:  limits,
		version: "sha256:" + hex.EncodeToString(sum[:]),
		mean:    map[calendar.Date]float64{},
	}
	extremes := map[string]map[calendar.Date]float64{"TMAX": {}, "TMIN": {}}
	scan := bufio.NewScanner(src)
	for line := 1; scan.Scan(); line++ {
		f := strings.Split(scan.Text(), ",")
		if len(f) < 6 {
			return nil, fmt.Errorf(
				"climate: record %s line %d: "+
					"%d fields, want at least 6",
				name, line, len(f),
			)
		}
		if f[0] != station.ID {
			return nil, fmt.Errorf(
				"climate: record %s line %d: "+
					"station %s, want %s",
				name, line, f[0], station.ID,
			)
		}
		into, kept := extremes[f[2]]
		if !kept || f[5] != "" {
			continue
		}
		d, err := parseYMD(f[1])
		if err != nil {
			return nil, fmt.Errorf(
				"climate: record %s line %d: %w",
				name, line, err,
			)
		}
		tenths, err := strconv.ParseFloat(f[3], 64)
		if err != nil {
			return nil, fmt.Errorf(
				"climate: record %s line %d: value %q: %w",
				name, line, f[3], err,
			)
		}
		if !Usable(tenths) {
			continue
		}
		into[d] = tenths / 10
	}
	if err := scan.Err(); err != nil {
		return nil, fmt.Errorf("climate: record %s: %w", name, err)
	}
	for d, high := range extremes["TMAX"] {
		if low, ok := extremes["TMIN"][d]; ok {
			r.mean[d] = (high + low) / 2
		}
	}
	return r, nil
}

// parseYMD reads a date written as four digits of year, two of month and
// two of day, with no separators.
func parseYMD(s string) (calendar.Date, error) {
	if len(s) != 8 {
		return calendar.Date{}, fmt.Errorf("date %q is not YYYYMMDD", s)
	}
	y, e1 := strconv.Atoi(s[:4])
	m, e2 := strconv.Atoi(s[4:6])
	d, e3 := strconv.Atoi(s[6:])
	if e1 != nil || e2 != nil || e3 != nil {
		return calendar.Date{}, fmt.Errorf("date %q is not YYYYMMDD", s)
	}
	return calendar.New(y, time.Month(m), d)
}

// Station is the station the record is from.
func (r *Record) Station() Station { return r.station }

// Daily is the recorded daily mean for every day from first to last. A
// single missing or flagged day makes the span ErrNoClimate, naming the
// first such day and how many there are; it never fills a gap.
func (r *Record) Daily(
	ctx context.Context, at calendar.Place, first, last calendar.Date,
) ([]float64, Provenance, error) {
	if err := ctx.Err(); err != nil {
		return nil, Provenance{}, err
	}
	if err := checkSpan(first, last); err != nil {
		return nil, Provenance{}, err
	}
	if err := r.limits.within(r.station, at); err != nil {
		return nil, Provenance{}, fmt.Errorf(
			"%w: %v", ErrNoClimate, err,
		)
	}
	out := make([]float64, 0, last.SubDays(first)+1)
	var missing int
	var firstMissing calendar.Date
	for d := first; !d.After(last); d = d.AddDays(1) {
		v, ok := r.mean[d]
		if !ok {
			if missing == 0 {
				firstMissing = d
			}
			missing++
			continue
		}
		out = append(out, v)
	}
	if missing > 0 {
		return nil, Provenance{}, fmt.Errorf(
			"%w: station %s has no usable mean for %d of the days "+
				"from %v to %v, the first %v",
			ErrNoClimate, r.station.ID, missing, first, last,
			firstMissing,
		)
	}
	source := provenance(RecordSource, r.version, r.station, at, false)
	return out, source, nil
}
