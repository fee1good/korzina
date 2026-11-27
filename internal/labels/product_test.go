package labels

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/catalog"
)

func TestProductName(t *testing.T) {
	tests := []struct {
		raw, want string
	}{
		{"Рис круглый, Цена за 1 кг", "Рис круглый"},
		{"Крупа Гречневая, 1 кг", "Крупа Гречневая"},
		{"Гречка ядрица 900г, 900 г", "Гречка ядрица 900 г"},
		{"Горох Мистраль Экстра элитный шлифованный, 900г, 900 г",
			"Горох Мистраль Экстра элитный шлифованный 900 г"},
		{"Хлопья овсяные Экстра Геркулес 1кг, 1 кг", "Хлопья овсяные Экстра Геркулес 1 кг"},
		{"Перловка Makfa, 800г", "Перловка Makfa 800 г"},
		{"Сайра Fish House тихоокеанская натуральная 240г",
			"Сайра Fish House тихоокеанская натуральная 240 г"},
		{"Сайра натуральная 230-250г, 250 г", "Сайра натуральная 230-250 г"},
		{"Яйцо куриное Экоптица Липецкое С2 10шт., 10 шт", "Яйцо куриное Экоптица Липецкое С2"},
		{"Яблоки Жигулевские, 1кг, Цена за 1 кг", "Яблоки Жигулевские"},
		{"Сахар белый свекловичный кристаллический 3кг, Цена за 1 кг",
			"Сахар белый свекловичный кристаллический"},
		{"Масло подсолнечное Корона Изобилия рафинированное дезодорированное, 1.7л, 1.7 л",
			"Масло подсолнечное Корона Изобилия рафинированное дезодорированное 1,7 л"},
		{"Кукуруза Кормилица сахарная 425мл, 340 г", "Кукуруза Кормилица сахарная 425 мл"},
		{"Горошек зелёный, из мозговых сортов, Кубаночка, 370 г",
			"Горошек зелёный, из мозговых сортов, Кубаночка 370 г"},
		{"Сыр Углече Поле Угличский 45% БЗМЖ, 200г", "Сыр Углече Поле Угличский 45% БЗМЖ 200 г"},
		{"Морковь мытая упаковка 1кг, 1 кг", "Морковь мытая упаковка 1 кг"},
		{"Горох колотый", "Горох колотый"},
	}
	for _, tt := range tests {
		if got := ProductName(tt.raw); got != tt.want {
			t.Errorf("ProductName(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

var (
	sizeTokenRe = regexp.MustCompile(`\d\s?(кг|мл|г|л|шт)\b`)
	glueRe      = regexp.MustCompile(`\d(кг|мл|г|л|шт)`)
)

func TestProductNameOnCatalog(t *testing.T) {
	c, err := catalog.FileSource{Path: "../../data/catalog.json"}.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range c.Items {
		got := ProductName(it.Name)
		if strings.Contains(got, "Цена за") || strings.HasSuffix(got, ",") {
			t.Errorf("ProductName(%q) = %q keeps the price tail", it.Name, got)
		}
		if n := len(sizeTokenRe.FindAllString(got, -1)); n > 1 {
			t.Errorf("ProductName(%q) = %q has %d sizes", it.Name, got, n)
		}
		if glueRe.MatchString(got) {
			t.Errorf("ProductName(%q) = %q glues number and unit", it.Name, got)
		}
		if !HasCategory(it.Category) {
			t.Errorf("category %q has no label", it.Category)
		}
	}
}

func TestQuantity(t *testing.T) {
	tests := []struct {
		p            basket.Purchase
		qty, detail string
	}{
		{basket.Purchase{Name: "Морковь, Цена за 1 кг", Packs: 2,
			PackSize: 1000, PackUnit: "г", Price: 39.9},
			"2 кг", "2 кг × 39,90 ₽/кг"},
		{basket.Purchase{Name: "Картофель отборный, 1 кг", Packs: 1,
			PackSize: 1000, PackUnit: "г", Price: 50},
			"1 кг", "1 кг × 50 ₽/кг"},
		{basket.Purchase{Name: "Гречка ядрица 900г, 900 г", Packs: 2,
			PackSize: 900, PackUnit: "г", Price: 59.9},
			"2 уп.", "2 уп. × 59,90 ₽"},
		{basket.Purchase{Name: "Картофель Global Village мытый 1.5кг, 1.5 кг", Packs: 1,
			PackSize: 1500, PackUnit: "г", Price: 99},
			"1 уп.", "1 уп. × 99 ₽"},
		{basket.Purchase{Name: "Яйцо куриное С2 10шт., 10 шт", Packs: 1,
			PackSize: 10, PackUnit: "шт", Price: 105},
			"10 шт.", "10 шт. (1 уп. × 105 ₽)"},
		{basket.Purchase{Name: "Яйца куриные Выручай С1 20шт., 20 шт", Packs: 2,
			PackSize: 20, PackUnit: "шт", Price: 190},
			"40 шт.", "40 шт. (2 уп. × 190 ₽)"},
		{basket.Purchase{Name: "Горох колотый", Packs: 3, Price: 10},
			"3 уп.", "3 уп. × 10 ₽"},
	}
	for _, tt := range tests {
		if got := Quantity(tt.p); got != tt.qty {
			t.Errorf("Quantity(%q) = %q, want %q", tt.p.Name, got, tt.qty)
		}
		if got := Detail(tt.p); got != tt.detail {
			t.Errorf("Detail(%q) = %q, want %q", tt.p.Name, got, tt.detail)
		}
	}
	if got := number(1.5); got != "1,5" {
		t.Errorf("number(1.5) = %q, want 1,5", got)
	}
}

func TestSections(t *testing.T) {
	ps := []basket.Purchase{
		{ItemID: "1", Category: "buckwheat"},
		{ItemID: "2", Category: "salt"},
		{ItemID: "3", Category: "potato"},
		{ItemID: "4", Category: "eggs"},
		{ItemID: "5", Category: "milk"},
		{ItemID: "6", Category: "unknown"},
		{ItemID: "7", Category: "loaf"},
		{ItemID: "8", Category: "hake"},
	}
	got := Sections(ps)
	var names, ids []string
	for _, s := range got {
		names = append(names, s.Name)
		for _, p := range s.Purchases {
			ids = append(ids, p.ItemID)
		}
	}
	wantNames := []string{
		"Овощи и фрукты", "Хлеб", "Молочное и яйца", "Мясо и рыба",
		"Крупы и бакалея", "Масло, сахар, соль и прочее",
	}
	if !slices.Equal(names, wantNames) {
		t.Errorf("sections = %q, want %q", names, wantNames)
	}
	if want := []string{"3", "7", "4", "5", "8", "1", "2", "6"}; !slices.Equal(ids, want) {
		t.Errorf("order = %q, want %q", ids, want)
	}
	if Sections(nil) != nil {
		t.Error("Sections(nil) must be empty")
	}
}

func TestEveryCategoryHasDepartment(t *testing.T) {
	for _, cat := range slices.Sorted(maps.Keys(categories)) {
		if _, ok := departmentOf[cat]; !ok {
			t.Errorf("category %q has no department", cat)
		}
	}
}
