package main

import (
	"bytes"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

var update = flag.Bool("update", false, "rewrite golden files")

var dataFlags = []string{
	"--catalog", "testdata/catalog.json",
	"--recipes", "testdata/recipes.yaml",
	"--nutrients", "../../data/nutrients.csv",
	"--norms", "../../data/norms.yaml",
}

var familyFlags = []string{
	"--member", "f:30", "--member", "m:9", "--member", "f:5",
}

func cli(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(t.Context(), args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func command(cmd string, extra ...string) []string {
	args := append([]string{cmd}, dataFlags...)
	args = append(args, familyFlags...)
	return append(args, extra...)
}

func TestGolden(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"plan", command("plan", "--budget", "3000")},
		{"plan_json", command("plan", "--budget", "3000", "--json")},
		{"plan_exclude_home", command("plan", "--budget", "3000",
			"--exclude", "meat", "--home", "potato:2000")},
		{"plan_low_budget", command("plan", "--budget", "300")},
		{"baseline", command("baseline", "--budget", "3000")},
		{"baseline_json", command("baseline", "--budget", "3000", "--json")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := cli(t, tt.args...)
			if code != exitOK {
				t.Fatalf("exit code %d, stderr: %s", code, stderr)
			}
			ext := ".txt"
			if slices.Contains(tt.args, "--json") {
				ext = ".json"
			}
			path := filepath.Join("testdata", tt.name+ext)
			if *update {
				if err := os.WriteFile(path, []byte(stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden (run with -update to create): %v", err)
			}
			if stdout != string(want) {
				t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s",
					path, stdout, want)
			}
		})
	}
}

func TestPlanJSONMatchesRequest(t *testing.T) {
	stdout, stderr, code := cli(t, command("plan", "--budget", "3000",
		"--exclude", "meat", "--home", "potato:2000", "--json")...)
	if code != exitOK {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}
	var res jsonResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if res.Mode != modePlan {
		t.Errorf("mode = %q, want plan", res.Mode)
	}
	if res.Total > res.Budget {
		t.Errorf("total %v exceeds budget %v", res.Total, res.Budget)
	}
	if len(res.Dishes) == 0 || len(res.Purchases) == 0 {
		t.Fatalf("empty plan: %+v", res)
	}
	if len(res.Coverage) != int(nutrition.NumNutrients) {
		t.Errorf("coverage has %d nutrients, want %d",
			len(res.Coverage), nutrition.NumNutrients)
	}
	meat := recipes.Meat.Categories()
	for _, p := range res.Purchases {
		if slices.Contains(meat, p.Category) {
			t.Errorf("meat item bought despite --exclude meat: %+v", p)
		}
	}
	book, err := recipes.Load("testdata/recipes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Dishes {
		i := slices.IndexFunc(book, func(r recipes.Recipe) bool { return r.ID == d.ID })
		if i < 0 {
			t.Fatalf("unknown dish %q", d.ID)
		}
		if book[i].HasTag(recipes.Meat) {
			t.Errorf("meat dish %q in plan", d.ID)
		}
	}
}

func TestRemovedDish(t *testing.T) {
	stdout, stderr, code := cli(t, command("plan", "--budget", "3000",
		"--remove", "buckwheat_liver,chicken_pilaf", "--remove", "pea_soup", "--json")...)
	if code != exitOK {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}
	var res jsonResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Dishes) == 0 {
		t.Fatal("no dishes")
	}
	for _, d := range res.Dishes {
		if slices.Contains([]string{"buckwheat_liver", "chicken_pilaf", "pea_soup"}, d.ID) {
			t.Errorf("removed dish %q in plan", d.ID)
		}
	}
}

func TestPinnedDish(t *testing.T) {
	stdout, stderr, code := cli(t, command("plan", "--budget", "3000",
		"--pin", "pea_soup:5", "--json")...)
	if code != exitOK {
		t.Fatalf("exit code %d, stderr: %s", code, stderr)
	}
	var res jsonResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Dishes, func(d jsonDish) bool { return d.ID == "pea_soup" })
	if i < 0 || res.Dishes[i].Portions < 5 {
		t.Errorf("pinned pea_soup missing or below 5 portions: %+v", res.Dishes)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"no command", nil, exitUsage, "no command"},
		{"unknown command", []string{"cook"}, exitUsage, `unknown command "cook"`},
		{"no members", append([]string{"plan", "--budget", "3000"}, dataFlags...),
			exitUsage, "--member is required"},
		{"bad member", command("plan", "--member", "x:30"), exitUsage, "sex must be f or m"},
		{"bad exclude", command("plan", "--exclude", "nuts"), exitUsage, `unknown tag "nuts"`},
		{"bad home", command("plan", "--home", "buckwheat"), exitUsage, "category:grams"},
		{"pin in baseline", command("baseline", "--pin", "pea_soup:1"),
			exitUsage, "flag provided but not defined"},
		{"home in baseline", command("baseline", "--home", "buckwheat:500"),
			exitUsage, "flag provided but not defined"},
		{"remove in baseline", command("baseline", "--remove", "pea_soup"),
			exitUsage, "flag provided but not defined"},
		{"empty remove", command("plan", "--remove", "pea_soup,"),
			exitUsage, "want dish ids"},
		{"unknown remove", command("plan", "--budget", "3000", "--remove", "pizza"),
			exitError, `unknown removed dish "pizza"`},
		{"zero max repeat", command("plan", "--budget", "3000", "--max-repeat", "0"),
			exitUsage, "--max-repeat must be at least 1"},
		{"extra args", command("plan", "--budget", "3000", "extra"),
			exitUsage, "unexpected arguments"},
		{"no budget", command("plan"), exitError, "budget must be a positive number"},
		{"unknown home category", command("plan", "--budget", "3000",
			"--home", "caviar:100"), exitError, `unknown at-home category "caviar"`},
		{"unknown pin", command("plan", "--budget", "3000", "--pin", "pizza:1"),
			exitError, `unknown pinned dish "pizza"`},
		{"pin over budget", command("plan", "--budget", "300", "--pin", "pea_soup:20"),
			exitError, "pinned dishes do not fit the budget"},
		{"missing catalog", append([]string{"plan", "--budget", "3000",
			"--catalog", "testdata/missing.json"}, familyFlags...),
			exitError, "read catalog"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := cli(t, tt.args...)
			if code != tt.code {
				t.Errorf("exit code %d, want %d, stderr: %s", code, tt.code, stderr)
			}
			if !strings.Contains(stderr, tt.msg) {
				t.Errorf("stderr %q does not contain %q", stderr, tt.msg)
			}
			if stdout != "" {
				t.Errorf("unexpected stdout: %q", stdout)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	_, stderr, code := cli(t, "plan", "-h")
	if code != exitOK {
		t.Errorf("exit code %d, want 0", code)
	}
	for _, f := range []string{
		"-budget", "-member", "-exclude", "-home", "-pin", "-max-repeat", "-json",
	} {
		if !strings.Contains(stderr, f) {
			t.Errorf("help does not mention %s", f)
		}
	}
}

func TestParseMember(t *testing.T) {
	tests := []struct {
		in   string
		want nutrition.Member
		ok   bool
	}{
		{"f:30", nutrition.Member{Sex: nutrition.Female, Age: 30}, true},
		{"M:9", nutrition.Member{Sex: nutrition.Male, Age: 9}, true},
		{"m:40:3", nutrition.Member{Sex: nutrition.Male, Age: 40, Activity: 3}, true},
		{"f", nutrition.Member{}, false},
		{"f:abc", nutrition.Member{}, false},
		{"f:-1", nutrition.Member{}, false},
		{"f:30:0", nutrition.Member{}, false},
		{"f:30:2:1", nutrition.Member{}, false},
	}
	for _, tt := range tests {
		got, err := parseMember(tt.in)
		if (err == nil) != tt.ok {
			t.Errorf("parseMember(%q) error = %v, want ok %v", tt.in, err, tt.ok)
			continue
		}
		if got != tt.want {
			t.Errorf("parseMember(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestListFlags(t *testing.T) {
	var tags tagList
	for _, s := range []string{"fish,meat", "fish", " eggs "} {
		if err := tags.Set(s); err != nil {
			t.Fatal(err)
		}
	}
	if got := tags.String(); got != "fish,meat,eggs" {
		t.Errorf("tags = %q, want fish,meat,eggs", got)
	}

	var home gramsMap
	for _, s := range []string{"rice:500", "buckwheat:200", "rice:250.5"} {
		if err := home.Set(s); err != nil {
			t.Fatal(err)
		}
	}
	if got := home.String(); got != "buckwheat:200,rice:750.5" {
		t.Errorf("home = %q", got)
	}
	for _, s := range []string{":5", "rice:", "rice:-1", "rice:NaN"} {
		if err := home.Set(s); err == nil {
			t.Errorf("home.Set(%q) accepted", s)
		}
	}

	var pins countMap
	if err := pins.Set("pea_soup:2"); err != nil {
		t.Fatal(err)
	}
	if err := pins.Set("pea_soup:3"); err != nil {
		t.Fatal(err)
	}
	if pins.counts["pea_soup"] != 5 {
		t.Errorf("pins = %v, want pea_soup:5", pins.counts)
	}
	for _, s := range []string{"pea_soup", "pea_soup:0", "pea_soup:1.5"} {
		if err := pins.Set(s); err == nil {
			t.Errorf("pins.Set(%q) accepted", s)
		}
	}
}

func TestWriteTextEmptyPlan(t *testing.T) {
	var b strings.Builder
	if err := writeText(&b, modePlan, basket.Result{Budget: 10}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"блюд нет", "покупок нет", "Итого: 0.00 ₽ из 10.00 ₽"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("output does not contain %q:\n%s", want, b.String())
		}
	}
}

func TestWriteTextNotOptimal(t *testing.T) {
	const warn = "Решение не доказано оптимальным"
	for _, optimal := range []bool{true, false} {
		var b strings.Builder
		res := basket.Result{Budget: 10, Optimal: optimal}
		if err := writeText(&b, modePlan, res); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), warn); got == optimal {
			t.Errorf("optimal %v: warning shown %v:\n%s", optimal, got, b.String())
		}
	}
}
