package model

import (
	"errors"
	"math"
	"slices"
	"testing"
)

// spec is a parameter as pyPhenology lists it in all_required_parameters:
// a search range, or a fixed value when low equals high.
type spec struct {
	name      string
	low, high float64
}

// pyPhenologyDefaults is every model's parameters in pyPhenology's order,
// copied again by hand from the Python (commit d82af2f), so that a slip in
// defaults.go is caught by comparing two copies.
var pyPhenologyDefaults = map[string][]spec{
	"ThermalTime": {{"t1", -67, 298}, {"T", -25, 25}, {"F", 0, 1000}},
	"M1": {{"t1", -67, 298}, {"T", -25, 25}, {"F", 0, 1000},
		{"k", 0, 50}},
	"FallCooling": {{"t1", 182, 365}, {"T", -25, 25}, {"F", 0, 1000}},
	"Uniforc": {{"t1", -67, 298}, {"F", 0, 200}, {"b", -20, 0},
		{"c", -50, 50}},
	"Unichill": {{"t0", -67, 298}, {"C", 0, 300}, {"F", 0, 200},
		{"b_f", -20, 0}, {"c_f", -50, 50}, {"a_c", 0, 20},
		{"b_c", -20, 20}, {"c_c", -50, 50}},
	"Alternating": {{"threshold", 5, 5}, {"t1", 1, 1}, {"a", -1000, 1000},
		{"b", 0, 5000}, {"c", -5, 0}},
	"MSB": {{"threshold", 5, 5}, {"t1", 1, 1}, {"d", -100, 100},
		{"a", -1000, 1000}, {"b", 0, 5000}, {"c", -5, 0}},
	"Sequential": {{"t0", -67, 298}, {"c_t_min", -25, 10},
		{"c_t_opt", -10, 10}, {"c_t_max", 0, 10}, {"C", 0, 100},
		{"f_t", 0, 20}, {"F", 0, 1000}},
	"Linear": {{"intercept", -67, 298}, {"slope", -25, 25},
		{"time_start", 0, 0}, {"time_length", 90, 90}},
	"Naive": {{"intercept", -67, 298}, {"slope", -25, 25}},
}

// valuesOf is a parameter list as a map of values by name.
func valuesOf(p []Parameter) map[string]float64 {
	values := map[string]float64{}
	for _, q := range p {
		values[q.Name] = q.Value
	}
	return values
}

// TestDefaultParameters: each model's names, order and ranges are
// pyPhenology's; a fixed default has Min, Max and Value the same.
func TestDefaultParameters(t *testing.T) {
	if len(pyPhenologyDefaults) != len(registry) {
		t.Fatalf("%d models in the table, %d registered",
			len(pyPhenologyDefaults), len(registry))
	}
	for name, want := range pyPhenologyDefaults {
		got, err := DefaultParameters(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %d parameters, want %d", name, len(got), len(want))
		}
		for i, w := range want {
			g := got[i]
			if g.Name != w.name || g.Min != w.low || g.Max != w.high {
				t.Errorf("%s[%d]: got %+v, want %+v", name, i, g, w)
			}
			if g.Value < g.Min || g.Value > g.Max {
				t.Errorf("%s %s: value %v is outside its range",
					name, g.Name, g.Value)
			}
		}
	}
}

// TestDefaultParametersFixedAndCopy: Alternating's threshold is 5 and its
// t1 is 1; and what DefaultParameters returns is the caller's own copy.
func TestDefaultParametersFixedAndCopy(t *testing.T) {
	got, err := DefaultParameters("Alternating")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Value != 5 || got[1].Value != 1 {
		t.Errorf("fixed defaults: got %v and %v, want 5 and 1",
			got[0].Value, got[1].Value)
	}
	got[0].Value = 99
	again, _ := DefaultParameters("Alternating")
	if again[0].Value != 5 {
		t.Error("DefaultParameters shares its slice with the registry")
	}
	if _, err := DefaultParameters("Nope"); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("unknown name: got %v, want ErrUnknownModel", err)
	}
}

// TestEveryModelBuilds: New makes each of the ten from its defaults, with
// its own name and its parameters in pyPhenology's order, and
// WithParameters of its own parameters gives the same model.
func TestEveryModelBuilds(t *testing.T) {
	for name := range pyPhenologyDefaults {
		defaults, _ := DefaultParameters(name)
		m := must(t, name, valuesOf(defaults))
		if m.Name() != name {
			t.Errorf("%s: Name is %q", name, m.Name())
		}
		if !slices.Equal(m.Parameters(), defaults) {
			t.Errorf("%s: parameters %v, want %v",
				name, m.Parameters(), defaults)
		}
		same, err := m.WithParameters(m.Parameters())
		if err != nil || same.Name() != name ||
			!slices.Equal(same.Parameters(), defaults) {
			t.Errorf("%s: WithParameters of its own: %v, %v", name, same, err)
		}
	}
}

// TestNewRefusals: each of these is refused with ErrParameter, or with
// ErrUnknownModel for the name.
func TestNewRefusals(t *testing.T) {
	full := map[string]float64{"t1": 1, "T": 0, "F": 10}
	with := func(name string, value float64) map[string]float64 {
		values := map[string]float64{"t1": 1, "T": 0, "F": 10}
		values[name] = value
		return values
	}
	cases := []struct {
		name   string
		model  string
		params map[string]float64
		want   error
	}{
		{"unknown model", "Nope", full, ErrUnknownModel},
		{"unknown parameter", "ThermalTime", with("x", 1), ErrParameter},
		{"missing parameter", "ThermalTime",
			map[string]float64{"t1": 1, "T": 0}, ErrParameter},
		{"no parameters", "ThermalTime", nil, ErrParameter},
		{"NaN value", "ThermalTime", with("F", math.NaN()), ErrParameter},
		{"infinite value", "ThermalTime", with("F", math.Inf(1)), ErrParameter},
	}
	for _, c := range cases {
		m, err := New(c.model, c.params)
		if !errors.Is(err, c.want) || m != nil {
			t.Errorf("%s: got %v, %v; want error %v", c.name, m, err, c.want)
		}
	}
}

// TestNewWidensRanges: a value outside the default range is taken, and the
// range grows to hold it; a value inside leaves the range alone. Alternating
// takes its fixed defaults when it is not given them.
//
// A parameter pyPhenology fixes by default, given another value, is fixed
// at that value, so a fit does not search it. Broken by widening, a
// threshold of 7 would be searched from 5 to 7.
func TestNewWidensRanges(t *testing.T) {
	m := must(t, "ThermalTime", map[string]float64{"t1": 500, "T": 0, "F": -4})
	byName := map[string]Parameter{}
	for _, p := range m.Parameters() {
		byName[p.Name] = p
	}
	if p := byName["t1"]; p.Value != 500 || p.Min != -67 || p.Max != 500 {
		t.Errorf("t1 widened upwards: %+v", p)
	}
	if p := byName["F"]; p.Value != -4 || p.Min != -4 || p.Max != 1000 {
		t.Errorf("F widened downwards: %+v", p)
	}
	if p := byName["T"]; p.Value != 0 || p.Min != -25 || p.Max != 25 {
		t.Errorf("T left alone: %+v", p)
	}
	a := must(t, "Alternating", map[string]float64{"a": 1, "b": 2, "c": -1})
	want := Parameter{Name: "threshold", Value: 5, Min: 5, Max: 5}
	if got := a.Parameters()[0]; got != want {
		t.Errorf("Alternating threshold: got %+v, want %+v", got, want)
	}
	b := must(t, "Alternating", map[string]float64{
		"a": 1, "b": 2, "c": -1, "threshold": 7, "t1": -3})
	given := []Parameter{{Name: "threshold", Value: 7, Min: 7, Max: 7},
		{Name: "t1", Value: -3, Min: -3, Max: -3}}
	if got := b.Parameters()[:2]; !slices.Equal(got, given) {
		t.Errorf("Alternating fixed parameters given: got %+v, want %+v",
			got, given)
	}
}

// TestWithParametersRefusals: each bad list is refused with ErrParameter
// and the receiver is as it was.
func TestWithParametersRefusals(t *testing.T) {
	m := must(t, "ThermalTime", map[string]float64{"t1": 1, "T": 0, "F": 10})
	good := m.Parameters()
	edit := func(change func(p []Parameter) []Parameter) []Parameter {
		return change(slices.Clone(good))
	}
	cases := map[string][]Parameter{
		"too few": good[:2],
		"too many": append(slices.Clone(good),
			Parameter{Name: "k", Value: 1, Min: 0, Max: 2}),
		"unknown name": edit(func(p []Parameter) []Parameter {
			p[2].Name = "G"
			return p
		}),
		"repeated name": edit(func(p []Parameter) []Parameter {
			p[2].Name = "t1"
			return p
		}),
		"NaN value": edit(func(p []Parameter) []Parameter {
			p[2].Value = math.NaN()
			return p
		}),
		"infinite minimum": edit(func(p []Parameter) []Parameter {
			p[2].Min = math.Inf(-1)
			return p
		}),
		"range the wrong way round": edit(func(p []Parameter) []Parameter {
			p[2].Min, p[2].Max = 20, 5
			return p
		}),
		"value above its range": edit(func(p []Parameter) []Parameter {
			p[2].Value = p[2].Max + 1
			return p
		}),
		"value below its range": edit(func(p []Parameter) []Parameter {
			p[2].Value = p[2].Min - 1
			return p
		}),
	}
	for name, list := range cases {
		next, err := m.WithParameters(list)
		if !errors.Is(err, ErrParameter) || next != nil {
			t.Errorf("%s: got %v, %v; want ErrParameter", name, next, err)
		}
	}
	if !slices.Equal(m.Parameters(), good) {
		t.Errorf("a refusal changed the model: %v", m.Parameters())
	}
}

// TestWithParametersMakesANewModel: the new model has the new values and
// the new range, in pyPhenology's order whatever order they were given in,
// and the receiver is unchanged.
func TestWithParametersMakesANewModel(t *testing.T) {
	m := must(t, "ThermalTime", map[string]float64{"t1": 1, "T": 0, "F": 10})
	before := m.Parameters()
	reversed := []Parameter{
		{Name: "F", Value: 3000, Min: 0, Max: 5000},
		{Name: "T", Value: 2, Min: -25, Max: 25},
		{Name: "t1", Value: 1, Min: -67, Max: 298},
	}
	next, err := m.WithParameters(reversed)
	if err != nil {
		t.Fatal(err)
	}
	got := next.Parameters()
	if got[0].Name != "t1" || got[1].Name != "T" || got[2].Name != "F" {
		t.Errorf("order: got %v", got)
	}
	if got[2].Value != 3000 || got[2].Max != 5000 {
		t.Errorf("new value and range: got %+v", got[2])
	}
	if !slices.Equal(m.Parameters(), before) {
		t.Errorf("receiver changed: %v", m.Parameters())
	}
	if next.Name() != "ThermalTime" {
		t.Errorf("Name: got %q", next.Name())
	}
}

// TestParametersIsACopy: writing to what Parameters returns does not
// change the model or what it predicts.
func TestParametersIsACopy(t *testing.T) {
	m := must(t, "ThermalTime", map[string]float64{"t1": 1, "T": 0, "F": 30})
	drivers := from1January(repeat(10, 6))
	before, _ := m.Predict(drivers)
	p := m.Parameters()
	p[0].Value, p[2].Value = 200, 1
	if after, _ := m.Predict(drivers); after != before {
		t.Errorf("prediction changed from %d to %d", before, after)
	}
	if m.Parameters()[2].Value != 30 {
		t.Errorf("parameters changed: %v", m.Parameters())
	}
}
