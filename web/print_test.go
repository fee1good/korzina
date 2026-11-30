package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const sheetTag = `<article class="sheet">`

func plain(s string) string {
	return strings.ReplaceAll(s, "\u00a0", " ")
}

func TestPrintSheet(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/print?budget=3000&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /print = %d, want 200\n%s", code, body)
	}
	mustContain(t, plain(body), "<html", "/static/print.css", sheetTag,
		"Итого 2990 ₽ из 3000 ₽", "Итого: 2990 ₽",
		"Кто в семье: женщина 30 лет, мальчик 9 лет, девочка 5 лет",
		"Гороховый суп", "7 порций", "Гречка с молоком", "5 порций",
		"Готовить в кастрюле, 90 мин. На 1 порцию: ржаной хлеб 50 г", "горох 70 г",
		"1) Замочите горох в холодной воде на ночь, воду слейте. 2) Залейте горох",
		"Готовить в кастрюле, 25 мин.",
		"Горох колотый 900 г", `class="box"`, "2 уп. × 59,90 ₽ = 119,80 ₽",
		"Картофель отборный", "3 кг × 72,64 ₽/кг = 217,92 ₽",
		"20 шт. (2 уп. × 106,99 ₽) = 213,98 ₽",
		`href="/plan?budget=3000&`)
	assertOrder(t, body, `<h3 class="dept">Овощи и фрукты</h3>`,
		`<h3 class="dept">Молочное и яйца</h3>`, `<h3 class="dept">Крупы и бакалея</h3>`)
	if ok, _ := regexp.MatchString(`на \d{2}\.\d{2}\.\d{4}`, body); !ok {
		t.Error("sheet has no price snapshot date")
	}
	for _, bad := range []string{`class="top"`, "<form", "htmx"} {
		if strings.Contains(body, bad) {
			t.Errorf("print sheet must not contain %q", bad)
		}
	}
	if n := strings.Count(body, sheetTag); n != 1 {
		t.Errorf("%d sheets, want 1", n)
	}
}

func TestPrintSheetNotes(t *testing.T) {
	fake := plannerWith(0, pct(nutrition.VitC, 80), pct(nutrition.Ca, 95), pct(nutrition.Fe, 100))
	ts := newTestServer(t, Config{Planner: fake})
	_, body, _ := get(t, ts, "/print?budget=3000&"+family, false)
	mustContain(t, body, `<p class="note">Не хватает до нормы: витамин C 80%.</p>`,
		`<p class="note">Почти норма: кальций 95%.</p>`)
	if strings.Contains(body, "железо") {
		t.Error("iron at 100% must not be listed on the sheet")
	}
}

var dishNameRe = regexp.MustCompile(`<span class="dish-name">([^<]+)</span>`)

func TestPrintSheetHasEveryDish(t *testing.T) {
	ts := newTestServer(t, Config{})
	query := "budget=3000&" + family
	code, frag, _ := get(t, ts, "/plan?"+query, true)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d, want 200", code)
	}
	var names []string
	for _, m := range dishNameRe.FindAllStringSubmatch(frag, -1) {
		names = append(names, m[1])
	}
	if len(names) == 0 {
		t.Fatal("plan has no dishes")
	}

	code, body, _ := get(t, ts, "/print?"+query, false)
	if code != http.StatusOK {
		t.Fatalf("GET /print = %d, want 200\n%s", code, body)
	}
	for _, name := range names {
		mustContain(t, body, "<strong>"+name+"</strong>")
	}
	if n := strings.Count(body, `<li class="dish">`); n != len(names) {
		t.Errorf("sheet has %d dishes, plan has %d", n, len(names))
	}
	if n := strings.Count(body, "На 1 порцию:"); n != len(names) {
		t.Errorf("sheet has %d recipes, want %d", n, len(names))
	}
	if n := strings.Count(body, `<p class="steps">1) `); n != len(names) {
		t.Errorf("sheet has %d step lists, want %d", n, len(names))
	}
	m := totalRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no total on the sheet")
	}
	if total, budget := rubles(t, m[1]), rubles(t, m[2]); total > budget {
		t.Errorf("total %v is over budget %v", total, budget)
	}
}

func TestPrintInvalid(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, _ := get(t, ts, "/print?budget=0&"+family, false)
	if code != http.StatusBadRequest {
		t.Fatalf("GET /print = %d, want 400", code)
	}
	mustContain(t, body, "Сумма сертификата должна быть больше нуля.", "<form")
	if fake.calls.Load() != 0 {
		t.Error("planner called for an invalid request")
	}
}

func TestPrintStyles(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/static/print.css", false)
	if code != http.StatusOK {
		t.Fatalf("GET /static/print.css = %d, want 200", code)
	}
	mustContain(t, body, "@page", "size: A4", "@media print",
		"break-after: page", ".toolbar")
	code, _, _ = get(t, ts, "/static/print.js", false)
	if code != http.StatusOK {
		t.Fatalf("GET /static/print.js = %d, want 200", code)
	}
}

func TestPlanLinksToPrint(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	_, body, _ := get(t, ts, "/plan?budget=3000&"+family+"&remove=pea_soup", false)
	mustContain(t, body, `href="/print?budget=3000&`, "remove=pea_soup",
		"Лист для печати", `href="/batch"`)
}

func batchFamily(i int, budget string, members ...string) string {
	q := url.Values{}
	q.Set(familyKey(i, keyBudget), budget)
	for _, m := range members {
		sex, age, _ := strings.Cut(m, ":")
		q.Add(familyKey(i, keySex), sex)
		q.Add(familyKey(i, keyAge), age)
		q.Add(familyKey(i, keyActivity), "1")
	}
	return q.Encode()
}

func threeFamilies() string {
	return strings.Join([]string{
		batchFamily(0, "3000", "f:30", "m:9", "f:5"),
		batchFamily(1, "2000", "m:40"),
		batchFamily(2, "1500", "f:70", "f:12") + "&f2.no=fish",
	}, "&")
}

func TestBatchForm(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts, "/batch", false)
	if code != http.StatusOK {
		t.Fatalf("GET /batch = %d, want 200", code)
	}
	mustContain(t, body, `action="/batch/print"`, "Семья 1",
		`name="f0.budget"`, `name="f0.sex"`, `name="f0.age"`, `name="f0.act"`,
		`name="f0.no" value="fish"`, "Добавить семью",
		"Распечатать листы для всех семей")
	if strings.Contains(body, "Убрать семью") {
		t.Error("a single family must not be removable")
	}
}

func TestBatchEditsFamilies(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	base := batchFamily(0, "1000", "f:30")

	_, body, _ := get(t, ts, "/batch?"+base+"&addfam=1", false)
	mustContain(t, body, `name="f1.budget"`, "Семья 2", `value="1000"`,
		"Убрать семью 2")

	_, body, _ = get(t, ts, "/batch?"+base+"&add=0", false)
	if n := strings.Count(body, `name="f0.age"`); n != 2 {
		t.Errorf("after add: %d members, want 2", n)
	}

	two := base + "&" + batchFamily(1, "2000", "m:40", "f:8")
	_, body, _ = get(t, ts, "/batch?"+two+"&del=1.0", false)
	if n := strings.Count(body, `name="f1.age"`); n != 1 {
		t.Errorf("after del: %d members in family 2, want 1", n)
	}
	if strings.Contains(body, `value="40"`) {
		t.Error("deleted member is still in the form")
	}

	_, body, _ = get(t, ts, "/batch?"+two+"&delfam=0", false)
	mustContain(t, body, `name="f0.budget"`, `value="2000"`)
	if strings.Contains(body, `name="f1.budget"`) || strings.Contains(body, `value="1000"`) {
		t.Error("deleted family is still in the form")
	}
}

func TestBatchCapsFamilies(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	var parts []string
	for i := range maxFamilies {
		parts = append(parts, batchFamily(i, "1000", "f:30"))
	}
	parts = append(parts, batchFamily(maxFamilies, "1000", "f:30"))
	_, body, _ := get(t, ts, "/batch?"+strings.Join(parts, "&")+"&addfam=1", false)
	if n := strings.Count(body, "<legend>Семья"); n != maxFamilies {
		t.Errorf("%d families, want %d", n, maxFamilies)
	}
	if strings.Contains(body, "Добавить семью") {
		t.Error("add family button shown at the limit")
	}
}

func TestBatchPrintThreeFamilies(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, _ := get(t, ts, "/batch/print?"+threeFamilies(), false)
	if code != http.StatusOK {
		t.Fatalf("GET /batch/print = %d, want 200\n%s", code, body)
	}
	if n := strings.Count(body, sheetTag); n != 3 {
		t.Errorf("%d sheets, want 3", n)
	}
	mustContain(t, plain(body), "/static/print.css",
		"Корзина на неделю, семья 1", "Корзина на неделю, семья 2",
		"Корзина на неделю, семья 3",
		"Кто в семье: женщина 30 лет, мальчик 9 лет, девочка 5 лет",
		"Кто в семье: мужчина 40 лет",
		"Кто в семье: женщина 70 лет, девочка 12 лет",
		"Итого 2990 ₽ из 3000 ₽", "Итого 1990 ₽ из 2000 ₽",
		"Итого 1490 ₽ из 1500 ₽", `href="/batch?f0.budget=3000&`)
	if got := strings.Count(body, "<strong>Гороховый суп</strong>"); got != 3 {
		t.Errorf("dish shown on %d sheets, want 3", got)
	}
	if got := fake.calls.Load(); got != 3 {
		t.Errorf("planner calls = %d, want 3", got)
	}
	if ex := fake.lastRequest().Exclude; len(ex) != 1 || ex[0] != recipes.Fish {
		t.Errorf("family 3 exclude = %v, want [fish]", ex)
	}
}

func TestBatchPrintInvalid(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	q := batchFamily(0, "3000", "f:30") + "&" + batchFamily(1, "", "m:40")
	code, body, _ := get(t, ts, "/batch/print?"+q, false)
	if code != http.StatusBadRequest {
		t.Fatalf("GET /batch/print = %d, want 400", code)
	}
	mustContain(t, body, "Семья 2: Укажите сумму сертификата.",
		`action="/batch/print"`, `value="3000"`, `name="f1.budget"`)
	if fake.calls.Load() != 0 {
		t.Error("planner called for an invalid batch")
	}

	code, body, _ = get(t, ts, "/batch/print", false)
	if code != http.StatusBadRequest {
		t.Fatalf("empty batch = %d, want 400", code)
	}
	mustContain(t, body, "Добавьте хотя бы одну семью.")
}

func TestBatchPrintPlannerError(t *testing.T) {
	fake := &fakePlanner{plan: func(_ context.Context, req basket.Request) (basket.Result, error) {
		if req.Budget == 2000 {
			return basket.Result{}, fmt.Errorf("solve: %w", basket.ErrNoSolution)
		}
		return fakeResult(req), nil
	}}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, _ := get(t, ts, "/batch/print?"+threeFamilies(), false)
	if code != http.StatusBadRequest {
		t.Fatalf("GET /batch/print = %d, want 400", code)
	}
	mustContain(t, body, "Семья 2: Не получилось собрать корзину", "<form")
	if strings.Contains(body, sheetTag) {
		t.Error("failed batch must not print sheets")
	}
}

func TestBatchPrintDeadline(t *testing.T) {
	fake := &fakePlanner{plan: func(ctx context.Context, req basket.Request) (basket.Result, error) {
		select {
		case <-time.After(60 * time.Millisecond):
			return fakeResult(req), nil
		case <-ctx.Done():
			return basket.Result{}, ctx.Err()
		}
	}}
	ts := newTestServer(t, Config{Planner: fake, Timeout: 100 * time.Millisecond})
	var parts []string
	for i := range 10 {
		parts = append(parts, batchFamily(i, fmt.Sprint(1000+i), "f:30"))
	}
	code, body, _ := get(t, ts, "/batch/print?"+strings.Join(parts, "&"), false)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("GET /batch/print = %d, want 503", code)
	}
	mustContain(t, body, "Не успели посчитать все семьи")
}

func TestBatchQueryRoundTrip(t *testing.T) {
	fams := []formState{
		{Budget: "3000", Members: []memberRow{{"f", "30", "2"}, {"m", "9", "1"}},
			No: []string{"fish", "eggs"}},
		{Budget: "1500", Members: []memberRow{{"m", "40", "1"}}},
	}
	q, err := url.ParseQuery(batchQuery(fams))
	if err != nil {
		t.Fatal(err)
	}
	got := readBatch(q)
	if fmt.Sprint(got) != fmt.Sprint(fams) {
		t.Errorf("round trip = %+v, want %+v", got, fams)
	}
}

func TestReadBatchIgnoresForeignKeys(t *testing.T) {
	q, err := url.ParseQuery("budget=1&f.budget=2&fx.budget=3&f-1.budget=4&" +
		"f20.budget=5&g0.budget=6&f3.budget=7&f1.budget=8&f1.pin=a:1&f1.hcat=rice")
	if err != nil {
		t.Fatal(err)
	}
	got := readBatch(q)
	if len(got) != 2 || got[0].Budget != "8" || got[1].Budget != "7" {
		t.Fatalf("readBatch = %+v, want families with budgets 8 and 7", got)
	}
	if got[0].Pin != nil || got[0].Home != nil {
		t.Errorf("batch family keeps pins or home rows: %+v", got[0])
	}
}

func TestMemberLabel(t *testing.T) {
	tests := []struct {
		m    nutrition.Member
		want string
	}{
		{nutrition.Member{Sex: nutrition.Female, Age: 30}, "женщина 30 лет"},
		{nutrition.Member{Sex: nutrition.Male, Age: 18}, "мужчина 18 лет"},
		{nutrition.Member{Sex: nutrition.Male, Age: 41}, "мужчина 41 год"},
		{nutrition.Member{Sex: nutrition.Female, Age: 3}, "девочка 3 года"},
		{nutrition.Member{Sex: nutrition.Male, Age: 1}, "мальчик 1 год"},
		{nutrition.Member{Sex: nutrition.Male, Age: 11}, "мальчик 11 лет"},
	}
	for _, tt := range tests {
		if got := memberLabel(tt.m); got != tt.want {
			t.Errorf("memberLabel(%+v) = %q, want %q", tt.m, got, tt.want)
		}
	}
}

func TestIngredientList(t *testing.T) {
	got := ingredientList([]recipes.Ingredient{
		{Category: "buckwheat", Grams: 70},
		{Category: "salt", Grams: 1.5},
		{Category: "butter", Grams: 5},
		{Category: "unknown", Grams: 1000},
	})
	want := "гречка 70 г, соль 1,5 г, сливочное масло 5 г, unknown 1000 г"
	if got != want {
		t.Errorf("ingredientList = %q, want %q", got, want)
	}
}
