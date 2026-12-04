// Derived from Pine modules by xzbnm, MPL-2.0.
package nct

import (
	"context"
	"fmt"
	"math"
	"slices"
)

type comparison struct{ mode NumericMode }

func (c comparison) value(v float64) float64 {
	return math.Floor(v*1e9+.5) / 1e9
}
func (c comparison) lt(a, b float64) bool { return c.value(a) < c.value(b) }
func (c comparison) le(a, b float64) bool { return c.value(a) <= c.value(b) }
func (c comparison) gt(a, b float64) bool { return c.value(a) > c.value(b) }
func (c comparison) ge(a, b float64) bool { return c.value(a) >= c.value(b) }
func (c comparison) eq(a, b float64) bool { return c.value(a) == c.value(b) }
func (c comparison) round(v float64) float64 {
	if c.mode == PineTS && math.Abs(v)*100 < 9007199254740991 {
		return math.Copysign(math.Round(math.Round(math.Abs(v)*100)/10)/10, v)
	}
	return math.Round(v*10) / 10
}

type point struct {
	price float64
	index int
}

type trend struct {
	start point
	pivot point
	nodes []Node
}

// Engine processes one historical chart in order using a fixed last_bar_index.
// Separate charts use separate engines. Callers serialize access to each Engine.
type Engine struct {
	config         Settings
	cmp            comparison
	bars           []Bar
	last           int
	end            int
	endTime        int64
	endTimePending bool
	up, down       trend
	complex        complexState
}

// New constructs a chart with the last historical bar index declared up front.
// The supplied bars may end before lastIndex, as with a chart with an open tail.
// An empty config.Mode selects DefaultMode.
func New(config Settings, lastIndex int) (*Engine, error) {
	if lastIndex < 0 || lastIndex == math.MaxInt {
		return nil, fmt.Errorf("invalid last chart index")
	}
	if config.Mode == "" {
		config.Mode = DefaultMode
	}
	if config.Mode != NodeMode && config.Mode != ComplexMode {
		return nil, fmt.Errorf("invalid mode %q", config.Mode)
	}
	if config.NumericMode != TradingView && config.NumericMode != PineTS {
		return nil, fmt.Errorf("invalid numeric mode %q", config.NumericMode)
	}
	if config.StartPoint < 1 || config.StartPoint > 5000 || config.EndPoint < 0 || config.EndPoint > 5000 {
		return nil, fmt.Errorf("invalid start or end point")
	}
	if config.Mode == ComplexMode && (config.Logarithmic || config.EndTime != nil) {
		return nil, fmt.Errorf("logarithmic counting and end time apply to node mode")
	}
	numbers := []float64{config.RatioBeforePercent, config.RatioLastPercent, config.MaxSpan, config.Deposit, config.Risk, config.FreeRisk, config.Reward}
	for _, value := range append(numbers, config.CorrectionPercent[:]...) {
		if !finite(value) {
			return nil, fmt.Errorf("non-finite setting")
		}
	}
	e := &Engine{
		config: config, cmp: comparison{config.NumericMode}, last: lastIndex, end: config.EndPoint,
		up: trend{start: point{price: 999999}}, down: trend{pivot: point{price: 999999}},
	}
	if config.Mode == NodeMode && config.EndTime != nil {
		e.endTime, e.endTimePending = *config.EndTime, true
		e.end = 0
	}
	if config.Mode == ComplexMode {
		e.complex.initialize(config)
	}
	return e, nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Push appends the next completed bar and advances the engine by one step.
// Equal timestamps are accepted in input order for range charts.
func (e *Engine) Push(bar Bar) error {
	index := len(e.bars)
	switch {
	case index > e.last:
		return fmt.Errorf("bar %d exceeds last chart index %d", index, e.last)
	case index > 0 && bar.Time < e.bars[index-1].Time:
		return fmt.Errorf("bar %d is out of chronological order", index)
	case !finite(bar.Open) || !finite(bar.High) || !finite(bar.Low) || !finite(bar.Close):
		return fmt.Errorf("bar %d contains a non-finite price", index)
	case bar.Low > min(bar.Open, bar.Close) || bar.High < max(bar.Open, bar.Close):
		return fmt.Errorf("bar %d has invalid OHLC", index)
	case e.config.Mode == NodeMode && e.config.Logarithmic && bar.Low <= 0:
		return fmt.Errorf("bar %d needs positive prices in logarithmic mode", index)
	}
	e.bars = append(e.bars, bar)
	if e.endTimePending && bar.Time >= e.endTime {
		e.end = e.last - index
		e.endTimePending = false
	}
	if index > e.last-e.config.StartPoint && index <= e.last-e.end+1 {
		if e.config.Mode == ComplexMode {
			e.countComplex(index, bar)
		} else if index > 1 {
			e.countNode(index, bar)
		}
	}
	if e.config.Mode == ComplexMode && index >= e.last-e.config.StartPoint && index <= e.last-e.end {
		e.checkSetups(index, bar)
	}
	return nil
}

// Snapshot returns the current state without sharing mutable slices.
func (e *Engine) Snapshot() Snapshot {
	i := len(e.bars) - 1
	s := Snapshot{Index: i, Up: e.copyNodes(e.up.nodes), Down: e.copyNodes(e.down.nodes)}
	if i >= 0 {
		s.Time = e.bars[i].Time
	}
	if e.config.Mode == ComplexMode {
		s.Positions = slices.Clone(e.complex.positions)
		for j := range s.Positions {
			s.Positions[j].Nodes = e.copyNodes(s.Positions[j].Nodes)
		}
		s.Exits = slices.Clone(e.complex.exits)
		stats := e.complex.statistics
		if finite(e.complex.balance) {
			v := e.complex.balance
			stats.Profit = &v
		} else {
			switch {
			case math.IsInf(e.complex.balance, 1):
				stats.ProfitState = "positive_infinity"
			case math.IsInf(e.complex.balance, -1):
				stats.ProfitState = "negative_infinity"
			default:
				stats.ProfitState = "nan"
			}
		}
		if n := stats.TP + stats.SL; n > 0 {
			v := e.cmp.round(float64(stats.TP) / float64(n) * 100)
			stats.WinRate = &v
		} else if stats.FR == 0 {
			v := 0.0
			stats.WinRate = &v
		}
		s.Statistics = &stats
	}
	return s
}

func (e *Engine) copyNodes(nodes []Node) []Node {
	result := make([]Node, len(nodes))
	copy(result, nodes)
	for i := range result {
		n := &result[i]
		n.TimePreNode = e.bars[n.IndexPreNode].Time
		n.TimeNode = e.bars[n.IndexNode].Time
		n.TimeCorrection = e.bars[n.IndexCorrection].Time
	}
	return result
}

// Replay runs a complete fixed chart. If visit is supplied it receives every
// candle snapshot. Cancellation is checked between candles.
func Replay(ctx context.Context, bars []Bar, config Settings, visit func(Snapshot) error) (Snapshot, error) {
	e, err := New(config, len(bars)-1)
	if err != nil {
		return Snapshot{}, err
	}
	for _, bar := range bars {
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		if err := e.Push(bar); err != nil {
			return Snapshot{}, err
		}
		if visit != nil {
			if err := visit(e.Snapshot()); err != nil {
				return Snapshot{}, fmt.Errorf("visit snapshot: %w", err)
			}
		}
	}
	return e.Snapshot(), nil
}
