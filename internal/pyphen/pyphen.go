// Package pyphen reads pyPhenology's test datasets (testdata/pyphenology)
// and builds model.Drivers from them, the way pyPhenology's
// utils.load_test_data and its predictor formatting do (models/utils/misc.py
// temperature_only_data_prep).
//
// It is for tests, and sits at the module's root, not under model, so the
// fit package's tests can import it too.
//
// pyPhenology's temperature files have a row for each site, year and day of
// the year, with days before 1 January numbered 0, -1, ... A site-year's
// rows become one Drivers whose Start is the date of its first row, and
// whose index i is the day of the year first + i.
//
// Observations whose site-year has no temperatures are dropped, as
// pyPhenology drops them.
package pyphen

import (
	"compress/gzip"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/janearc/gophernology/calendar"
	"github.com/janearc/gophernology/model"
)

// The phenophase ids in pyPhenology's observations.
const (
	// AllPhenophases keeps every observation.
	AllPhenophases = 0
	// Budburst is phenophase 371.
	Budburst = 371
	// ColouredLeaves is phenophase 498.
	ColouredLeaves = 498
	// Flowers is phenophase 501.
	Flowers = 501
)

// ErrDataset is wrapped by every refusal to load a dataset.
var ErrDataset = errors.New("pyphen: dataset refused")

// Observation is one row of a pyPhenology observations file.
type Observation struct {
	Species    string
	Site       string
	Year       int
	DayOfYear  int // the observed day, counted from 1 January of Year
	Phenophase int
}

// SiteYear names one site-year of temperatures.
type SiteYear struct {
	Site string
	Year int
}

// Series is one site-year's drivers and the day of the year of its first
// day.
type Series struct {
	Drivers  model.Drivers
	FirstDay int // the day of the year of index 0
}

// Dataset is a dataset's observations and the drivers they predict from.
type Dataset struct {
	Observations []Observation // those with temperatures, in file order
	Dropped      int           // those without, as pyPhenology drops them
	Series       map[SiteYear]Series
}

// files names each dataset's observations file and temperature file.
var files = map[string][2]string{
	"vaccinium": {"vaccinium_obs.csv", "vaccinium_temperature.csv"},
	"aspen":     {"aspen_obs.csv", "aspen_temperature.csv.gz"},
}

// Load reads the dataset ("vaccinium" or "aspen") from dir, keeping the
// observations of one phenophase, or all of them for AllPhenophases.
func Load(dir, name string, phenophase int) (Dataset, error) {
	names, ok := files[name]
	if !ok {
		return Dataset{}, fmt.Errorf(
			"%w: no dataset %q", ErrDataset, name,
		)
	}
	observations, err := readObservations(
		filepath.Join(dir, names[0]), phenophase)
	if err != nil {
		return Dataset{}, err
	}
	series, err := readSeries(filepath.Join(dir, names[1]))
	if err != nil {
		return Dataset{}, err
	}
	set := Dataset{Series: series}
	for _, o := range observations {
		if _, has := series[SiteYear{o.Site, o.Year}]; has {
			set.Observations = append(set.Observations, o)
		} else {
			set.Dropped++
		}
	}
	return set, nil
}

// ObservedIndex is the index into the observation's drivers of the day it
// was observed. It is only meaningful for an observation of the dataset.
func (s Dataset) ObservedIndex(o Observation) int {
	return o.DayOfYear - s.Series[SiteYear{o.Site, o.Year}].FirstDay
}

// table is a csv file with its header.
type table struct {
	column map[string]int
	rows   [][]string
}

// readTable reads a csv file, through gzip when its name ends in .gz.
func readTable(path string) (table, error) {
	file, err := os.Open(path)
	if err != nil {
		return table{}, fmt.Errorf("%w: %v", ErrDataset, err)
	}
	defer file.Close()
	var in io.Reader = file
	if strings.HasSuffix(path, ".gz") {
		zipped, err := gzip.NewReader(file)
		if err != nil {
			return table{}, fmt.Errorf(
				"%w: %s: %v", ErrDataset, path, err,
			)
		}
		defer zipped.Close()
		in = zipped
	}
	records, err := csv.NewReader(in).ReadAll()
	if err != nil || len(records) == 0 {
		return table{}, fmt.Errorf("%w: %s: unreadable or empty: %v",
			ErrDataset, path, err)
	}
	column := map[string]int{}
	for i, name := range records[0] {
		column[name] = i
	}
	return table{column: column, rows: records[1:]}, nil
}

// columns is the positions of the named columns, or an error naming the
// first one the file lacks.
func (t table) columns(path string, names ...string) ([]int, error) {
	positions := make([]int, len(names))
	for i, name := range names {
		at, ok := t.column[name]
		if !ok {
			return nil, fmt.Errorf("%w: %s has no column %q",
				ErrDataset, path, name)
		}
		positions[i] = at
	}
	return positions, nil
}

// readObservations reads an observations file, keeping one phenophase or
// all of them.
func readObservations(path string, phenophase int) ([]Observation, error) {
	t, err := readTable(path)
	if err != nil {
		return nil, err
	}
	at, err := t.columns(path,
		"species", "site_id", "year", "doy", "phenophase")
	if err != nil {
		return nil, err
	}
	var kept []Observation
	for n, row := range t.rows {
		numbers, err := integers(row, at[2:])
		if err != nil {
			return nil, rowError(path, n, err)
		}
		o := Observation{
			Species: row[at[0]], Site: row[at[1]], Year: numbers[0],
			DayOfYear: numbers[1], Phenophase: numbers[2],
		}
		if phenophase == AllPhenophases || o.Phenophase == phenophase {
			kept = append(kept, o)
		}
	}
	return kept, nil
}

// rowError is the refusal of the n-th row after the header of a file; the
// header is line 1.
func rowError(path string, n int, err error) error {
	return fmt.Errorf("%w: %s line %d: %v", ErrDataset, path, n+2, err)
}

// integers parses the fields of a row at these positions as whole numbers.
func integers(row []string, at []int) ([]int, error) {
	numbers := make([]int, len(at))
	for i, position := range at {
		n, err := strconv.Atoi(row[position])
		if err != nil {
			return nil, err
		}
		numbers[i] = n
	}
	return numbers, nil
}

// temperatureRow is one row of a temperature file.
type temperatureRow struct {
	day         int
	temperature float64
	dayLength   float64
	latitude    float64
}

// readSeries reads a temperature file into a Series for each site-year.
func readSeries(path string) (map[SiteYear]Series, error) {
	t, err := readTable(path)
	if err != nil {
		return nil, err
	}
	at, err := t.columns(path, "site_id", "year", "doy", "temperature",
		"daylength", "latitude")
	if err != nil {
		return nil, err
	}
	grouped := map[SiteYear][]temperatureRow{}
	for n, record := range t.rows {
		key, row, err := parseRow(record, at)
		if err != nil {
			return nil, rowError(path, n, err)
		}
		grouped[key] = append(grouped[key], row)
	}
	series := make(map[SiteYear]Series, len(grouped))
	for key, rows := range grouped {
		s, err := build(key, rows)
		if err != nil {
			return nil, fmt.Errorf(
				"%w: %s: %v", ErrDataset, path, err,
			)
		}
		series[key] = s
	}
	return series, nil
}

// parseRow reads one record of a temperature file, with the positions of
// site_id, year, doy, temperature, daylength and latitude in at.
func parseRow(record []string, at []int) (SiteYear, temperatureRow, error) {
	numbers, err := integers(record, at[1:3])
	if err != nil {
		return SiteYear{}, temperatureRow{}, err
	}
	var reals [3]float64
	for i, position := range at[3:] {
		reals[i], err = strconv.ParseFloat(record[position], 64)
		if err != nil {
			return SiteYear{}, temperatureRow{}, err
		}
	}
	return SiteYear{record[at[0]], numbers[0]},
		temperatureRow{day: numbers[1], temperature: reals[0],
			dayLength: reals[1], latitude: reals[2]}, nil
}

// build makes one site-year's Series from its rows, in any order. The days
// must run one after another from a day on or before 1 January, with one
// latitude.
func build(key SiteYear, rows []temperatureRow) (Series, error) {
	slices.SortFunc(rows, func(a, b temperatureRow) int {
		return a.day - b.day
	})
	first := rows[0].day
	if first > 1 {
		return Series{}, fmt.Errorf(
			"%v starts on day %d, after 1 January", key, first,
		)
	}
	january := calendar.Date{Year: key.Year, Month: time.January, Day: 1}
	drivers := model.Drivers{
		Start:    january.AddDays(first - 1),
		Latitude: rows[0].latitude,
	}
	for i, row := range rows {
		if row.day != first+i || row.latitude != drivers.Latitude {
			return Series{}, fmt.Errorf(
				"%v: day %d breaks the series", key, row.day,
			)
		}
		drivers.Temperature = append(
			drivers.Temperature, row.temperature,
		)
		drivers.DayLength = append(drivers.DayLength, row.dayLength)
	}
	return Series{Drivers: drivers, FirstDay: first}, nil
}
