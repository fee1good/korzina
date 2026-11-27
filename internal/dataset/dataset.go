package dataset

import (
	"context"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

type Paths struct {
	Catalog   string
	Nutrients string
	Norms     string
	Recipes   string
}

func DefaultPaths() Paths {
	return Paths{
		Catalog:   "data/catalog.json",
		Nutrients: "data/nutrients.csv",
		Norms:     "data/norms.yaml",
		Recipes:   "data/recipes.yaml",
	}
}

type Data struct {
	Catalog catalog.Catalog
	Foods   nutrition.Foods
	Norms   *nutrition.Norms
	Recipes []recipes.Recipe
}

func Load(ctx context.Context, p Paths) (Data, error) {
	cat, err := catalog.FileSource{Path: p.Catalog}.Load(ctx)
	if err != nil {
		return Data{}, err
	}
	foods, err := nutrition.LoadFoods(p.Nutrients)
	if err != nil {
		return Data{}, err
	}
	norms, err := nutrition.LoadNorms(p.Norms)
	if err != nil {
		return Data{}, err
	}
	book, err := recipes.Load(p.Recipes)
	if err != nil {
		return Data{}, err
	}
	return Data{Catalog: cat, Foods: foods, Norms: norms, Recipes: book}, nil
}

func (d Data) Planner(solver basket.Solver) (*basket.Planner, error) {
	return basket.NewPlanner(d.Catalog, d.Foods, d.Norms, d.Recipes, solver)
}
