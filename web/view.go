package web

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fee1good/korzina/internal/basket"
)

const barScale = 150

type option struct {
	Value string
	Name  string
}

type memberView struct {
	Index      int
	Number     int
	Sex        string
	Age        string
	Activity   string
	Prefix     string
	Action     string
	DelValue   string
	Activities []option
}

type tagView struct {
	Value   string
	Name    string
	Checked bool
}

type homeView struct {
	Index    int
	Number   int
	Category string
	Grams    string
}

type formView struct {
	Budget     string
	Members    []memberView
	CanAdd     bool
	Tags       []tagView
	Home       []homeView
	Categories []option
	Activities []option
}

type pageView struct {
	Form     formView
	Result   *resultView
	Errors   []string
	FormOpen bool
}

type dishView struct {
	Name      string
	Portions  string
	Pinned    bool
	RemoveURL string
	PinURL    string
	UnpinURL  string
}

type purchaseView struct {
	Name  string
	Packs int
	Price string
	Cost  string
}

type coverageView struct {
	Name    string
	Amount  string
	Norm    string
	Percent string
	Width   string
	Short   bool
}

type resultView struct {
	Errors     []string
	Budget     string
	Total      string
	Left       string
	Dishes     []dishView
	Purchases  []purchaseView
	Coverage   []coverageView
	Shortfalls []string
	Optimal    bool
	Store      string
	PriceDate  string
	Compare    *compareView
	PrintURL   string
}

func categoryOptions(cats map[string]bool) []option {
	var out []option
	for cat := range cats {
		out = append(out, option{Value: cat, Name: categoryName(cat)})
	}
	slices.SortFunc(out, func(a, b option) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	return out
}

func (s *Server) page(f formState, res *resultView, errs []string) pageView {
	v := formView{
		Budget:     f.Budget,
		CanAdd:     len(f.Members) < maxMembers,
		Categories: s.options,
		Activities: activityOptions(),
		Tags:       tagViews(f.No),
	}
	for i, m := range f.Members {
		v.Members = append(v.Members, memberView{
			Index:      i,
			Number:     i + 1,
			Sex:        m.Sex,
			Age:        m.Age,
			Activity:   cmp.Or(m.Activity, "1"),
			Action:     "/",
			DelValue:   strconv.Itoa(i),
			Activities: v.Activities,
		})
	}
	for i, h := range f.Home {
		v.Home = append(v.Home, homeView{
			Index:    i,
			Number:   i + 1,
			Category: h.Category,
			Grams:    h.Grams,
		})
	}
	return pageView{
		Form:     v,
		Result:   res,
		Errors:   errs,
		FormOpen: res == nil,
	}
}

func (s *Server) result(f formState, res basket.Result) *resultView {
	v := &resultView{
		Budget:    rub(res.Budget),
		Total:     rub(res.Total),
		Left:      rub(math.Max(0, res.Budget-res.Total)),
		Optimal:   res.Optimal,
		Store:     s.store,
		PriceDate: ruDate(s.priceDate),
		PrintURL:  "/print?" + f.query(),
	}
	pinned := pinnedIDs(f.Pin)
	for _, d := range res.Dishes {
		v.Dishes = append(v.Dishes, dishView{
			Name:      d.Name,
			Portions:  portions(d.Portions),
			Pinned:    slices.Contains(pinned, d.ID),
			RemoveURL: planURL(f.removeDish(d.ID)),
			PinURL:    planURL(f.pinDish(d.ID, d.Portions)),
			UnpinURL:  planURL(f.unpinDish(d.ID)),
		})
	}
	for _, p := range res.Purchases {
		v.Purchases = append(v.Purchases, purchaseView{
			Name:  p.Name,
			Packs: p.Packs,
			Price: rub(p.Price),
			Cost:  rub(p.Cost),
		})
	}
	for _, c := range res.Coverage {
		l := nutrientLabels[c.Nutrient]
		v.Coverage = append(v.Coverage, coverageView{
			Name:    l.name,
			Amount:  amount(c.Amount) + " " + l.unit,
			Norm:    amount(c.Norm) + " " + l.unit,
			Percent: percent(c),
			Width:   barWidth(c.Percent),
			Short:   c.Short(),
		})
	}
	for _, c := range res.Shortfalls() {
		v.Shortfalls = append(v.Shortfalls, fmt.Sprintf("%s: %s%% из %.0f%%",
			strings.ToLower(nutrientLabels[c.Nutrient].name), percent(c), c.Target))
	}
	return v
}

func activityOptions() []option {
	out := make([]option, 0, len(activityLabels))
	for _, a := range activityLabels {
		out = append(out, option{Value: strconv.Itoa(a.group), Name: a.name})
	}
	return out
}

func tagViews(checked []string) []tagView {
	out := make([]tagView, 0, len(tagLabels))
	for _, t := range tagLabels {
		out = append(out, tagView{
			Value:   string(t.tag),
			Name:    t.name,
			Checked: slices.Contains(checked, string(t.tag)),
		})
	}
	return out
}

func planURL(f formState) string {
	return "/plan?" + f.query()
}

func pinnedIDs(pins []string) []string {
	var out []string
	for _, p := range pins {
		id, _, _ := strings.Cut(p, ":")
		out = append(out, id)
	}
	return out
}

func (f formState) unpinDish(id string) formState {
	f.Pin = slices.DeleteFunc(slices.Clone(f.Pin), func(p string) bool {
		pid, _, _ := strings.Cut(p, ":")
		return pid == id
	})
	return f
}

func (f formState) pinDish(id string, n int) formState {
	f = f.unpinDish(id)
	f.Pin = append(f.Pin, id+":"+strconv.Itoa(n))
	f.Remove = slices.DeleteFunc(slices.Clone(f.Remove),
		func(r string) bool { return r == id })
	return f
}

func (f formState) removeDish(id string) formState {
	f = f.unpinDish(id)
	if !slices.Contains(f.Remove, id) {
		f.Remove = append(slices.Clone(f.Remove), id)
	}
	return f
}

func barWidth(p float64) string {
	w := math.Min(math.Max(p, 0), barScale)
	return strconv.FormatFloat(w, 'f', 1, 64)
}

func percent(c basket.Coverage) string {
	p := math.Round(c.Percent)
	if c.Short() {
		p = math.Floor(c.Percent)
	}
	return strconv.FormatFloat(p, 'f', 0, 64)
}

func amount(v float64) string {
	if math.Abs(v) < 10 {
		return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1)
	}
	return group(int64(math.Round(v)))
}

func rub(v float64) string {
	kop := int64(math.Round(v * 100))
	s := group(kop / 100)
	if rest := kop % 100; rest != 0 {
		s += fmt.Sprintf(",%02d", abs(rest))
	}
	return s + " ₽"
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func group(v int64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	digits := strconv.FormatInt(v, 10)
	if len(digits) <= 4 {
		return sign + digits
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(" ")
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}

func portions(n int) string {
	return strconv.Itoa(n) + " " + plural(n, "порция", "порции", "порций")
}

func plural(n int, one, few, many string) string {
	n = n % 100
	switch {
	case n >= 11 && n <= 14:
		return many
	case n%10 == 1:
		return one
	case n%10 >= 2 && n%10 <= 4:
		return few
	default:
		return many
	}
}

func ruDate(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02.01.2006")
}
