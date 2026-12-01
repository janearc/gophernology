package model

// This file is data: each model's parameters in pyPhenology's order, with
// the default search ranges its all_required_parameters gives (commit
// d82af2f). A parameter pyPhenology fixes by default, such as Alternating's
// threshold, has Min, Max and Value all equal to that default.

// ranged is a parameter with a search range and no fixed value. Its Value
// is the middle of the range: a place to start, not a pyPhenology default.
func ranged(name string, low, high float64) Parameter {
	return Parameter{
		Name: name, Value: (low + high) / 2, Min: low, Max: high,
	}
}

// fixed is a parameter pyPhenology fixes to a value unless it is given a
// range.
func fixed(name string, value float64) Parameter {
	return Parameter{Name: name, Value: value, Min: value, Max: value}
}

// registry holds every model's definition, by name. It is read only.
var registry = map[string]definition{
	"ThermalTime": {"ThermalTime", []Parameter{
		ranged("t1", -67, 298), ranged("T", -25, 25),
		ranged("F", 0, 1000),
	}, func(b base) Model { return ThermalTime{b} }},
	"M1": {"M1", []Parameter{
		ranged("t1", -67, 298), ranged("T", -25, 25),
		ranged("F", 0, 1000), ranged("k", 0, 50),
	}, func(b base) Model { return M1{b} }},
	"FallCooling": {"FallCooling", []Parameter{
		ranged("t1", 182, 365), ranged("T", -25, 25),
		ranged("F", 0, 1000),
	}, func(b base) Model { return FallCooling{b} }},
	"Uniforc": {"Uniforc", []Parameter{
		ranged("t1", -67, 298), ranged("F", 0, 200),
		ranged("b", -20, 0), ranged("c", -50, 50),
	}, func(b base) Model { return Uniforc{b} }},
	"Unichill": {"Unichill", []Parameter{
		ranged("t0", -67, 298), ranged("C", 0, 300),
		ranged("F", 0, 200), ranged("b_f", -20, 0),
		ranged("c_f", -50, 50), ranged("a_c", 0, 20),
		ranged("b_c", -20, 20), ranged("c_c", -50, 50),
	}, func(b base) Model { return Unichill{b} }},
	"Alternating": {"Alternating", []Parameter{
		fixed("threshold", 5), fixed("t1", 1),
		ranged("a", -1000, 1000), ranged("b", 0, 5000),
		ranged("c", -5, 0),
	}, func(b base) Model { return Alternating{b} }},
	"MSB": {"MSB", []Parameter{
		fixed("threshold", 5), fixed("t1", 1), ranged("d", -100, 100),
		ranged("a", -1000, 1000), ranged("b", 0, 5000),
		ranged("c", -5, 0),
	}, func(b base) Model { return MSB{b} }},
	"Sequential": {"Sequential", []Parameter{
		ranged("t0", -67, 298), ranged("c_t_min", -25, 10),
		ranged("c_t_opt", -10, 10), ranged("c_t_max", 0, 10),
		ranged("C", 0, 100), ranged("f_t", 0, 20),
		ranged("F", 0, 1000),
	}, func(b base) Model { return Sequential{b} }},
	"Linear": {"Linear", []Parameter{
		ranged("intercept", -67, 298), ranged("slope", -25, 25),
		fixed("time_start", 0), fixed("time_length", 90),
	}, func(b base) Model { return Linear{b} }},
	"Naive": {"Naive", []Parameter{
		ranged("intercept", -67, 298), ranged("slope", -25, 25),
	}, func(b base) Model { return Naive{b} }},
}
