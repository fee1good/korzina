package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/internal/dialog"
)

const tokenEnv = "TELEGRAM_BOT_TOKEN"

var errNoToken = errors.New(tokenEnv + " is not set: get a token from @BotFather " +
	"and pass it in the environment")

type options struct {
	paths      dataset.Paths
	timeout    time.Duration
	workers    int
	solveLimit time.Duration
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stderr, log); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		log.Error("bot stopped", "error", err)
		stop()
		os.Exit(1)
	}
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("korzina-bot", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	defaults := dataset.DefaultPaths()
	fs.StringVar(&opts.paths.Catalog, "catalog", defaults.Catalog, "catalog path")
	fs.StringVar(&opts.paths.Nutrients, "nutrients", defaults.Nutrients, "nutrients path")
	fs.StringVar(&opts.paths.Norms, "norms", defaults.Norms, "norms path")
	fs.StringVar(&opts.paths.Recipes, "recipes", defaults.Recipes, "recipes path")
	fs.DurationVar(&opts.timeout, "timeout", dialog.DefaultTimeout,
		"max time to wait for one basket, including the queue")
	fs.IntVar(&opts.workers, "workers", dialog.DefaultWorkers,
		"baskets solved at the same time")
	fs.DurationVar(&opts.solveLimit, "solve-limit", 0,
		"solver time budget for one basket, 0 keeps the built-in default")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if opts.workers < 1 {
		return options{}, fmt.Errorf("--workers must be at least 1, got %d", opts.workers)
	}
	if opts.solveLimit < 0 {
		return options{}, fmt.Errorf("--solve-limit must not be negative, got %v", opts.solveLimit)
	}
	if opts.solveLimit >= opts.timeout {
		return options{}, fmt.Errorf("--solve-limit %v must be less than --timeout %v",
			opts.solveLimit, opts.timeout)
	}
	return opts, nil
}

func newDialog(ctx context.Context, opts options) (*dialog.Dialog, error) {
	data, err := dataset.Load(ctx, opts.paths)
	if err != nil {
		return nil, err
	}
	planner, err := data.Planner()
	if err != nil {
		return nil, err
	}
	planner.SetTimeLimit(opts.solveLimit)
	return dialog.New(dialog.Config{
		Planner:   planner,
		Norms:     data.Norms,
		Recipes:   data.Recipes,
		Store:     data.Catalog.Meta.Store,
		PriceDate: data.Catalog.Meta.CapturedAt,
		Timeout:   opts.timeout,
		Workers:   opts.workers,
	})
}

func run(
	ctx context.Context, args []string, getenv func(string) string,
	stderr io.Writer, log *slog.Logger,
) error {
	opts, err := parseArgs(args, stderr)
	if err != nil {
		return err
	}
	token := getenv(tokenEnv)
	if token == "" {
		return errNoToken
	}
	d, err := newDialog(ctx, opts)
	if err != nil {
		return err
	}
	h := &handler{dialog: d, store: dialog.NewStore(dialog.DefaultTTL, nil), log: log}
	b, err := bot.New(token,
		bot.WithDefaultHandler(h.handle),
		bot.WithErrorsHandler(func(err error) {
			log.Warn("telegram polling error", "error", err)
		}),
	)
	if err != nil {
		return fmt.Errorf("connect to telegram, check %s: %w", tokenEnv, err)
	}
	if _, err := b.SetMyCommands(ctx, &bot.SetMyCommandsParams{
		Commands: []models.BotCommand{
			{Command: "start", Description: "Собрать корзину заново"},
			{Command: "help", Description: "Как пользоваться ботом"},
		},
	}); err != nil {
		log.Warn("failed to set bot commands", "error", err)
	}
	log.Info("bot started")
	b.Start(ctx)
	log.Info("bot stopped")
	return nil
}
