package model

import "github.com/janearc/gophernology/model/internal/transform"

// Uniforc is pyPhenology's Uniforc model (chuine_models.py, after Chuine
// 2000): a single phase forcing model. Each day from day t1 on adds a
// forcing unit 1 / (1 + exp(b * (T - c))) for the day's temperature T, and
// the event happens on the first day the units sum to at least F.
//
// The units and their sum are float32, as in pyPhenology. Its parameters
// are t1, F, b and c. Build one with New.
type Uniforc struct{ base }

// Unichill is pyPhenology's Unichill model (chuine_models.py, after Chuine
// 2000): a two phase model. Chilling units accumulate from day t0 by the
// three parameter sigmoid of the temperature (a_c, b_c, c_c).
//
// Forcing units accumulate by the two parameter sigmoid (b_f, c_f) on the
// days after the chilling sum has reached C, counting the day it does.
//
// The event happens when the forcing units sum to at least F. Both sums
// are float32, as in pyPhenology. Its parameters are t0, C, F, b_f, c_f,
// a_c, b_c and c_c. Build one with New.
type Unichill struct{ base }

// Predict returns the index of the day the forcing units reach F.
func (m Uniforc) Predict(d Drivers) (day int, ok bool) {
	first := dayOfYearAt(d.Start)
	onset, b, c := m.value("t1"), m.value("b"), m.value("c")
	forcing := make([]float32, len(d.Temperature))
	for i, temperature := range d.Temperature {
		if float64(first+i) >= onset {
			forcing[i] = transform.Sigmoid2(temperature, b, c)
		}
	}
	needed := float32(m.value("F"))
	return transform.CrossingIndex(transform.Accumulate(forcing), needed)
}

// Predict returns the index of the day the forcing units reach F, once the
// chilling units have reached C.
func (m Unichill) Predict(d Drivers) (day int, ok bool) {
	chilled := transform.Accumulate(m.chilling(d))
	required := float32(m.value("C"))
	b, c := m.value("b_f"), m.value("c_f")
	forcing := make([]float32, len(d.Temperature))
	for i, temperature := range d.Temperature {
		// not "at least": a sum that is not a number is not below C
		// either
		if !(chilled[i] < required) {
			forcing[i] = transform.Sigmoid2(temperature, b, c)
		}
	}
	needed := float32(m.value("F"))
	return transform.CrossingIndex(transform.Accumulate(forcing), needed)
}

// chilling is each day's chilling unit: the three parameter sigmoid of the
// temperature from day t0 on, and zero before it.
func (m Unichill) chilling(d Drivers) []float32 {
	first := dayOfYearAt(d.Start)
	onset := m.value("t0")
	a, b, c := m.value("a_c"), m.value("b_c"), m.value("c_c")
	units := make([]float32, len(d.Temperature))
	for i, temperature := range d.Temperature {
		if float64(first+i) >= onset {
			units[i] = transform.Sigmoid3(temperature, a, b, c)
		}
	}
	return units
}
