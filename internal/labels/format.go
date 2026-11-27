package labels

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/basket"
)

func Percent(c basket.Coverage) string {
	p := math.Round(c.Percent)
	if c.Short() {
		p = math.Floor(c.Percent)
	}
	return strconv.FormatFloat(p, 'f', 0, 64)
}

func Amount(v float64) string {
	if math.Abs(v) < 10 {
		return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1)
	}
	return Group(int64(math.Round(v)))
}

func Rub(v float64) string {
	kop := int64(math.Round(v * 100))
	s := Group(kop / 100)
	if rest := kop % 100; rest != 0 {
		s += fmt.Sprintf(",%02d", abs(rest))
	}
	return s + "\u00a0₽"
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func Group(v int64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	digits := strconv.FormatInt(v, 10)
	if len(digits) <= 4 {
		return sign + digits
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString("\u00a0")
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}

func Grams(v float64) string {
	if v == math.Trunc(v) {
		return Group(int64(v))
	}
	return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1)
}

func Minutes(m int) string {
	return strconv.Itoa(m) + "\u00a0мин"
}

func Portions(n int) string {
	return strconv.Itoa(n) + "\u00a0" + Plural(n, "порция", "порции", "порций")
}

func Plural(n int, one, few, many string) string {
	n = n % 100
	switch {
	case n >= 11 && n <= 14:
		return many
	case n%10 == 1:
		return one
	case n%10 >= 2 && n%10 <= 4:
		return few
	default:
		return many
	}
}
