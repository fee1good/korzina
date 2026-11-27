package labels

import "github.com/fee1good/korzina/internal/basket"

type Section struct {
	Name      string
	Purchases []basket.Purchase
}

var departments = []struct {
	name       string
	categories []string
}{
	{"Овощи и фрукты", []string{
		"potato", "cabbage", "carrot", "beet", "onion", "garlic", "cucumber",
		"tomato", "apple", "banana", "orange", "frozen_veg",
	}},
	{"Хлеб", []string{"bread_rye", "loaf"}},
	{"Молочное и яйца", []string{
		"milk", "kefir", "cottage_cheese", "sour_cream", "cheese", "butter", "eggs",
	}},
	{"Мясо и рыба", []string{
		"chicken_whole", "chicken_legs", "chicken_liver", "minced_meat",
		"pollock", "hake", "herring",
	}},
	{"Крупы и бакалея", []string{
		"buckwheat", "rice", "millet", "oat_flakes", "pearl_barley", "peas",
		"beans", "lentils", "pasta", "flour", "canned_fish", "saury",
		"green_peas", "corn", "tomato_paste",
	}},
	{"Масло, сахар, соль и прочее", []string{"sunflower_oil", "sugar", "salt", "tea"}},
}

var departmentOf = func() map[string]int {
	m := map[string]int{}
	for i, d := range departments {
		for _, cat := range d.categories {
			m[cat] = i
		}
	}
	return m
}()

func Sections(ps []basket.Purchase) []Section {
	other := len(departments) - 1
	groups := make([][]basket.Purchase, len(departments))
	for _, p := range ps {
		i, ok := departmentOf[p.Category]
		if !ok {
			i = other
		}
		groups[i] = append(groups[i], p)
	}
	var out []Section
	for i, g := range groups {
		if len(g) > 0 {
			out = append(out, Section{Name: departments[i].name, Purchases: g})
		}
	}
	return out
}
