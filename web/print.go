package web

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const (
	maxFamilies  = 20
	familyPrefix = "f"
	keyAddFamily = "addfam"
	keyDelFamily = "delfam"
)

var cookwareNames = map[recipes.Cookware]string{
	recipes.Pot:  "Готовить в кастрюле",
	recipes.Pan:  "Готовить на сковороде",
	recipes.None: "Без готовки",
}

type printDish struct {
	Name        string
	Portions    string
	Cookware    string
	Ingredients string
}

type sheetView struct {
	*resultView
	Number int
	Family string
	Menu   []printDish
}

type printView struct {
	Title    string
	BackURL  string
	BackName string
	Sheets   []sheetView
}

type familyView struct {
	Index   int
	Number  int
	Prefix  string
	Budget  string
	Members []memberView
	CanAdd  bool
	Tags    []tagView
}

type batchView struct {
	Families  []familyView
	CanAdd    bool
	CanDelete bool
	Errors    []string
}

func (s *Server) handlePrint(w http.ResponseWriter, r *http.Request) {
	f := readForm(r.URL.Query())
	req, msgs := s.request(f)
	if len(msgs) > 0 {
		s.fail(w, r, f, http.StatusBadRequest, msgs, false)
		return
	}
	res, err := s.plan(r.Context(), req)
	if err != nil {
		status, msg := s.failure(err, req)
		s.fail(w, r, f, status, []string{msg}, false)
		return
	}
	s.render(w, r, http.StatusOK, "print", printView{
		Title:    "Корзина на неделю: лист для печати",
		BackURL:  planURL(f),
		BackName: "Вернуться к корзине",
		Sheets:   []sheetView{s.sheet(f, req, res, 0)},
	})
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fams := editBatch(readBatch(q), q)
	s.render(w, r, http.StatusOK, "batch", s.batchPage(fams, nil))
}

func (s *Server) handleBatchPrint(w http.ResponseWriter, r *http.Request) {
	fams := readBatch(r.URL.Query())
	if len(fams) == 0 {
		s.render(w, r, http.StatusBadRequest, "batch",
			s.batchPage(fams, []string{"Добавьте хотя бы одну семью."}))
		return
	}
	reqs := make([]basket.Request, len(fams))
	var msgs []string
	for i, f := range fams {
		req, errs := s.request(f)
		for _, e := range errs {
			msgs = append(msgs, fmt.Sprintf("Семья %d: %s", i+1, e))
		}
		reqs[i] = req
	}
	if len(msgs) > 0 {
		s.render(w, r, http.StatusBadRequest, "batch", s.batchPage(fams, msgs))
		return
	}

	ctx, cancel := context.WithTimeoutCause(r.Context(), s.batchLimit, errBatchSlow)
	defer cancel()
	view := printView{
		Title:    "Корзины на неделю: листы для печати",
		BackURL:  "/batch?" + batchQuery(fams),
		BackName: "Вернуться к списку семей",
	}
	for i, f := range fams {
		res, err := s.plan(ctx, reqs[i])
		if err != nil {
			status, msg := s.failure(err, reqs[i])
			msg = fmt.Sprintf("Семья %d: %s", i+1, msg)
			s.render(w, r, status, "batch", s.batchPage(fams, []string{msg}))
			return
		}
		view.Sheets = append(view.Sheets, s.sheet(f, reqs[i], res, i+1))
	}
	s.render(w, r, http.StatusOK, "print", view)
}

func (s *Server) sheet(
	f formState, req basket.Request, res basket.Result, number int,
) sheetView {
	v := sheetView{
		resultView: s.result(f, res),
		Number:     number,
		Family:     familyLabel(req.Members),
	}
	for _, d := range res.Dishes {
		pd := printDish{Name: d.Name, Portions: labels.Portions(d.Portions)}
		if r, ok := s.recipes[d.ID]; ok {
			pd.Cookware = cookwareNames[r.Cookware]
			pd.Ingredients = ingredientList(r.Ingredients)
		}
		v.Menu = append(v.Menu, pd)
	}
	return v
}

func ingredientList(ins []recipes.Ingredient) string {
	parts := make([]string, 0, len(ins))
	for _, in := range ins {
		parts = append(parts, fmt.Sprintf("%s %s г",
			strings.ToLower(labels.Category(in.Category)), grams(in.Grams)))
	}
	return strings.Join(parts, ", ")
}

func grams(v float64) string {
	if v == math.Trunc(v) {
		return labels.Group(int64(v))
	}
	return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1)
}

func familyLabel(members []nutrition.Member) string {
	parts := make([]string, 0, len(members))
	for _, m := range members {
		parts = append(parts, memberLabel(m))
	}
	return strings.Join(parts, ", ")
}

func memberLabel(m nutrition.Member) string {
	var who string
	switch {
	case m.Age >= adultAge && m.Sex == nutrition.Female:
		who = "женщина"
	case m.Age >= adultAge:
		who = "мужчина"
	case m.Sex == nutrition.Female:
		who = "девочка"
	default:
		who = "мальчик"
	}
	return fmt.Sprintf("%s %d %s", who, m.Age, labels.Plural(m.Age, "год", "года", "лет"))
}

func readBatch(q url.Values) []formState {
	groups := map[int]url.Values{}
	for key, vals := range q {
		head, field, ok := strings.Cut(key, ".")
		if !ok {
			continue
		}
		num, ok := strings.CutPrefix(head, familyPrefix)
		if !ok {
			continue
		}
		i, err := strconv.Atoi(num)
		if err != nil || i < 0 || i >= maxFamilies {
			continue
		}
		if groups[i] == nil {
			groups[i] = url.Values{}
		}
		groups[i][field] = vals
	}
	var out []formState
	for _, i := range slices.Sorted(maps.Keys(groups)) {
		f := readForm(groups[i])
		out = append(out, formState{Budget: f.Budget, Members: f.Members, No: f.No})
	}
	return out
}

func editBatch(fams []formState, q url.Values) []formState {
	fams = slices.Clone(fams)
	if i, ok := index(q.Get(keyAdd), len(fams)); ok &&
		len(fams[i].Members) < maxMembers {
		fams[i].Members = append(slices.Clone(fams[i].Members),
			memberRow{Activity: "1"})
	}
	if fi, mi, ok := strings.Cut(q.Get(keyDel), "."); ok {
		i, iok := index(fi, len(fams))
		if iok {
			if j, jok := index(mi, len(fams[i].Members)); jok {
				fams[i].Members = slices.Delete(
					slices.Clone(fams[i].Members), j, j+1)
			}
		}
	}
	if i, ok := index(q.Get(keyDelFamily), len(fams)); ok {
		fams = slices.Delete(fams, i, i+1)
	}
	if q.Get(keyAddFamily) != "" && len(fams) < maxFamilies {
		fams = append(fams, formState{})
	}
	return fams
}

func index(s string, n int) (int, bool) {
	i, err := strconv.Atoi(s)
	return i, err == nil && i >= 0 && i < n
}

func batchQuery(fams []formState) string {
	var b strings.Builder
	for i, f := range fams {
		f.writeQuery(&b, familyKey(i, ""))
	}
	return b.String()
}

func familyKey(i int, field string) string {
	return familyPrefix + strconv.Itoa(i) + "." + field
}

func (s *Server) batchPage(fams []formState, errs []string) batchView {
	if len(fams) == 0 {
		fams = []formState{{}}
	}
	acts := activityOptions()
	v := batchView{
		CanAdd:    len(fams) < maxFamilies,
		CanDelete: len(fams) > 1,
		Errors:    errs,
	}
	for i, f := range fams {
		members := f.Members
		if len(members) == 0 {
			members = []memberRow{{Activity: "1"}}
		}
		fv := familyView{
			Index:  i,
			Number: i + 1,
			Prefix: familyKey(i, ""),
			Budget: f.Budget,
			CanAdd: len(members) < maxMembers,
			Tags:   tagViews(f.No),
		}
		for j, m := range members {
			fv.Members = append(fv.Members, memberView{
				Index:      j,
				Number:     j + 1,
				Sex:        m.Sex,
				Age:        m.Age,
				Activity:   cmp.Or(m.Activity, "1"),
				Prefix:     fv.Prefix,
				Action:     "/batch",
				DelValue:   strconv.Itoa(i) + "." + strconv.Itoa(j),
				Activities: acts,
			})
		}
		v.Families = append(v.Families, fv)
	}
	return v
}
