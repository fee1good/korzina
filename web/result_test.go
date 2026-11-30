package web

import (
	"context"
	"math"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
)

const approxNote = "Это хороший вариант, но, возможно, не самый лучший."

var (
	warnRe   = regexp.MustCompile(`<p class="warn">Не хватает до нормы: ([^<]*)</p>`)
	almostRe = regexp.MustCompile(`<p class="almost-note">Почти норма: ([^<]*)</p>`)
)

func plannerWith(gap float64, coverage ...basket.Coverage) *fakePlanner {
	return &fakePlanner{
		plan: func(_ context.Context, req basket.Request) (basket.Result, error) {
			res := fakeResult(req)
			res.Optimal = gap == 0
			res.Gap = gap
			res.Coverage = coverage
			return res, nil
		},
	}
}

func pct(n nutrition.Nutrient, p float64) basket.Coverage {
	return cov(n, p, 100)
}

func TestResultBlockOrder(t *testing.T) {
	fake := plannerWith(0, pct(nutrition.Ca, 120))
	fake.baseline = func(_ context.Context, req basket.Request) (basket.Result, error) {
		return basket.Result{Budget: req.Budget, Total: 600,
			Coverage: []basket.Coverage{pct(nutrition.Ca, 10)}}, nil
	}
	ts := newTestServer(t, Config{Planner: fake})
	for _, fragment := range []bool{false, true} {
		code, body, _ := get(t, ts, "/plan?budget=3000&"+family, fragment)
		if code != http.StatusOK {
			t.Fatalf("GET /plan = %d, want 200", code)
		}
		order := []string{
			`id="summary"`, "Лист для печати", "Изменить семью",
			`id="compare-title"`, `class="compare-summary"`,
			`id="menu-title"`, `id="shop-title"`, `id="norms-title"`,
		}
		last := -1
		for _, mark := range order {
			i := strings.Index(body, mark)
			if i < 0 {
				t.Fatalf("fragment=%v: no %q in the result", fragment, mark)
			}
			if i < last {
				t.Errorf("fragment=%v: %q is out of order", fragment, mark)
			}
			last = i
		}
		menu := strings.Index(body, `id="menu-title"`)
		cols := strings.Index(body, `<div class="cols">`)
		if cols < 0 || cols > menu {
			t.Errorf("fragment=%v: menu and purchases are not wrapped in columns", fragment)
		}
		mustContain(t, body, `href="/?budget=3000&sex=f&age=30`)
	}
}

func TestResultShortfallThresholds(t *testing.T) {
	fake := plannerWith(0,
		pct(nutrition.Kcal, 101),
		pct(nutrition.VitC, 89.6),
		pct(nutrition.VitA, 90),
		pct(nutrition.Ca, 99.7),
		pct(nutrition.Fe, 100),
		pct(nutrition.Mg, 30),
	)
	ts := newTestServer(t, Config{Planner: fake})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)

	m := warnRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no shortfall message for nutrients below 90%")
	}
	if want := "витамин C 89%, магний 30%."; m[1] != want {
		t.Errorf("shortfalls = %q, want %q", m[1], want)
	}
	m = almostRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no almost-norm message for nutrients at 90-99%")
	}
	if want := "витамин A 90%, кальций 99%."; m[1] != want {
		t.Errorf("almost = %q, want %q", m[1], want)
	}
	for _, s := range []string{"железо", "энергия"} {
		if strings.Contains(m[1], s) || strings.Contains(warnRe.FindString(body), s) {
			t.Errorf("%s at 100%% must not be reported as missing", s)
		}
	}
	mustContain(t, body, `<li class="nutrient short">`, `<li class="nutrient almost">`,
		`<li class="nutrient ok">`)
}

func TestResultHidesMessagesWhenNormsMet(t *testing.T) {
	ts := newTestServer(t, Config{Planner: plannerWith(0,
		pct(nutrition.VitC, 100), pct(nutrition.Ca, 150))})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if strings.Contains(body, `class="warn"`) || strings.Contains(body, `class="almost-note"`) {
		t.Error("met norms must not produce shortfall messages")
	}
}

func TestResultGapNotice(t *testing.T) {
	tests := []struct {
		gap  float64
		want bool
	}{
		{0, false},
		{0.005, false},
		{0.02, false},
		{0.021, true},
		{0.3, true},
		{math.Inf(1), true},
	}
	for _, tt := range tests {
		ts := newTestServer(t, Config{Planner: plannerWith(tt.gap)})
		_, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
		if got := strings.Contains(body, approxNote); got != tt.want {
			t.Errorf("gap %v: notice shown = %v, want %v", tt.gap, got, tt.want)
		}
		if strings.Contains(body, "остановлен по времени") {
			t.Errorf("gap %v: old time-limit wording is still shown", tt.gap)
		}
	}
}
