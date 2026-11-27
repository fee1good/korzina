package basket

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/highs"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

type scenario struct {
	name    string
	members []nutrition.Member
	budget  float64
	noFish  bool
}

func (s scenario) request() Request {
	req := Request{Budget: s.budget, Members: s.members}
	if s.noFish {
		req.Exclude = []recipes.Tag{recipes.Fish}
	}
	return req
}

func scenarios() []scenario {
	one := []nutrition.Member{{Sex: nutrition.Female, Age: 30}}
	five := append(family(),
		nutrition.Member{Sex: nutrition.Male, Age: 35},
		nutrition.Member{Sex: nutrition.Female, Age: 14},
	)
	var out []scenario
	for _, base := range []scenario{
		{name: "1p_1500", members: one, budget: 1500},
		{name: "3p_3000", members: family(), budget: 3000},
		{name: "5p_6000", members: five, budget: 6000},
	} {
		out = append(out, base)
		base.name += "_nofish"
		base.noFish = true
		out = append(out, base)
	}
	return out
}

func BenchmarkPlan(b *testing.B) {
	p := loadPlanner(b)
	for _, s := range scenarios() {
		b.Run(s.name, func(b *testing.B) {
			req := s.request()
			for b.Loop() {
				if _, err := p.Plan(b.Context(), req); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestSolverTuning(t *testing.T) {
	if os.Getenv("KORZINA_TUNE") == "" {
		t.Skip("set KORZINA_TUNE=1 to sweep solver options")
	}
	p := loadPlanner(t)
	grid := []highs.Options{
		{TimeLimit: solveTimeLimit, MIPRelGap: 0.005, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: time.Second, MIPRelGap: 0.005, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: time.Second, MIPRelGap: 0.01, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: time.Second, MIPRelGap: 0.02, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: 800 * time.Millisecond, MIPRelGap: 0.01, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: 500 * time.Millisecond, MIPRelGap: 0.01, MIPMaxNodes: mipMaxNodes},
		{TimeLimit: 500 * time.Millisecond, MIPRelGap: 0.02, MIPMaxNodes: mipMaxNodes},
	}
	if spec := os.Getenv("KORZINA_TUNE_OPTS"); spec != "" {
		grid = nil
		for f := range strings.FieldsSeq(spec) {
			var o highs.Options
			tl, gap, ok := strings.Cut(f, ",")
			if !ok {
				t.Fatalf("bad option %q, want time,gap", f)
			}
			d, err := time.ParseDuration(tl)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Sscanf(gap, "%g", &o.MIPRelGap); err != nil {
				t.Fatal(err)
			}
			o.TimeLimit = d
			o.MIPMaxNodes = mipMaxNodes
			grid = append(grid, o)
		}
	}
	ref := map[string][]Coverage{}
	for _, o := range grid {
		p.options = o
		for _, s := range scenarios() {
			start := time.Now()
			res, err := p.Plan(t.Context(), s.request())
			took := time.Since(start)
			if err != nil {
				t.Fatalf("%s %v: %v", s.name, o, err)
			}
			if _, ok := ref[s.name]; !ok {
				ref[s.name] = res.Coverage
			}
			worst, at := 0.0, nutrition.Nutrient(0)
			for i, c := range res.Coverage {
				d := deficit(ref[s.name][i]) - deficit(c)
				if -d > worst {
					worst, at = -d, c.Nutrient
				}
			}
			t.Logf("time=%v gap=%g | %-14s | %6.2fs | total %7.2f | optimal %v | "+
				"worst extra deficit %.2f pp (%v)",
				o.TimeLimit, o.MIPRelGap, s.name, took.Seconds(), res.Total,
				res.Optimal, worst, at)
		}
	}
}

func deficit(c Coverage) float64 {
	return max(0, c.Target-c.Percent)
}
