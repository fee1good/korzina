package basket

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/highs"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

var (
	ErrInvalidRequest = errors.New("invalid request")
	ErrInvalidData    = errors.New("invalid planner data")
	ErrNoSolution     = errors.New("no solution")
)

const (
	DefaultMaxRepeat = 4

	kcalMin       = 0.90
	kcalMax       = 1.15
	baselineShare = 0.30
	costWeight    = 1e-3
	kcalWeight    = 10
	proteinWeight = 3
	calciumWeight = 2
	otherWeight   = 1
	brandShare    = 0.03

	solveTimeLimit  = 1800 * time.Millisecond
	firstPhaseShare = 0.75
	mipRelGap       = 0.005
	mipMaxNodes     = 5000
	shortfallTol    = 1e-6
	moneyEps        = 1e-6
)

var baselineCategories = []string{
	"buckwheat", "rice", "millet", "oat_flakes", "pearl_barley",
	"pasta", "bread_rye", "loaf", "sugar", "sunflower_oil", "butter",
}

type Solver interface {
	Solve(highs.Problem) (highs.Solution, error)
}

type SolverFunc func(highs.Problem) (highs.Solution, error)

func (f SolverFunc) Solve(p highs.Problem) (highs.Solution, error) {
	return f(p)
}

type Request struct {
	Budget    float64
	Members   []nutrition.Member
	Exclude   []recipes.Tag
	AtHome    map[string]float64
	Pinned    map[string]int
	Removed   []string
	MaxRepeat int
}

type Dish struct {
	ID       string
	Name     string
	Portions int
}

type Purchase struct {
	ItemID   string
	Name     string
	Category string
	Packs    int
	PackSize float64
	PackUnit string
	Grams    float64
	Price    float64
	Cost     float64
}

type Coverage struct {
	Nutrient nutrition.Nutrient
	Amount   float64
	Norm     float64
	Percent  float64
	Target   float64
}

func (c Coverage) Short() bool {
	return c.Percent < c.Target-1e-6
}

type Result struct {
	Budget    float64
	Optimal   bool
	Gap       float64
	Total     float64
	Dishes    []Dish
	Purchases []Purchase
	Coverage  []Coverage
}

func (r Result) Shortfalls() []Coverage {
	var out []Coverage
	for _, c := range r.Coverage {
		if c.Short() {
			out = append(out, c)
		}
	}
	return out
}

type dish struct {
	recipe    recipes.Recipe
	nutrients nutrition.Vector
}

type product struct {
	item  catalog.Item
	grams float64
}

type Planner struct {
	solver     Solver
	norms      *nutrition.Norms
	foods      nutrition.Foods
	dishes     []dish
	products   []product
	planProds  []product
	categories map[string]bool
	options    highs.Options
}

func NewPlanner(
	cat catalog.Catalog,
	foods nutrition.Foods,
	norms *nutrition.Norms,
	book []recipes.Recipe,
	solver Solver,
) (*Planner, error) {
	if norms == nil {
		return nil, fmt.Errorf("%w: nil norms", ErrInvalidData)
	}
	if solver == nil {
		solver = SolverFunc(highs.Solve)
	}
	p := &Planner{
		solver:     solver,
		norms:      norms,
		foods:      foods,
		categories: map[string]bool{},
		options: highs.Options{
			TimeLimit:   solveTimeLimit,
			MIPRelGap:   mipRelGap,
			MIPMaxNodes: mipMaxNodes,
		},
	}
	var errs []error
	for _, it := range cat.Items {
		g, err := packGrams(it, foods)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		p.products = append(p.products, product{item: it, grams: g})
		p.categories[it.Category] = true
	}
	for _, r := range book {
		v, err := r.Nutrients(foods)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, in := range r.Ingredients {
			if !p.categories[in.Category] {
				errs = append(errs, fmt.Errorf(
					"%w: recipe %q: category %q is not sold",
					ErrInvalidData, r.ID, in.Category))
			}
		}
		p.dishes = append(p.dishes, dish{recipe: r, nutrients: v})
	}
	if len(p.dishes) == 0 {
		errs = append(errs, fmt.Errorf("%w: no recipes", ErrInvalidData))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	p.planProds = undominated(p.products)
	return p, nil
}

func (p *Planner) SetTimeLimit(d time.Duration) {
	if d > 0 {
		p.options.TimeLimit = d
	}
}

func undominated(prods []product) []product {
	return slices.DeleteFunc(slices.Clone(prods), func(a product) bool {
		return slices.ContainsFunc(prods, func(b product) bool {
			return dominates(b, a)
		})
	})
}

func dominates(b, a product) bool {
	if b.item.ID == a.item.ID || b.item.Category != a.item.Category ||
		b.grams < a.grams || b.item.Price > a.item.Price {
		return false
	}
	return b.grams > a.grams || b.item.Price < a.item.Price || b.item.ID < a.item.ID
}

func packGrams(it catalog.Item, foods nutrition.Foods) (float64, error) {
	switch it.PackUnit {
	case "г", "мл":
		return it.PackSize, nil
	case "шт":
		f, ok := foods[it.Category]
		if !ok || !(f.PieceG > 0) {
			return 0, fmt.Errorf(
				"%w: item %q: no piece weight for category %q",
				ErrInvalidData, it.ID, it.Category)
		}
		return it.PackSize * f.PieceG, nil
	default:
		return 0, fmt.Errorf(
			"%w: item %q: unknown pack unit %q", ErrInvalidData, it.ID, it.PackUnit)
	}
}

func (p *Planner) Plan(ctx context.Context, req Request) (Result, error) {
	norm, err := p.prepare(ctx, req)
	if err != nil {
		return Result{}, err
	}

	var dishes []dish
	for _, d := range p.dishes {
		if !excluded(d.recipe, req.Exclude) &&
			!slices.Contains(req.Removed, d.recipe.ID) {
			dishes = append(dishes, d)
		}
	}
	if len(dishes) == 0 {
		return Result{}, fmt.Errorf("%w: every dish is excluded", ErrInvalidRequest)
	}
	if err := p.checkPinned(req, dishes, norm); err != nil {
		return Result{}, err
	}

	repeat := cmp.Or(req.MaxRepeat, DefaultMaxRepeat)
	limit := float64(repeat) * float64(len(req.Members))

	m := newModel()
	xs := make([]int, len(dishes))
	for i, d := range dishes {
		pin := float64(req.Pinned[d.recipe.ID])
		xs[i] = m.addCol(0, pin, max(limit, pin), true)
	}

	need := map[string]float64{}
	for i, d := range dishes {
		for _, in := range d.recipe.Ingredients {
			need[in.Category] += in.Grams * m.upper[xs[i]]
		}
	}
	used := map[string]bool{}
	for cat, g := range need {
		used[cat] = g > req.AtHome[cat]
	}
	prods, ys := addProducts(&m, p.planProds, req.Budget, used, func(pr product) float64 {
		return math.Ceil((need[pr.item.Category] - req.AtHome[pr.item.Category]) / pr.grams)
	})

	for _, cat := range slices.Sorted(maps.Keys(used)) {
		terms := []term{}
		for j, pr := range prods {
			if pr.item.Category == cat {
				terms = append(terms, term{ys[j], pr.grams})
			}
		}
		for i, d := range dishes {
			terms = append(terms, term{xs[i], -d.recipe.Grams(cat)})
		}
		m.addRow(-req.AtHome[cat], highs.Inf, terms)
	}

	for n := range nutrition.NumNutrients {
		terms := make([]term, len(dishes))
		for i, d := range dishes {
			terms[i] = term{xs[i], d.nutrients[n]}
		}
		addNutrientRow(&m, n, norm[n], terms)
	}

	sol, optimal, err := p.solve(ctx, m)
	if se, ok := errors.AsType[*solveError](err); ok && se.infeasible() &&
		len(req.Pinned) > 0 {
		return Result{}, fmt.Errorf(
			"%w: pinned dishes do not fit the budget: %w", ErrInvalidRequest, err)
	}
	if err != nil {
		return Result{}, err
	}

	res := Result{Budget: req.Budget, Optimal: optimal, Gap: sol.Gap}
	var eaten nutrition.Vector
	want := map[string]float64{}
	for i, d := range dishes {
		k := roundCount(sol.ColValue[xs[i]])
		if k == 0 {
			continue
		}
		for _, in := range d.recipe.Ingredients {
			want[in.Category] += in.Grams * float64(k)
		}
		res.Dishes = append(res.Dishes, Dish{
			ID:       d.recipe.ID,
			Name:     d.recipe.Name,
			Portions: k,
		})
		eaten = eaten.Add(d.nutrients.Scale(float64(k)))
	}
	slices.SortFunc(res.Dishes, func(a, b Dish) int {
		return cmp.Or(cmp.Compare(b.Portions, a.Portions), cmp.Compare(a.ID, b.ID))
	})
	for cat, g := range req.AtHome {
		want[cat] -= g
	}
	packs := mergeBrands(prods, packCounts(ys, sol), want, req.Budget)
	res.Purchases, res.Total = purchases(prods, packs)
	res.Coverage = coverage(eaten, norm)
	return res, nil
}

func (p *Planner) Baseline(ctx context.Context, req Request) (Result, error) {
	norm, err := p.prepare(ctx, req)
	if err != nil {
		return Result{}, err
	}

	allowed := map[string]bool{}
	for _, cat := range baselineCategories {
		if !p.categories[cat] {
			continue
		}
		if t, ok := recipes.TagOf(cat); ok && slices.Contains(req.Exclude, t) {
			continue
		}
		allowed[cat] = true
	}
	if len(allowed) == 0 {
		return Result{}, fmt.Errorf(
			"%w: every baseline category is excluded", ErrInvalidRequest)
	}

	m := newModel()
	prods, ys := addProducts(&m, p.products, req.Budget, allowed, func(pr product) float64 {
		perPack := p.foods[pr.item.Category].Nutrients(pr.grams)[nutrition.Kcal]
		if !(perPack > 0) {
			return 0
		}
		return math.Ceil(baselineShare * norm[nutrition.Kcal] / perPack)
	})

	gives := func(pr product, n nutrition.Nutrient) float64 {
		return p.foods[pr.item.Category].Nutrients(pr.grams)[n]
	}
	share := max(baselineShare, 1/float64(len(allowed)))
	for _, cat := range slices.Sorted(maps.Keys(allowed)) {
		var abs, rel []term
		for j, pr := range prods {
			k := gives(pr, nutrition.Kcal)
			if pr.item.Category == cat {
				abs = append(abs, term{ys[j], k})
				rel = append(rel, term{ys[j], (1 - share) * k})
			} else {
				rel = append(rel, term{ys[j], -share * k})
			}
		}
		m.addRow(-highs.Inf, baselineShare*norm[nutrition.Kcal], abs)
		m.addRow(-highs.Inf, 0, rel)
	}

	kcal := make([]term, len(prods))
	for j, pr := range prods {
		kcal[j] = term{ys[j], gives(pr, nutrition.Kcal)}
	}
	addNutrientRow(&m, nutrition.Kcal, norm[nutrition.Kcal], kcal)

	sol, optimal, err := p.solve(ctx, m)
	if err != nil {
		return Result{}, err
	}

	res := Result{Budget: req.Budget, Optimal: optimal, Gap: sol.Gap}
	res.Purchases, res.Total = purchases(prods, packCounts(ys, sol))
	var bought nutrition.Vector
	for _, pc := range res.Purchases {
		bought = bought.Add(p.foods[pc.Category].Nutrients(pc.Grams))
	}
	res.Coverage = coverage(bought, norm)
	return res, nil
}

func (p *Planner) prepare(ctx context.Context, req Request) (nutrition.Vector, error) {
	if err := ctx.Err(); err != nil {
		return nutrition.Vector{}, err
	}
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+format,
			append([]any{ErrInvalidRequest}, args...)...))
	}
	if !(req.Budget > 0) || math.IsInf(req.Budget, 0) {
		fail("budget must be a positive number, got %v", req.Budget)
	}
	if len(req.Members) == 0 {
		fail("no family members")
	}
	if req.MaxRepeat < 0 {
		fail("max repeat must not be negative, got %d", req.MaxRepeat)
	}
	for _, t := range req.Exclude {
		if _, ok := recipes.ParseTag(string(t)); !ok {
			fail("unknown exclude tag %q", t)
		}
	}
	for _, cat := range slices.Sorted(maps.Keys(req.AtHome)) {
		g := req.AtHome[cat]
		switch {
		case !p.categories[cat]:
			fail("unknown at-home category %q", cat)
		case !(g >= 0) || math.IsInf(g, 0):
			fail("at-home %q: grams must be non-negative, got %v", cat, g)
		}
	}
	for _, id := range req.Removed {
		if !slices.ContainsFunc(p.dishes, func(d dish) bool { return d.recipe.ID == id }) {
			fail("unknown removed dish %q", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(req.Pinned)) {
		if req.Pinned[id] < 0 {
			fail("pinned %q: portions must not be negative, got %d", id, req.Pinned[id])
		}
	}
	norm, err := p.norms.FamilyNorm(req.Members)
	if err != nil {
		errs = append(errs, fmt.Errorf("%w: %w", ErrInvalidRequest, err))
	}
	return norm, errors.Join(errs...)
}

func (p *Planner) checkPinned(req Request, allowed []dish, norm nutrition.Vector) error {
	var errs []error
	var kcal float64
	for _, id := range slices.Sorted(maps.Keys(req.Pinned)) {
		i := slices.IndexFunc(allowed, func(d dish) bool { return d.recipe.ID == id })
		if i >= 0 {
			kcal += float64(req.Pinned[id]) * allowed[i].nutrients[nutrition.Kcal]
			continue
		}
		if slices.ContainsFunc(p.dishes, func(d dish) bool { return d.recipe.ID == id }) {
			errs = append(errs, fmt.Errorf(
				"%w: pinned dish %q is excluded or removed", ErrInvalidRequest, id))
			continue
		}
		errs = append(errs, fmt.Errorf(
			"%w: unknown pinned dish %q", ErrInvalidRequest, id))
	}
	if limit := kcalMax * norm[nutrition.Kcal]; kcal > limit {
		errs = append(errs, fmt.Errorf(
			"%w: pinned dishes give %.0f kcal, over the %.0f%% cap of %.0f kcal",
			ErrInvalidRequest, kcal, 100*kcalMax, limit))
	}
	return errors.Join(errs...)
}

func addProducts(
	m *model, all []product, budget float64, cats map[string]bool,
	bound func(product) float64,
) ([]product, []int) {
	var prods []product
	var ys []int
	var budgetRow []term
	for _, pr := range all {
		if !cats[pr.item.Category] {
			continue
		}
		price := pr.item.Price
		up := min(math.Floor(budget/price), max(bound(pr), 0))
		col := m.addCol(costWeight*price/budget, 0, up, true)
		prods = append(prods, pr)
		ys = append(ys, col)
		budgetRow = append(budgetRow, term{col, price})
	}
	m.addRow(-highs.Inf, budget, budgetRow)
	return prods, ys
}

func addNutrientRow(m *model, n nutrition.Nutrient, norm float64, terms []term) {
	if !(norm > 0) {
		return
	}
	target := norm
	if n == nutrition.Kcal {
		target = kcalMin * norm
		m.addRow(-highs.Inf, kcalMax*norm, terms)
	}
	s := m.addSlack(weight(n))
	m.addRow(target, highs.Inf, append(slices.Clone(terms), term{s, norm}))
}

func weight(n nutrition.Nutrient) float64 {
	switch n {
	case nutrition.Kcal:
		return kcalWeight
	case nutrition.Protein:
		return proteinWeight
	case nutrition.Ca:
		return calciumWeight
	default:
		return otherWeight
	}
}

type solveError struct {
	status  highs.ModelStatus
	clipped bool
}

func (e *solveError) Error() string {
	return fmt.Sprintf("%v: solver status %s", ErrNoSolution, e.status)
}

func (e *solveError) Unwrap() error {
	return ErrNoSolution
}

func (e *solveError) infeasible() bool {
	return e.status == highs.StatusInfeasible ||
		e.status == highs.StatusUnboundedOrInfeasible
}

func (p *Planner) solve(ctx context.Context, m model) (highs.Solution, bool, error) {
	began := time.Now()
	first := p.options
	first.TimeLimit = time.Duration(firstPhaseShare * float64(p.options.TimeLimit))
	sol, err := p.run(ctx, m, nil, first)
	if se, ok := errors.AsType[*solveError](err); ok && se.clipped &&
		se.status == highs.StatusTimeLimit {
		<-ctx.Done()
		return highs.Solution{}, false, ctx.Err()
	}
	if err != nil {
		return highs.Solution{}, false, err
	}
	optimal := sol.Status == highs.StatusOptimal
	short := m.shortfall(sol.ColValue)
	if !(short > shortfallTol) {
		return sol, optimal, nil
	}
	second := p.options
	if second.TimeLimit > 0 {
		second.TimeLimit = max(p.options.TimeLimit-time.Since(began),
			p.options.TimeLimit/10)
	}
	cheaper, err := p.run(ctx, m.priceOnly(short+shortfallTol*(1+short)),
		sol.ColValue, second)
	if errors.Is(err, ErrNoSolution) {
		return sol, false, nil
	}
	if err != nil {
		return highs.Solution{}, false, err
	}
	cheaper.Gap = sol.Gap
	return cheaper, optimal && cheaper.Status == highs.StatusOptimal, nil
}

func (p *Planner) run(
	ctx context.Context, m model, start []float64, opts highs.Options,
) (highs.Solution, error) {
	if err := ctx.Err(); err != nil {
		return highs.Solution{}, err
	}
	var clipped bool
	if deadline, ok := ctx.Deadline(); ok {
		left := max(time.Until(deadline), time.Millisecond)
		if opts.TimeLimit == 0 || left < opts.TimeLimit {
			opts.TimeLimit = left
			clipped = true
		}
	}
	prob := m.problem()
	prob.Start = start
	prob.Options = opts
	sol, err := p.solver.Solve(prob)
	if err != nil {
		return highs.Solution{}, fmt.Errorf("solve basket: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return highs.Solution{}, err
	}
	if sol.ColValue == nil {
		return highs.Solution{}, &solveError{status: sol.Status, clipped: clipped}
	}
	if len(sol.ColValue) != len(m.cost) {
		return highs.Solution{}, fmt.Errorf(
			"%w: solver returned %d columns, want %d",
			ErrNoSolution, len(sol.ColValue), len(m.cost))
	}
	return sol, nil
}

func packCounts(ys []int, sol highs.Solution) []int {
	out := make([]int, len(ys))
	for j, y := range ys {
		out[j] = roundCount(sol.ColValue[y])
	}
	return out
}

type merge struct {
	cat   string
	keep  int
	packs int
	extra float64
}

func mergeBrands(
	prods []product, packs []int, want map[string]float64, budget float64,
) []int {
	spent := map[string]float64{}
	brands := map[string]int{}
	var total float64
	for j, pr := range prods {
		if packs[j] > 0 {
			cost := pr.item.Price * float64(packs[j])
			spent[pr.item.Category] += cost
			brands[pr.item.Category]++
			total += cost
		}
	}
	var merges []merge
	for _, cat := range slices.Sorted(maps.Keys(brands)) {
		if brands[cat] < 2 || !(want[cat] > 0) {
			continue
		}
		best := merge{cat: cat, keep: -1}
		for j, pr := range prods {
			if pr.item.Category != cat {
				continue
			}
			k := int(math.Ceil(want[cat]/pr.grams - shortfallTol))
			extra := pr.item.Price*float64(k) - spent[cat]
			if best.keep < 0 || extra < best.extra {
				best = merge{cat: cat, keep: j, packs: k, extra: extra}
			}
		}
		merges = append(merges, best)
	}
	slices.SortStableFunc(merges, func(a, b merge) int {
		return cmp.Compare(a.extra, b.extra)
	})
	out := slices.Clone(packs)
	allowance := brandShare * total
	for _, mg := range merges {
		if mg.extra > allowance+moneyEps || total+mg.extra > budget+moneyEps {
			continue
		}
		for j, pr := range prods {
			if pr.item.Category == mg.cat {
				out[j] = 0
			}
		}
		out[mg.keep] = mg.packs
		allowance -= max(mg.extra, 0)
		total += mg.extra
	}
	return out
}

func purchases(prods []product, packs []int) ([]Purchase, float64) {
	var out []Purchase
	var total float64
	for j, pr := range prods {
		k := packs[j]
		if k == 0 {
			continue
		}
		cost := pr.item.Price * float64(k)
		out = append(out, Purchase{
			ItemID:   pr.item.ID,
			Name:     pr.item.Name,
			Category: pr.item.Category,
			Packs:    k,
			PackSize: pr.item.PackSize,
			PackUnit: pr.item.PackUnit,
			Grams:    pr.grams * float64(k),
			Price:    pr.item.Price,
			Cost:     cost,
		})
		total += cost
	}
	slices.SortFunc(out, func(a, b Purchase) int {
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(a.ItemID, b.ItemID))
	})
	return out, total
}

func coverage(got, norm nutrition.Vector) []Coverage {
	out := make([]Coverage, 0, nutrition.NumNutrients)
	for n := range nutrition.NumNutrients {
		c := Coverage{Nutrient: n, Amount: got[n], Norm: norm[n], Target: 100}
		if n == nutrition.Kcal {
			c.Target = kcalMin * 100
		}
		if norm[n] > 0 {
			c.Percent = 100 * got[n] / norm[n]
		}
		out = append(out, c)
	}
	return out
}

func excluded(r recipes.Recipe, tags []recipes.Tag) bool {
	return slices.ContainsFunc(tags, r.HasTag)
}

func roundCount(v float64) int {
	return int(math.Max(0, math.Round(v)))
}
