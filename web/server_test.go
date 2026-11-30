package web

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/internal/labels"
)

const family = "sex=f&age=30&act=1&sex=m&age=9&act=1&sex=f&age=5&act=1"

var testData = sync.OnceValues(func() (dataset.Data, error) {
	return dataset.Load(context.Background(), dataset.Paths{
		Catalog:   "../data/catalog.json",
		Nutrients: "../data/nutrients.csv",
		Norms:     "../data/norms.yaml",
		Recipes:   "../data/recipes.yaml",
	})
})

func loadData(t *testing.T) dataset.Data {
	t.Helper()
	data, err := testData()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func newTestServer(t *testing.T, cfg Config) *httptest.Server {
	t.Helper()
	cfg.Data = loadData(t)
	if cfg.Planner == nil {
		p, err := cfg.Data.Planner()
		if err != nil {
			t.Fatal(err)
		}
		cfg.Planner = p
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func get(t *testing.T, ts *httptest.Server, path string, fragment bool) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if fragment {
		req.Header.Set("HX-Request", "true")
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, html.UnescapeString(string(body)), resp.Header
}

func mustContain(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Errorf("response does not contain %q", p)
		}
	}
}

type fakePlanner struct {
	calls     atomic.Int32
	baseCalls atomic.Int32
	mu        sync.Mutex
	last      basket.Request
	plan      func(ctx context.Context, req basket.Request) (basket.Result, error)
	baseline  func(ctx context.Context, req basket.Request) (basket.Result, error)
}

func (f *fakePlanner) Plan(ctx context.Context, req basket.Request) (basket.Result, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.last = req
	f.mu.Unlock()
	if f.plan != nil {
		return f.plan(ctx, req)
	}
	return fakeResult(req), nil
}

func (f *fakePlanner) Baseline(ctx context.Context, req basket.Request) (basket.Result, error) {
	f.baseCalls.Add(1)
	if f.baseline != nil {
		return f.baseline(ctx, req)
	}
	return basket.Result{Budget: req.Budget, Optimal: true, Total: 500}, nil
}

func (f *fakePlanner) lastRequest() basket.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

func fakeResult(req basket.Request) basket.Result {
	return basket.Result{
		Budget:  req.Budget,
		Optimal: true,
		Total:   req.Budget - 10,
		Dishes: []basket.Dish{
			{ID: "pea_soup", Name: "Гороховый суп", Portions: 7},
			{ID: "buckwheat_milk", Name: "Гречка с молоком", Portions: 5},
		},
		Purchases: []basket.Purchase{
			{ItemID: "e", Name: "Яйцо куриное Галичское С1 10шт., 10 шт",
				Category: "eggs", Packs: 2, PackSize: 10, PackUnit: "шт",
				Price: 106.99, Cost: 213.98},
			{ItemID: "x", Name: "Горох колотый 900г, 900 г", Category: "peas",
				Packs: 2, PackSize: 900, PackUnit: "г", Price: 59.9, Cost: 119.8},
			{ItemID: "p", Name: "Картофель отборный, 1 кг", Category: "potato",
				Packs: 3, PackSize: 1000, PackUnit: "г", Price: 72.64, Cost: 217.92},
		},
	}
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/healthz", false)
	if code != http.StatusOK || strings.TrimSpace(body) != "ok" {
		t.Fatalf("GET /healthz = %d %q, want 200 ok", code, body)
	}
}

func TestIndexServesForm(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, h := get(t, ts, "/", false)
	if code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", code)
	}
	if ct := h.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	mustContain(t, body,
		`action="/plan"`, `name="budget"`, `name="sex"`, `name="age"`,
		`name="act"`, `name="no" value="fish"`, `name="no" value="eggs"`,
		`name="hcat"`, `name="hg"`, "Гречка", "Собрать корзину",
		"Добавить человека", "/static/htmx.min.js")
	if strings.Contains(body, `id="result"`) {
		t.Error("empty form must not show a result")
	}
}

func TestIndexAddsAndDeletesRows(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	_, body, _ := get(t, ts, "/?budget=2000&sex=f&age=30&act=2&add=1", false)
	if n := strings.Count(body, `name="age"`); n != 2 {
		t.Errorf("after add: %d member rows, want 2", n)
	}
	mustContain(t, body, `value="2000"`, `value="30"`, `value="2" selected`)

	_, body, _ = get(t, ts, "/?"+family+"&del=1", false)
	if n := strings.Count(body, `name="age"`); n != 2 {
		t.Errorf("after delete: %d member rows, want 2", n)
	}
	if strings.Contains(body, `value="9"`) {
		t.Error("deleted member is still in the form")
	}

	_, body, _ = get(t, ts, "/?hcat=potato&hg=500&addhome=1", false)
	if n := strings.Count(body, `name="hg"`); n != 2 {
		t.Errorf("after addhome: %d home rows, want 2", n)
	}
	mustContain(t, body, `value="potato" selected`)
}

var totalRe = regexp.MustCompile(`Итого ([\d\x{a0},]+)\x{a0}₽ из ([\d\x{a0},]+)\x{a0}₽`)

func rubles(t *testing.T, s string) float64 {
	t.Helper()
	s = strings.NewReplacer(" ", "", " ", "", ",", ".").Replace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("parse rubles %q: %v", s, err)
	}
	return v
}

func TestPlanValid(t *testing.T) {
	ts := newTestServer(t, Config{})
	code, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d, want 200\n%s", code, body)
	}
	mustContain(t, body, "<html", `id="result"`, "Меню на неделю",
		"Список покупок", "Сколько нормы закрывает меню", "Кальций",
		`class="dish`, "remove=", "pin=", `hx-get="/plan?`, `x1="100"`)
	m := totalRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no total in the page")
	}
	total, budget := rubles(t, m[1]), rubles(t, m[2])
	if budget != 3000 {
		t.Errorf("budget = %v, want 3000", budget)
	}
	if !(total > 0) || total > budget {
		t.Errorf("total = %v, want in (0, %v]", total, budget)
	}
}

func TestPlanFragment(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, h := get(t, ts,
		"/plan?budget=3000&pin=pea_soup:7&remove=oatmeal_milk_apple&"+family, true)
	if code != http.StatusOK {
		t.Fatalf("GET /plan fragment = %d, want 200", code)
	}
	if strings.Contains(body, "<html") {
		t.Error("fragment must not contain the page")
	}
	mustContain(t, body, `id="plan-form"`, `hx-swap-oob="true"`,
		`name="pin" value="pea_soup:7" checked`,
		`name="remove" value="oatmeal_milk_apple" checked`)
	mustContain(t, body, `<section id="result"`, "Гороховый суп", "7 порций")
	if !strings.Contains(h.Get("Vary"), "HX-Request") {
		t.Errorf("Vary = %q, want HX-Request", h.Get("Vary"))
	}
}

func TestPlanGroupsPurchases(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d, want 200", code)
	}
	body = plain(body)
	mustContain(t, body, "Горох колотый 900 г", "2 уп. × 59,90 ₽",
		"Картофель отборный", "3 кг × 72,64 ₽/кг",
		"Яйцо куриное Галичское С1", "20 шт. (2 уп. × 106,99 ₽)")
	for _, bad := range []string{"Цена за", "900г, 900 г", "10шт."} {
		if strings.Contains(body, bad) {
			t.Errorf("purchase list keeps raw name part %q", bad)
		}
	}
	assertOrder(t, body, "Овощи и фрукты", "Картофель отборный",
		"Молочное и яйца", "Яйцо куриное", "Крупы и бакалея", "Горох колотый")
}

func assertOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(body[at:], p)
		if i < 0 {
			t.Fatalf("%q missing or out of order after offset %d", p, at)
		}
		at += i + len(p)
	}
}

func TestPlanInvalid(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"no members", "budget=3000", "Добавьте хотя бы одного человека"},
		{"zero budget", "budget=0&" + family, "Сумма сертификата должна быть больше нуля"},
		{"no budget", family, "Укажите сумму сертификата"},
		{"text budget", "budget=много&" + family, "должна быть числом"},
		{"huge budget", "budget=5000000&" + family, "слишком большая"},
		{"no age", "budget=3000&sex=f&age=&act=1", "Человек 1: укажите возраст"},
		{"baby", "budget=3000&sex=f&age=0&act=1", "Человек 1: возраст должен быть"},
		{"bad sex", "budget=3000&sex=x&age=30&act=1", "Человек 1: выберите пол"},
		{"bad activity", "budget=3000&sex=f&age=30&act=9", "Человек 1: выберите активность"},
		{"bad tag", "budget=3000&no=cats&" + family, "Неизвестная отметка"},
		{"bad home", "budget=3000&hcat=caviar&hg=10&" + family, "выберите продукт из списка"},
		{"bad grams", "budget=3000&hcat=potato&hg=-1&" + family, "граммы должны быть числом"},
		{"unknown dish", "budget=3000&remove=pizza&" + family, "не найдено"},
		{"pinned and removed", "budget=3000&pin=pea_soup:2&remove=pea_soup&" + family,
			"и убрано, и оставлено"},
		{"pinned excluded", "budget=3000&no=dairy&pin=millet_porridge_milk:2&" + family,
			"не подходит под отметки"},
	}
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body, _ := get(t, ts, "/plan?"+tt.query, false)
			if code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", code)
			}
			mustContain(t, body, tt.want, `class="errors"`, "<form")
		})
	}
}

func TestPlanInvalidFragment(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/plan?budget=0&pin=pea_soup:7&"+family, true)
	if code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", code)
	}
	if strings.Contains(body, "<html") {
		t.Error("fragment error must not contain the page")
	}
	mustContain(t, body, `<section id="result"`, "больше нуля",
		`id="plan-form"`, `hx-swap-oob="true"`,
		`name="pin" value="pea_soup:7" checked`)
	form := body[strings.Index(body, `id="plan-form"`):]
	if strings.Contains(form, `class="errors"`) {
		t.Error("errors must be shown once, in the result, not in the form")
	}
}

func TestPlanPinnedTooMuch(t *testing.T) {
	ts := newTestServer(t, Config{})
	code, body, _ := get(t, ts, "/plan?budget=3000&pin=pea_soup:100&"+family, false)
	if code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400\n%s", code, body)
	}
	mustContain(t, body, "Блюда, которые вы оставили обязательно, не помещаются")
}

func TestPlanPlannerErrors(t *testing.T) {
	tests := []struct {
		name  string
		query string
		err   error
		code  int
		want  string
	}{
		{"no solution", "", fmt.Errorf("x: %w", basket.ErrNoSolution),
			http.StatusBadRequest, "увеличить сумму"},
		{"pinned no solution", "&pin=pea_soup:3", fmt.Errorf("x: %w", basket.ErrNoSolution),
			http.StatusBadRequest, "оставили обязательно"},
		{"everything removed", "", fmt.Errorf("x: %w", basket.ErrInvalidRequest),
			http.StatusBadRequest, "слишком много блюд убрано"},
		{"solver crash", "", errors.New("solve basket: boom"),
			http.StatusInternalServerError, "Что-то пошло не так"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakePlanner{plan: func(context.Context, basket.Request) (basket.Result, error) {
				return basket.Result{}, tt.err
			}}
			ts := newTestServer(t, Config{Planner: fake})
			code, body, _ := get(t, ts, "/plan?budget=3000&"+family+tt.query, false)
			if code != tt.code {
				t.Fatalf("status = %d, want %d", code, tt.code)
			}
			mustContain(t, body, tt.want)
			if strings.Contains(body, "boom") || strings.Contains(body, "solver") {
				t.Error("internal error text leaked to the page")
			}
		})
	}
}

func TestPlanTimeout(t *testing.T) {
	fake := &fakePlanner{plan: func(ctx context.Context, _ basket.Request) (basket.Result, error) {
		<-ctx.Done()
		return basket.Result{}, ctx.Err()
	}}
	ts := newTestServer(t, Config{Planner: fake, Timeout: 50 * time.Millisecond})
	code, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
	mustContain(t, body, "Сервер сейчас занят")
}

func TestPlanLimitsParallelSolves(t *testing.T) {
	var running, peak atomic.Int32
	fake := &fakePlanner{plan: func(_ context.Context, req basket.Request) (basket.Result, error) {
		n := running.Add(1)
		defer running.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		return fakeResult(req), nil
	}}
	ts := newTestServer(t, Config{Planner: fake, Workers: 2, Timeout: 5 * time.Second})
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Go(func() {
			resp, err := ts.Client().Get(fmt.Sprintf("%s/plan?budget=%d&%s", ts.URL, 1000+i, family))
			if err != nil {
				t.Error(err)
				return
			}
			_ = resp.Body.Close()
			codes[i] = resp.StatusCode
		})
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Errorf("request %d = %d, want 200", i, code)
		}
	}
	if p := peak.Load(); p > 2 {
		t.Errorf("parallel solves = %d, want at most 2", p)
	}
	if n := fake.calls.Load(); n != 6 {
		t.Errorf("planner calls = %d, want 6", n)
	}
}

func TestPlanBusyWhileWaitingForWorker(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	fake := &fakePlanner{plan: func(_ context.Context, req basket.Request) (basket.Result, error) {
		close(started)
		<-release
		return fakeResult(req), nil
	}}
	ts := newTestServer(t, Config{Planner: fake, Workers: 1, Timeout: 50 * time.Millisecond})
	var wg sync.WaitGroup
	wg.Go(func() {
		resp, err := ts.Client().Get(ts.URL + "/plan?budget=1000&" + family)
		if err != nil {
			t.Error(err)
			return
		}
		_ = resp.Body.Close()
	})
	<-started
	code, body, _ := get(t, ts, "/plan?budget=2000&"+family, true)
	close(release)
	wg.Wait()
	if code != http.StatusServiceUnavailable {
		t.Errorf("queued request = %d, want 503", code)
	}
	mustContain(t, body, "Сервер сейчас занят")
	if n := fake.calls.Load(); n != 1 {
		t.Errorf("planner calls = %d, want 1", n)
	}
}

func TestPlanCache(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	get(t, ts, "/plan?budget=3000&"+family, false)
	get(t, ts, "/plan?budget=3000&sex=f&age=5&act=1&sex=f&age=30&act=1&sex=m&age=9&act=1", true)
	if n := fake.calls.Load(); n != 1 {
		t.Errorf("planner calls for the same request = %d, want 1", n)
	}
	get(t, ts, "/plan?budget=3001&"+family, false)
	if n := fake.calls.Load(); n != 2 {
		t.Errorf("planner calls after a new budget = %d, want 2", n)
	}
}

func TestPlanDoesNotCacheErrors(t *testing.T) {
	fake := &fakePlanner{plan: func(context.Context, basket.Request) (basket.Result, error) {
		return basket.Result{}, errors.New("boom")
	}}
	ts := newTestServer(t, Config{Planner: fake})
	get(t, ts, "/plan?budget=3000&"+family, false)
	get(t, ts, "/plan?budget=3000&"+family, false)
	if n := fake.calls.Load(); n != 2 {
		t.Errorf("planner calls = %d, want 2", n)
	}
}

var hrefRe = regexp.MustCompile(`href="(/plan\?[^"]+)"`)

func TestDishButtons(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, true)
	var remove, pin string
	for _, m := range hrefRe.FindAllStringSubmatch(body, -1) {
		switch {
		case strings.Contains(m[1], "remove=pea_soup"):
			remove = m[1]
		case strings.Contains(m[1], "pin=pea_soup%3A7"):
			pin = m[1]
		}
	}
	if remove == "" || pin == "" {
		t.Fatalf("no remove or pin link for pea_soup in:\n%s", body)
	}

	code, body, _ := get(t, ts, pin, true)
	if code != http.StatusOK {
		t.Fatalf("pin = %d, want 200", code)
	}
	if got := fake.lastRequest().Pinned["pea_soup"]; got != 7 {
		t.Errorf("pinned pea_soup = %d, want 7", got)
	}
	mustContain(t, body, "оставлено", "Не держать")

	var unpinThenRemove string
	for _, m := range hrefRe.FindAllStringSubmatch(body, -1) {
		if strings.Contains(m[1], "remove=pea_soup") {
			unpinThenRemove = m[1]
		}
	}
	if strings.Contains(unpinThenRemove, "pin=pea_soup") {
		t.Errorf("remove link keeps the pin: %s", unpinThenRemove)
	}

	code, _, _ = get(t, ts, remove, true)
	if code != http.StatusOK {
		t.Fatalf("remove = %d, want 200", code)
	}
	req := fake.lastRequest()
	if len(req.Removed) != 1 || req.Removed[0] != "pea_soup" || len(req.Pinned) != 0 {
		t.Errorf("after remove: removed %v pinned %v, want [pea_soup] and none",
			req.Removed, req.Pinned)
	}
}

func TestDishRecipeOpens(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, true)
	if n := strings.Count(body, `<details class="how">`); n != 2 {
		t.Errorf("%d recipes on the page, want 2", n)
	}
	mustContain(t, body,
		"<summary>Как готовить, 90\u00a0мин</summary>",
		"<summary>Как готовить, 25\u00a0мин</summary>",
		"Готовить в кастрюле. На одну порцию взрослого:",
		`<li><span>Горох</span> <span class="grams">70 г</span></li>`,
		`<li><span>Гречка</span> <span class="grams">70 г</span></li>`,
		"<li>Замочите горох в холодной воде на ночь, воду слейте.</li>",
		"<li>Добавьте масло и залейте тёплым молоком.</li>")
}

func TestEveryCategoryHasRussianName(t *testing.T) {
	data := loadData(t)
	for _, it := range data.Catalog.Items {
		if !labels.HasCategory(it.Category) {
			t.Errorf("category %q has no Russian name", it.Category)
		}
	}
}

func TestResultCacheEvictsOldest(t *testing.T) {
	c := newResultCache(2)
	c.put("a", basket.Result{Total: 1})
	c.put("b", basket.Result{Total: 2})
	if _, ok := c.get("a"); !ok {
		t.Fatal("a must be cached")
	}
	c.put("c", basket.Result{Total: 3})
	if _, ok := c.get("b"); ok {
		t.Error("b is the least recently used and must be evicted")
	}
	if r, ok := c.get("a"); !ok || r.Total != 1 {
		t.Error("a must stay cached")
	}
	if c.len() != 2 {
		t.Errorf("len = %d, want 2", c.len())
	}
}

func TestFormatting(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{ruDate("2026-11-26"), "26.11.2026"},
		{barWidth(250), "150.0"},
		{barWidth(-1), "0.0"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestWarmCachesExample(t *testing.T) {
	data := loadData(t)
	p, err := data.Planner()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Data: data, Planner: p})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Warm(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := s.cache.len(); n != 2 {
		t.Errorf("cache has %d entries after warm, want plan and baseline", n)
	}
}
