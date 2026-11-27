package labels

import (
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

type Nutrient struct {
	Name string
	Unit string
	Gen  string
}

var nutrients = [nutrition.NumNutrients]Nutrient{
	nutrition.Kcal:    {"Энергия", "ккал", "энергии"},
	nutrition.Protein: {"Белки", "г", "белка"},
	nutrition.Fat:     {"Жиры", "г", "жиров"},
	nutrition.Carbs:   {"Углеводы", "г", "углеводов"},
	nutrition.Fiber:   {"Пищевые волокна", "г", "пищевых волокон"},
	nutrition.VitC:    {"Витамин C", "мг", "витамина C"},
	nutrition.VitA:    {"Витамин A", "мкг", "витамина A"},
	nutrition.B1:      {"Витамин B1", "мг", "витамина B1"},
	nutrition.B2:      {"Витамин B2", "мг", "витамина B2"},
	nutrition.Folate:  {"Фолаты", "мкг", "фолатов"},
	nutrition.Ca:      {"Кальций", "мг", "кальция"},
	nutrition.Fe:      {"Железо", "мг", "железа"},
	nutrition.Mg:      {"Магний", "мг", "магния"},
}

func NutrientOf(n nutrition.Nutrient) Nutrient {
	if n < 0 || n >= nutrition.NumNutrients {
		return Nutrient{Name: n.Key(), Gen: n.Key()}
	}
	return nutrients[n]
}

type Tag struct {
	Tag  recipes.Tag
	Name string
}

var tags = []Tag{
	{recipes.Fish, "рыба"},
	{recipes.Meat, "мясо и птица"},
	{recipes.Dairy, "молочное"},
	{recipes.Eggs, "яйца"},
}

func Tags() []Tag {
	return append([]Tag(nil), tags...)
}

var cookware = map[recipes.Cookware]string{
	recipes.Pot:  "Готовить в кастрюле",
	recipes.Pan:  "Готовить на сковороде",
	recipes.None: "Без готовки",
}

func Cookware(c recipes.Cookware) string {
	return cookware[c]
}

var categories = map[string]string{
	"buckwheat":      "Гречка",
	"rice":           "Рис",
	"millet":         "Пшено",
	"oat_flakes":     "Овсяные хлопья",
	"pearl_barley":   "Перловка",
	"peas":           "Горох",
	"beans":          "Фасоль",
	"lentils":        "Чечевица",
	"pasta":          "Макароны",
	"flour":          "Мука",
	"eggs":           "Яйца",
	"chicken_whole":  "Курица целая",
	"chicken_legs":   "Куриные окорочка",
	"chicken_liver":  "Куриная печень",
	"minced_meat":    "Фарш",
	"pollock":        "Минтай",
	"hake":           "Хек",
	"herring":        "Сельдь",
	"canned_fish":    "Рыбные консервы",
	"saury":          "Сайра",
	"milk":           "Молоко",
	"kefir":          "Кефир",
	"cottage_cheese": "Творог",
	"sour_cream":     "Сметана",
	"cheese":         "Сыр",
	"butter":         "Сливочное масло",
	"sunflower_oil":  "Подсолнечное масло",
	"potato":         "Картофель",
	"cabbage":        "Капуста",
	"carrot":         "Морковь",
	"beet":           "Свёкла",
	"onion":          "Лук",
	"garlic":         "Чеснок",
	"cucumber":       "Огурцы",
	"tomato":         "Помидоры",
	"apple":          "Яблоки",
	"banana":         "Бананы",
	"orange":         "Апельсины",
	"frozen_veg":     "Замороженные овощи",
	"green_peas":     "Зелёный горошек",
	"corn":           "Кукуруза консервированная",
	"tomato_paste":   "Томатная паста",
	"bread_rye":      "Ржаной хлеб",
	"loaf":           "Батон",
	"sugar":          "Сахар",
	"salt":           "Соль",
	"tea":            "Чай",
}

func Category(cat string) string {
	if name, ok := categories[cat]; ok {
		return name
	}
	return cat
}

func HasCategory(cat string) bool {
	_, ok := categories[cat]
	return ok
}
