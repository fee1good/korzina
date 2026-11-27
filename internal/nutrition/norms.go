package nutrition

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	ErrInvalidNorms  = errors.New("invalid norms")
	ErrInvalidMember = errors.New("invalid member")
)

type Sex string

const (
	Male   Sex = "m"
	Female Sex = "f"
)

func (s Sex) valid() bool {
	return s == Male || s == Female
}

type Member struct {
	Sex      Sex
	Age      int
	Activity int
}

type ageBand struct {
	lo, hi int
}

func (b ageBand) contains(age int) bool {
	return age >= b.lo && age <= b.hi
}

type childRow struct {
	band   ageBand
	sex    Sex
	values Vector
}

type adultTable struct {
	bands   []Vector
	elderly []Vector
}

type Norms struct {
	DefaultActivity int
	ageBands        []ageBand
	elderlyBands    []ageBand
	groups          []int
	adults          map[Sex]map[int]adultTable
	caOver65        float64
	children        []childRow
}

const elderlyFrom = 65

type rawNorms struct {
	Nutrients            []string `yaml:"nutrients"`
	DefaultActivityGroup int      `yaml:"default_activity_group"`
	Adults               struct {
		ActivityGroups map[int]struct {
			KFA float64 `yaml:"kfa"`
		} `yaml:"activity_groups"`
		AgeBands     []string                                `yaml:"age_bands"`
		ElderlyBands []string                                `yaml:"elderly_bands"`
		Macro        map[Sex]map[string]map[string][]float64 `yaml:"macro"`
		Micro        map[Sex]map[string]float64              `yaml:"micro"`
		CaOver65     float64                                 `yaml:"ca_mg_over_65"`
	} `yaml:"adults"`
	Children []struct {
		Ages   string             `yaml:"ages"`
		Sex    string             `yaml:"sex"`
		Values map[string]float64 `yaml:",inline"`
	} `yaml:"children"`
}

func LoadNorms(path string) (*Norms, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read norms: %w", err)
	}
	n, err := ParseNorms(data)
	if err != nil {
		return nil, fmt.Errorf("parse norms %s: %w", path, err)
	}
	return n, nil
}

func ParseNorms(data []byte) (*Norms, error) {
	var raw rawNorms
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode yaml: %w", err)
	}
	return raw.build()
}

func (raw rawNorms) build() (*Norms, error) {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+format,
			append([]any{ErrInvalidNorms}, args...)...))
	}

	if !slices.Equal(raw.Nutrients, nutrientKeys[:]) {
		fail("nutrients list %v does not match %v", raw.Nutrients, nutrientKeys)
	}

	n := &Norms{
		DefaultActivity: raw.DefaultActivityGroup,
		adults:          map[Sex]map[int]adultTable{},
		caOver65:        raw.Adults.CaOver65,
	}
	for g := range raw.Adults.ActivityGroups {
		n.groups = append(n.groups, g)
	}
	slices.Sort(n.groups)
	if len(n.groups) == 0 {
		fail("no activity groups")
	}
	if !slices.Contains(n.groups, n.DefaultActivity) {
		fail("default activity group %d is not defined", n.DefaultActivity)
	}
	if !(n.caOver65 > 0) {
		fail("ca_mg_over_65 must be positive, got %v", n.caOver65)
	}

	var err error
	if n.ageBands, err = parseBands(raw.Adults.AgeBands); err != nil {
		fail("age_bands: %v", err)
	}
	if n.elderlyBands, err = parseBands(raw.Adults.ElderlyBands); err != nil {
		fail("elderly_bands: %v", err)
	}
	if len(n.ageBands) > 0 && n.ageBands[len(n.ageBands)-1].hi != elderlyFrom-1 {
		fail("age bands must end at %d", elderlyFrom-1)
	}
	if len(n.elderlyBands) > 0 && n.elderlyBands[0].lo != elderlyFrom {
		fail("elderly bands must start at %d", elderlyFrom)
	}

	for _, sex := range []Sex{Male, Female} {
		tables, err := raw.adultTables(sex, n)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		n.adults[sex] = tables
	}

	for i, row := range raw.Children {
		c, err := parseChild(row.Ages, row.Sex, row.Values)
		if err != nil {
			errs = append(errs, fmt.Errorf("children[%d]: %w", i, err))
			continue
		}
		n.children = append(n.children, c)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return n, nil
}

func (raw rawNorms) adultTables(sex Sex, n *Norms) (map[int]adultTable, error) {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: adults %s: "+format,
			append([]any{ErrInvalidNorms, sex}, args...)...))
	}
	macro := raw.Adults.Macro[sex]
	micro := raw.Adults.Micro[sex]

	var base Vector
	for _, nut := range microNutrients {
		v, ok := micro[nut.Key()]
		if !ok || !(v > 0) {
			fail("micro %s must be positive, got %v", nut, v)
		}
		base[nut] = v
	}

	tables := make(map[int]adultTable, len(n.groups))
	newRows := func(count int) []Vector {
		rows := make([]Vector, count)
		for i := range rows {
			rows[i] = base
		}
		return rows
	}
	elderly := newRows(len(n.elderlyBands))
	for _, nut := range macroNutrients {
		series := macro[nut.Key()]
		values, ok := series["elderly"]
		if !ok || len(values) != len(n.elderlyBands) {
			fail("macro %s elderly needs %d values, got %v",
				nut, len(n.elderlyBands), values)
		}
		for i := range min(len(values), len(elderly)) {
			elderly[i][nut] = values[i]
		}
	}
	for _, g := range n.groups {
		bands := newRows(len(n.ageBands))
		for _, nut := range macroNutrients {
			values, ok := macro[nut.Key()][strconv.Itoa(g)]
			if !ok || len(values) != len(n.ageBands) {
				fail("macro %s group %d needs %d values, got %v",
					nut, g, len(n.ageBands), values)
			}
			for i := range min(len(values), len(bands)) {
				bands[i][nut] = values[i]
			}
		}
		tables[g] = adultTable{bands: bands, elderly: elderly}
	}
	for g, t := range tables {
		for _, row := range append(slices.Clone(t.bands), t.elderly...) {
			for _, nut := range macroNutrients {
				if !(row[nut] > 0) {
					fail("macro %s group %d must be positive", nut, g)
				}
			}
		}
	}
	return tables, errors.Join(errs...)
}

func parseChild(ages, sex string, values map[string]float64) (childRow, error) {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+format,
			append([]any{ErrInvalidNorms}, args...)...))
	}
	c := childRow{sex: Sex(sex)}
	band, err := parseBand(ages)
	if err != nil {
		fail("ages: %v", err)
	}
	c.band = band
	if sex != "any" && !c.sex.valid() {
		fail("sex must be m, f or any, got %q", sex)
	}
	for nut := range NumNutrients {
		v, ok := values[nut.Key()]
		if !ok || !(v > 0) {
			fail("%s must be positive, got %v", nut, v)
		}
		c.values[nut] = v
	}
	for key := range values {
		if _, ok := NutrientByKey(key); !ok {
			fail("unknown field %q", key)
		}
	}
	return c, errors.Join(errs...)
}

func parseBands(specs []string) ([]ageBand, error) {
	bands := make([]ageBand, 0, len(specs))
	for _, s := range specs {
		b, err := parseBand(s)
		if err != nil {
			return nil, err
		}
		if len(bands) > 0 && b.lo != bands[len(bands)-1].hi+1 {
			return nil, fmt.Errorf("band %q does not follow previous one", s)
		}
		bands = append(bands, b)
	}
	if len(bands) == 0 {
		return nil, errors.New("no bands")
	}
	return bands, nil
}

func parseBand(s string) (ageBand, error) {
	if lo, ok := strings.CutSuffix(s, "+"); ok {
		v, err := strconv.Atoi(lo)
		if err != nil {
			return ageBand{}, fmt.Errorf("bad band %q: %w", s, err)
		}
		return ageBand{lo: v, hi: math.MaxInt}, nil
	}
	loStr, hiStr, ok := strings.Cut(s, "-")
	if !ok {
		return ageBand{}, fmt.Errorf("bad band %q", s)
	}
	lo, err := strconv.Atoi(loStr)
	if err != nil {
		return ageBand{}, fmt.Errorf("bad band %q: %w", s, err)
	}
	hi, err := strconv.Atoi(hiStr)
	if err != nil {
		return ageBand{}, fmt.Errorf("bad band %q: %w", s, err)
	}
	if lo > hi {
		return ageBand{}, fmt.Errorf("bad band %q: lower bound above upper", s)
	}
	return ageBand{lo: lo, hi: hi}, nil
}

func (n *Norms) Daily(m Member) (Vector, error) {
	if !m.Sex.valid() {
		return Vector{}, fmt.Errorf(
			"%w: sex must be m or f, got %q", ErrInvalidMember, m.Sex)
	}
	if m.Age < 1 {
		return Vector{}, fmt.Errorf(
			"%w: age %d is below 1 year", ErrInvalidMember, m.Age)
	}
	if m.Age < n.ageBands[0].lo {
		return n.child(m)
	}
	return n.adult(m)
}

func (n *Norms) child(m Member) (Vector, error) {
	for _, c := range n.children {
		if c.band.contains(m.Age) && (c.sex == "any" || c.sex == m.Sex) {
			return c.values, nil
		}
	}
	return Vector{}, fmt.Errorf(
		"%w: no child norm for %s age %d", ErrInvalidMember, m.Sex, m.Age)
}

func (n *Norms) adult(m Member) (Vector, error) {
	group := cmp.Or(m.Activity, n.DefaultActivity)
	table, ok := n.adults[m.Sex][group]
	if !ok {
		return Vector{}, fmt.Errorf(
			"%w: unknown activity group %d", ErrInvalidMember, m.Activity)
	}
	if m.Age >= elderlyFrom {
		v, err := pick(n.elderlyBands, table.elderly, m.Age)
		if err != nil {
			return Vector{}, err
		}
		v[Ca] = n.caOver65
		return v, nil
	}
	return pick(n.ageBands, table.bands, m.Age)
}

func pick(bands []ageBand, rows []Vector, age int) (Vector, error) {
	for i, b := range bands {
		if b.contains(age) {
			return rows[i], nil
		}
	}
	return Vector{}, fmt.Errorf("%w: no adult norm for age %d", ErrInvalidMember, age)
}

func (n *Norms) FamilyNorm(members []Member) (Vector, error) {
	var sum Vector
	var errs []error
	for i, m := range members {
		v, err := n.Daily(m)
		if err != nil {
			errs = append(errs, fmt.Errorf("member %d: %w", i, err))
			continue
		}
		sum = sum.Add(v)
	}
	if err := errors.Join(errs...); err != nil {
		return Vector{}, err
	}
	return sum.Scale(7), nil
}

type AgeGroup struct {
	From  int
	To    int
	Child bool
	BySex bool
}

func (g AgeGroup) Open() bool {
	return g.To == math.MaxInt
}

func (n *Norms) AgeGroups() []AgeGroup {
	var out []AgeGroup
	for _, c := range n.children {
		i := slices.IndexFunc(out, func(g AgeGroup) bool {
			return g.From == c.band.lo && g.To == c.band.hi
		})
		if i < 0 {
			out = append(out, AgeGroup{From: c.band.lo, To: c.band.hi, Child: true})
			i = len(out) - 1
		}
		if c.sex != "any" {
			out[i].BySex = true
		}
	}
	slices.SortFunc(out, func(a, b AgeGroup) int { return cmp.Compare(a.From, b.From) })
	for _, b := range append(slices.Clone(n.ageBands), n.elderlyBands...) {
		out = append(out, AgeGroup{From: b.lo, To: b.hi})
	}
	return out
}
