package basket

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/highs"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const moneyTol = 1e-6

func TestPlanFitsBudget(t *testing.T) {
	t.Parallel()
	p := loadUntimedPlanner(t)
	res, err := p.Plan(t.Context(), Request{Budget: 3000, Members: family()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total > 3000+moneyTol {
		t.Errorf("total %.2f exceeds budget 3000", res.Total)
	}
	if len(res.Dishes) == 0 || len(res.Purchases) == 0 {
		t.Fatalf("empty plan: %d dishes, %d purchases", len(res.Dishes), len(res.Purchases))
	}
	assertTotal(t, res)
	assertIngredientsBought(t, p, res, nil)

	kcal := res.Coverage[nutrition.Kcal]
	if kcal.Percent < 100*kcalMin-moneyTol || kcal.Percent > 100*kcalMax+moneyTol {
		t.Errorf("kcal coverage %.1f%% outside %v-%v%%", kcal.Percent, 100*kcalMin, 100*kcalMax)
	}
	limit := DefaultMaxRepeat * len(family())
	for _, d := range res.Dishes {
		if d.Portions > limit {
			t.Errorf("dish %s: %d portions, limit %d", d.ID, d.Portions, limit)
		}
	}
	if len(res.Coverage) != int(nutrition.NumNutrients) {
		t.Errorf("coverage has %d nutrients, want %d", len(res.Coverage), nutrition.NumNutrients)
	}
}

func TestPlanCalcium(t *testing.T) {
	t.Parallel()
	five := append(family(),
		nutrition.Member{Sex: nutrition.Male, Age: 35},
		nutrition.Member{Sex: nutrition.Female, Age: 14},
	)
	tests := []struct {
		name    string
		budget  float64
		members []nutrition.Member
	}{
		{"three people 3000", 3000, family()},
		{"five people 6000", 6000, five},
	}
	p := loadUntimedPlanner(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := p.Plan(t.Context(), Request{Budget: tt.budget, Members: tt.members})
			if err != nil {
				t.Fatal(err)
			}
			if ca := res.Coverage[nutrition.Ca]; ca.Percent < 90 {
				t.Errorf("calcium coverage %.1f%%, want at least 90%%", ca.Percent)
			}
		})
	}
}

func TestPlanExcludeFish(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	res, err := p.Plan(t.Context(), Request{
		Budget:  3000,
		Members: family(),
		Exclude: []recipes.Tag{recipes.Fish},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dishes) == 0 {
		t.Fatal("no dishes")
	}
	fish := recipes.Fish.Categories()
	for _, d := range res.Dishes {
		r := recipeByID(t, d.ID)
		if r.HasTag(recipes.Fish) {
			t.Errorf("fish dish %s in plan", d.ID)
		}
	}
	for _, pc := range res.Purchases {
		if slices.Contains(fish, pc.Category) {
			t.Errorf("fish product %s (%s) in plan", pc.Name, pc.Category)
		}
	}
}

func TestPlanAtHomeLowersCost(t *testing.T) {
	t.Parallel()
	p := loadUntimedPlanner(t)
	req := Request{Budget: 6000, Members: family()}
	base, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if short := base.Shortfalls(); len(short) > 0 {
		t.Fatalf("base plan must cover norms, short: %v", short)
	}

	byCost := slices.Clone(base.Purchases)
	slices.SortFunc(byCost, func(a, b Purchase) int { return cmp.Compare(b.Cost, a.Cost) })
	req.AtHome = map[string]float64{}
	for _, pc := range byCost[:3] {
		req.AtHome[pc.Category] += pc.Grams
	}

	home, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if home.Total >= base.Total {
		t.Errorf("at-home total %.2f, want below %.2f (home %v)", home.Total, base.Total, req.AtHome)
	}
	assertIngredientsBought(t, p, home, req.AtHome)
}

func TestPlanTinyBudgetShowsShortfall(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	res, err := p.Plan(t.Context(), Request{Budget: 300, Members: family()})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total > 300+moneyTol {
		t.Errorf("total %.2f exceeds budget 300", res.Total)
	}
	assertTotal(t, res)
	short := res.Shortfalls()
	if !slices.ContainsFunc(short, func(c Coverage) bool { return c.Nutrient == nutrition.Kcal }) {
		t.Errorf("kcal shortfall not reported: %v", short)
	}
	for _, c := range short {
		if !(c.Norm > 0) {
			t.Errorf("shortfall without norm %+v", c)
		}
	}
	if kcal := res.Coverage[nutrition.Kcal].Percent; !(kcal > 0) || kcal >= 100*kcalMin {
		t.Errorf("kcal coverage %.1f%%, want between 0 and %.0f%%", kcal, 100*kcalMin)
	}
}

func TestPlanNotWorseThanBaseline(t *testing.T) {
	t.Parallel()
	p := loadUntimedPlanner(t)
	req := Request{Budget: 3000, Members: family()}
	plan, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	base, err := p.Baseline(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []nutrition.Nutrient{nutrition.Protein, nutrition.VitC} {
		got, ref := plan.Coverage[n].Percent, base.Coverage[n].Percent
		if got < ref {
			t.Errorf("%s: plan %.1f%%, baseline %.1f%%", n, got, ref)
		}
		if plan.Coverage[n].Short() {
			t.Errorf("%s: plan covers %.1f%% at budget %.0f", n, got, req.Budget)
		}
	}
}

func TestBaseline(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	req := Request{Budget: 3000, Members: family()}
	res, err := p.Baseline(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dishes) != 0 {
		t.Errorf("baseline has dishes: %v", res.Dishes)
	}
	if len(res.Purchases) == 0 {
		t.Fatal("baseline bought nothing")
	}
	if res.Total > req.Budget+moneyTol {
		t.Errorf("total %.2f exceeds budget", res.Total)
	}
	assertTotal(t, res)

	norm, err := p.norms.FamilyNorm(req.Members)
	if err != nil {
		t.Fatal(err)
	}
	kcalByCat := map[string]float64{}
	for _, pc := range res.Purchases {
		if !slices.Contains(baselineCategories, pc.Category) {
			t.Errorf("category %s is not a baseline category", pc.Category)
		}
		kcalByCat[pc.Category] += p.foods[pc.Category].Nutrients(pc.Grams)[nutrition.Kcal]
	}
	for cat, kcal := range kcalByCat {
		if kcal > baselineShare*norm[nutrition.Kcal]+moneyTol {
			t.Errorf("%s gives %.0f kcal, cap %.0f", cat, kcal, baselineShare*norm[nutrition.Kcal])
		}
	}
	kcal := res.Coverage[nutrition.Kcal].Percent
	if kcal < 100*kcalMin-moneyTol || kcal > 100*kcalMax+moneyTol {
		t.Errorf("kcal coverage %.1f%% outside corridor", kcal)
	}
}

func TestBaselineShareOfOwnEnergy(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	res, err := p.Baseline(t.Context(), Request{Budget: 300, Members: family()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Purchases) == 0 {
		t.Fatal("baseline bought nothing")
	}
	var total float64
	kcalByCat := map[string]float64{}
	for _, pc := range res.Purchases {
		k := p.foods[pc.Category].Nutrients(pc.Grams)[nutrition.Kcal]
		kcalByCat[pc.Category] += k
		total += k
	}
	for cat, kcal := range kcalByCat {
		if share := kcal / total; share > baselineShare+1e-6 {
			t.Errorf("%s gives %.1f%% of basket energy, cap %.0f%%",
				cat, 100*share, 100*baselineShare)
		}
	}
}

func TestBaselineExcludeDairy(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	res, err := p.Baseline(t.Context(), Request{
		Budget:  3000,
		Members: family(),
		Exclude: []recipes.Tag{recipes.Dairy},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, pc := range res.Purchases {
		if pc.Category == "butter" {
			t.Errorf("butter bought despite dairy exclusion")
		}
	}
}

func TestPlanRemoveDish(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	req := Request{Budget: 3000, Members: family()}
	res, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dishes) == 0 {
		t.Fatal("no dishes")
	}
	removed := res.Dishes[0].ID
	req.Removed = []string{removed}
	res, err = p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dishes) == 0 {
		t.Fatal("no dishes after removal")
	}
	for _, d := range res.Dishes {
		if d.ID == removed {
			t.Errorf("removed dish %s still in plan with %d portions", d.ID, d.Portions)
		}
	}
}

func TestPlanPinnedAndMaxRepeat(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	const pinned = "pea_soup"
	res, err := p.Plan(t.Context(), Request{
		Budget:    3000,
		Members:   family(),
		Pinned:    map[string]int{pinned: 5},
		MaxRepeat: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	limit := len(family())
	var found bool
	for _, d := range res.Dishes {
		if d.ID == pinned {
			found = true
			if d.Portions < 5 {
				t.Errorf("pinned dish has %d portions, want at least 5", d.Portions)
			}
			continue
		}
		if d.Portions > limit {
			t.Errorf("dish %s: %d portions, limit %d", d.ID, d.Portions, limit)
		}
	}
	if !found {
		t.Errorf("pinned dish %s missing", pinned)
	}
}

func TestPlanInvalidRequest(t *testing.T) {
	p := loadPlanner(t)
	p.solver = SolverFunc(func(highs.Problem) (highs.Solution, error) {
		t.Error("solver must not be called")
		return highs.Solution{}, nil
	})
	valid := func() Request { return Request{Budget: 1000, Members: family()} }
	tests := []struct {
		name   string
		mutate func(*Request)
	}{
		{"zero budget", func(r *Request) { r.Budget = 0 }},
		{"nan budget", func(r *Request) { r.Budget = math.NaN() }},
		{"inf budget", func(r *Request) { r.Budget = math.Inf(1) }},
		{"no members", func(r *Request) { r.Members = nil }},
		{"infant", func(r *Request) { r.Members[0].Age = 0 }},
		{"negative repeat", func(r *Request) { r.MaxRepeat = -1 }},
		{"unknown tag", func(r *Request) { r.Exclude = []recipes.Tag{"gluten"} }},
		{"unknown home", func(r *Request) { r.AtHome = map[string]float64{"caviar": 100} }},
		{"negative home", func(r *Request) { r.AtHome = map[string]float64{"rice": -1} }},
		{"unknown pinned", func(r *Request) { r.Pinned = map[string]int{"sushi": 1} }},
		{"negative pinned", func(r *Request) { r.Pinned = map[string]int{"pea_soup": -1} }},
		{"pinned excluded", func(r *Request) {
			r.Exclude = []recipes.Tag{recipes.Fish}
			r.Pinned = map[string]int{fishRecipe(t): 1}
		}},
		{"pinned over kcal cap", func(r *Request) { r.Pinned = map[string]int{"pea_soup": 500} }},
		{"unknown removed", func(r *Request) { r.Removed = []string{"sushi"} }},
		{"pinned removed", func(r *Request) {
			r.Removed = []string{"pea_soup"}
			r.Pinned = map[string]int{"pea_soup": 1}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := valid()
			tt.mutate(&req)
			_, err := p.Plan(t.Context(), req)
			if !errors.Is(err, ErrInvalidRequest) {
				t.Errorf("err = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestPlanEveryDishExcluded(t *testing.T) {
	p := loadPlanner(t)
	p.dishes = slices.DeleteFunc(p.dishes, func(d dish) bool { return len(d.recipe.Tags) == 0 })
	p.solver = SolverFunc(func(highs.Problem) (highs.Solution, error) {
		t.Error("solver must not be called")
		return highs.Solution{}, nil
	})
	_, err := p.Plan(t.Context(), Request{
		Budget:  1000,
		Members: family(),
		Exclude: []recipes.Tag{recipes.Fish, recipes.Meat, recipes.Dairy, recipes.Eggs},
	})
	if !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("err = %v, want ErrInvalidRequest", err)
	}
}

func TestPlanPinnedOverBudget(t *testing.T) {
	t.Parallel()
	p := loadPlanner(t)
	_, err := p.Plan(t.Context(), Request{
		Budget:  300,
		Members: family(),
		Pinned:  map[string]int{"pea_soup": 20},
	})
	if !errors.Is(err, ErrInvalidRequest) || !errors.Is(err, ErrNoSolution) {
		t.Errorf("err = %v, want ErrInvalidRequest wrapping ErrNoSolution", err)
	}
}

func TestPlanCanceledDuringSolve(t *testing.T) {
	p := loadPlanner(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		cancel()
		return highs.Solve(pr)
	})
	_, err := p.Plan(ctx, Request{Budget: 300, Members: family()})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestPlanDeadlineCutSolverIsNotNoSolution(t *testing.T) {
	p := loadUntimedPlanner(t)
	slow := errors.New("slow")
	ctx, cancel := context.WithTimeoutCause(t.Context(), 50*time.Millisecond, slow)
	defer cancel()
	var limit time.Duration
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		limit = pr.Options.TimeLimit
		return highs.Solution{Status: highs.StatusTimeLimit}, nil
	})
	_, err := p.Plan(ctx, Request{Budget: 3000, Members: family()})
	if limit <= 0 || limit > 50*time.Millisecond {
		t.Errorf("solver time limit = %v, want cut to the deadline", limit)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if errors.Is(err, ErrNoSolution) {
		t.Errorf("err = %v, deadline cut must not be ErrNoSolution", err)
	}
	if !errors.Is(context.Cause(ctx), slow) {
		t.Errorf("cause = %v, want %v", context.Cause(ctx), slow)
	}
}

func TestPlanAcceptsStoppedEarlySolution(t *testing.T) {
	p := loadPlanner(t)
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		return highs.Solution{
			Status:   highs.StatusSolutionLimit,
			ColValue: make([]float64, len(pr.Cost)),
		}, nil
	})
	req := Request{Budget: 1000, Members: family()}
	for name, solve := range map[string]func(context.Context, Request) (Result, error){
		"plan": p.Plan, "baseline": p.Baseline,
	} {
		res, err := solve(t.Context(), req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(res.Dishes) != 0 || len(res.Purchases) != 0 || res.Total != 0 {
			t.Errorf("%s: zero solution gave %+v", name, res)
		}
		if res.Optimal {
			t.Errorf("%s: stopped-early solution reported as optimal", name)
		}
	}
}

func TestPlanReportsOptimal(t *testing.T) {
	p := loadPlanner(t)
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		return highs.Solution{
			Status:   highs.StatusOptimal,
			ColValue: make([]float64, len(pr.Cost)),
		}, nil
	})
	req := Request{Budget: 1000, Members: family()}
	for name, solve := range map[string]func(context.Context, Request) (Result, error){
		"plan": p.Plan, "baseline": p.Baseline,
	} {
		res, err := solve(t.Context(), req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !res.Optimal {
			t.Errorf("%s: optimal solution reported as not optimal", name)
		}
	}
}

func TestPlanReportsGap(t *testing.T) {
	p := loadPlanner(t)
	var calls int
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		calls++
		sol, err := highs.Solve(pr)
		if calls == 1 {
			sol.Gap = 0.004
		} else {
			sol.Status = highs.StatusTimeLimit
			sol.Gap = 0.3
		}
		return sol, err
	})
	res, err := p.Plan(t.Context(), Request{Budget: 3000, Members: family()})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("solver calls = %d, want the norms phase and the price phase", calls)
	}
	if res.Gap != 0.004 || res.Optimal {
		t.Errorf("gap = %v, optimal = %v, want the norms phase gap 0.004 "+
			"and not optimal", res.Gap, res.Optimal)
	}
}

func TestPlanHugeMaxRepeat(t *testing.T) {
	p := loadPlanner(t)
	var upper []float64
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		upper = slices.Clone(pr.ColUpper)
		return highs.Solution{Status: highs.StatusInfeasible}, nil
	})
	req := Request{Budget: 1000, Members: family(), MaxRepeat: math.MaxInt/2 + 1}
	if _, err := p.Plan(t.Context(), req); !errors.Is(err, ErrNoSolution) {
		t.Fatalf("err = %v, want ErrNoSolution", err)
	}
	if len(upper) < len(p.dishes) {
		t.Fatalf("solver got %d columns, want at least %d", len(upper), len(p.dishes))
	}
	for i, up := range upper[:len(p.dishes)] {
		if !(up > 0) {
			t.Errorf("dish column %d: upper bound %v, want positive", i, up)
		}
	}
}

func TestPlanPinnedSolverGaveUp(t *testing.T) {
	p := loadPlanner(t)
	p.solver = SolverFunc(func(highs.Problem) (highs.Solution, error) {
		return highs.Solution{Status: highs.StatusTimeLimit}, nil
	})
	_, err := p.Plan(t.Context(), Request{
		Budget:  3000,
		Members: family(),
		Pinned:  map[string]int{"pea_soup": 1},
	})
	if !errors.Is(err, ErrNoSolution) {
		t.Fatalf("err = %v, want ErrNoSolution", err)
	}
	if errors.Is(err, ErrInvalidRequest) {
		t.Errorf("err = %v, solver giving up must not be an invalid request", err)
	}
}

func TestPlanCanceled(t *testing.T) {
	p := loadPlanner(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := Request{Budget: 1000, Members: family()}
	if _, err := p.Plan(ctx, req); !errors.Is(err, context.Canceled) {
		t.Errorf("plan err = %v, want context.Canceled", err)
	}
	if _, err := p.Baseline(ctx, req); !errors.Is(err, context.Canceled) {
		t.Errorf("baseline err = %v, want context.Canceled", err)
	}
}

func TestPlanSolverFailures(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name   string
		solver SolverFunc
		want   error
	}{
		{"error", func(highs.Problem) (highs.Solution, error) {
			return highs.Solution{}, boom
		}, boom},
		{"infeasible", func(highs.Problem) (highs.Solution, error) {
			return highs.Solution{Status: highs.StatusInfeasible}, nil
		}, ErrNoSolution},
		{"short solution", func(highs.Problem) (highs.Solution, error) {
			return highs.Solution{Status: highs.StatusOptimal, ColValue: []float64{1}}, nil
		}, ErrNoSolution},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := loadPlanner(t)
			p.solver = tt.solver
			req := Request{Budget: 1000, Members: family()}
			if _, err := p.Plan(t.Context(), req); !errors.Is(err, tt.want) {
				t.Errorf("plan err = %v, want %v", err, tt.want)
			}
			if _, err := p.Baseline(t.Context(), req); !errors.Is(err, tt.want) {
				t.Errorf("baseline err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPlanSecondPhaseLowersCost(t *testing.T) {
	req := Request{
		Budget:  10000,
		Members: family(),
		Exclude: []recipes.Tag{recipes.Dairy},
	}
	p := loadUntimedPlanner(t)
	var calls int
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		calls++
		if calls > 1 {
			return highs.Solution{Status: highs.StatusTimeLimit}, nil
		}
		return highs.Solve(pr)
	})
	first, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("solver calls = %d, want 2", calls)
	}

	p.solver = SolverFunc(highs.Solve)
	got, err := p.Plan(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Shortfalls()) == 0 {
		t.Fatal("want a shortfall so that the second phase runs")
	}
	if !(got.Total < first.Total-moneyTol) {
		t.Errorf("total = %.2f, want below first phase %.2f", got.Total, first.Total)
	}
	if s, f := weightedShortfall(got), weightedShortfall(first); s > f+1e-4 {
		t.Errorf("weighted shortfall = %v, first phase %v", s, f)
	}
}

func TestPlanSecondPhaseKeepsShortfall(t *testing.T) {
	p := loadPlanner(t)
	var probs []highs.Problem
	var first highs.Solution
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		probs = append(probs, pr)
		sol, err := highs.Solve(pr)
		if len(probs) == 1 {
			first = sol
		}
		return sol, err
	})
	if _, err := p.Plan(t.Context(), Request{Budget: 300, Members: family()}); err != nil {
		t.Fatal(err)
	}
	if len(probs) != 2 {
		t.Fatalf("solver calls = %d, want 2", len(probs))
	}
	one, two := probs[0], probs[1]
	if one.Start != nil {
		t.Error("first phase must not get a start")
	}
	if !slices.Equal(two.Start, first.ColValue) {
		t.Error("second phase must start from the first phase solution")
	}
	if len(two.RowLower) != len(one.RowLower)+1 {
		t.Fatalf("second phase rows = %d, want %d", len(two.RowLower), len(one.RowLower)+1)
	}
	var short float64
	for j, c := range one.Cost {
		if !one.Integrality[j] {
			short += c * first.ColValue[j]
			if two.Cost[j] != 0 {
				t.Errorf("column %d: second phase shortfall cost %v, want 0", j, two.Cost[j])
			}
		} else if two.Cost[j] != c {
			t.Errorf("column %d: second phase price cost %v, want %v", j, two.Cost[j], c)
		}
	}
	if up := two.RowUpper[len(two.RowUpper)-1]; up < short || up > short+1e-3 {
		t.Errorf("shortfall cap = %v, want just above %v", up, short)
	}
}

func TestPlanSkipsSecondPhaseWhenCovered(t *testing.T) {
	p := loadUntimedPlanner(t)
	var calls int
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		calls++
		return highs.Solve(pr)
	})
	res, err := p.Plan(t.Context(), Request{Budget: 6000, Members: family()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Shortfalls()) != 0 {
		t.Fatalf("want full coverage, got shortfalls %+v", res.Shortfalls())
	}
	if calls != 1 {
		t.Errorf("solver calls = %d, want 1", calls)
	}
}

func weightedShortfall(r Result) float64 {
	var s float64
	for _, c := range r.Coverage {
		if c.Norm > 0 && c.Percent < c.Target {
			s += weight(c.Nutrient) * (c.Target - c.Percent) / 100
		}
	}
	return s
}

func TestPlanPassesSolverOptions(t *testing.T) {
	p := loadPlanner(t)
	var got []highs.Options
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		got = append(got, pr.Options)
		return highs.Solve(pr)
	})
	if _, err := p.Plan(t.Context(), Request{Budget: 300, Members: family()}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("solver calls = %d, want 2", len(got))
	}
	want := highs.Options{
		TimeLimit:   time.Duration(firstPhaseShare * float64(solveTimeLimit)),
		MIPRelGap:   mipRelGap,
		MIPMaxNodes: mipMaxNodes,
	}
	if got[0] != want {
		t.Errorf("first phase options = %+v, want %+v", got[0], want)
	}
	second := got[1]
	if second.MIPRelGap != mipRelGap || second.MIPMaxNodes != mipMaxNodes {
		t.Errorf("second phase options = %+v, want gap and nodes of %+v", second, want)
	}
	lo, hi := solveTimeLimit/10, solveTimeLimit
	if second.TimeLimit < lo || second.TimeLimit > hi {
		t.Errorf("second phase time limit = %v, want within [%v, %v]",
			second.TimeLimit, lo, hi)
	}
}

func TestNewPlannerInvalidData(t *testing.T) {
	foods, err := nutrition.LoadFoods(nutrientsPath)
	if err != nil {
		t.Fatal(err)
	}
	norms, err := nutrition.LoadNorms(normsPath)
	if err != nil {
		t.Fatal(err)
	}
	book, err := recipes.Parse([]byte(`
recipes:
  - id: buckwheat_plain
    name: Гречка
    cookware: pot
    minutes: 20
    steps: [Сварите гречку., Посолите.]
    ingredients:
      buckwheat: 80
      salt: 1
`))
	if err != nil {
		t.Fatal(err)
	}
	item := func(id, cat, unit string) catalog.Item {
		return catalog.Item{ID: id, Category: cat, Name: id, PackSize: 1000, PackUnit: unit, Price: 50}
	}
	tests := []struct {
		name  string
		items []catalog.Item
		book  []recipes.Recipe
		norms *nutrition.Norms
	}{
		{"unknown unit", []catalog.Item{item("b", "buckwheat", "кг"), item("s", "salt", "г")}, book, norms},
		{"piece without weight", []catalog.Item{
			item("b", "buckwheat", "шт"), item("s", "salt", "г"),
		}, book, norms},
		{"category not sold", []catalog.Item{item("b", "buckwheat", "г")}, book, norms},
		{"no recipes", []catalog.Item{item("b", "buckwheat", "г")}, nil, norms},
		{"nil norms", []catalog.Item{item("b", "buckwheat", "г")}, book, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPlanner(catalog.Catalog{Items: tt.items}, foods, tt.norms, tt.book, nil)
			if !errors.Is(err, ErrInvalidData) {
				t.Errorf("err = %v, want ErrInvalidData", err)
			}
		})
	}

	p, err := NewPlanner(catalog.Catalog{Items: []catalog.Item{
		item("b", "buckwheat", "г"), item("s", "salt", "г"),
		{ID: "e", Category: "eggs", Name: "e", PackSize: 10, PackUnit: "шт", Price: 100},
	}}, foods, norms, book, nil)
	if err != nil {
		t.Fatal(err)
	}
	eggs := p.products[2]
	if want := 10 * foods["eggs"].PieceG; eggs.grams != want {
		t.Errorf("egg pack grams = %v, want %v", eggs.grams, want)
	}
}

func assertTotal(t *testing.T, res Result) {
	t.Helper()
	var sum float64
	for _, pc := range res.Purchases {
		if pc.Packs <= 0 {
			t.Errorf("purchase %s with %d packs", pc.Name, pc.Packs)
		}
		if math.Abs(pc.Cost-pc.Price*float64(pc.Packs)) > moneyTol {
			t.Errorf("purchase %s: cost %.2f != %d x %.2f", pc.Name, pc.Cost, pc.Packs, pc.Price)
		}
		sum += pc.Cost
	}
	if math.Abs(sum-res.Total) > moneyTol {
		t.Errorf("total %.2f, sum of purchases %.2f", res.Total, sum)
	}
}

func assertIngredientsBought(t *testing.T, p *Planner, res Result, home map[string]float64) {
	t.Helper()
	need := map[string]float64{}
	for _, d := range res.Dishes {
		for _, in := range recipeByID(t, d.ID).Ingredients {
			need[in.Category] += in.Grams * float64(d.Portions)
		}
	}
	have := maps.Clone(home)
	if have == nil {
		have = map[string]float64{}
	}
	for _, pc := range res.Purchases {
		have[pc.Category] += pc.Grams
	}
	for cat, g := range need {
		if have[cat] < g-1e-6 {
			t.Errorf("%s: need %.0f g, have %.0f g", cat, g, have[cat])
		}
	}
}

func recipeByID(t *testing.T, id string) recipes.Recipe {
	t.Helper()
	book, err := recipes.Load(recipesPath)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(book, func(r recipes.Recipe) bool { return r.ID == id })
	if i < 0 {
		t.Fatalf("recipe %s not found", id)
	}
	return book[i]
}

func fishRecipe(t *testing.T) string {
	t.Helper()
	book, err := recipes.Load(recipesPath)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(book, func(r recipes.Recipe) bool { return r.HasTag(recipes.Fish) })
	if i < 0 {
		t.Fatal("no fish recipe")
	}
	return book[i].ID
}

func TestUndominated(t *testing.T) {
	pr := func(id, cat string, grams, price float64) product {
		return product{item: catalog.Item{ID: id, Category: cat, Price: price}, grams: grams}
	}
	got := undominated([]product{
		pr("big_cheap", "rice", 1000, 60),
		pr("small_dear", "rice", 900, 70),
		pr("small_cheap", "rice", 500, 30),
		pr("twin_b", "milk", 1000, 80),
		pr("twin_a", "milk", 1000, 80),
		pr("other_cat", "salt", 500, 100),
	})
	var ids []string
	for _, p := range got {
		ids = append(ids, p.item.ID)
	}
	want := []string{"big_cheap", "small_cheap", "twin_a", "other_cat"}
	if !slices.Equal(ids, want) {
		t.Errorf("undominated = %v, want %v", ids, want)
	}
}

func TestBaselineKeepsDominatedPacks(t *testing.T) {
	p := loadPlanner(t)
	if len(p.planProds) >= len(p.products) {
		t.Fatalf("plan products %d, catalog %d: want some packs dropped for the plan",
			len(p.planProds), len(p.products))
	}
	var cols int
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		cols = len(pr.Cost)
		return highs.Solution{Status: highs.StatusInfeasible}, nil
	})
	if _, err := p.Baseline(t.Context(), Request{Budget: 3000, Members: family()}); err == nil {
		t.Fatal("want an error from the infeasible solver")
	}
	var want int
	for _, pr := range p.products {
		if slices.Contains(baselineCategories, pr.item.Category) {
			want++
		}
	}
	if cols != want+1 {
		t.Errorf("baseline model has %d columns, want %d products and one slack", cols, want)
	}
}

func TestPlanCapsSolverTimeByDeadline(t *testing.T) {
	p := loadPlanner(t)
	var got []time.Duration
	p.solver = SolverFunc(func(pr highs.Problem) (highs.Solution, error) {
		got = append(got, pr.Options.TimeLimit)
		return highs.Solve(pr)
	})
	limit := 300 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	_, _ = p.Plan(ctx, Request{Budget: 3000, Members: family()})
	if len(got) == 0 {
		t.Fatal("solver was not called")
	}
	for i, tl := range got {
		if tl <= 0 || tl > limit {
			t.Errorf("solve %d time limit = %v, want within (0, %v]", i, tl, limit)
		}
	}
}

func TestSetTimeLimit(t *testing.T) {
	p := &Planner{options: highs.Options{TimeLimit: solveTimeLimit}}
	p.SetTimeLimit(0)
	if p.options.TimeLimit != solveTimeLimit {
		t.Errorf("zero limit changed TimeLimit to %v", p.options.TimeLimit)
	}
	p.SetTimeLimit(6 * time.Second)
	if p.options.TimeLimit != 6*time.Second {
		t.Errorf("TimeLimit = %v, want 6s", p.options.TimeLimit)
	}
}
