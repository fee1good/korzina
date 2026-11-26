package nutrition

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

var ErrInvalidFood = errors.New("invalid food row")

type Food struct {
	Category    string
	FDCIDs      []string
	Description string
	EdibleShare float64
	PieceG      float64
	Per100g     Vector
	Note        string
}

func (f Food) EdibleGrams(asBought float64) float64 {
	return asBought * f.EdibleShare
}

func (f Food) Nutrients(asBought float64) Vector {
	return f.Per100g.Scale(f.EdibleGrams(asBought) / 100)
}

type Foods map[string]Food

func LoadFoods(path string) (Foods, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read nutrients: %w", err)
	}
	foods, err := ParseFoods(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse nutrients %s: %w", path, err)
	}
	return foods, nil
}

func ParseFoods(r io.Reader) (Foods, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	col, err := columnIndex(header)
	if err != nil {
		return nil, err
	}
	foods := Foods{}
	var errs []error
	for line := 2; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		f, err := parseFood(rec, col)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", line, err))
			continue
		}
		if _, dup := foods[f.Category]; dup {
			errs = append(errs, fmt.Errorf(
				"line %d: %w: duplicate category %q",
				line, ErrInvalidFood, f.Category))
			continue
		}
		foods[f.Category] = f
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return foods, nil
}

type columns struct {
	category, fdcIDs, description, edibleShare, pieceG, note int
	nutrients                                                [NumNutrients]int
}

func columnIndex(header []string) (columns, error) {
	pos := make(map[string]int, len(header))
	for i, h := range header {
		pos[strings.TrimSpace(h)] = i
	}
	var errs []error
	find := func(name string) int {
		i, ok := pos[name]
		if !ok {
			errs = append(errs, fmt.Errorf("missing column %q", name))
			return -1
		}
		return i
	}
	col := columns{
		category:    find("category"),
		fdcIDs:      find("fdc_ids"),
		description: find("usda_description"),
		edibleShare: find("edible_share"),
		pieceG:      find("piece_g"),
		note:        find("note"),
	}
	for n := range NumNutrients {
		col.nutrients[n] = find(n.Key())
	}
	return col, errors.Join(errs...)
}

func parseFood(rec []string, col columns) (Food, error) {
	f := Food{
		Category:    strings.TrimSpace(rec[col.category]),
		FDCIDs:      strings.Fields(rec[col.fdcIDs]),
		Description: rec[col.description],
		Note:        rec[col.note],
	}
	var errs []error
	if f.Category == "" {
		errs = append(errs, fmt.Errorf("%w: empty category", ErrInvalidFood))
	}
	share, err := parseNumber(rec[col.edibleShare])
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("%w: edible_share: %w", ErrInvalidFood, err))
	case !(share > 0 && share <= 1):
		errs = append(errs, fmt.Errorf(
			"%w: edible_share must be in (0, 1], got %v", ErrInvalidFood, share))
	}
	f.EdibleShare = share
	if raw := strings.TrimSpace(rec[col.pieceG]); raw != "" {
		piece, err := parseNumber(raw)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%w: piece_g: %w", ErrInvalidFood, err))
		case !(piece > 0):
			errs = append(errs, fmt.Errorf(
				"%w: piece_g must be positive, got %v", ErrInvalidFood, piece))
		}
		f.PieceG = piece
	}
	for n := range NumNutrients {
		v, err := parseNumber(rec[col.nutrients[n]])
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%w: %s: %w", ErrInvalidFood, n, err))
		case !(v >= 0):
			errs = append(errs, fmt.Errorf(
				"%w: %s must be non-negative, got %v", ErrInvalidFood, n, v))
		}
		f.Per100g[n] = v
	}
	if err := errors.Join(errs...); err != nil {
		return Food{}, fmt.Errorf("category %q: %w", f.Category, err)
	}
	return f, nil
}

func parseNumber(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}
