package catalog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileSourceLoadsRepoCatalog(t *testing.T) {
	c, err := FileSource{Path: "../../data/catalog.json"}.Load(t.Context())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(c.Items) != 140 {
		t.Errorf("items = %d, want 140", len(c.Items))
	}
	if c.Meta.CapFactor != 1.3 {
		t.Errorf("cap factor = %v, want 1.3", c.Meta.CapFactor)
	}
	first := c.Items[0]
	want := Item{
		ID:              "515e631a-a079-5ae8-abb8-b787c3d204ab",
		Category:        "buckwheat",
		Name:            "Крупа Гречневая, 1 кг",
		PackSize:        1000,
		PackUnit:        "г",
		Price:           59.99,
		PricePerUnit:    59.99,
		PriceUnit:       "кг",
		StoreMaxPerUnit: 59.99,
		StoreMin:        39.99,
		StoreMax:        59.99,
		RosstatPerUnit:  119.09,
		RosstatItem:     "Крупа гречневая-ядрица, кг",
	}
	if first != want {
		t.Errorf("first item = %+v, want %+v", first, want)
	}
}

func TestFileSourceJoinsValidationErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	data := `{"meta": {}, "items": [
		{"id": "a", "category": "rice", "pack_size": 900, "price_rub": 80},
		{"id": "b", "category": "", "pack_size": 900, "price_rub": 80},
		{"id": "c", "category": "rice", "pack_size": 0, "price_rub": -1}
	]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := FileSource{Path: path}.Load(t.Context())
	if !errors.Is(err, ErrInvalidItem) {
		t.Fatalf("err = %v, want ErrInvalidItem", err)
	}
	msg := err.Error()
	for _, part := range []string{
		`item 1 ("b"): invalid catalog item: empty category`,
		`item 2 ("c"): invalid catalog item: price must be positive, got -1`,
		`invalid catalog item: pack size must be positive, got 0`,
	} {
		if !strings.Contains(msg, part) {
			t.Errorf("error %q does not contain %q", msg, part)
		}
	}
	if strings.Contains(msg, `item 0`) {
		t.Errorf("valid item reported: %q", msg)
	}
}

func TestValidateAcceptsValidCatalog(t *testing.T) {
	c := Catalog{Items: []Item{{ID: "a", Category: "rice", PackSize: 1, Price: 1}}}
	if err := c.Validate(); err != nil {
		t.Errorf("validate: %v", err)
	}
}

func TestFileSourceErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (FileSource{Path: "../../data/catalog.json"}).Load(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled ctx: err = %v, want context.Canceled", err)
	}

	missing := filepath.Join(t.TempDir(), "nope.json")
	if _, err := (FileSource{Path: missing}).Load(t.Context()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: err = %v, want os.ErrNotExist", err)
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"items": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (FileSource{Path: bad}).Load(t.Context()); err == nil {
		t.Error("malformed json: want error")
	}
}

var _ Source = FileSource{}
