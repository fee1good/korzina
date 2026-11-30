package basket

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/nutrition"
)

func TestMergeBrands(t *testing.T) {
	t.Parallel()
	prod := func(id, cat string, grams, price float64) product {
		return product{
			item:  catalog.Item{ID: id, Category: cat, Price: price},
			grams: grams,
		}
	}
	prods := []product{
		prod("rye600", "bread_rye", 600, 50),
		prod("rye500", "bread_rye", 500, 45),
		prod("milk1l", "milk", 1000, 80),
		prod("milk900", "milk", 900, 70),
		prod("salt", "salt", 1000, 40),
	}
	tests := []struct {
		name   string
		packs  []int
		want   map[string]float64
		budget float64
		got    []int
	}{
		{
			name:   "cheaper single brand",
			packs:  []int{1, 1, 0, 0, 1},
			want:   map[string]float64{"bread_rye": 1000, "salt": 1000},
			budget: 1000,
			got:    []int{0, 2, 0, 0, 1},
		},
		{
			name:   "dearer within three percent of total",
			packs:  []int{1, 1, 0, 0, 5},
			want:   map[string]float64{"bread_rye": 1080, "salt": 5000},
			budget: 1000,
			got:    []int{2, 0, 0, 0, 5},
		},
		{
			name:   "extra over all merges capped at three percent",
			packs:  []int{1, 1, 1, 1, 0},
			want:   map[string]float64{"bread_rye": 1080, "milk": 1900},
			budget: 1000,
			got:    []int{2, 0, 1, 1, 0},
		},
		{
			name:   "merge does not fit the budget",
			packs:  []int{1, 1, 0, 0, 5},
			want:   map[string]float64{"bread_rye": 1080, "salt": 5000},
			budget: 298,
			got:    []int{1, 1, 0, 0, 5},
		},
		{
			name:   "single brand stays",
			packs:  []int{0, 3, 2, 0, 1},
			want:   map[string]float64{"bread_rye": 1200, "milk": 1500},
			budget: 1000,
			got:    []int{0, 3, 2, 0, 1},
		},
		{
			name:   "nothing needed after at-home",
			packs:  []int{1, 1, 0, 0, 0},
			want:   map[string]float64{"bread_rye": -200},
			budget: 1000,
			got:    []int{1, 1, 0, 0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			packs := slices.Clone(tt.packs)
			got := mergeBrands(prods, packs, tt.want, tt.budget)
			if !slices.Equal(got, tt.got) {
				t.Errorf("packs = %v, want %v", got, tt.got)
			}
			if !slices.Equal(packs, tt.packs) {
				t.Errorf("input packs changed to %v", packs)
			}
		})
	}
}

func TestMergeBrandsSwitchesToUnboughtBrand(t *testing.T) {
	t.Parallel()
	prods := []product{
		{item: catalog.Item{ID: "rye600", Category: "bread_rye", Price: 50}, grams: 600},
		{item: catalog.Item{ID: "rye500", Category: "bread_rye", Price: 45}, grams: 500},
		{item: catalog.Item{ID: "rye1000", Category: "bread_rye", Price: 70}, grams: 1000},
	}
	packs := []int{1, 1, 0}
	got := mergeBrands(prods, packs, map[string]float64{"bread_rye": 1000}, 1000)
	if want := []int{0, 0, 1}; !slices.Equal(got, want) {
		t.Errorf("packs = %v, want %v", got, want)
	}
}

func TestPlanOneBrandPerCategory(t *testing.T) {
	t.Parallel()
	five := append(family(),
		nutrition.Member{Sex: nutrition.Male, Age: 35},
		nutrition.Member{Sex: nutrition.Female, Age: 14},
	)
	tests := []struct {
		name    string
		members []nutrition.Member
		budget  float64
	}{
		{name: "3p_3000", members: family(), budget: 3000},
		{name: "5p_6000", members: five, budget: 6000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := loadUntimedPlanner(t)
			req := Request{Budget: tt.budget, Members: tt.members}
			res, err := p.Plan(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			assertTotal(t, res)
			assertIngredientsBought(t, p, res, nil)

			need := map[string]float64{}
			for _, d := range res.Dishes {
				for _, in := range recipeByID(t, d.ID).Ingredients {
					need[in.Category] += in.Grams * float64(d.Portions)
				}
			}
			spent := map[string]float64{}
			brands := map[string][]string{}
			for _, pc := range res.Purchases {
				spent[pc.Category] += pc.Cost
				brands[pc.Category] = append(brands[pc.Category], pc.Name)
			}
			for _, cat := range slices.Sorted(maps.Keys(brands)) {
				if len(brands[cat]) < 2 {
					continue
				}
				single := math.Inf(1)
				for _, pr := range p.products {
					if pr.item.Category == cat {
						k := math.Ceil(need[cat]/pr.grams - shortfallTol)
						single = min(single, k*pr.item.Price)
					}
				}
				extra := single - spent[cat]
				merged := res.Total + extra
				if merged <= res.Budget+moneyTol && extra <= brandShare*res.Total {
					t.Errorf("%s: %d brands %q, one brand costs %.2f more "+
						"and gives total %.2f within budget %.0f", cat,
						len(brands[cat]), brands[cat], extra, merged, res.Budget)
				}
			}
		})
	}
}
