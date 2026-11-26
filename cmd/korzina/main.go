package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/catalog"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

const usage = `usage: korzina <command> [flags]

commands:
  plan       weekly menu and shopping list that covers family norms
  baseline   cheapest calories from grains, pasta, bread, sugar and oil

run "korzina <command> -h" to see command flags
`

type mode string

const (
	modePlan     mode = "plan"
	modeBaseline mode = "baseline"
)

type options struct {
	mode      mode
	req       basket.Request
	json      bool
	catalog   string
	nutrients string
	norms     string
	recipes   string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	context.AfterFunc(ctx, stop)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args, stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case err != nil:
		_, _ = fmt.Fprintln(stderr, "korzina:", err)
		return exitUsage
	}

	res, err := execute(ctx, opts)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "korzina:", err)
		return exitError
	}

	if opts.json {
		err = writeJSON(stdout, opts.mode, res)
	} else {
		err = writeText(stdout, opts.mode, res)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "korzina: write output:", err)
		return exitError
	}
	return exitOK
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return options{}, errors.New("no command")
	}
	var opts options
	switch cmd := args[0]; cmd {
	case string(modePlan), string(modeBaseline):
		opts.mode = mode(cmd)
	case "-h", "-help", "--help", "help":
		_, _ = fmt.Fprint(stderr, usage)
		return options{}, flag.ErrHelp
	default:
		_, _ = fmt.Fprint(stderr, usage)
		return options{}, fmt.Errorf("unknown command %q", cmd)
	}

	fs := flag.NewFlagSet("korzina "+string(opts.mode), flag.ContinueOnError)
	fs.SetOutput(stderr)

	members := &memberList{}
	exclude := &tagList{}
	home := &gramsMap{}
	fs.Float64Var(&opts.req.Budget, "budget", 0, "certificate amount in rubles")
	fs.Var(members, "member", "family member as sex:age[:activity], "+
		"sex is f or m, repeat for each member")
	fs.Var(exclude, "exclude", "tag to exclude (fish, meat, dairy, eggs), "+
		"repeat or separate with commas")
	fs.BoolVar(&opts.json, "json", false, "print machine-readable json")
	fs.StringVar(&opts.catalog, "catalog", "data/catalog.json", "catalog path")
	fs.StringVar(&opts.nutrients, "nutrients", "data/nutrients.csv", "nutrients path")
	fs.StringVar(&opts.norms, "norms", "data/norms.yaml", "norms path")
	fs.StringVar(&opts.recipes, "recipes", "data/recipes.yaml", "recipes path")

	pins := &countMap{}
	removed := &idList{}
	if opts.mode == modePlan {
		fs.Var(home, "home", "food at home as category:grams, repeatable")
		fs.Var(pins, "pin", "dish to keep as dish_id:portions, repeatable")
		fs.Var(removed, "remove", "dish id to leave out of the menu, "+
			"repeat or separate with commas")
		fs.IntVar(&opts.req.MaxRepeat, "max-repeat", basket.DefaultMaxRepeat,
			"max portions of one dish per family member")
	}

	if err := fs.Parse(args[1:]); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if len(members.members) == 0 {
		return options{}, errors.New("at least one --member is required")
	}
	if opts.mode == modePlan && opts.req.MaxRepeat < 1 {
		return options{}, fmt.Errorf(
			"--max-repeat must be at least 1, got %d", opts.req.MaxRepeat)
	}

	opts.req.Members = members.members
	opts.req.Exclude = exclude.tags
	if len(home.grams) > 0 {
		opts.req.AtHome = home.grams
	}
	if len(pins.counts) > 0 {
		opts.req.Pinned = pins.counts
	}
	opts.req.Removed = removed.ids
	return opts, nil
}

func execute(ctx context.Context, opts options) (basket.Result, error) {
	planner, err := loadPlanner(ctx, opts)
	if err != nil {
		return basket.Result{}, err
	}
	if opts.mode == modeBaseline {
		return planner.Baseline(ctx, opts.req)
	}
	return planner.Plan(ctx, opts.req)
}

func loadPlanner(ctx context.Context, opts options) (*basket.Planner, error) {
	cat, err := catalog.FileSource{Path: opts.catalog}.Load(ctx)
	if err != nil {
		return nil, err
	}
	foods, err := nutrition.LoadFoods(opts.nutrients)
	if err != nil {
		return nil, err
	}
	norms, err := nutrition.LoadNorms(opts.norms)
	if err != nil {
		return nil, err
	}
	book, err := recipes.Load(opts.recipes)
	if err != nil {
		return nil, err
	}
	return basket.NewPlanner(cat, foods, norms, book, nil)
}
