package web

import (
	"context"
	"errors"
	"net/http"
	"regexp"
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
	mustContain(t, body, `class="compare"`, "Обычная корзина", "Наша корзина",
		"обычная корзина: ", "наша корзина: ", "белка в ")
	m := summaryRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no summary phrase above the comparison")
	}
	if !strings.HasPrefix(m[1], "На те же 3000\u00a0₽: ") {
		t.Errorf("summary = %q, want it to start with the budget", m[1])
	}
	rows := strings.Count(body, `class="pair base"`)
	if rows != int(nutrition.NumNutrients) {
		t.Errorf("baseline bars = %d, want %d", rows, nutrition.NumNutrients)
	}
	if n := strings.Count(body, `class="pair ours`); n != rows {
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
	}}
	base := basket.Result{Budget: 3000, Total: 576, Coverage: []basket.Coverage{
		cov(nutrition.Kcal, 3600, 4000),
		cov(nutrition.Protein, 100, 100),
		cov(nutrition.VitC, 0, 100),
		cov(nutrition.VitA, 0.1, 100),
		cov(nutrition.Ca, 10, 100),
		cov(nutrition.Fe, 45, 100),
		cov(nutrition.Mg, 150, 100),
	}}
	v := compareBaskets(ours, base)
	want := "На те же 3000\u00a0₽: белка в 1,8 раза больше, " +
		"витамина C и витамина A в обычной корзине почти нет."
	if v.Summary != want {
		t.Errorf("summary = %q\nwant      %q", v.Summary, want)
	}
	if len(v.Rows) != 7 || v.Rows[2].Base.Percent != "0" || v.Rows[2].Ours.Percent != "105" {
		t.Errorf("rows = %+v", v.Rows)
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
