package main

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/catalog"
)

const (
	capFactor     = 1.3
	perCategory   = 3
	capturedAt    = "2026-11-26"
	rosstatPeriod = "2026-10"

	candidatesFile = "5ka_basket_candidates.csv"
	rosstatFile    = "rosstat_10-2026_rf_msk.csv"
)

type rosstatRef struct {
	category string
	prefix   string
}

var rosstatRefs = []rosstatRef{
	{"buckwheat", "Крупа гречневая-ядрица"},
	{"rice", "Рис шлифованный"},
	{"millet", "Пшено"},
	{"oat_flakes", "Овсяные хлопья"},
	{"pearl_barley", "Крупы овсяная и перловая"},
	{"peas", "Горох и фасоль"},
	{"beans", "Горох и фасоль"},
	{"lentils", "Горох и фасоль"},
	{"pasta", "Макаронные изделия из пшеничной муки высшего сорта"},
	{"flour", "Мука пшеничная"},
	{"eggs", "Яйца куриные"},
	{"chicken_whole", "Куры охлажденные и мороженые"},
	{"chicken_legs", "Окорочка куриные"},
	{"chicken_liver", "Печень птицы"},
	{"minced_meat", "Фарш мясной"},
	{"pollock", "Рыба мороженая разделанная (кроме лососевых пород)"},
	{"hake", "Рыба мороженая разделанная (кроме лососевых пород)"},
	{"herring", "Сельдь соленая"},
	{"canned_fish", "Консервы рыбные натуральные и с добавлением масла"},
	{"saury", "Консервы рыбные натуральные и с добавлением масла"},
	{"milk", "Молоко питьевое цельное пастеризованное 2,5-3,2% жирности"},
	{"kefir", "Кефир"},
	{"cottage_cheese", "Творог"},
	{"sour_cream", "Сметана"},
	{"cheese", "Сыры твердые"},
	{"butter", "Масло сливочное"},
	{"sunflower_oil", "Масло подсолнечное"},
	{"potato", "Картофель"},
	{"cabbage", "Капуста белокочанная свежая"},
	{"carrot", "Морковь"},
	{"beet", "Свёкла столовая"},
	{"onion", "Лук репчатый"},
	{"garlic", "Чеснок"},
	{"cucumber", "Огурцы свежие"},
	{"tomato", "Помидоры свежие"},
	{"apple", "Яблоки"},
	{"banana", "Бананы"},
	{"orange", "Апельсины"},
	{"frozen_veg", "Овощи замороженные"},
	{"green_peas", "Горошек зеленый консервированный"},
	{"corn", "Овощи натуральные консервированные"},
	{"tomato_paste", "Консервы томатные"},
	{"bread_rye", "Хлеб из ржаной муки"},
	{"loaf", "Хлеб и булочные изделия из пшеничной муки"},
	{"sugar", "Сахар-песок"},
	{"salt", "Соль поваренная пищевая"},
	{"tea", "Чай черный байховый, кг"},
}

var liquids = map[string]bool{"milk": true, "kefir": true, "sunflower_oil": true}

var junk = regexp.MustCompile(
	`(?i)посудомоеч|finish|тёрт|терт|измельч|жгуч|протёрт|протерт|` +
		`резан|соломк|с чесноком|с зеленью|приправ|айдахо|бэби|черри|` +
		`корнишон|хрустик|черника|клубник|ваниль|шоколад|с травами|рататуй|` +
		`по-деревенски|малосол|замороженн.*фасол|фасол.*замороженн`,
)

var nameTail = regexp.MustCompile(
	`(?i),?[\s\p{Z}]*(цена за 1 кг|1 кг)[\s\p{Z}]*$`,
)

func normName(title string) string {
	return strings.ToLower(strings.TrimSpace(nameTail.ReplaceAllString(title, "")))
}

func parseNum(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil
}

func round(x float64, digits int) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	return v
}

type rosstatPrice struct {
	name string
	msk  float64
	rf   float64
}

type rosstatTable []rosstatPrice

func (t rosstatTable) lookup(prefix string) (float64, string, error) {
	for _, p := range t {
		if strings.HasPrefix(p.name, prefix) {
			return cmp.Or(p.msk, p.rf), p.name, nil
		}
	}
	return 0, "", fmt.Errorf("no rosstat price for %q", prefix)
}

func readCSV(path string) ([]map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("parse %s: missing header", path)
	}
	header := records[0]
	rows := make([]map[string]string, 0, len(records)-1)
	for _, rec := range records[1:] {
		row := make(map[string]string, len(header))
		for i, h := range header {
			row[h] = rec[i]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func loadRosstat(path string) (rosstatTable, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	var t rosstatTable
	index := make(map[string]int, len(rows))
	for _, r := range rows {
		msk, _ := parseNum(r["msk_rub"])
		rf, _ := parseNum(r["rf_rub"])
		p := rosstatPrice{name: r["name"], msk: msk, rf: rf}
		if i, ok := index[p.name]; ok {
			t[i] = p
			continue
		}
		index[p.name] = len(t)
		t = append(t, p)
	}
	return t, nil
}

func unitSize(row map[string]string, category string) (float64, string, error) {
	if category == "eggs" {
		pcs := 10
		if s := row["pack_pcs"]; s != "" {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return 0, "", fmt.Errorf("parse pack_pcs %q: %w", s, err)
			}
			pcs = n
		}
		return float64(pcs) / 10, "10 шт", nil
	}
	g, ok := parseNum(row["pack_g_or_ml"])
	if !ok {
		return 0, "", nil
	}
	if liquids[category] {
		return g / 1000, "л", nil
	}
	return g / 1000, "кг", nil
}

func packUnit(category string) string {
	switch {
	case category == "eggs":
		return "шт"
	case liquids[category]:
		return "мл"
	default:
		return "г"
	}
}

func build(rawDir string) (catalog.Catalog, []string, error) {
	ros, err := loadRosstat(filepath.Join(rawDir, rosstatFile))
	if err != nil {
		return catalog.Catalog{}, nil, err
	}
	rows, err := readCSV(filepath.Join(rawDir, candidatesFile))
	if err != nil {
		return catalog.Catalog{}, nil, err
	}

	prefixes := make(map[string]string, len(rosstatRefs))
	for _, ref := range rosstatRefs {
		prefixes[ref.category] = ref.prefix
	}

	type key struct{ category, name string }
	seen := make(map[key]bool)
	byCat := make(map[string][]catalog.Item)
	for i, r := range rows {
		cat := r["category"]
		k := key{cat, normName(r["title"])}
		if seen[k] || junk.MatchString(r["title"]) {
			continue
		}
		size, unit, err := unitSize(r, cat)
		if err != nil {
			return catalog.Catalog{}, nil, fmt.Errorf("row %d: %w", i+2, err)
		}
		hi, hiOK := parseNum(r["price_max_rub"])
		lo, _ := parseNum(r["price_min_rub"])
		if size == 0 || !hiOK {
			continue
		}
		prefix, known := prefixes[cat]
		if !known {
			return catalog.Catalog{}, nil, fmt.Errorf(
				"row %d: unknown category %q", i+2, cat)
		}
		ref, refName, err := ros.lookup(prefix)
		if err != nil {
			return catalog.Catalog{}, nil, err
		}
		perUnitHi := hi / size
		perUnit := perUnitHi
		if ref != 0 {
			perUnit = min(perUnitHi, ref*capFactor)
		}
		scale := 1000.0
		if cat == "eggs" {
			scale = 10
		}
		seen[k] = true
		byCat[cat] = append(byCat[cat], catalog.Item{
			ID:              r["uuid"],
			Category:        cat,
			Name:            r["title"],
			PackSize:        round(size*scale, 1),
			PackUnit:        packUnit(cat),
			Price:           round(perUnit*size, 2),
			PricePerUnit:    round(perUnit, 2),
			PriceUnit:       unit,
			Capped:          perUnit < perUnitHi,
			StoreMaxPerUnit: round(perUnitHi, 2),
			StoreMin:        lo,
			StoreMax:        hi,
			RosstatPerUnit:  ref,
			RosstatItem:     refName,
		})
	}

	var items []catalog.Item
	var missing []string
	for _, ref := range rosstatRefs {
		cands := byCat[ref.category]
		if len(cands) == 0 {
			missing = append(missing, ref.category)
		}
		slices.SortStableFunc(cands, func(a, b catalog.Item) int {
			return cmp.Or(
				cmp.Compare(a.StoreMaxPerUnit, b.StoreMaxPerUnit),
				cmp.Compare(b.PackSize, a.PackSize),
			)
		})
		items = append(items, cands[:min(len(cands), perCategory)]...)
	}

	return catalog.Catalog{
		Meta: catalog.Meta{
			Store:      "Пятёрочка, Москва",
			Source:     "edadeal.ru (зеркало каталога 5ka.ru)",
			CapturedAt: capturedAt,
			PriceRule: fmt.Sprintf(
				"верхняя цена по магазинам Москвы, но не выше "+
					"средней цены Росстата по Москве × %v", capFactor),
			RosstatPeriod: rosstatPeriod,
			CapFactor:     capFactor,
		},
		Items: items,
	}, missing, nil
}
