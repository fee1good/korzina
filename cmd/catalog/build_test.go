package main

import (
	"path/filepath"
	"testing"

	"github.com/fee1good/korzina/internal/catalog"
)

func TestBuildMatchesCommittedCatalog(t *testing.T) {
	want, err := catalog.FileSource{Path: "../../data/catalog.json"}.Load(t.Context())
	if err != nil {
		t.Fatalf("load committed catalog: %v", err)
	}
	got, missing, err := build("../../data/raw")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(missing) > 0 {
		t.Errorf("categories without items: %v", missing)
	}
	if got.Meta != want.Meta {
		t.Errorf("meta = %+v, want %+v", got.Meta, want.Meta)
	}

	wantPrice := make(map[string]float64, len(want.Items))
	for _, it := range want.Items {
		wantPrice[it.ID] = it.Price
	}
	gotPrice := make(map[string]float64, len(got.Items))
	for _, it := range got.Items {
		gotPrice[it.ID] = it.Price
	}
	for id, p := range wantPrice {
		g, ok := gotPrice[id]
		switch {
		case !ok:
			t.Errorf("item %s missing from go build", id)
		case g != p:
			t.Errorf("item %s price = %v, want %v", id, g, p)
		}
	}
	for id := range gotPrice {
		if _, ok := wantPrice[id]; !ok {
			t.Errorf("unexpected item %s in go build", id)
		}
	}

	if len(got.Items) != len(want.Items) {
		t.Fatalf("items = %d, want %d", len(got.Items), len(want.Items))
	}
	for i := range want.Items {
		if got.Items[i] != want.Items[i] {
			t.Errorf("item %d = %+v, want %+v", i, got.Items[i], want.Items[i])
		}
	}
}

func TestRunWritesLoadableCatalog(t *testing.T) {
	out := filepath.Join(t.TempDir(), "catalog.json")
	if err := run("../../data/raw", out); err != nil {
		t.Fatalf("run: %v", err)
	}
	c, err := catalog.FileSource{Path: out}.Load(t.Context())
	if err != nil {
		t.Fatalf("load written catalog: %v", err)
	}
	if len(c.Items) != 140 {
		t.Errorf("items = %d, want 140", len(c.Items))
	}
}

func TestRound(t *testing.T) {
	cases := []struct {
		x      float64
		digits int
		want   float64
	}{
		{0.125, 2, 0.12},
		{0.375, 2, 0.38},
		{2.675, 2, 2.67},
		{77.7666, 2, 77.77},
		{999.95, 1, 1000},
	}
	for _, c := range cases {
		if got := round(c.x, c.digits); got != c.want {
			t.Errorf("round(%v, %d) = %v, want %v", c.x, c.digits, got, c.want)
		}
	}
}

func TestNormName(t *testing.T) {
	cases := map[string]string{
		"Картофель, 1 кг":           "картофель",
		"Морковь, цена за 1 кг":     "морковь",
		"Лук репчатый, 1 кг":        "лук репчатый",
		"Гречка ядрица 900г, 900 г": "гречка ядрица 900г, 900 г",
	}
	for in, want := range cases {
		if got := normName(in); got != want {
			t.Errorf("normName(%q) = %q, want %q", in, got, want)
		}
	}
}
