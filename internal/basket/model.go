package basket

import (
	"slices"

	"github.com/fee1good/korzina/internal/highs"
)

type term struct {
	col  int
	coef float64
}

type model struct {
	cost    []float64
	lower   []float64
	upper   []float64
	integer []bool
	slack   []bool
	rowLo   []float64
	rowUp   []float64
	start   []int
	index   []int
	value   []float64
}

func newModel() model {
	return model{start: []int{0}}
}

func (m *model) addCol(cost, lo, up float64, integer bool) int {
	m.cost = append(m.cost, cost)
	m.lower = append(m.lower, lo)
	m.upper = append(m.upper, up)
	m.integer = append(m.integer, integer)
	m.slack = append(m.slack, false)
	return len(m.cost) - 1
}

func (m *model) addSlack(cost float64) int {
	col := m.addCol(cost, 0, 1, false)
	m.slack[col] = true
	return col
}

func (m *model) shortfall(x []float64) float64 {
	var s float64
	for j, isSlack := range m.slack {
		if isSlack {
			s += m.cost[j] * x[j]
		}
	}
	return s
}

func (m model) priceOnly(shortfall float64) model {
	out := m
	out.cost = slices.Clone(m.cost)
	out.rowLo = slices.Clone(m.rowLo)
	out.rowUp = slices.Clone(m.rowUp)
	out.start = slices.Clone(m.start)
	out.index = slices.Clone(m.index)
	out.value = slices.Clone(m.value)
	var bound []term
	for j, isSlack := range m.slack {
		if isSlack {
			bound = append(bound, term{j, m.cost[j]})
			out.cost[j] = 0
		}
	}
	out.addRow(-highs.Inf, shortfall, bound)
	return out
}

func (m *model) addRow(lo, up float64, terms []term) {
	for _, t := range terms {
		if t.coef == 0 {
			continue
		}
		m.index = append(m.index, t.col)
		m.value = append(m.value, t.coef)
	}
	m.rowLo = append(m.rowLo, lo)
	m.rowUp = append(m.rowUp, up)
	m.start = append(m.start, len(m.index))
}

func (m *model) problem() highs.Problem {
	return highs.Problem{
		Sense:       highs.Minimize,
		Cost:        m.cost,
		ColLower:    m.lower,
		ColUpper:    m.upper,
		RowLower:    m.rowLo,
		RowUpper:    m.rowUp,
		Rows:        highs.Matrix{Start: m.start, Index: m.index, Value: m.value},
		Integrality: m.integer,
	}
}
