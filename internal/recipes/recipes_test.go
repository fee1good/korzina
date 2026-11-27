package recipes

import (
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/nutrition"
)

const (
	recipesPath   = "../../data/recipes.yaml"
	nutrientsPath = "../../data/nutrients.csv"
	catalogPath   = "../../data/catalog.json"
)

func loadAll(t *testing.T) ([]Recipe, nutrition.Foods, catalog.Catalog) {
	t.Helper()
	rs, err := Load(recipesPath)
	if err != nil {
		t.Fatalf("load recipes: %v", err)
	}
	foods, err := nutrition.LoadFoods(nutrientsPath)
	if err != nil {
		t.Fatalf("load foods: %v", err)
	}
	c, err := catalog.FileSource{Path: catalogPath}.Load(t.Context())
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return rs, foods, c
}

func TestRecipeBookSize(t *testing.T) {
	rs, _, _ := loadAll(t)
	if n := len(rs); n < 30 || n > 50 {
		t.Fatalf("recipes = %d, want 30-50", n)
	}
}

func TestEveryRecipeHasSteps(t *testing.T) {
	rs, _, _ := loadAll(t)
	for _, r := range rs {
		if n := len(r.Steps); n < 2 || n > 4 {
			t.Errorf("recipe %q: %d steps, want 2-4", r.ID, n)
		}
		if r.Minutes < 5 || r.Minutes > 90 {
			t.Errorf("recipe %q: %d minutes, want 5-90", r.ID, r.Minutes)
		}
		for i, st := range r.Steps {
			if n := utf8.RuneCountInString(st); n > 120 {
				t.Errorf("recipe %q: step %d has %d chars, want at most 120", r.ID, i+1, n)
			}
			if strings.Contains(strings.ToLower(st), "духовк") {
				t.Errorf("recipe %q: step %d needs an oven", r.ID, i+1)
			}
		}
	}
}

func TestEveryIngredientIsInCatalogAndNutrients(t *testing.T) {
	rs, foods, c := loadAll(t)
	inCatalog := map[string]bool{}
	for _, it := range c.Items {
		inCatalog[it.Category] = true
	}
	for _, r := range rs {
		for _, in := range r.Ingredients {
			if !inCatalog[in.Category] {
				t.Errorf("recipe %q: category %q is not in catalog", r.ID, in.Category)
			}
			if _, ok := foods[in.Category]; !ok {
				t.Errorf("recipe %q: category %q is not in nutrients", r.ID, in.Category)
			}
		}
	}
}

func TestPortionCalories(t *testing.T) {
	rs, foods, _ := loadAll(t)
	for _, r := range rs {
		v, err := r.Nutrients(foods)
		if err != nil {
			t.Errorf("recipe %q: %v", r.ID, err)
			continue
		}
		if kcal := v[nutrition.Kcal]; kcal < 250 || kcal > 900 {
			t.Errorf("recipe %q: %.0f kcal per portion, want 250-900", r.ID, kcal)
		}
	}
}

func TestTagCategoriesExistInCatalog(t *testing.T) {
	_, _, c := loadAll(t)
	inCatalog := map[string]bool{}
	for _, it := range c.Items {
		inCatalog[it.Category] = true
	}
	for _, tag := range []Tag{Fish, Meat, Dairy, Eggs} {
		for _, cat := range tag.Categories() {
			if !inCatalog[cat] {
				t.Errorf("tag %q: category %q is not in catalog", tag, cat)
			}
		}
	}
}

func TestNutrientsUseEdibleShare(t *testing.T) {
	foods := nutrition.Foods{
		"eggs": {
			Category:    "eggs",
			EdibleShare: 0.88,
			Per100g:     nutrition.Vector{nutrition.Kcal: 143, nutrition.Protein: 12.56},
		},
		"milk": {
			Category:    "milk",
			EdibleShare: 1,
			Per100g:     nutrition.Vector{nutrition.Kcal: 61, nutrition.Protein: 3.15},
		},
	}
	r := Recipe{
		ID: "omelette",
		Ingredients: []Ingredient{
			{Category: "eggs", Grams: 110},
			{Category: "milk", Grams: 50},
		},
	}
	got, err := r.Nutrients(foods)
	if err != nil {
		t.Fatal(err)
	}
	wantKcal := 110*0.88*143/100 + 50*61.0/100
	wantProtein := 110*0.88*12.56/100 + 50*3.15/100
	if math.Abs(got[nutrition.Kcal]-wantKcal) > 1e-9 {
		t.Errorf("kcal = %v, want %v", got[nutrition.Kcal], wantKcal)
	}
	if math.Abs(got[nutrition.Protein]-wantProtein) > 1e-9 {
		t.Errorf("protein = %v, want %v", got[nutrition.Protein], wantProtein)
	}
}

func TestNutrientsUnknownCategory(t *testing.T) {
	r := Recipe{ID: "x", Ingredients: []Ingredient{{Category: "caviar", Grams: 10}}}
	_, err := r.Nutrients(nutrition.Foods{})
	if !errors.Is(err, ErrUnknownCategory) {
		t.Fatalf("err = %v, want ErrUnknownCategory", err)
	}
}

func TestParseSortsIngredientsAndTags(t *testing.T) {
	rs, err := Parse([]byte(`
recipes:
  - id: omelette
    name: Омлет
    cookware: pan
    minutes: 10
    steps:
      - " Взбейте яйца с молоком. "
      - Жарьте под крышкой.
    tags: [eggs, dairy]
    ingredients:
      milk: 50
      eggs: 110
      salt: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	r := rs[0]
	var cats []string
	for _, in := range r.Ingredients {
		cats = append(cats, in.Category)
	}
	if got := strings.Join(cats, ","); got != "eggs,milk,salt" {
		t.Errorf("ingredients = %s, want eggs,milk,salt", got)
	}
	if len(r.Tags) != 2 || r.Tags[0] != Dairy || r.Tags[1] != Eggs {
		t.Errorf("tags = %v, want [dairy eggs]", r.Tags)
	}
	if r.Grams("eggs") != 110 || r.Grams("rice") != 0 {
		t.Errorf("grams: eggs = %v, rice = %v", r.Grams("eggs"), r.Grams("rice"))
	}
	if r.Minutes != 10 || len(r.Steps) != 2 || r.Steps[0] != "Взбейте яйца с молоком." {
		t.Errorf("minutes = %d, steps = %q", r.Minutes, r.Steps)
	}
	if !r.HasTag(Eggs) || r.HasTag(Fish) {
		t.Errorf("HasTag mismatch for %v", r.Tags)
	}
}

func TestParseRejectsInvalidRecipes(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "empty file",
			yaml: `recipes: []`,
			want: "no recipes",
		},
		{
			name: "missing fish tag",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b], tags: [], ingredients: {pollock: 100}}`,
			want: `missing tag "fish"`,
		},
		{
			name: "stale tag",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b], tags: [meat], ingredients: {rice: 100}}`,
			want: `tag "meat" has no matching ingredient`,
		},
		{
			name: "unknown tag",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b], tags: [vegan], ingredients: {rice: 100}}`,
			want: `unknown tag "vegan"`,
		},
		{
			name: "oven is not allowed",
			yaml: `
recipes:
  - {id: a, name: A, cookware: oven, minutes: 10, steps: [a, b], ingredients: {rice: 100}}`,
			want: "cookware must be pot, pan or none",
		},
		{
			name: "non-positive grams",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b], ingredients: {rice: 0}}`,
			want: "grams must be positive",
		},
		{
			name: "no ingredients",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot}`,
			want: "no ingredients",
		},
		{
			name: "duplicate id",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b], ingredients: {rice: 100}}
  - {id: a, name: B, cookware: pot, minutes: 10, steps: [a, b], ingredients: {rice: 100}}`,
			want: "duplicate id",
		},
		{
			name: "one step",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a], ingredients: {rice: 100}}`,
			want: "want 2-4 steps, got 1",
		},
		{
			name: "five steps",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, b, c, d, e],
     ingredients: {rice: 100}}`,
			want: "want 2-4 steps, got 5",
		},
		{
			name: "empty step",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 10, steps: [a, " "], ingredients: {rice: 100}}`,
			want: "step 2 is empty",
		},
		{
			name: "no minutes",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, steps: [a, b], ingredients: {rice: 100}}`,
			want: "minutes must be 5-90, got 0",
		},
		{
			name: "too long",
			yaml: `
recipes:
  - {id: a, name: A, cookware: pot, minutes: 120, steps: [a, b], ingredients: {rice: 100}}`,
			want: "minutes must be 5-90, got 120",
		},
		{
			name: "empty id and name",
			yaml: `
recipes:
  - {cookware: pot, minutes: 10, steps: [a, b], ingredients: {rice: 100}}`,
			want: "empty id",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if !errors.Is(err, ErrInvalidRecipe) {
				t.Fatalf("err = %v, want ErrInvalidRecipe", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseCollectsAllErrors(t *testing.T) {
	_, err := Parse([]byte(`
recipes:
  - {id: a, name: A, cookware: oven, minutes: 10, steps: [a, b], ingredients: {rice: 100}}
  - {id: b, name: B, cookware: pot, minutes: 10, steps: [a, b], ingredients: {hake: 100}}`))
	for _, part := range []string{"recipe 0", "recipe 1"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("err = %v, want it to mention %q", err, part)
		}
	}
}

func TestTagOf(t *testing.T) {
	tests := map[string]Tag{
		"pollock": Fish, "minced_meat": Meat, "kefir": Dairy, "eggs": Eggs, "rice": "",
	}
	for cat, want := range tests {
		got, ok := TagOf(cat)
		if got != want || ok != (want != "") {
			t.Errorf("TagOf(%q) = %q, %v; want %q", cat, got, ok, want)
		}
	}
}
