package recipes

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/fee1good/korzina/internal/nutrition"
)

var (
	ErrInvalidRecipe   = errors.New("invalid recipe")
	ErrUnknownCategory = errors.New("unknown category")
)

type Tag string

const (
	Fish  Tag = "fish"
	Meat  Tag = "meat"
	Dairy Tag = "dairy"
	Eggs  Tag = "eggs"
)

var tagCategories = map[Tag][]string{
	Fish:  {"canned_fish", "hake", "herring", "pollock", "saury"},
	Meat:  {"chicken_legs", "chicken_liver", "chicken_whole", "minced_meat"},
	Dairy: {"butter", "cheese", "cottage_cheese", "kefir", "milk", "sour_cream"},
	Eggs:  {"eggs"},
}

func ParseTag(s string) (Tag, bool) {
	t := Tag(s)
	_, ok := tagCategories[t]
	return t, ok
}

func (t Tag) Categories() []string {
	return slices.Clone(tagCategories[t])
}

func TagOf(category string) (Tag, bool) {
	for t, cats := range tagCategories {
		if slices.Contains(cats, category) {
			return t, true
		}
	}
	return "", false
}

type Cookware string

const (
	Pot  Cookware = "pot"
	Pan  Cookware = "pan"
	None Cookware = "none"
)

func (c Cookware) valid() bool {
	return c == Pot || c == Pan || c == None
}

type Ingredient struct {
	Category string
	Grams    float64
}

const (
	MinSteps   = 2
	MaxSteps   = 4
	MinMinutes = 5
	MaxMinutes = 90
)

type Recipe struct {
	ID          string
	Name        string
	Cookware    Cookware
	Minutes     int
	Steps       []string
	Tags        []Tag
	Ingredients []Ingredient
}

func (r Recipe) HasTag(t Tag) bool {
	return slices.Contains(r.Tags, t)
}

func (r Recipe) Grams(category string) float64 {
	for _, in := range r.Ingredients {
		if in.Category == category {
			return in.Grams
		}
	}
	return 0
}

func (r Recipe) Nutrients(foods nutrition.Foods) (nutrition.Vector, error) {
	var total nutrition.Vector
	var errs []error
	for _, in := range r.Ingredients {
		f, ok := foods[in.Category]
		if !ok {
			errs = append(errs, fmt.Errorf(
				"recipe %q: %w %q", r.ID, ErrUnknownCategory, in.Category))
			continue
		}
		total = total.Add(f.Nutrients(in.Grams))
	}
	if err := errors.Join(errs...); err != nil {
		return nutrition.Vector{}, err
	}
	return total, nil
}

type rawRecipe struct {
	ID          string             `yaml:"id"`
	Name        string             `yaml:"name"`
	Cookware    string             `yaml:"cookware"`
	Minutes     int                `yaml:"minutes"`
	Steps       []string           `yaml:"steps"`
	Tags        []string           `yaml:"tags"`
	Ingredients map[string]float64 `yaml:"ingredients"`
}

type rawFile struct {
	Recipes []rawRecipe `yaml:"recipes"`
}

func Load(path string) ([]Recipe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read recipes: %w", err)
	}
	rs, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse recipes %s: %w", path, err)
	}
	return rs, nil
}

func Parse(data []byte) ([]Recipe, error) {
	var raw rawFile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode yaml: %w", err)
	}
	if len(raw.Recipes) == 0 {
		return nil, fmt.Errorf("%w: no recipes", ErrInvalidRecipe)
	}
	out := make([]Recipe, 0, len(raw.Recipes))
	seen := make(map[string]bool, len(raw.Recipes))
	var errs []error
	for i, rr := range raw.Recipes {
		r, err := rr.build()
		if err == nil && seen[r.ID] {
			err = fmt.Errorf("%w: duplicate id", ErrInvalidRecipe)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("recipe %d (%q): %w", i, rr.ID, err))
			continue
		}
		seen[r.ID] = true
		out = append(out, r)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

func (rr rawRecipe) build() (Recipe, error) {
	r := Recipe{
		ID:       strings.TrimSpace(rr.ID),
		Name:     strings.TrimSpace(rr.Name),
		Cookware: Cookware(rr.Cookware),
		Minutes:  rr.Minutes,
	}
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+format,
			append([]any{ErrInvalidRecipe}, args...)...))
	}
	if r.ID == "" {
		fail("empty id")
	}
	if r.Name == "" {
		fail("empty name")
	}
	if !r.Cookware.valid() {
		fail("cookware must be pot, pan or none, got %q", rr.Cookware)
	}
	if r.Minutes < MinMinutes || r.Minutes > MaxMinutes {
		fail("minutes must be %d-%d, got %d", MinMinutes, MaxMinutes, rr.Minutes)
	}
	if n := len(rr.Steps); n < MinSteps || n > MaxSteps {
		fail("want %d-%d steps, got %d", MinSteps, MaxSteps, n)
	}
	for i, st := range rr.Steps {
		st = strings.TrimSpace(st)
		if st == "" {
			fail("step %d is empty", i+1)
			continue
		}
		r.Steps = append(r.Steps, st)
	}

	for _, s := range rr.Tags {
		t, ok := ParseTag(s)
		switch {
		case !ok:
			fail("unknown tag %q", s)
		case slices.Contains(r.Tags, t):
			fail("duplicate tag %q", s)
		default:
			r.Tags = append(r.Tags, t)
		}
	}

	if len(rr.Ingredients) == 0 {
		fail("no ingredients")
	}
	want := map[Tag]bool{}
	for _, cat := range slices.Sorted(maps.Keys(rr.Ingredients)) {
		g := rr.Ingredients[cat]
		if !(g > 0) {
			fail("ingredient %q: grams must be positive, got %v", cat, g)
			continue
		}
		r.Ingredients = append(r.Ingredients, Ingredient{Category: cat, Grams: g})
		if t, ok := TagOf(cat); ok {
			want[t] = true
		}
	}
	for _, t := range slices.Sorted(maps.Keys(want)) {
		if !r.HasTag(t) {
			fail("missing tag %q required by ingredients", t)
		}
	}
	for _, t := range r.Tags {
		if !want[t] {
			fail("tag %q has no matching ingredient", t)
		}
	}
	slices.Sort(r.Tags)

	if err := errors.Join(errs...); err != nil {
		return Recipe{}, err
	}
	return r, nil
}
