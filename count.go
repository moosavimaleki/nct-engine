// Derived from Pine modules by xzbnm, MPL-2.0.
package nct

import "math"

func (e *Engine) countComplex(i int, bar Bar) {
	c := e.cmp
	if c.lt(bar.Low, e.up.start.price) {
		e.up.start = point{bar.Low, i}
	}
	if c.gt(bar.High, e.down.start.price) {
		e.down.start = point{bar.High, i}
	}
	if i < 2 {
		return
	}

	pivot, before := e.bars[i-1], e.bars[i-2]
	if c.ge(pivot.High, before.High) && c.ge(pivot.High, bar.High) {
		correction := point{bar.Low, i}
		if c.gt(pivot.Open, pivot.Close) && c.lt(pivot.Low, bar.Low) {
			correction = point{pivot.Low, i - 1}
		}
		e.appendPivot(&e.up, Up, point{pivot.High, i - 1}, correction)
	} else if n := len(e.up.nodes); n > 0 && c.le(bar.Low, e.up.nodes[n-1].LowCorrection) {
		e.correct(&e.up, Up, point{bar.Low, i})
	}
	if c.le(pivot.Low, before.Low) && c.le(pivot.Low, bar.Low) {
		n := len(e.down.nodes)
		if !(n > 0 && c.le(pivot.Open, pivot.Close) && c.eq(e.down.nodes[n-1].LowCorrection, pivot.High)) {
			e.appendPivot(&e.down, Down, point{pivot.Low, i - 1}, point{bar.High, i})
		}
	} else if n := len(e.down.nodes); n > 0 && c.ge(bar.High, e.down.nodes[n-1].LowCorrection) {
		e.correct(&e.down, Down, point{bar.High, i})
	}
}

func (e *Engine) appendPivot(t *trend, side Direction, pivot, correction point) {
	startIndex := t.start.index
	if n := len(t.nodes); n > 0 {
		startIndex = t.nodes[n-1].IndexCorrection
	}
	source := e.bars[startIndex].Low
	if side == Down {
		source = e.bars[startIndex].High
	}
	e.addNode(t, side, point{source, startIndex}, pivot, correction)
}

func (e *Engine) countNode(i int, bar Bar) {
	c := e.cmp
	prev := e.bars[i-1]
	if c.lt(bar.Low, e.up.start.price) {
		e.up.start = point{bar.Low, i}
	}
	if c.gt(bar.High, e.up.pivot.price) {
		e.up.pivot = point{bar.High, i}
	}
	isRed := c.gt(bar.Open, bar.Close)
	if n := len(e.up.nodes); n > 0 {
		last := &e.up.nodes[n-1]
		if c.le(bar.Low, last.LowCorrection) {
			e.correct(&e.up, Up, point{bar.Low, i})
		} else if isRed && c.gt(prev.Open, prev.Close) {
			if c.ge(bar.High, last.HighNode) {
				last.HighNode, last.IndexNode = bar.High, i
			}
			if c.lt(bar.Low, prev.Low) {
				last.LowCorrection, last.IndexCorrection = bar.Low, i
			}
			e.updateAmount(last, Up)
			e.sortTail(&e.up, Up)
			if n := len(e.up.nodes); n > 0 {
				at := e.up.nodes[n-1].IndexCorrection
				e.up.start = point{e.bars[at].Low, at}
			}
		}
	}
	if isRed {
		if n := len(e.up.nodes); n > 0 {
			at := e.up.nodes[n-1].IndexCorrection
			e.up.start = point{e.bars[at].Low, at}
		}
		e.addNode(&e.up, Up, e.up.start, e.up.pivot, point{bar.Low, i})
		e.up.pivot = point{bar.Low, i}
	}

	if c.lt(bar.Low, e.down.pivot.price) {
		e.down.pivot = point{bar.Low, i}
	}
	if c.gt(bar.High, e.down.start.price) {
		e.down.start = point{bar.High, i}
	}
	isGreen := c.lt(bar.Open, bar.Close)
	if n := len(e.down.nodes); n > 0 {
		last := &e.down.nodes[n-1]
		if c.ge(bar.High, last.LowCorrection) {
			e.correct(&e.down, Down, point{bar.High, i})
		} else if isGreen && c.lt(prev.Open, prev.Close) {
			if c.le(bar.Low, last.HighNode) {
				last.HighNode, last.IndexNode = bar.Low, i
			}
			e.correct(&e.down, Down, point{bar.High, i})
		}
	}
	if isGreen {
		if n := len(e.down.nodes); n > 0 {
			at := e.down.nodes[n-1].IndexCorrection
			e.down.start = point{e.bars[at].High, at}
		}
		e.addNode(&e.down, Down, e.down.start, e.down.pivot, point{bar.High, i})
		e.down.pivot = point{bar.High, i}
	}
}

func (e *Engine) addNode(t *trend, side Direction, start, pivot, correction point) {
	n := Node{
		IndexPreNode: start.index, IndexNode: pivot.index, IndexCorrection: correction.index, NumberNode: 1,
		LowPreNode: start.price, HighNode: pivot.price, LowCorrection: correction.price,
	}
	e.updateAmount(&n, side)
	t.nodes = append(t.nodes, n)
	e.sortTail(t, side)
}

func (e *Engine) correct(t *trend, side Direction, correction point) {
	n := &t.nodes[len(t.nodes)-1]
	n.LowCorrection, n.IndexCorrection = correction.price, correction.index
	e.updateAmount(n, side)
	e.sortTail(t, side)
}

func (e *Engine) updateAmount(n *Node, side Direction) {
	first, second := n.HighNode, n.LowCorrection
	if side == Down {
		first, second = second, first
	}
	n.AmountCorrection = first - second
	if e.config.Logarithmic {
		n.logAmountCorrection = math.Log(first) - math.Log(second)
	}
}

func (e *Engine) strength(n Node) float64 {
	if e.config.Logarithmic {
		return n.logAmountCorrection
	}
	return n.AmountCorrection
}

func (e *Engine) symmetry(nodes []Node, n Node, side Direction) bool {
	if len(nodes) < 4 {
		return false
	}
	a, b := nodes[len(nodes)-4], nodes[len(nodes)-3]
	if b.NumberNode != 2 || e.cmp.lt(e.strength(n), e.strength(b)) {
		return false
	}
	target, anchor, measure, end := n.HighNode, b.LowCorrection, b.HighNode, a.LowPreNode
	if e.config.Logarithmic {
		target, anchor, measure, end = math.Log(target), math.Log(anchor), math.Log(measure), math.Log(end)
	}
	s := float64(side)
	return e.cmp.ge(s*target, s*(anchor+(measure-end)))
}

func (e *Engine) sortTail(t *trend, side Direction) {
	c, s := e.cmp, float64(side)
	for len(t.nodes) > 0 {
		i := len(t.nodes) - 1
		n := t.nodes[i]
		if i == 0 {
			if c.le(s*n.LowCorrection, s*n.LowPreNode) {
				t.nodes = t.nodes[:0]
			}
			return
		}

		previous := t.nodes[i-1]
		strongerCorrection := c.gt(s*n.LowCorrection, s*previous.LowCorrection)
		lessExtremePivot := c.lt(s*n.HighNode, s*previous.HighNode)
		equalCorrection := c.eq(n.LowCorrection, previous.LowCorrection)
		var merge int
		if strongerCorrection {
			switch {
			case c.lt(e.strength(n), e.strength(previous)):
				n.NumberNode = 1
			case previous.NumberNode == 2:
				merge = 2
			case e.config.Symmetry && e.symmetry(t.nodes, n, side):
				merge = 3
			default:
				n.NumberNode = 2
			}
		} else if lessExtremePivot {
			// Complex keeps equal-correction nodes distinct. Lib_NCT rewires them.
			if e.config.Mode == ComplexMode && equalCorrection {
				n.NumberNode = 1
			} else {
				merge = 1
				n.IndexNode, n.HighNode = previous.IndexNode, previous.HighNode
				n.NumberNode = previous.NumberNode
				e.updateAmount(&n, side)
				n.IndexPreNode, n.LowPreNode = previous.IndexPreNode, previous.LowPreNode
				t.nodes[i-1] = n
				t.nodes = t.nodes[:i]
				continue
			}
		} else if previous.NumberNode == 2 {
			merge = 2
		} else if e.config.Mode == ComplexMode && equalCorrection {
			n.NumberNode = 2
		} else {
			merge = 1
		}
		if merge == 0 {
			t.nodes[i] = n
			return
		}
		old := t.nodes[i-merge]
		n.IndexPreNode, n.LowPreNode = old.IndexPreNode, old.LowPreNode
		n.NumberNode = 1
		t.nodes[i-merge] = n
		t.nodes = t.nodes[:i-merge+1]
	}
}
