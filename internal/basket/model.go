package basket

import "github.com/fee1good/korzina/internal/highs"

type term struct {
	col  int
	coef float64
}

type model struct {
	cost    []float64
	lower   []float64
	upper   []float64
	integer []bool
	rowLo   []float64
	rowUp   []float64
	start   []int
	index   []int
	value   []float64
}

func (m *model) addCol(cost, lo, up float64, integer bool) int {
	m.cost = append(m.cost, cost)
	m.lower = append(m.lower, lo)
	m.upper = append(m.upper, up)
	m.integer = append(m.integer, integer)
	return len(m.cost) - 1
}

func (m *model) addRow(lo, up float64, terms []term) {
	if len(m.start) == 0 {
		m.start = append(m.start, 0)
	}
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
	start := m.start
	if len(start) == 0 {
		start = []int{0}
	}
	return highs.Problem{
		Sense:       highs.Minimize,
		Cost:        m.cost,
		ColLower:    m.lower,
		ColUpper:    m.upper,
		RowLower:    m.rowLo,
		RowUpper:    m.rowUp,
		Rows:        highs.Matrix{Start: start, Index: m.index, Value: m.value},
		Integrality: m.integer,
	}
}
