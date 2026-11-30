package highs

import (
	"io"
	"math"
	"os"
	"syscall"
	"testing"
	"time"
)

const tol = 1e-6

func wyndor() Problem {
	return Problem{
		Sense:    Maximize,
		Cost:     []float64{3, 5},
		ColLower: []float64{0, 0},
		ColUpper: []float64{Inf, Inf},
		RowLower: []float64{-Inf, -Inf, -Inf},
		RowUpper: []float64{4, 12, 18},
		Rows: Matrix{
			Start: []int{0, 1, 2, 4},
			Index: []int{0, 1, 0, 1},
			Value: []float64{1, 2, 3, 2},
		},
	}
}

func knapsack(integer bool) Problem {
	return Problem{
		Sense:    Maximize,
		Cost:     []float64{5, 4},
		ColLower: []float64{0, 0},
		ColUpper: []float64{Inf, Inf},
		RowLower: []float64{-Inf, -Inf},
		RowUpper: []float64{24, 6},
		Rows: Matrix{
			Start: []int{0, 2, 4},
			Index: []int{0, 1, 0, 1},
			Value: []float64{6, 4, 1, 2},
		},
		Integrality: []bool{integer, integer},
	}
}

func TestSolveOptimal(t *testing.T) {
	tests := []struct {
		name      string
		problem   Problem
		objective float64
		cols      []float64
		rows      []float64
	}{
		{
			name:      "lp maximize",
			problem:   wyndor(),
			objective: 36,
			cols:      []float64{2, 6},
			rows:      []float64{2, 12, 18},
		},
		{
			name: "lp minimize with offset",
			problem: Problem{
				Offset:   1,
				Cost:     []float64{2, 3},
				ColLower: []float64{0, 0},
				ColUpper: []float64{Inf, Inf},
				RowLower: []float64{4, 6},
				RowUpper: []float64{Inf, Inf},
				Rows: Matrix{
					Start: []int{0, 2, 4},
					Index: []int{0, 1, 0, 1},
					Value: []float64{1, 1, 1, 3},
				},
			},
			objective: 10,
			cols:      []float64{3, 1},
			rows:      []float64{4, 6},
		},
		{
			name:      "lp relaxation is fractional",
			problem:   knapsack(false),
			objective: 21,
			cols:      []float64{3, 1.5},
			rows:      []float64{24, 6},
		},
		{
			name:      "mip",
			problem:   knapsack(true),
			objective: 20,
			cols:      []float64{4, 0},
			rows:      []float64{24, 4},
		},
		{
			name: "equality row",
			problem: Problem{
				Cost:        []float64{1, 2},
				ColLower:    []float64{0, 0},
				ColUpper:    []float64{Inf, Inf},
				RowLower:    []float64{7},
				RowUpper:    []float64{7},
				Rows:        Matrix{Start: []int{0, 2}, Index: []int{0, 1}, Value: []float64{2, 3}},
				Integrality: []bool{true, true},
			},
			objective: 4,
			cols:      []float64{2, 1},
			rows:      []float64{7},
		},
		{
			name: "no rows",
			problem: Problem{
				Cost:     []float64{1},
				ColLower: []float64{2},
				ColUpper: []float64{5},
				Rows:     Matrix{Start: []int{0}},
			},
			objective: 2,
			cols:      []float64{2},
			rows:      []float64{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sol, err := Solve(tt.problem)
			if err != nil {
				t.Fatalf("solve: %v", err)
			}
			if sol.Status != StatusOptimal {
				t.Fatalf("status = %s, want optimal", sol.Status)
			}
			if math.Abs(sol.Objective-tt.objective) > tol {
				t.Errorf("objective = %v, want %v", sol.Objective, tt.objective)
			}
			assertClose(t, "col", sol.ColValue, tt.cols)
			assertClose(t, "row", sol.RowValue, tt.rows)
		})
	}
}

func TestSolveInfeasible(t *testing.T) {
	tests := []struct {
		name    string
		integer bool
	}{
		{name: "lp", integer: false},
		{name: "mip", integer: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Problem{
				Cost:        []float64{1, 1},
				ColLower:    []float64{0, 0},
				ColUpper:    []float64{1, 1},
				RowLower:    []float64{3},
				RowUpper:    []float64{Inf},
				Rows:        Matrix{Start: []int{0, 2}, Index: []int{0, 1}, Value: []float64{1, 1}},
				Integrality: []bool{tt.integer, tt.integer},
			}
			sol, err := Solve(p)
			if err != nil {
				t.Fatalf("solve: %v", err)
			}
			if sol.Status != StatusInfeasible {
				t.Fatalf("status = %s, want infeasible", sol.Status)
			}
			if sol.ColValue != nil {
				t.Errorf("col values = %v, want nil", sol.ColValue)
			}
		})
	}
}

func TestSolveUnbounded(t *testing.T) {
	p := Problem{
		Sense:    Maximize,
		Cost:     []float64{1},
		ColLower: []float64{0},
		ColUpper: []float64{Inf},
		Rows:     Matrix{Start: []int{0}},
	}
	sol, err := Solve(p)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if sol.Status != StatusUnbounded && sol.Status != StatusUnboundedOrInfeasible {
		t.Errorf("status = %s, want unbounded", sol.Status)
	}
	if sol.ColValue != nil {
		t.Errorf("col values = %v, want nil", sol.ColValue)
	}
}

func TestSolveInvalidProblem(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Problem)
	}{
		{name: "no columns", mutate: func(p *Problem) {
			*p = Problem{Rows: Matrix{Start: []int{0}}}
		}},
		{name: "column bounds", mutate: func(p *Problem) { p.ColUpper = p.ColUpper[:1] }},
		{name: "row bounds", mutate: func(p *Problem) { p.RowUpper = p.RowUpper[:2] }},
		{name: "integrality", mutate: func(p *Problem) { p.Integrality = []bool{true} }},
		{name: "start length", mutate: func(p *Problem) { p.Rows.Start = p.Rows.Start[:3] }},
		{name: "value length", mutate: func(p *Problem) { p.Rows.Value = p.Rows.Value[:3] }},
		{name: "start end", mutate: func(p *Problem) { p.Rows.Start[3] = 3 }},
		{name: "start decreases", mutate: func(p *Problem) { p.Rows.Start[1] = 3 }},
		{name: "column index", mutate: func(p *Problem) { p.Rows.Index[0] = 2 }},
		{name: "time limit", mutate: func(p *Problem) { p.Options.TimeLimit = -time.Second }},
		{name: "rel gap", mutate: func(p *Problem) { p.Options.MIPRelGap = -0.1 }},
		{name: "nan rel gap", mutate: func(p *Problem) { p.Options.MIPRelGap = math.NaN() }},
		{name: "max nodes", mutate: func(p *Problem) { p.Options.MIPMaxNodes = -1 }},
		{name: "mip start", mutate: func(p *Problem) { p.Start = []float64{1} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := wyndor()
			tt.mutate(&p)
			if _, err := Solve(p); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestSolveWithOptions(t *testing.T) {
	p := knapsack(true)
	p.Options = Options{TimeLimit: 5 * time.Second, MIPRelGap: 0.01, MIPMaxNodes: 100}
	sol, err := Solve(p)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if sol.Status != StatusOptimal {
		t.Fatalf("status = %s, want optimal", sol.Status)
	}
	if math.Abs(sol.Objective-20) > tol {
		t.Errorf("objective = %v, want 20", sol.Objective)
	}
}

func TestSolveWithStart(t *testing.T) {
	for name, start := range map[string]func(n int) []float64{
		"feasible": func(n int) []float64 { return make([]float64, n) },
		"infeasible": func(n int) []float64 {
			s := make([]float64, n)
			for i := range s {
				s[i] = 100
			}
			return s
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := knapsack(true)
			p.Start = start(len(p.Cost))
			sol, err := Solve(p)
			if err != nil {
				t.Fatalf("solve: %v", err)
			}
			if sol.Status != StatusOptimal {
				t.Fatalf("status = %s, want optimal", sol.Status)
			}
			if math.Abs(sol.Objective-20) > tol {
				t.Errorf("objective = %v, want 20", sol.Objective)
			}
		})
	}
}

func TestSolveStoppedEarlyKeepsIncumbent(t *testing.T) {
	n := 30
	p := Problem{
		Sense:       Maximize,
		Cost:        make([]float64, n),
		ColLower:    make([]float64, n),
		ColUpper:    make([]float64, n),
		RowLower:    []float64{-Inf},
		RowUpper:    []float64{0},
		Rows:        Matrix{Start: []int{0, n}},
		Integrality: make([]bool, n),
		Options:     Options{MIPMaxNodes: 1},
	}
	var capacity float64
	for i := range n {
		w := float64(1000 + 37*i*i%911)
		p.Cost[i] = w + float64(i%7)
		p.ColUpper[i] = 1
		p.Integrality[i] = true
		p.Rows.Index = append(p.Rows.Index, i)
		p.Rows.Value = append(p.Rows.Value, w)
		capacity += w
	}
	p.RowUpper[0] = math.Floor(capacity / 2)

	sol, err := Solve(p)
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	if sol.Status != StatusSolutionLimit {
		t.Fatalf("status = %s, want solution limit", sol.Status)
	}
	if len(sol.ColValue) != n {
		t.Fatalf("col values = %v, want %d values", sol.ColValue, n)
	}
	if sol.RowValue[0] > p.RowUpper[0]+tol {
		t.Errorf("row value %v exceeds capacity %v", sol.RowValue[0], p.RowUpper[0])
	}
}

func TestSolveIsSilent(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := syscall.Dup(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Dup2(int(w.Fd()), 1); err != nil {
		t.Fatal(err)
	}

	_, solveErr := Solve(knapsack(true))

	if err := syscall.Dup2(saved, 1); err != nil {
		t.Fatal(err)
	}
	_ = syscall.Close(saved)
	_ = w.Close()
	out, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}

	if solveErr != nil {
		t.Fatalf("solve: %v", solveErr)
	}
	if len(out) > 0 {
		t.Errorf("solver wrote to stdout:\n%s", out)
	}
}

func TestModelStatusString(t *testing.T) {
	tests := []struct {
		status ModelStatus
		want   string
	}{
		{StatusOptimal, "optimal"},
		{StatusInfeasible, "infeasible"},
		{StatusHighsInterrupt, "highs interrupt"},
		{ModelStatus(99), "model status 99"},
		{ModelStatus(-1), "model status -1"},
	}
	for _, tt := range tests {
		if got := tt.status.String(); got != tt.want {
			t.Errorf("ModelStatus(%d).String() = %q, want %q", int(tt.status), got, tt.want)
		}
	}
}

func assertClose(t *testing.T, name string, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s values = %v, want %v", name, got, want)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > tol {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func TestSolveReportsGap(t *testing.T) {
	lp, err := Solve(wyndor())
	if err != nil {
		t.Fatal(err)
	}
	if lp.Gap != 0 {
		t.Errorf("lp gap = %v, want 0", lp.Gap)
	}

	n := 40
	p := Problem{Sense: Maximize, RowLower: []float64{-Inf}, RowUpper: []float64{1000.5}}
	p.Rows.Start = []int{0, n}
	for i := range n {
		p.Cost = append(p.Cost, float64(37+(i*53)%91))
		p.ColLower = append(p.ColLower, 0)
		p.ColUpper = append(p.ColUpper, 1)
		p.Integrality = append(p.Integrality, true)
		p.Rows.Index = append(p.Rows.Index, i)
		p.Rows.Value = append(p.Rows.Value, float64(41+(i*67)%97))
	}
	exact, err := Solve(p)
	if err != nil {
		t.Fatal(err)
	}
	if exact.Gap > tol {
		t.Errorf("exact mip gap = %v, want 0", exact.Gap)
	}
	p.Options.MIPRelGap = 0.3
	loose, err := Solve(p)
	if err != nil {
		t.Fatal(err)
	}
	if !(loose.Gap > tol) || loose.Gap > 0.3 {
		t.Errorf("loose mip gap = %v, want a fraction in (0, 0.3]", loose.Gap)
	}
}
