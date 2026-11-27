package labels

import (
	"testing"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

func TestFormatting(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{Rub(3000), "3000\u00a0₽"},
		{Rub(12345.5), "12\u00a0345,50\u00a0₽"},
		{Rub(49.99), "49,99\u00a0₽"},
		{Rub(-12.5), "-12,50\u00a0₽"},
		{Amount(39900), "39\u00a0900"},
		{Amount(2.25), "2,2"},
		{Group(1234567), "1\u00a0234\u00a0567"},
		{Grams(70), "70"},
		{Grams(1500), "1500"},
		{Grams(2.5), "2,5"},
		{Minutes(25), "25\u00a0мин"},
		{Cookware(recipes.Pan), "Готовить на сковороде"},
		{Cookware(recipes.None), "Без готовки"},
		{Portions(1), "1\u00a0порция"},
		{Portions(3), "3\u00a0порции"},
		{Portions(12), "12\u00a0порций"},
		{Portions(21), "21\u00a0порция"},
		{Plural(111, "год", "года", "лет"), "лет"},
		{Percent(basket.Coverage{Percent: 89.6, Target: 90}), "89"},
		{Percent(basket.Coverage{Percent: 99.6, Target: 90}), "100"},
		{NutrientOf(nutrition.Ca).Name, "Кальций"},
		{NutrientOf(nutrition.NumNutrients).Name, "nutrient(13)"},
		{Category("cottage_cheese"), "Творог"},
		{Category("unknown"), "unknown"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestTagsAreCopied(t *testing.T) {
	got := Tags()
	got[0].Name = "changed"
	if Tags()[0].Name == "changed" {
		t.Error("Tags returns the shared slice")
	}
}
