package web

import (
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

type nutrientLabel struct {
	name string
	unit string
	gen  string
}

var nutrientLabels = [nutrition.NumNutrients]nutrientLabel{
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

type tagLabel struct {
	tag  recipes.Tag
	name string
}

var tagLabels = []tagLabel{
	{recipes.Fish, "рыба"},
	{recipes.Meat, "мясо и птица"},
	{recipes.Dairy, "молочное"},
	{recipes.Eggs, "яйца"},
}

type activityLabel struct {
	group int
	name  string
}

var activityLabels = []activityLabel{
	{1, "очень низкая: сидячая работа"},
	{2, "низкая: лёгкий труд"},
	{3, "средняя: работа на ногах"},
	{4, "высокая: тяжёлый физический труд"},
}

var categoryNames = map[string]string{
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

func categoryName(cat string) string {
	if name, ok := categoryNames[cat]; ok {
		return name
	}
	return cat
}
