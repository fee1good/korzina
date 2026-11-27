package labels

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/basket"
)

const (
	perKgSuffix = ", Цена за 1 кг"
	pieceUnit   = "шт"
)

const sizePattern = `(\d+(?:[.,]\d+)?(?:-\d+(?:[.,]\d+)?)?)\s?(кг|мл|г|л|шт)\.?`

var (
	tailSizeRe = regexp.MustCompile(`^(.*[^,\s])\s*,\s*` + sizePattern + `$`)
	bodySizeRe = regexp.MustCompile(`^(.*[^,\s])[,\s]+` + sizePattern + `$`)
)

type size struct {
	amount string
	unit   string
}

func (s size) String() string {
	out := strings.ReplaceAll(s.amount, ".", ",") + " " + s.unit
	if s.unit == pieceUnit {
		out += "."
	}
	return out
}

func (s size) oneKg() bool {
	return s.amount == "1" && s.unit == "кг"
}

func cutSize(re *regexp.Regexp, name string) (string, size, bool) {
	m := re.FindStringSubmatch(name)
	if m == nil {
		return name, size{}, false
	}
	return m[1], size{amount: m[2], unit: m[3]}, true
}

type product struct {
	name  string
	loose bool
}

func parseProduct(raw string) product {
	name, loose := strings.CutSuffix(strings.TrimSpace(raw), perKgSuffix)
	name, tail, hasTail := cutSize(tailSizeRe, name)
	name, body, hasBody := cutSize(bodySizeRe, name)
	if !hasBody && hasTail && tail.oneKg() {
		loose = true
	}
	sz, ok := body, hasBody
	if !ok {
		sz, ok = tail, hasTail
	}
	if !ok || loose || sz.unit == pieceUnit {
		return product{name: name, loose: loose}
	}
	return product{name: name + " " + sz.String(), loose: loose}
}

func ProductName(raw string) string {
	return parseProduct(raw).name
}

func Quantity(p basket.Purchase) string {
	if pieces(p) {
		return number(float64(p.Packs)*p.PackSize) + "\u00a0шт."
	}
	if unit, ok := looseUnit(p); ok {
		return number(float64(p.Packs)*p.PackSize/1000) + "\u00a0" + unit
	}
	return packs(p.Packs)
}

func Detail(p basket.Purchase) string {
	price := Rub(p.Price)
	if pieces(p) {
		return Quantity(p) + " (" + packs(p.Packs) + " × " + price + ")"
	}
	if unit, ok := looseUnit(p); ok {
		return Quantity(p) + " × " + price + "/" + unit
	}
	return packs(p.Packs) + " × " + price
}

var bulkUnits = map[string]string{"г": "кг", "мл": "л"}

func pieces(p basket.Purchase) bool {
	return p.PackUnit == pieceUnit && p.PackSize > 0
}

func looseUnit(p basket.Purchase) (string, bool) {
	unit, ok := bulkUnits[p.PackUnit]
	if !ok || p.PackSize != 1000 || !parseProduct(p.Name).loose {
		return "", false
	}
	return unit, true
}

func packs(n int) string {
	return strconv.Itoa(n) + "\u00a0уп."
}

func number(v float64) string {
	v = math.Round(v*100) / 100
	return strings.Replace(strconv.FormatFloat(v, 'f', -1, 64), ".", ",", 1)
}
