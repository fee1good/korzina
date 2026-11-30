package web

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
)

var summaryRe = regexp.MustCompile(`<p class="compare-summary">(На те же [^<]+)</p>`)

func TestPlanComparesWithBaseline(t *testing.T) {
	ts := newTestServer(t, Config{})
	code, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d, want 200\n%s", code, body)
	}
	mustContain(t, body, `class="compare"`, "До и после", "Обычная корзина",
		"Наша корзина", "обычная корзина: ", "наша корзина: ", "белка в ",
		"Даже если потратить на обычную корзину все 3000\u00a0₽")
	m := summaryRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no summary phrase above the comparison")
	}
	if !strings.HasPrefix(m[1], "На те же 3000\u00a0₽: ") {
		t.Errorf("summary = %q, want it to start with the budget", m[1])
	}
	if n := strings.Count(body, `<li class="tile `); n != len(keyNutrients) {
		t.Errorf("key tiles = %d, want %d", n, len(keyNutrients))
	}
	rows := strings.Count(body, `class="pair base"`)
	if want := int(nutrition.NumNutrients) - len(keyNutrients); rows != want {
		t.Errorf("baseline bars = %d, want %d", rows, want)
	}
	if n := strings.Count(body, `class="pair ours `); n != rows {
		t.Errorf("our bars = %d, want %d", n, rows)
	}
}

func TestCompareInFragmentAndCached(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, true)
	mustContain(t, body, `class="compare"`, "На те же 3000\u00a0₽")
	get(t, ts, "/plan?budget=3000&remove=pea_soup&"+family, true)
	get(t, ts, "/plan?budget=3000&pin=pea_soup:7&"+family, true)
	if n := fake.baseCalls.Load(); n != 1 {
		t.Errorf("baseline calls = %d, want 1: dish actions must reuse it", n)
	}
	if n := fake.calls.Load(); n != 3 {
		t.Errorf("plan calls = %d, want 3", n)
	}
}

func TestCompareSkippedWhenBaselineFails(t *testing.T) {
	fake := &fakePlanner{
		baseline: func(context.Context, basket.Request) (basket.Result, error) {
			return basket.Result{}, errors.New("boom")
		},
	}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	mustContain(t, body, "Меню на неделю")
	if strings.Contains(body, `class="compare"`) || strings.Contains(body, "boom") {
		t.Error("failed baseline must hide the comparison block")
	}
}

func TestBaselineRequestDropsDishChoices(t *testing.T) {
	fake := &fakePlanner{}
	var got basket.Request
	fake.baseline = func(_ context.Context, req basket.Request) (basket.Result, error) {
		got = req
		return basket.Result{Budget: req.Budget}, nil
	}
	ts := newTestServer(t, Config{Planner: fake})
	get(t, ts, "/plan?budget=3000&no=fish&hcat=potato&hg=500&remove=pea_soup&"+family, true)
	if got.Budget != 3000 || len(got.Members) != 3 || len(got.Exclude) != 1 {
		t.Errorf("baseline request = %+v, want budget, members and exclusions", got)
	}
	if got.Removed != nil || got.Pinned != nil || got.AtHome != nil {
		t.Errorf("baseline request keeps dish choices or home stock: %+v", got)
	}
}

func cov(n nutrition.Nutrient, amount, norm float64) basket.Coverage {
	c := basket.Coverage{Nutrient: n, Amount: amount, Norm: norm, Target: 100}
	c.Percent = 100 * amount / norm
	return c
}

func TestCompareSummary(t *testing.T) {
	ours := basket.Result{Budget: 3000, Total: 2990, Coverage: []basket.Coverage{
		cov(nutrition.Kcal, 3900, 4000),
		cov(nutrition.Protein, 180, 100),
		cov(nutrition.VitC, 105, 100),
		cov(nutrition.VitA, 300, 100),
		cov(nutrition.Ca, 60, 100),
		cov(nutrition.Fe, 50, 100),
		cov(nutrition.Mg, 100, 100),
		cov(nutrition.Folate, 100, 100),
	}}
	base := basket.Result{Budget: 3000, Total: 576, Coverage: []basket.Coverage{
		cov(nutrition.Kcal, 3600, 4000),
		cov(nutrition.Protein, 100, 100),
		cov(nutrition.VitC, 0, 100),
		cov(nutrition.VitA, 0.1, 100),
		cov(nutrition.Ca, 10, 100),
		cov(nutrition.Fe, 45, 100),
		cov(nutrition.Mg, 150, 100),
		cov(nutrition.Folate, 100, 100),
	}}
	v := compareBaskets(ours, base)
	want := "На те же 3000\u00a0₽: белка в 1,8 раза больше, " +
		"витамина C и витамина A в обычной корзине почти нет."
	if v.Summary != want {
		t.Errorf("summary = %q\nwant      %q", v.Summary, want)
	}
	var key, rest []string
	for _, r := range v.Key {
		key = append(key, r.Name)
	}
	for _, r := range v.Rows {
		rest = append(rest, r.Name)
	}
	wantKey := []string{"Кальций", "Железо", "Витамин C", "Витамин A", "Белки"}
	if !slices.Equal(key, wantKey) {
		t.Errorf("key nutrients = %q, want %q", key, wantKey)
	}
	if !slices.Equal(rest, []string{"Фолаты", "Магний", "Энергия"}) {
		t.Errorf("other nutrients = %q, want folate first and energy last", rest)
	}
	if c := v.Key[2]; c.Base.Percent != "0" || c.Ours.Percent != "105" ||
		c.Ours.Level != levelOK || v.Key[0].Ours.Level != levelShort {
		t.Errorf("key rows = %+v", v.Key)
	}
	wantStretched := "Даже если потратить на обычную корзину все 3000\u00a0₽, " +
		"она даст только 0% нормы витамина C, 0% витамина A и 52% кальция."
	if v.Stretched != wantStretched {
		t.Errorf("stretched = %q\nwant        %q", v.Stretched, wantStretched)
	}
	if v.BaseTotal != "576\u00a0₽" || v.OurTotal != "2990\u00a0₽" {
		t.Errorf("totals = %q, %q", v.BaseTotal, v.OurTotal)
	}

	same := compareBaskets(base, base)
	if !strings.Contains(same.Summary, "заметной разницы") {
		t.Errorf("summary for equal baskets = %q", same.Summary)
	}
}

func TestTimes(t *testing.T) {
	tests := []struct {
		r    float64
		want string
	}{
		{1.84, "1,8 раза"},
		{2.01, "2 раза"},
		{4.96, "5 раз"},
		{9.97, "10 раз"},
		{21.2, "21 раз"},
		{26.7, "27 раз"},
		{3.0, "3 раза"},
	}
	for _, tt := range tests {
		if got := times(tt.r); got != tt.want {
			t.Errorf("times(%v) = %q, want %q", tt.r, got, tt.want)
		}
	}
}

func TestStretchedSkipsCoveredNutrients(t *testing.T) {
	base := basket.Result{Budget: 3000, Total: 1000, Coverage: []basket.Coverage{
		cov(nutrition.VitC, 40, 100),
		cov(nutrition.Ca, 30, 100),
		cov(nutrition.Fe, 29, 100),
	}}
	want := "Даже если потратить на обычную корзину все 3000\u00a0₽, " +
		"она даст только 87% нормы железа."
	if got := stretched(base); got != want {
		t.Errorf("stretched = %q\nwant        %q", got, want)
	}
	if got := stretched(basket.Result{Budget: 3000}); got != "" {
		t.Errorf("stretched for empty baseline = %q, want empty", got)
	}
	over := basket.Result{Budget: 3000, Total: 3500, Coverage: []basket.Coverage{
		cov(nutrition.VitC, 40, 100),
	}}
	want = "Даже если потратить на обычную корзину все 3000\u00a0₽, " +
		"она даст только 40% нормы витамина C."
	if got := stretched(over); got != want {
		t.Errorf("stretched over budget = %q\nwant                    %q", got, want)
	}
	full := basket.Result{Budget: 3000, Total: 3000, Coverage: []basket.Coverage{
		cov(nutrition.VitC, 95, 100),
	}}
	if got := stretched(full); got != "" {
		t.Errorf("stretched without shortfalls = %q, want empty", got)
	}
}

func TestLevelThresholds(t *testing.T) {
	tests := []struct {
		pct     float64
		level   string
		percent string
	}{
		{0, levelShort, "0"},
		{89.6, levelShort, "89"},
		{90, levelAlmost, "90"},
		{99.7, levelAlmost, "99"},
		{100, levelOK, "100"},
		{100.4, levelOK, "100"},
		{140.6, levelOK, "141"},
	}
	kcal := []struct {
		pct   float64
		level string
	}{
		{89.6, levelShort},
		{90, levelOK},
		{95, levelOK},
	}
	for _, tt := range kcal {
		c := basket.Coverage{Nutrient: nutrition.Kcal, Percent: tt.pct, Target: 90}
		if got := level(c); got != tt.level {
			t.Errorf("kcal level(%v) = %q, want %q", tt.pct, got, tt.level)
		}
	}
	for _, tt := range tests {
		c := basket.Coverage{Nutrient: nutrition.Ca, Percent: tt.pct, Target: 100}
		if got := level(c); got != tt.level {
			t.Errorf("level(%v) = %q, want %q", tt.pct, got, tt.level)
		}
		if got := percent(c); got != tt.percent {
			t.Errorf("percent(%v) = %q, want %q", tt.pct, got, tt.percent)
		}
	}
}
