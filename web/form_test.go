package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

func TestRequestKeyDiffersByEveryField(t *testing.T) {
	base := func() basket.Request {
		return basket.Request{
			Budget: 3000,
			Members: []nutrition.Member{
				{Sex: nutrition.Female, Age: 30, Activity: 1},
				{Sex: nutrition.Male, Age: 9},
			},
			Exclude: []recipes.Tag{recipes.Fish, recipes.Meat},
			AtHome:  map[string]float64{"rice": 500},
			Pinned:  map[string]int{"pea_soup": 7},
			Removed: []string{"oatmeal", "borscht"},
		}
	}
	key := requestKey(base())
	same := base()
	same.Members[0], same.Members[1] = same.Members[1], same.Members[0]
	same.Exclude = []recipes.Tag{recipes.Meat, recipes.Fish}
	same.Removed = []string{"borscht", "oatmeal"}
	if got := requestKey(same); got != key {
		t.Errorf("reordered request key = %q, want %q", got, key)
	}

	tests := map[string]func(*basket.Request){
		"budget":   func(r *basket.Request) { r.Budget = 3001 },
		"age":      func(r *basket.Request) { r.Members[1].Age = 10 },
		"sex":      func(r *basket.Request) { r.Members[1].Sex = nutrition.Female },
		"activity": func(r *basket.Request) { r.Members[0].Activity = 2 },
		"exclude":  func(r *basket.Request) { r.Exclude = []recipes.Tag{recipes.Fish} },
		"home":     func(r *basket.Request) { r.AtHome["rice"] = 600 },
		"home cat": func(r *basket.Request) { r.AtHome = map[string]float64{"millet": 500} },
		"no home":  func(r *basket.Request) { r.AtHome = nil },
		"pinned":   func(r *basket.Request) { r.Pinned["pea_soup"] = 8 },
		"removed":  func(r *basket.Request) { r.Removed = []string{"oatmeal"} },
		"repeat":   func(r *basket.Request) { r.MaxRepeat = 2 },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			req := base()
			mutate(&req)
			if requestKey(req) == key {
				t.Errorf("key did not change: %q", key)
			}
		})
	}
}

func TestPlanSumsAtHomeRows(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	code, body, _ := get(t, ts,
		"/plan?budget=3000&hcat=rice&hg=500&hcat=rice&hg=200&hcat=&hg=&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d\n%s", code, body)
	}
	home := fake.lastRequest().AtHome
	if len(home) != 1 || home["rice"] != 700 {
		t.Errorf("at home = %v, want rice 700", home)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	for _, path := range []string{"/", "/healthz", "/static/style.css"} {
		_, _, h := get(t, ts, path, false)
		if got := h.Get("Content-Security-Policy"); got != contentSecurityPolicy {
			t.Errorf("%s: CSP = %q", path, got)
		}
		if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", path, got)
		}
		if got := h.Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s: Referrer-Policy = %q", path, got)
		}
	}
}

func TestReadFormBoundsRepeatedValues(t *testing.T) {
	q := url.Values{}
	for range 5000 {
		q.Add(keySex, "f")
		q.Add(keyAge, "30")
		q.Add(keyHomeCat, "rice")
		q.Add(keyHomeG, "1")
		q.Add(keyNo, "fish")
		q.Add(keyPin, "pea_soup:2")
		q.Add(keyRemove, "oatmeal")
	}
	for i := range 5000 {
		q.Add(keyRemove, "dish_"+strconv.Itoa(i))
	}
	q.Set(keyBudget, strings.Repeat("9", 10000))

	f := readForm(q)
	if len(f.Members) != maxMembers+1 {
		t.Errorf("members = %d, want %d", len(f.Members), maxMembers+1)
	}
	if len(f.Home) != maxHome {
		t.Errorf("home rows = %d, want %d", len(f.Home), maxHome)
	}
	if len(f.No) != 1 || len(f.Pin) != 1 {
		t.Errorf("no = %v, pin = %v, want one value each", f.No, f.Pin)
	}
	if len(f.Remove) != maxListValues {
		t.Errorf("remove = %d values, want %d", len(f.Remove), maxListValues)
	}
	if len(f.Budget) != maxValueLen {
		t.Errorf("budget length = %d, want %d", len(f.Budget), maxValueLen)
	}
}

func TestClipKeepsValidUTF8(t *testing.T) {
	got := clip(strings.Repeat("я", maxValueLen))
	if !utf8.ValidString(got) || len(got) > maxValueLen {
		t.Errorf("clip = %q (%d bytes)", got, len(got))
	}
}

func TestPlanRejectsTooManyMembersCheaply(t *testing.T) {
	fake := &fakePlanner{}
	ts := newTestServer(t, Config{Planner: fake})
	path := "/plan?budget=3000" + strings.Repeat("&sex=f&age=30&act=1", 3000)
	code, body, _ := get(t, ts, path, false)
	if code != http.StatusBadRequest {
		t.Fatalf("GET /plan = %d, want 400", code)
	}
	mustContain(t, body, "не больше 20 человек")
	if n := strings.Count(body, `name="age"`); n != maxMembers+1 {
		t.Errorf("rendered member rows = %d, want %d", n, maxMembers+1)
	}
	if fake.calls.Load() != 0 {
		t.Errorf("planner calls = %d, want 0", fake.calls.Load())
	}
}

func TestResultFormKeepsPinnedAndRemoved(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts,
		"/plan?budget=3000&pin=pea_soup:7&remove=oatmeal_milk_apple&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET /plan = %d\n%s", code, body)
	}
	form := body[strings.Index(body, `id="plan-form"`):]
	mustContain(t, form,
		`name="pin" value="pea_soup:7" checked`,
		`name="remove" value="oatmeal_milk_apple" checked`)
}

func TestIndexKeepsPinnedAndRemovedWhileEditing(t *testing.T) {
	ts := newTestServer(t, Config{Planner: &fakePlanner{}})
	code, body, _ := get(t, ts,
		"/?add=1&budget=3000&pin=pea_soup:7&remove=oatmeal_milk_apple&"+family, false)
	if code != http.StatusOK {
		t.Fatalf("GET / = %d\n%s", code, body)
	}
	mustContain(t, body,
		`name="pin" value="pea_soup:7" checked`,
		`name="remove" value="oatmeal_milk_apple" checked`)
}
