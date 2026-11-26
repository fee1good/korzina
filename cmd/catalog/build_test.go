package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestBuildRejectsBadRows(t *testing.T) {
	const header = "category,title,price_min_rub,price_max_rub,pack_g_or_ml,pack_pcs,uuid\n"
	const rosstat = "code,name,rf_rub,msk_rub\n1,\"Крупа гречневая-ядрица, кг\",80,90\n" +
		"2,\"Яйца куриные, 10 шт\",100,110\n"
	tests := []struct {
		name, candidates, rosstat, msg string
	}{
		{"bad pack_pcs", header + "eggs,Яйца С1,90,100,,ten,e1\n", rosstat, "parse pack_pcs"},
		{"unknown category", header + "caviar,Икра,900,1000,100,,c1\n", rosstat,
			`unknown category "caviar"`},
		{"no rosstat price", header + "rice,Рис,60,70,900,,r1\n", rosstat,
			`no rosstat price for "Рис шлифованный"`},
		{"empty candidates", "", rosstat, "missing header"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, data string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(candidatesFile, tt.candidates)
			write(rosstatFile, tt.rosstat)
			_, _, err := build(dir)
			if err == nil || !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("err = %v, want it to contain %q", err, tt.msg)
			}
		})
	}
}

func TestBuildReportsMissingCategories(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		candidatesFile: "category,title,price_min_rub,price_max_rub,pack_g_or_ml,pack_pcs,uuid\n" +
			"buckwheat,Гречка,60,70,900,,b1\n",
		rosstatFile: "code,name,rf_rub,msk_rub\n1,\"Крупа гречневая-ядрица, кг\",80,90\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, missing, err := build(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "b1" {
		t.Errorf("items = %+v, want only b1", got.Items)
	}
	if slices.Contains(missing, "buckwheat") || !slices.Contains(missing, "rice") {
		t.Errorf("missing = %v, want rice but not buckwheat", missing)
	}
}
