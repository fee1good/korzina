package dataset

import (
	"testing"
)

func testPaths() Paths {
	return Paths{
		Catalog:   "../../data/catalog.json",
		Nutrients: "../../data/nutrients.csv",
		Norms:     "../../data/norms.yaml",
		Recipes:   "../../data/recipes.yaml",
	}
}

func TestLoad(t *testing.T) {
	data, err := Load(t.Context(), testPaths())
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Catalog.Items) == 0 || len(data.Foods) == 0 ||
		data.Norms == nil || len(data.Recipes) == 0 {
		t.Fatalf("incomplete data: %d items, %d foods, norms %v, %d recipes",
			len(data.Catalog.Items), len(data.Foods), data.Norms != nil, len(data.Recipes))
	}
	if _, err := data.Planner(nil); err != nil {
		t.Fatalf("Planner: %v", err)
	}
}

func TestLoadReportsMissingFile(t *testing.T) {
	for name, edit := range map[string]func(*Paths){
		"catalog":   func(p *Paths) { p.Catalog = "missing.json" },
		"nutrients": func(p *Paths) { p.Nutrients = "missing.csv" },
		"norms":     func(p *Paths) { p.Norms = "missing.yaml" },
		"recipes":   func(p *Paths) { p.Recipes = "missing.yaml" },
	} {
		t.Run(name, func(t *testing.T) {
			p := testPaths()
			edit(&p)
			if _, err := Load(t.Context(), p); err == nil {
				t.Error("Load = nil error, want error")
			}
		})
	}
}
