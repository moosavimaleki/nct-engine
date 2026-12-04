package nct_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	nct "hamgit.ir/hamed19/nct-go-engine"
)

func chart() []nct.Bar {
	return []nct.Bar{
		{Time: 1000, Open: 100, High: 101, Low: 99, Close: 100},
		{Time: 2000, Open: 100, High: 104, Low: 100, Close: 103},
		{Time: 3000, Open: 103, High: 103, Low: 101, Close: 102},
		{Time: 4000, Open: 102, High: 106, Low: 102, Close: 105},
		{Time: 5000, Open: 105, High: 105, Low: 103, Close: 104},
	}
}

func TestNodeReferenceModes(t *testing.T) {
	for _, test := range []struct {
		name                     string
		mode                     nct.Mode
		start, pivot, correction int
		high, low                float64
	}{
		{"complex pivot from previous bar", nct.ComplexMode, 0, 1, 2, 104, 101},
		{"node initial extrema start at bar two", nct.NodeMode, 2, 3, 4, 106, 103},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s := nct.DefaultSettings(test.mode)
			s.EndTime = nil
			var atTwo nct.Snapshot
			end, err := nct.Replay(context.Background(), chart(), s, func(row nct.Snapshot) error {
				if row.Index == 2 {
					atTwo = row
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			result := atTwo
			if test.mode == nct.NodeMode {
				result = end
			}
			if len(result.Up) != 1 {
				t.Fatalf("expected one upward node, have %+v", result.Up)
			}
			got := result.Up[0]
			if got.IndexPreNode != test.start || got.IndexNode != test.pivot ||
				got.IndexCorrection != test.correction || got.HighNode != test.high ||
				got.LowCorrection != test.low || got.NumberNode != 1 ||
				got.AmountCorrection != test.high-test.low {
				t.Fatalf("unexpected node %+v", got)
			}
			if got.TimeNode != chart()[test.pivot].Time || got.TimeCorrection != chart()[test.correction].Time {
				t.Fatalf("bad pivot time %+v", got)
			}
		})
	}
}

func TestDefaultCountingMode(t *testing.T) {
	t.Parallel()
	settings := nct.DefaultSettings("")
	complexSettings := nct.DefaultSettings(nct.ComplexMode)
	if !reflect.DeepEqual(settings, complexSettings) {
		t.Fatalf("omitted mode returned %+v, want %+v", settings, complexSettings)
	}

	bars := chart()
	ctx := context.Background()
	want, err := nct.Replay(ctx, bars, complexSettings, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings.Mode = ""
	got, err := nct.Replay(ctx, bars, settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("omitted mode returned %+v, want %+v", got, want)
	}
}

func TestReplayMatchesPushAndRetainsSnapshots(t *testing.T) {
	t.Parallel()
	bars := chart()
	settings := nct.DefaultSettings(nct.ComplexMode)
	stream, err := nct.New(settings, len(bars)-1)
	if err != nil {
		t.Fatal(err)
	}
	end, err := nct.Replay(context.Background(), bars, settings, func(view nct.Snapshot) error {
		if err := stream.Push(bars[view.Index]); err != nil {
			return err
		}
		if !reflect.DeepEqual(view, stream.Snapshot()) {
			t.Fatalf("different state at %d", view.Index)
		}
		if len(view.Up) > 0 {
			view.Up[0].HighNode = 0
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(end, stream.Snapshot()) || end.Up[0].HighNode == 0 {
		t.Fatal("snapshot mutation escaped into the engine")
	}
}

func TestRejectedBarDoesNotAdvanceChart(t *testing.T) {
	t.Parallel()
	e, err := nct.New(nct.DefaultSettings(nct.ComplexMode), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Push(chart()[0]); err != nil {
		t.Fatal(err)
	}
	if err = e.Push(nct.Bar{Time: 2000, Open: 100, Low: 101, High: 102, Close: 102}); err == nil {
		t.Fatal("invalid bar accepted")
	}
	if e.Snapshot().Index != 0 {
		t.Fatal("engine advanced after rejection")
	}
	if err = e.Push(chart()[1]); err != nil {
		t.Fatal(err)
	}
}

func TestReplayCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := nct.Replay(ctx, chart(), nct.DefaultSettings(nct.ComplexMode), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
