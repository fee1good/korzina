package catalog

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"strings"
)

var ErrInvalidItem = errors.New("invalid catalog item")

type Meta struct {
	Store         string  `json:"store"`
	Source        string  `json:"source"`
	CapturedAt    string  `json:"captured_at"`
	PriceRule     string  `json:"price_rule"`
	RosstatPeriod string  `json:"rosstat_period"`
	CapFactor     float64 `json:"cap_factor"`
}

type Item struct {
	ID              string  `json:"id"`
	Category        string  `json:"category"`
	Name            string  `json:"name"`
	PackSize        float64 `json:"pack_size"`
	PackUnit        string  `json:"pack_unit"`
	Price           float64 `json:"price_rub"`
	PricePerUnit    float64 `json:"price_per_unit_rub"`
	PriceUnit       string  `json:"price_unit"`
	Capped          bool    `json:"capped"`
	StoreMaxPerUnit float64 `json:"price_5ka_max_per_unit_rub"`
	StoreMin        float64 `json:"price_5ka_min_rub"`
	StoreMax        float64 `json:"price_5ka_max_rub"`
	RosstatPerUnit  float64 `json:"rosstat_msk_per_unit_rub"`
	RosstatItem     string  `json:"rosstat_item"`
}

type Catalog struct {
	Meta  Meta   `json:"meta"`
	Items []Item `json:"items"`
}

func (c Catalog) Validate() error {
	var errs []error
	for i, it := range c.Items {
		if err := it.validate(); err != nil {
			errs = append(errs, fmt.Errorf("item %d (%q): %w", i, it.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (it Item) validate() error {
	var errs []error
	if strings.TrimSpace(it.ID) == "" {
		errs = append(errs, fmt.Errorf("%w: empty id", ErrInvalidItem))
	}
	if strings.TrimSpace(it.Category) == "" {
		errs = append(errs, fmt.Errorf("%w: empty category", ErrInvalidItem))
	}
	if !(it.Price > 0) {
		errs = append(errs, fmt.Errorf(
			"%w: price must be positive, got %v", ErrInvalidItem, it.Price))
	}
	if !(it.PackSize > 0) {
		errs = append(errs, fmt.Errorf(
			"%w: pack size must be positive, got %v", ErrInvalidItem, it.PackSize))
	}
	return errors.Join(errs...)
}

type Source interface {
	Load(ctx context.Context) (Catalog, error)
}

type FileSource struct {
	Path string
}

func (s FileSource) Load(ctx context.Context) (Catalog, error) {
	if err := ctx.Err(); err != nil {
		return Catalog{}, err
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return Catalog{}, fmt.Errorf("read catalog: %w", err)
	}
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return Catalog{}, fmt.Errorf("decode catalog %s: %w", s.Path, err)
	}
	if err := c.Validate(); err != nil {
		return Catalog{}, fmt.Errorf("validate catalog %s: %w", s.Path, err)
	}
	return c, nil
}
