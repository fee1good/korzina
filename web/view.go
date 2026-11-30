package web

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
)

const (
	barScale  = 150
	gapNotice = 0.02
)

type option struct {
	Value string
	Name  string
}

type memberView struct {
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
	CanAddHome bool
	Categories []option
	Activities []option
	Pinned     []option
	Removed    []option
}

type pageView struct {
	Form    formView
	Result  *resultView
	Errors  []string
	OOB     bool
	Example string
}

type dishView struct {
	Name      string
	Portions  string
	Pinned    bool
	RemoveURL string
	PinURL    string
	UnpinURL  string
	Recipe    *recipeView
}

type recipeView struct {
	Cookware    string
	Minutes     string
	Ingredients []ingredientView
	Steps       []string
}

type ingredientView struct {
	Name  string
	Grams string
}

type purchaseView struct {
	Name   string
	Detail string
	Cost   string
}

type sectionView struct {
	Name      string
	Purchases []purchaseView
}

type coverageView struct {
	Name   string
	Amount string
	Norm   string
	Bar    barView
}

type resultView struct {
	Errors     []string
	Budget     string
	Total      string
	Left       string
	Dishes     []dishView
	Sections   []sectionView
	Coverage   []coverageView
	Shortfalls []string
	Almost     []string
	Approx     bool
	Store      string
	PriceDate  string
	Compare    *compareView
	PrintURL   string
	EditURL    string
}

func categoryOptions(cats map[string]bool) []option {
	var out []option
	for cat := range cats {
		out = append(out, option{Value: cat, Name: labels.Category(cat)})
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
		CanAddHome: len(f.Home) < maxHome,
		Categories: s.options,
		Activities: activityOptions(),
		Tags:       tagViews(f.No),
		Removed:    s.dishOptions(f.Remove),
	}
	for _, p := range f.Pin {
		id, _, _ := strings.Cut(p, ":")
		v.Pinned = append(v.Pinned, option{Value: p, Name: s.dishName(id)})
	}
	for i, m := range f.Members {
		v.Members = append(v.Members, memberView{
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
		Form:    v,
		Result:  res,
		Errors:  errs,
		Example: "/?" + exampleQuery,
	}
}

func (s *Server) result(f formState, res basket.Result) *resultView {
	v := &resultView{
		Budget:    labels.Rub(res.Budget),
		Total:     labels.Rub(res.Total),
		Left:      labels.Rub(math.Max(0, res.Budget-res.Total)),
		Approx:    !(res.Gap <= gapNotice),
		Store:     s.store,
		PriceDate: ruDate(s.priceDate),
		PrintURL:  "/print?" + f.query(),
		EditURL:   "/?" + f.query(),
	}
	pinned := pinnedIDs(f.Pin)
	for _, d := range res.Dishes {
		v.Dishes = append(v.Dishes, dishView{
			Name:      d.Name,
			Portions:  labels.Portions(d.Portions),
			Pinned:    slices.Contains(pinned, d.ID),
			RemoveURL: planURL(f.removeDish(d.ID)),
			PinURL:    planURL(f.pinDish(d.ID, d.Portions)),
			UnpinURL:  planURL(f.unpinDish(d.ID)),
			Recipe:    s.recipeView(d.ID),
		})
	}
	for _, sec := range labels.Sections(res.Purchases) {
		sv := sectionView{Name: sec.Name}
		for _, p := range sec.Purchases {
			sv.Purchases = append(sv.Purchases, purchaseView{
				Name:   labels.ProductName(p.Name),
				Detail: labels.Detail(p),
				Cost:   labels.Rub(p.Cost),
			})
		}
		v.Sections = append(v.Sections, sv)
	}
	for _, c := range res.Coverage {
		l := labels.NutrientOf(c.Nutrient)
		v.Coverage = append(v.Coverage, coverageView{
			Name:   l.Name,
			Amount: labels.Amount(c.Amount) + " " + l.Unit,
			Norm:   labels.Amount(c.Norm) + " " + l.Unit,
			Bar:    bar(l.Name, c, coverColor(c)),
		})
	}
	for _, c := range res.Coverage {
		msg := lowerFirst(labels.NutrientOf(c.Nutrient).Name) + " " + percent(c) + "%"
		switch level(c) {
		case levelShort:
			v.Shortfalls = append(v.Shortfalls, msg)
		case levelAlmost:
			v.Almost = append(v.Almost, msg)
		}
	}
	return v
}

func lowerFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToLower(r)) + s[size:]
}

func activityOptions() []option {
	out := make([]option, 0, len(activityLabels))
	for _, a := range activityLabels {
		out = append(out, option{Value: strconv.Itoa(a.group), Name: a.name})
	}
	return out
}

func tagViews(checked []string) []tagView {
	out := make([]tagView, 0, len(labels.Tags()))
	for _, t := range labels.Tags() {
		out = append(out, tagView{
			Value:   string(t.Tag),
			Name:    t.Name,
			Checked: slices.Contains(checked, string(t.Tag)),
		})
	}
	return out
}

func (s *Server) dishOptions(ids []string) []option {
	var out []option
	for _, id := range ids {
		out = append(out, option{Value: id, Name: s.dishName(id)})
	}
	return out
}

func (s *Server) recipeView(id string) *recipeView {
	r, ok := s.recipes[id]
	if !ok {
		return nil
	}
	v := &recipeView{
		Cookware: labels.Cookware(r.Cookware),
		Minutes:  labels.Minutes(r.Minutes),
		Steps:    slices.Clone(r.Steps),
	}
	for _, in := range r.Ingredients {
		v.Ingredients = append(v.Ingredients, ingredientView{
			Name:  labels.Category(in.Category),
			Grams: labels.Grams(in.Grams),
		})
	}
	return v
}

func (s *Server) dishName(id string) string {
	if r, ok := s.recipes[id]; ok {
		return r.Name
	}
	return id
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

func ruDate(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02.01.2006")
}
