package web

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
	"github.com/fee1good/korzina/internal/nutrition"
)

const (
	notableRatio   = 1.2
	notablePercent = 5
	maxHighlights  = 3

	colorBase  = "#6b7280"
	colorOK    = "#2e7d32"
	colorShort = "#b3261e"
)

type barView struct {
	Label   string
	Percent string
	Width   string
	Color   string
	Short   bool
}

type compareRow struct {
	Name string
	Base barView
	Ours barView
}

type compareView struct {
	Summary   string
	Budget    string
	BaseTotal string
	OurTotal  string
	Rows      []compareRow
}

type highlight struct {
	nutrient nutrition.Nutrient
	ratio    float64
}

func compareBaskets(ours, base basket.Result) *compareView {
	baseCov := map[nutrition.Nutrient]basket.Coverage{}
	for _, c := range base.Coverage {
		baseCov[c.Nutrient] = c
	}
	v := &compareView{
		Budget:    labels.Rub(ours.Budget),
		BaseTotal: labels.Rub(base.Total),
		OurTotal:  labels.Rub(ours.Total),
	}
	var notable []highlight
	for _, c := range ours.Coverage {
		b, ok := baseCov[c.Nutrient]
		if !ok {
			continue
		}
		name := labels.NutrientOf(c.Nutrient).Name
		v.Rows = append(v.Rows, compareRow{
			Name: name,
			Base: bar(name+", обычная корзина", b, colorBase),
			Ours: bar(name+", наша корзина", c, coverColor(c)),
		})
		if h, ok := notableGain(c, b); ok {
			notable = append(notable, h)
		}
	}
	v.Summary = summary(ours.Budget, notable)
	return v
}

func bar(label string, c basket.Coverage, color string) barView {
	return barView{
		Label:   label,
		Percent: labels.Percent(c),
		Width:   barWidth(c.Percent),
		Color:   color,
		Short:   c.Short(),
	}
}

func coverColor(c basket.Coverage) string {
	if c.Short() {
		return colorShort
	}
	return colorOK
}

func notableGain(ours, base basket.Coverage) (highlight, bool) {
	if ours.Nutrient == nutrition.Kcal || ours.Percent < notablePercent {
		return highlight{}, false
	}
	if base.Percent < notablePercent || base.Amount <= 0 {
		return highlight{ours.Nutrient, math.Inf(1)}, true
	}
	r := ours.Amount / base.Amount
	if r < notableRatio {
		return highlight{}, false
	}
	return highlight{ours.Nutrient, r}, true
}

func summary(budget float64, notable []highlight) string {
	head := "На те же " + labels.Rub(budget)
	if len(notable) == 0 {
		return head + " заметной разницы с обычной корзиной нет."
	}
	slices.SortStableFunc(notable, func(a, b highlight) int {
		ap, bp := a.nutrient == nutrition.Protein, b.nutrient == nutrition.Protein
		if ap != bp {
			if ap {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ratio, a.ratio)
	})
	notable = notable[:min(len(notable), maxHighlights)]

	var parts, missing []string
	for _, h := range notable {
		name := labels.NutrientOf(h.nutrient).Gen
		if math.IsInf(h.ratio, 1) {
			missing = append(missing, name)
			continue
		}
		parts = append(parts, name+" в "+times(h.ratio)+" больше")
	}
	if len(missing) > 0 {
		parts = append(parts,
			strings.Join(missing, " и ")+" в обычной корзине почти нет")
	}
	return head + ": " + strings.Join(parts, ", ") + "."
}

func times(r float64) string {
	if r < 10 {
		tenths := math.Round(r * 10)
		if math.Mod(tenths, 10) != 0 {
			return strings.Replace(
				strconv.FormatFloat(tenths/10, 'f', 1, 64), ".", ",", 1) + " раза"
		}
		r = tenths / 10
	}
	n := int(math.Round(r))
	return strconv.Itoa(n) + " " + labels.Plural(n, "раз", "раза", "раз")
}
