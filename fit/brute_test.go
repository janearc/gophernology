package fit

import (
	"context"
	"errors"
	"math"
	"testing"
)

// TestBruteFindsTheGridMinimum: 21 points from -1 to 1 are a step of 0.1,
// so a minimum at (0.3, -0.5) is a grid point and is found, after every
// one of the 441 points is asked.
func TestBruteFindsTheGridMinimum(t *testing.T) {
	f := func(x []float64) float64 {
		a, b := x[0]-0.3, x[1]+0.5
		return a*a + b*b
	}
	r, err := Brute(context.Background(), f, box(2, -1, 1),
		BruteOptions{Points: 21})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(r.X[0]-0.3) > 1e-9 || math.Abs(r.X[1]+0.5) > 1e-9 ||
		r.Evaluations != 441 || !r.Converged || r.Iterations != 0 {
		t.Errorf("got %+v", r)
	}
}

// TestBruteHoldsFixedBounds: a fixed parameter is not a grid axis.
func TestBruteHoldsFixedBounds(t *testing.T) {
	f := func(x []float64) float64 {
		if x[1] != 7 {
			t.Fatalf("fixed parameter at %v", x[1])
		}
		return math.Abs(x[0] - 0.5)
	}
	r, err := Brute(context.Background(), f, []Bound{{0, 1}, {7, 7}},
		BruteOptions{Points: 5})
	if err != nil {
		t.Fatal(err)
	}
	if r.Evaluations != 5 || r.X[0] != 0.5 {
		t.Errorf("got %+v", r)
	}
}

// TestBruteKeepsTheFirstMinimum: on a tie the first grid point in order
// is kept, the last parameter varying fastest, as numpy's argmin keeps
// the first.
func TestBruteKeepsTheFirstMinimum(t *testing.T) {
	flat := func([]float64) float64 { return 2 }
	r, err := Brute(context.Background(), flat, box(2, -3, 3),
		BruteOptions{Points: 4})
	if err != nil {
		t.Fatal(err)
	}
	if r.X[0] != -3 || r.X[1] != -3 || r.Loss != 2 {
		t.Errorf("got %+v", r)
	}
}

// TestBruteRefuses: fewer than two points, bad bounds, nothing to search,
// and a cancelled context.
func TestBruteRefuses(t *testing.T) {
	f := func([]float64) float64 { return 0 }
	if _, err := Brute(context.Background(), f, box(1, 0, 1),
		BruteOptions{Points: 1}); !errors.Is(err, ErrOptions) {
		t.Errorf("one point: %v", err)
	}
	if _, err := Brute(context.Background(), f, []Bound{{1, 0}},
		BruteOptions{Points: 3}); !errors.Is(err, ErrBounds) {
		t.Errorf("turned bound: %v", err)
	}
	if _, err := Brute(context.Background(), f, []Bound{{1, 1}},
		BruteOptions{Points: 3}); !errors.Is(err, ErrNothingToFit) {
		t.Errorf("fixed bound: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Brute(ctx, f, box(1, 0, 1),
		BruteOptions{Points: 3}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}
