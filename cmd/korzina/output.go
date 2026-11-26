package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
)

type nutrientLabel struct {
	name string
	unit string
}

var nutrientLabels = [nutrition.NumNutrients]nutrientLabel{
	nutrition.Kcal:    {"Энергия", "ккал"},
	nutrition.Protein: {"Белки", "г"},
	nutrition.Fat:     {"Жиры", "г"},
	nutrition.Carbs:   {"Углеводы", "г"},
	nutrition.Fiber:   {"Пищевые волокна", "г"},
	nutrition.VitC:    {"Витамин C", "мг"},
	nutrition.VitA:    {"Витамин A", "мкг"},
	nutrition.B1:      {"Витамин B1", "мг"},
	nutrition.B2:      {"Витамин B2", "мг"},
	nutrition.Folate:  {"Фолаты", "мкг"},
	nutrition.Ca:      {"Кальций", "мг"},
	nutrition.Fe:      {"Железо", "мг"},
	nutrition.Mg:      {"Магний", "мг"},
}

func writeText(w io.Writer, m mode, res basket.Result) error {
	var b strings.Builder

	if m == modePlan {
		b.WriteString("Меню на неделю\n")
		if len(res.Dishes) == 0 {
			b.WriteString("  блюд нет\n")
		} else {
			t := newTable(&b)
			t.row("  порций\tблюдо\n")
			for _, d := range res.Dishes {
				t.row("  %d\t%s\n", d.Portions, d.Name)
			}
			if err := t.flush(); err != nil {
				return err
			}
		}
		b.WriteString("\n")
	} else {
		b.WriteString("Обычная корзина: крупы, макароны, хлеб, сахар, масло\n\n")
	}

	b.WriteString("Покупки\n")
	if len(res.Purchases) == 0 {
		b.WriteString("  покупок нет\n")
	} else {
		t := newTable(&b)
		t.row("  товар\tупаковок\tцена\tсумма\n")
		for _, p := range res.Purchases {
			t.row("  %s\t%d\t%s\t%s\n",
				p.Name, p.Packs, rub(p.Price), rub(p.Cost))
		}
		if err := t.flush(); err != nil {
			return err
		}
	}
	fmt.Fprintf(&b, "Итого: %s из %s\n\n", rub(res.Total), rub(res.Budget))

	b.WriteString("Покрытие норм семьи за неделю\n")
	t := newTable(&b)
	t.row("  нутриент\tполучено\tнорма\t%%\t\n")
	for _, c := range res.Coverage {
		l := nutrientLabels[c.Nutrient]
		mark := ""
		if c.Short() {
			mark = "недобор"
		}
		t.row("  %s\t%s %s\t%s %s\t%s\t%s\n",
			l.name, amount(c.Amount), l.unit, amount(c.Norm), l.unit,
			percent(c), mark)
	}
	if err := t.flush(); err != nil {
		return err
	}

	if short := res.Shortfalls(); len(short) > 0 {
		names := make([]string, len(short))
		for i, c := range short {
			names[i] = fmt.Sprintf("%s %s из %.0f%%",
				nutrientLabels[c.Nutrient].name, percent(c), c.Target)
		}
		fmt.Fprintf(&b, "\nНедобор: %s\n", strings.Join(names, ", "))
	}
	if !res.Optimal {
		b.WriteString("\nРешение не доказано оптимальным: возможно, есть вариант лучше\n")
	}

	_, err := io.WriteString(w, trimLines(b.String()))
	return err
}

func trimLines(s string) string {
	var b strings.Builder
	for line := range strings.Lines(s) {
		b.WriteString(strings.TrimRight(line, " \n"))
		b.WriteByte('\n')
	}
	return b.String()
}

func percent(c basket.Coverage) string {
	p := math.Round(c.Percent)
	if c.Short() {
		p = math.Floor(c.Percent)
	}
	return fmt.Sprintf("%.0f%%", p)
}

type table struct {
	tw  *tabwriter.Writer
	err error
}

func newTable(w io.Writer) *table {
	return &table{tw: tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)}
}

func (t *table) row(format string, args ...any) {
	if t.err != nil {
		return
	}
	_, t.err = fmt.Fprintf(t.tw, format, args...)
}

func (t *table) flush() error {
	if t.err != nil {
		return t.err
	}
	return t.tw.Flush()
}

func rub(v float64) string {
	return fmt.Sprintf("%.2f ₽", v)
}

func amount(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

type jsonDish struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Portions int    `json:"portions"`
}

type jsonPurchase struct {
	ItemID   string  `json:"item_id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Packs    int     `json:"packs"`
	Grams    float64 `json:"grams"`
	Price    float64 `json:"price_rub"`
	Cost     float64 `json:"cost_rub"`
}

type jsonCoverage struct {
	Nutrient string  `json:"nutrient"`
	Amount   float64 `json:"amount"`
	Norm     float64 `json:"norm"`
	Percent  float64 `json:"percent"`
	Target   float64 `json:"target_percent"`
	Short    bool    `json:"short"`
}

type jsonResult struct {
	Mode      mode           `json:"mode"`
	Budget    float64        `json:"budget_rub"`
	Total     float64        `json:"total_rub"`
	Optimal   bool           `json:"optimal"`
	Dishes    []jsonDish     `json:"dishes"`
	Purchases []jsonPurchase `json:"purchases"`
	Coverage  []jsonCoverage `json:"coverage"`
}

func writeJSON(w io.Writer, m mode, res basket.Result) error {
	out := jsonResult{
		Mode:      m,
		Budget:    round(res.Budget, 2),
		Total:     round(res.Total, 2),
		Optimal:   res.Optimal,
		Dishes:    make([]jsonDish, 0, len(res.Dishes)),
		Purchases: make([]jsonPurchase, 0, len(res.Purchases)),
		Coverage:  make([]jsonCoverage, 0, len(res.Coverage)),
	}
	for _, d := range res.Dishes {
		out.Dishes = append(out.Dishes, jsonDish{
			ID: d.ID, Name: d.Name, Portions: d.Portions,
		})
	}
	for _, p := range res.Purchases {
		out.Purchases = append(out.Purchases, jsonPurchase{
			ItemID:   p.ItemID,
			Name:     p.Name,
			Category: p.Category,
			Packs:    p.Packs,
			Grams:    round(p.Grams, 2),
			Price:    round(p.Price, 2),
			Cost:     round(p.Cost, 2),
		})
	}
	for _, c := range res.Coverage {
		out.Coverage = append(out.Coverage, jsonCoverage{
			Nutrient: c.Nutrient.Key(),
			Amount:   round(c.Amount, 2),
			Norm:     round(c.Norm, 2),
			Percent:  round(c.Percent, 1),
			Target:   round(c.Target, 1),
			Short:    c.Short(),
		})
	}
	data, err := json.Marshal(out, jsontext.WithIndent("  "))
	if err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	data = append(data, '\n')
	_, err = w.Write(data)
	return err
}

func round(v float64, digits int) float64 {
	p := math.Pow10(digits)
	return math.Round(v*p) / p
}
