package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/web"
)

var dataArgs = []string{
	"--catalog", "../../data/catalog.json",
	"--nutrients", "../../data/nutrients.csv",
	"--norms", "../../data/norms.yaml",
	"--recipes", "../../data/recipes.yaml",
}

func TestParseArgsDefaults(t *testing.T) {
	opts, err := parseArgs(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.addr != ":8080" {
		t.Errorf("addr = %q, want :8080", opts.addr)
	}
	if opts.paths != dataset.DefaultPaths() {
		t.Errorf("paths = %+v, want defaults", opts.paths)
	}
	if opts.timeout != web.DefaultTimeout || opts.workers != web.DefaultWorkers {
		t.Errorf("timeout %v workers %d, want defaults", opts.timeout, opts.workers)
	}
	if opts.solveLimit != 0 {
		t.Errorf("solveLimit = %v, want 0", opts.solveLimit)
	}
}

func TestParseArgsSolveLimit(t *testing.T) {
	opts, err := parseArgs([]string{"--solve-limit", "6s"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.solveLimit != 6*time.Second {
		t.Errorf("solveLimit = %v, want 6s", opts.solveLimit)
	}
}

func TestParseArgsRejectsBadInput(t *testing.T) {
	for _, args := range [][]string{
		{"--workers", "0"},
		{"extra"},
		{"--nope"},
		{"--solve-limit", "-1s"},
		{"--solve-limit", "30s", "--timeout", "20s"},
	} {
		if _, err := parseArgs(args, io.Discard); err == nil {
			t.Errorf("parseArgs(%q) = nil error, want error", args)
		}
	}
}

func TestServerStartsWithData(t *testing.T) {
	opts, err := parseArgs(append([]string{"--addr", "127.0.0.1:0", "--timeout", "5s"},
		dataArgs...), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.timeout != 5*time.Second {
		t.Errorf("timeout = %v, want 5s", opts.timeout)
	}
	srv, err := newServer(t.Context(), opts, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	resp, err := ts.Client().Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		t.Errorf("GET /healthz = %d %q, want 200 ok", resp.StatusCode, body)
	}
}

func TestServerFailsWithoutData(t *testing.T) {
	opts, err := parseArgs([]string{"--catalog", "missing.json"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newServer(t.Context(), opts, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("newServer with a missing catalog = nil error, want error")
	}
}
