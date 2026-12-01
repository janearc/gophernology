package model

import (
	"testing"
	"time"

	"github.com/janearc/gophernology/calendar"
)

// day is a calendar date.
func day(year int, month time.Month, dayOfMonth int) calendar.Date {
	return calendar.Date{Year: year, Month: month, Day: dayOfMonth}
}

// must builds a model by name, or stops the test.
func must(t *testing.T, name string, params map[string]float64) Model {
	t.Helper()
	m, err := New(name, params)
	if err != nil {
		t.Fatalf("New(%q, %v): %v", name, params, err)
	}
	return m
}

// repeat is a series of n days all at one value.
func repeat(value float64, n int) []float64 {
	series := make([]float64, n)
	for i := range series {
		series[i] = value
	}
	return series
}

// from1January is drivers starting on 1 January 2027, where the day of the
// year of index i is i + 1.
func from1January(temperature []float64) Drivers {
	return Drivers{Start: day(2027, time.January, 1), Temperature: temperature}
}

// predictCase is one hand-worked prediction: a model, drivers, and the
// index and ok it must give.
type predictCase struct {
	name    string
	model   string
	params  map[string]float64
	drivers Drivers
	index   int
	ok      bool
}

// runCases checks each case.
func runCases(t *testing.T, cases []predictCase) {
	t.Helper()
	for _, c := range cases {
		m := must(t, c.model, c.params)
		index, ok := m.Predict(c.drivers)
		if index != c.index || ok != c.ok {
			t.Errorf("%s: %s%v gave %d, %v; want %d, %v",
				c.name, c.model, c.params, index, ok, c.index, c.ok)
		}
	}
}
