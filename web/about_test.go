package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestAboutServesSources(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, h := get(t, ts, "/about", false)
	if code != http.StatusOK {
		t.Fatalf("GET /about = %d, want 200", code)
	}
	if ct := h.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	mustContain(t, body,
		"<title>Как считаем</title>",
		"Пятёрочка, Москва", "edadeal.ru", "26.11.2026",
		"USDA FoodData Central, SR Legacy, апрель 2018",
		"МР 2.3.1.0253-21", "22.07.2021",
		"Росстат", "октябрь 2026",
		"верхняя цена по магазинам Москвы",
		"Сколько порций каждого блюда", "Сколько упаковок каждого товара",
		"не больше суммы сертификата", "4 порций на каждого человека",
		"витамин C", "кальций", "железо", "фолаты",
		"Сезонность", "Акции", "Наличие в конкретном магазине")
	assertOrder(t, body, "Задача", "Модель", "Правило цены",
		"Источники данных", "Что не учитывается")
}

func TestFooterOnAllPages(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	pages := []string{
		"/",
		"/about",
		"/batch",
		"/plan?budget=3000&" + family,
		"/print?budget=3000&" + family,
	}
	for _, path := range pages {
		code, body, _ := get(t, ts, path, false)
		if code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, code)
			continue
		}
		_, foot, ok := strings.Cut(body, `<footer class="foot">`)
		if !ok {
			t.Errorf("GET %s: no footer", path)
			continue
		}
		for _, want := range []string{
			"на 26.11.2026", "не является сервисом X5 или какого-либо фонда",
			`href="/about"`,
		} {
			if !strings.Contains(foot, want) {
				t.Errorf("GET %s: footer does not contain %q", path, want)
			}
		}
	}
}

func TestHeaderLinksToAbout(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	for _, path := range []string{"/", "/batch"} {
		_, body, _ := get(t, ts, path, false)
		head, _, ok := strings.Cut(body, "</header>")
		if !ok || !strings.Contains(head, `<a href="/about">Как считаем</a>`) {
			t.Errorf("GET %s: header has no link to /about", path)
		}
	}
}

func TestIndexIntroAndExample(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	_, body, _ := get(t, ts, "/", false)
	mustContain(t, body, "скрытым голодом", "меню на неделю с рецептами",
		"Пример: мама и двое детей, 3000 ₽")
	assertOrder(t, body, `class="intro"`, `id="plan-form"`)

	_, example, _ := get(t, ts, "/?"+exampleQuery, false)
	mustContain(t, example, `name="budget"`, `value="3000"`,
		`name="age" type="text" inputmode="numeric" autocomplete="off" value="30"`,
		`value="9"`, `value="5"`)
	if n := strings.Count(example, `<p class="row-title">Человек `); n != 3 {
		t.Errorf("example fills %d members, want 3", n)
	}
}

func TestResultHidesIntro(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family, false)
	if strings.Contains(body, `class="intro"`) {
		t.Error("result page must not show the intro")
	}
}

func TestRuMonth(t *testing.T) {
	tests := map[string]string{
		"2026-10": "октябрь 2026",
		"2025-01": "январь 2025",
		"bad":     "bad",
	}
	for in, want := range tests {
		if got := ruMonth(in); got != want {
			t.Errorf("ruMonth(%q) = %q, want %q", in, got, want)
		}
	}
}
