package web

import (
	"cmp"
	"fmt"
	"maps"
	"math"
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
	maxMembers    = 20
	maxHome       = 50
	maxListValues = 100
	maxValueLen   = 64
	maxBudget     = 100000
	maxAge        = 120
	maxGrams      = 100000
	adultAge      = 18
)

const (
	keyBudget   = "budget"
	keySex      = "sex"
	keyAge      = "age"
	keyActivity = "act"
	keyNo       = "no"
	keyHomeCat  = "hcat"
	keyHomeG    = "hg"
	keyPin      = "pin"
	keyRemove   = "remove"
	keyAdd      = "add"
	keyDel      = "del"
	keyAddHome  = "addhome"
	keyDelHome  = "delhome"
)

type memberRow struct {
	Sex      string
	Age      string
	Activity string
}

type homeRow struct {
	Category string
	Grams    string
}

type formState struct {
	Budget  string
	Members []memberRow
	No      []string
	Home    []homeRow
	Pin     []string
	Remove  []string
}

func readForm(q url.Values) formState {
	f := formState{
		Budget: clip(q.Get(keyBudget)),
		No:     unique(q[keyNo], maxListValues),
		Pin:    unique(q[keyPin], maxListValues),
		Remove: unique(q[keyRemove], maxListValues),
	}
	sexes, ages, acts := q[keySex], q[keyAge], q[keyActivity]
	for i := range min(max(len(sexes), len(ages), len(acts)), maxMembers+1) {
		f.Members = append(f.Members, memberRow{
			Sex:      clip(at(sexes, i)),
			Age:      clip(at(ages, i)),
			Activity: clip(at(acts, i)),
		})
	}
	cats, grams := q[keyHomeCat], q[keyHomeG]
	for i := range min(max(len(cats), len(grams)), maxHome) {
		f.Home = append(f.Home, homeRow{
			Category: clip(at(cats, i)),
			Grams:    clip(at(grams, i)),
		})
	}
	return f
}

func at(s []string, i int) string {
	if i < len(s) {
		return s[i]
	}
	return ""
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxValueLen {
		return s
	}
	return strings.ToValidUTF8(s[:maxValueLen], "")
}

func unique(vals []string, limit int) []string {
	var out []string
	for _, v := range vals {
		if len(out) == limit {
			break
		}
		if v = clip(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (f formState) query() string {
	var b strings.Builder
	f.writeQuery(&b, "")
	return b.String()
}

func (f formState) writeQuery(b *strings.Builder, prefix string) {
	add := func(key, value string) {
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(prefix + key))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(value))
	}
	if f.Budget != "" {
		add(keyBudget, f.Budget)
	}
	for _, m := range f.Members {
		add(keySex, m.Sex)
		add(keyAge, m.Age)
		add(keyActivity, m.Activity)
	}
	for _, t := range f.No {
		add(keyNo, t)
	}
	for _, h := range f.Home {
		if h.Category == "" && h.Grams == "" {
			continue
		}
		add(keyHomeCat, h.Category)
		add(keyHomeG, h.Grams)
	}
	for _, p := range f.Pin {
		add(keyPin, p)
	}
	for _, r := range f.Remove {
		add(keyRemove, r)
	}
}

func (f formState) edit(q url.Values) formState {
	if q.Get(keyAdd) != "" && len(f.Members) < maxMembers {
		f.Members = append(slices.Clone(f.Members), memberRow{Activity: "1"})
	}
	if i, err := strconv.Atoi(q.Get(keyDel)); err == nil && i >= 0 && i < len(f.Members) {
		f.Members = slices.Delete(slices.Clone(f.Members), i, i+1)
	}
	if q.Get(keyAddHome) != "" && len(f.Home) < maxHome {
		f.Home = append(slices.Clone(f.Home), homeRow{})
	}
	if i, err := strconv.Atoi(q.Get(keyDelHome)); err == nil && i >= 0 && i < len(f.Home) {
		f.Home = slices.Delete(slices.Clone(f.Home), i, i+1)
	}
	return f
}

func (f formState) withDefaults() formState {
	if len(f.Members) == 0 {
		f.Members = []memberRow{{Activity: "1"}}
	}
	if len(f.Home) == 0 {
		f.Home = []homeRow{{}}
	}
	return f
}

func (s *Server) request(f formState) (basket.Request, []string) {
	var req basket.Request
	var errs []string
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	budget, ok := parseNumber(f.Budget)
	switch {
	case f.Budget == "":
		fail("Укажите сумму сертификата.")
	case !ok:
		fail("Сумма сертификата должна быть числом, например 3000.")
	case !(budget > 0):
		fail("Сумма сертификата должна быть больше нуля.")
	case budget > maxBudget:
		fail("Сумма сертификата слишком большая: не больше %s.", labels.Rub(maxBudget))
	default:
		req.Budget = budget
	}

	switch {
	case len(f.Members) == 0:
		fail("Добавьте хотя бы одного человека.")
	case len(f.Members) > maxMembers:
		fail("В одной семье может быть не больше %d человек.", maxMembers)
	}
	for i, row := range f.Members {
		m, msg := s.member(row)
		if msg != "" {
			fail("Человек %d: %s", i+1, msg)
			continue
		}
		req.Members = append(req.Members, m)
	}

	for _, v := range f.No {
		t, ok := recipes.ParseTag(v)
		switch {
		case !ok:
			fail("Неизвестная отметка «не едим»: %q.", v)
		case !slices.Contains(req.Exclude, t):
			req.Exclude = append(req.Exclude, t)
		}
	}

	for i, h := range f.Home {
		if h.Category == "" && h.Grams == "" {
			continue
		}
		g, ok := parseNumber(h.Grams)
		switch {
		case !s.categories[h.Category]:
			fail("Есть дома, строка %d: выберите продукт из списка.", i+1)
		case h.Grams == "":
			fail("Есть дома, строка %d: укажите, сколько граммов.", i+1)
		case !ok || g < 0 || g > maxGrams:
			fail("Есть дома, строка %d: граммы должны быть числом от 0 до %d.",
				i+1, maxGrams)
		default:
			if req.AtHome == nil {
				req.AtHome = map[string]float64{}
			}
			req.AtHome[h.Category] += g
		}
	}

	for _, id := range f.Remove {
		if _, ok := s.recipes[id]; !ok {
			fail("Блюдо %q не найдено, его нельзя убрать.", id)
			continue
		}
		if !slices.Contains(req.Removed, id) {
			req.Removed = append(req.Removed, id)
		}
	}

	for _, v := range f.Pin {
		id, count, _ := strings.Cut(v, ":")
		r, ok := s.recipes[id]
		n, err := strconv.Atoi(count)
		switch {
		case !ok:
			fail("Блюдо %q не найдено, его нельзя оставить.", id)
		case err != nil || n < 1 || n > 100:
			fail("Блюдо «%s»: число порций должно быть от 1 до 100.", r.Name)
		case slices.Contains(req.Removed, id):
			fail("Блюдо «%s» и убрано, и оставлено обязательно. "+
				"Выберите что-то одно.", r.Name)
		case slices.ContainsFunc(req.Exclude, r.HasTag):
			fail("Блюдо «%s» не подходит под отметки «не едим», "+
				"его нельзя оставить обязательно.", r.Name)
		default:
			if req.Pinned == nil {
				req.Pinned = map[string]int{}
			}
			req.Pinned[id] = n
		}
	}
	return req, errs
}

func (s *Server) member(row memberRow) (nutrition.Member, string) {
	var m nutrition.Member
	switch nutrition.Sex(row.Sex) {
	case nutrition.Female, nutrition.Male:
		m.Sex = nutrition.Sex(row.Sex)
	default:
		return m, "выберите пол."
	}
	if row.Age == "" {
		return m, "укажите возраст."
	}
	age, err := strconv.Atoi(row.Age)
	if err != nil || age < 1 || age > maxAge {
		return m, fmt.Sprintf(
			"возраст должен быть целым числом от 1 до %d лет.", maxAge)
	}
	m.Age = age
	if age >= adultAge {
		act, err := strconv.Atoi(cmp.Or(row.Activity, "1"))
		if err != nil || !slices.ContainsFunc(activityLabels,
			func(a activityLabel) bool { return a.group == act }) {
			return m, fmt.Sprintf("выберите активность от 1 до %d.",
				len(activityLabels))
		}
		m.Activity = act
	}
	if _, err := s.norms.Daily(m); err != nil {
		return m, "для такого возраста нет нормы питания."
	}
	return m, ""
}

func parseNumber(s string) (float64, bool) {
	s = strings.NewReplacer(" ", "", " ", "", " ", "", ",", ".").Replace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func requestKey(req basket.Request) string {
	var b strings.Builder
	fmt.Fprintf(&b, "b=%v", req.Budget)
	members := slices.Clone(req.Members)
	slices.SortFunc(members, func(x, y nutrition.Member) int {
		return strings.Compare(memberKey(x), memberKey(y))
	})
	for _, m := range members {
		b.WriteString(";m=" + memberKey(m))
	}
	for _, t := range slices.Sorted(slices.Values(req.Exclude)) {
		b.WriteString(";x=" + string(t))
	}
	for _, cat := range slices.Sorted(maps.Keys(req.AtHome)) {
		fmt.Fprintf(&b, ";h=%s:%v", cat, req.AtHome[cat])
	}
	for _, id := range slices.Sorted(maps.Keys(req.Pinned)) {
		fmt.Fprintf(&b, ";p=%s:%d", id, req.Pinned[id])
	}
	for _, id := range slices.Sorted(slices.Values(req.Removed)) {
		b.WriteString(";r=" + id)
	}
	fmt.Fprintf(&b, ";k=%d", req.MaxRepeat)
	return b.String()
}

func memberKey(m nutrition.Member) string {
	return fmt.Sprintf("%s:%d:%d", m.Sex, m.Age, m.Activity)
}
