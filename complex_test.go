package nct

import (
	"math"
	"testing"
)

func TestCloseWithTouchOnBothSides(t *testing.T) {
	tests := []struct {
		name     string
		side     Direction
		freeRisk float64
		outcome  string
	}{
		{"buy leaves free risk armed", Up, 100, "fr"},
		{"sell leaves free risk armed", Down, 100, "fr"},
		{"buy also hits stop", Up, 150, "sl"},
		{"sell also hits stop", Down, 150, "sl"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := DefaultSettings(ComplexMode)
			s.FreeRisk = tc.freeRisk
			e, err := New(s, 5)
			if err != nil {
				t.Fatal(err)
			}
			stop, target := 100-float64(tc.side)*2, 100+float64(tc.side)*2
			e.complex.positions = []Position{{Side: tc.side, Entry: 100, Stop: stop, Target: target, Amount: 2}}
			e.complex.active[0] = []int{0}
			e.checkSide(1, Bar{High: 102.1, Low: 97.9}, nil, tc.side, 0)
			events := e.complex.exits
			if len(events) != 2 || events[0].Kind != "tp" || events[1].Kind != tc.outcome {
				t.Fatalf("got %+v", events)
			}
			if !e.complex.positions[0].Closed || len(e.complex.active[0]) != 0 {
				t.Fatal("position remained open")
			}
		})
	}
}

func TestZeroDistanceKeepsPineDownSubtractionOrder(t *testing.T) {
	t.Parallel()
	s := DefaultSettings(ComplexMode)
	s.NumericMode = PineTS
	e, err := New(s, 1)
	if err != nil {
		t.Fatal(err)
	}
	n := Node{HighNode: 100, LowCorrection: 100}
	e.updateAmount(&n, Down)
	if n.AmountCorrection != 0 || math.Signbit(n.AmountCorrection) {
		t.Fatalf("got signed amount %v", n.AmountCorrection)
	}
	p := Position{Amount: n.AmountCorrection}
	e.closePosition(0, 0, "tp", &p)
	state := e.Snapshot().Statistics
	if state.Profit != nil || state.ProfitState != "negative_infinity" {
		t.Fatalf("got %+v", state)
	}
}
