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

	shortPercent = 90
	normPercent  = 100
	percentEps   = 1e-6

	colorBase   = "#6b7280"
	colorOK     = "#2e7d32"
	colorAlmost = "#9a6700"
	colorShort  = "#b3261e"

	levelShort  = "short"
	levelAlmost = "almost"
	levelOK     = "ok"
)

var keyNutrients = []nutrition.Nutrient{
	nutrition.Ca, nutrition.Fe, nutrition.VitC, nutrition.VitA, nutrition.Protein,
}

var stretchNutrients = []nutrition.Nutrient{
	nutrition.VitC, nutrition.VitA, nutrition.Folate, nutrition.Ca, nutrition.Fe,
}

type barView struct {
	Label   string
	Percent string
	Width   string
	Color   string
	Level   string
}

type compareRow struct {
	Name string
	Base barView
	Ours barView
}

type compareView struct {
	Summary   string
	Stretched string
	Budget    string
	BaseTotal string
	OurTotal  string
	Key       []compareRow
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
	for _, c := range compareOrder(ours.Coverage) {
		b, ok := baseCov[c.Nutrient]
		if !ok {
			continue
		}
		name := labels.NutrientOf(c.Nutrient).Name
		row := compareRow{
			Name: name,
			Base: bar(name+", обычная корзина", b, colorBase),
			Ours: bar(name+", наша корзина", c, coverColor(c)),
		}
		if slices.Contains(keyNutrients, c.Nutrient) {
			v.Key = append(v.Key, row)
		} else {
			v.Rows = append(v.Rows, row)
		}
		if h, ok := notableGain(c, b); ok {
			notable = append(notable, h)
		}
	}
	v.Summary = summary(ours.Budget, notable)
	v.Stretched = stretched(base)
	return v
}

func compareOrder(cov []basket.Coverage) []basket.Coverage {
	rank := func(n nutrition.Nutrient) int {
		if i := slices.Index(keyNutrients, n); i >= 0 {
			return i
		}
		switch n {
		case nutrition.Folate:
			return len(keyNutrients)
		case nutrition.Kcal:
			return math.MaxInt
		}
		return len(keyNutrients) + 1 + int(n)
	}
	out := slices.Clone(cov)
	slices.SortStableFunc(out, func(a, b basket.Coverage) int {
		return cmp.Compare(rank(a.Nutrient), rank(b.Nutrient))
	})
	return out
}

func stretched(base basket.Result) string {
	if !(base.Total > 0) || !(base.Budget > 0) {
		return ""
	}
	scale := max(base.Budget/base.Total, 1)
	byNutrient := map[nutrition.Nutrient]basket.Coverage{}
	for _, c := range base.Coverage {
		byNutrient[c.Nutrient] = c
	}
	var parts []string
	for _, n := range stretchNutrients {
		c, ok := byNutrient[n]
		if !ok || !(c.Norm > 0) {
			continue
		}
		c.Percent *= scale
		if level(c) != levelShort {
			continue
		}
		part := percent(c) + "%"
		if len(parts) == 0 {
			part += " нормы"
		}
		parts = append(parts, part+" "+labels.NutrientOf(n).Gen)
	}
	if len(parts) == 0 {
		return ""
	}
	return "Даже если потратить на обычную корзину все " +
		labels.Rub(base.Budget) + ", она даст только " + joinAnd(parts) + "."
}

func joinAnd(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	last := len(parts) - 1
	return strings.Join(parts[:last], ", ") + " и " + parts[last]
}

func bar(label string, c basket.Coverage, color string) barView {
	return barView{
		Label:   label,
		Percent: percent(c),
		Width:   barWidth(c.Percent),
		Color:   color,
		Level:   level(c),
	}
}

func level(c basket.Coverage) string {
	switch {
	case c.Percent < shortPercent-percentEps:
		return levelShort
	case c.Percent < normPercent-percentEps:
		return levelAlmost
	default:
		return levelOK
	}
}

func percent(c basket.Coverage) string {
	p := math.Round(c.Percent)
	if level(c) != levelOK {
		p = math.Floor(c.Percent + percentEps)
	}
	return strconv.FormatFloat(max(p, 0), 'f', 0, 64)
}

func coverColor(c basket.Coverage) string {
	switch level(c) {
	case levelShort:
		return colorShort
	case levelAlmost:
		return colorAlmost
	default:
		return colorOK
	}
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
