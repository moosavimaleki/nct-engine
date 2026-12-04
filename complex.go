// Derived from complex.pine by xzbnm, MPL-2.0.
package nct

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

type ratioRule struct {
	left, right int
	minimum     float64
}

type complexState struct {
	digits     []byte
	rules      []ratioRule
	badRules   bool
	balance    float64
	positions  []Position
	active     [2][]int
	used       map[[2]float64]struct{}
	exits      []Exit
	statistics Statistics
}

func (s *complexState) initialize(config Settings) {
	s.balance = config.Deposit
	s.used = make(map[[2]float64]struct{})
	if config.Pattern > 0 {
		s.digits = []byte(strings.TrimRight(strconv.FormatInt(config.Pattern, 10), "0"))
	}
	if !config.Advanced {
		return
	}
	text := strings.NewReplacer(" ", "", ";", "|", ",", "|", "-", "|", ">", "<").Replace(config.AdvancedRules)
	for _, item := range strings.Split(text, "|") {
		if item == "" {
			continue
		}
		pair, percentage, ok := strings.Cut(item, ":")
		first, second, pairOK := strings.Cut(pair, "<")
		left, err1 := strconv.ParseFloat(first, 64)
		right, err2 := strconv.ParseFloat(second, 64)
		minimum, err3 := strconv.ParseFloat(percentage, 64)
		if !ok || !pairOK || err1 != nil || err2 != nil || err3 != nil ||
			!finite(minimum) || !(left >= 1 && left < float64(len(s.digits)+1)) ||
			!(right >= 1 && right < float64(len(s.digits)+1)) || int(left) == int(right) {
			s.badRules = true
			return
		}
		s.rules = append(s.rules, ratioRule{int(left) - 1, int(right) - 1, minimum})
	}
}

func (e *Engine) checkSetups(i int, bar Bar) {
	if e.config.Sell {
		e.checkSide(i, bar, e.down.nodes, Down, 0)
	}
	if e.config.Buy {
		e.checkSide(i, bar, e.up.nodes, Up, 1)
	}
}

func (e *Engine) checkSide(i int, bar Bar, nodes []Node, side Direction, slot int) {
	c, state, d := e.cmp, &e.complex, float64(side)
	leading, opposite := bar.High, bar.Low
	if side == Down {
		leading, opposite = bar.Low, bar.High
	}
	width := max(len(state.digits), 1)
	for start := len(nodes) - width; start >= 0; start-- {
		window := nodes[start : start+width]
		n := window[width-1]
		if len(state.digits) == 0 {
			// ReverseNumber(0) takes the initialized first node without scanning.
			n = nodes[0]
			window = nodes[:0]
		}
		if !c.ge(leading*d, n.HighNode*d) || !e.matches(nodes, start, window, side) {
			continue
		}
		key := [2]float64{c.value(n.HighNode), c.value(n.LowCorrection)}
		if _, exists := state.used[key]; exists {
			continue
		}
		state.used[key] = struct{}{}
		amount := n.AmountCorrection * e.config.Reward
		state.active[slot] = append(state.active[slot], len(state.positions))
		state.positions = append(state.positions, Position{
			Side: side, EntryBar: i, IndexNode: n.IndexNode, IndexCorrection: n.IndexCorrection,
			Entry: n.HighNode, Stop: n.LowCorrection, Target: n.HighNode + d*amount, Amount: amount,
			Nodes: slices.Clone(window),
		})
	}
	keep := state.active[slot][:0]
	for _, id := range state.active[slot] {
		p := &state.positions[id]
		if c.ge(leading*d, p.Target*d) {
			e.closePosition(i, id, "tp", p)
		}
		freePrice := p.Entry + d*(p.Amount*(e.config.FreeRisk/100))
		if c.ge(leading*d, freePrice*d) {
			p.FreeRisk = true
		}
		// Pine evaluates TP, free-risk and SL independently within one bar.
		if c.lt(opposite*d, p.Stop*d) {
			kind := "sl"
			if p.FreeRisk {
				kind = "fr"
			}
			e.closePosition(i, id, kind, p)
		}
		if !p.Closed {
			keep = append(keep, id)
		}
	}
	state.active[slot] = keep
}

func (e *Engine) closePosition(bar, id int, kind string, p *Position) {
	state := &e.complex
	lot := (state.balance * e.config.Risk / 100) / (p.Amount * 10000) / 10
	if p.Amount == 0 && e.config.NumericMode == TradingView {
		lot = math.NaN()
	}
	risk := state.balance * (e.config.Risk / 100)
	switch kind {
	case "tp":
		state.statistics.TP++
		state.balance += risk * e.config.Reward
	case "sl":
		state.statistics.SL++
		state.balance -= risk
	case "fr":
		state.statistics.FR++
	}
	state.balance = e.cmp.round(state.balance - 3.5*lot)
	p.Closed = true
	state.exits = append(state.exits, Exit{bar, id, kind})
}

func (e *Engine) percent(part, whole float64, zeroSafe bool) float64 {
	if e.cmp.eq(whole, 0) {
		if zeroSafe {
			return 0
		}
		return math.NaN()
	}
	return part * 100 / whole
}

func (e *Engine) matches(nodes []Node, start int, window []Node, side Direction) bool {
	s, c, d := e.config, e.cmp, float64(side)
	if e.complex.badRules {
		return false
	}
	width := len(window)
	anchor := nodes[0]
	first, second := 0, 1
	if side == Down {
		first, second = width-3, width-2
	}
	for i, n := range window {
		digit := e.complex.digits[i]
		if digit != '8' && digit != byte(n.NumberNode)+'0' {
			return false
		}
		if i < 7 {
			if s.CorrectionEnabled[i] && c.lt(e.percent(d*(n.HighNode-n.LowCorrection), d*(n.HighNode-n.LowPreNode), true), s.CorrectionPercent[i]) {
				return false
			}
			if s.MinCandles[i] > 0 && s.MinCandles[i] > n.IndexCorrection-n.IndexPreNode {
				return false
			}
		}
		if s.RatioLast && i == width-1 {
			previous := nodes[0]
			if i > 0 {
				previous = window[i-1]
			}
			if c.lt(e.percent(d*(previous.HighNode-n.HighNode), d*(previous.HighNode-previous.LowPreNode), false), s.RatioLastPercent) {
				return false
			}
		}
		if s.RatioBefore && i == 0 && start > 0 {
			previous := nodes[start-1]
			if c.lt(e.percent(d*(previous.HighNode-n.HighNode), d*(previous.HighNode-previous.LowCorrection), false), s.RatioBeforePercent) {
				return false
			}
		}
		if s.SymmetryFilter {
			if i == first {
				anchor = n
			}
			if i == second && c.lt(anchor.HighNode+(anchor.HighNode-anchor.LowPreNode), n.HighNode) {
				return false
			}
		}
		if s.Sharp && (i == first || i == second) &&
			(!e.isSharp(n.IndexPreNode, n.IndexNode, side) || !e.isSharp(n.IndexNode, n.IndexCorrection, -side)) {
			return false
		}
	}
	if s.MaxSpanEnabled && width > 0 && c.gt(e.span(window, side), s.MaxSpan) {
		return false
	}
	for _, rule := range e.complex.rules {
		if rule.left >= width || rule.right >= width {
			return false
		}
		left, right := window[rule.left], window[rule.right]
		if c.lt(e.percent(d*(left.HighNode-right.HighNode), d*(left.HighNode-left.LowPreNode), true), rule.minimum) {
			return false
		}
	}
	return true
}

func (e *Engine) span(window []Node, side Direction) float64 {
	width, d := len(window), float64(side)
	if width == 2 && side == Down {
		// The Pine sell branch initializes both extremes to zero for two nodes.
		if e.cmp.lt(window[0].HighNode, 0) {
			return -window[0].HighNode
		}
		return 0
	}
	tail := window[max(0, width-3):]
	edge := tail[0].HighNode
	for _, n := range tail[1:] {
		if e.cmp.gt(d*n.HighNode, d*edge) {
			edge = n.HighNode
		}
	}
	return d * (edge - tail[0].LowPreNode)
}

func (e *Engine) isSharp(from, to int, side Direction) bool {
	for i := from; i < to; i++ {
		b := e.bars[i]
		if e.cmp.le(float64(side)*b.Close, float64(side)*b.Open) {
			return false
		}
	}
	return true
}
