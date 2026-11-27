package basket

import (
	"testing"

	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const (
	catalogPath   = "../../data/catalog.json"
	nutrientsPath = "../../data/nutrients.csv"
	normsPath     = "../../data/norms.yaml"
	recipesPath   = "../../data/recipes.yaml"
)

func loadPlanner(t testing.TB) *Planner {
	t.Helper()
	cat, err := catalog.FileSource{Path: catalogPath}.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	foods, err := nutrition.LoadFoods(nutrientsPath)
	if err != nil {
		t.Fatal(err)
	}
	norms, err := nutrition.LoadNorms(normsPath)
	if err != nil {
		t.Fatal(err)
	}
	book, err := recipes.Load(recipesPath)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewPlanner(cat, foods, norms, book, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func loadUntimedPlanner(t testing.TB) *Planner {
	t.Helper()
	p := loadPlanner(t)
	p.options.TimeLimit = 0
	return p
}

func family() []nutrition.Member {
	return []nutrition.Member{
		{Sex: nutrition.Female, Age: 30},
		{Sex: nutrition.Male, Age: 9},
		{Sex: nutrition.Female, Age: 5},
	}
}
