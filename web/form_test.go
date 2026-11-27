package web

import (
	"net/http"
	"testing"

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
