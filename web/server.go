package web

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

//go:embed templates static
var assets embed.FS

const (
	DefaultTimeout = 20 * time.Second
	DefaultWorkers = 2

	cacheSize = 256
)

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

var (
	errBusy      = errors.New("planner is busy")
	errBatchSlow = errors.New("batch took too long")
)

func BatchTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return 3 * timeout
}

type Planner interface {
	Plan(ctx context.Context, req basket.Request) (basket.Result, error)
	Baseline(ctx context.Context, req basket.Request) (basket.Result, error)
}

type Config struct {
	Data    dataset.Data
	Planner Planner
	Timeout time.Duration
	Workers int
	Logger  *slog.Logger
}

type Server struct {
	planner    Planner
	norms      *nutrition.Norms
	recipes    map[string]recipes.Recipe
	categories map[string]bool
	options    []option
	priceDate  string
	store      string
	source     string
	priceRule  string
	rosstat    string
	timeout    time.Duration
	batchLimit time.Duration
	slots      chan struct{}
	cache      *resultCache
	tmpl       *template.Template
	static     http.Handler
	log        *slog.Logger
}

func New(cfg Config) (*Server, error) {
	if cfg.Planner == nil {
		return nil, errors.New("web: nil planner")
	}
	if cfg.Data.Norms == nil {
		return nil, errors.New("web: nil norms")
	}
	static, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, fmt.Errorf("static files: %w", err)
	}
	s := &Server{
		planner:    cfg.Planner,
		norms:      cfg.Data.Norms,
		recipes:    map[string]recipes.Recipe{},
		categories: map[string]bool{},
		priceDate:  cfg.Data.Catalog.Meta.CapturedAt,
		store:      cfg.Data.Catalog.Meta.Store,
		source:     cfg.Data.Catalog.Meta.Source,
		priceRule:  cfg.Data.Catalog.Meta.PriceRule,
		rosstat:    cfg.Data.Catalog.Meta.RosstatPeriod,
		timeout:    cfg.Timeout,
		slots:      make(chan struct{}, max(cfg.Workers, 1)),
		cache:      newResultCache(cacheSize),
		static:     http.StripPrefix("/static/", http.FileServerFS(static)),
		log:        cfg.Logger,
	}
	if s.timeout <= 0 {
		s.timeout = DefaultTimeout
	}
	tmpl, err := template.New("").
		Funcs(template.FuncMap{"site": s.site}).
		ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	s.tmpl = tmpl
	s.batchLimit = BatchTimeout(s.timeout)
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	for _, r := range cfg.Data.Recipes {
		s.recipes[r.ID] = r
	}
	for _, it := range cfg.Data.Catalog.Items {
		s.categories[it.Category] = true
	}
	s.options = categoryOptions(s.categories)
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /about", s.handleAbout)
	mux.HandleFunc("GET /plan", s.handlePlan)
	mux.HandleFunc("GET /print", s.handlePrint)
	mux.HandleFunc("GET /batch", s.handleBatch)
	mux.HandleFunc("GET /batch/print", s.handleBatchPrint)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.Handle("GET /static/", s.static)
	return secureHeaders(mux)
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := readForm(q).edit(q).withDefaults()
	s.render(w, r, http.StatusOK, "page", s.page(f, nil, nil))
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	f := readForm(r.URL.Query())
	partial := isFragment(r)
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")

	req, msgs := s.request(f)
	if len(msgs) > 0 {
		s.fail(w, r, f, http.StatusBadRequest, msgs, partial)
		return
	}
	ctx, cancel := context.WithTimeoutCause(r.Context(), s.timeout, errBusy)
	defer cancel()
	res, err := s.solve(ctx, requestKey(req), req, s.planner.Plan)
	if err != nil {
		status, msg := s.failure(err, req)
		s.fail(w, r, f, status, []string{msg}, partial)
		return
	}
	view := s.result(f, res)
	view.Compare = s.compare(ctx, req, res)
	if partial {
		s.renderFragment(w, r, http.StatusOK, f, view)
		return
	}
	s.render(w, r, http.StatusOK, "page", s.page(f, view, nil))
}

func isFragment(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" &&
		r.Header.Get("HX-History-Restore-Request") != "true"
}

func (s *Server) fail(
	w http.ResponseWriter, r *http.Request, f formState,
	status int, msgs []string, partial bool,
) {
	if partial {
		s.renderFragment(w, r, status, f.withDefaults(), &resultView{Errors: msgs})
		return
	}
	s.render(w, r, status, "page", s.page(f.withDefaults(), nil, msgs))
}

func (s *Server) renderFragment(
	w http.ResponseWriter, r *http.Request, status int,
	f formState, res *resultView,
) {
	v := s.page(f, res, nil)
	v.OOB = true
	s.render(w, r, status, "fragment", v)
}

func (s *Server) compare(
	ctx context.Context, req basket.Request, res basket.Result,
) *compareView {
	breq := baselineRequest(req)
	base, err := s.solve(ctx, "baseline|"+requestKey(breq), breq, s.planner.Baseline)
	if err != nil {
		s.log.Warn("failed to build baseline basket", "error", err)
		return nil
	}
	return compareBaskets(res, base)
}

func baselineRequest(req basket.Request) basket.Request {
	return basket.Request{
		Budget:  req.Budget,
		Members: req.Members,
		Exclude: req.Exclude,
	}
}

type solveFunc func(context.Context, basket.Request) (basket.Result, error)

func (s *Server) solve(
	ctx context.Context, key string, req basket.Request, fn solveFunc,
) (basket.Result, error) {
	if res, ok := s.cache.get(key); ok {
		return res, nil
	}
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return basket.Result{}, context.Cause(ctx)
	}
	defer func() { <-s.slots }()

	res, err := fn(ctx, req)
	if err != nil {
		if ctx.Err() != nil {
			return basket.Result{}, context.Cause(ctx)
		}
		return basket.Result{}, err
	}
	s.cache.put(key, res)
	return res, nil
}

func (s *Server) Warm(ctx context.Context) error {
	q, err := url.ParseQuery(exampleQuery)
	if err != nil {
		return fmt.Errorf("parse example query: %w", err)
	}
	req, msgs := s.request(readForm(q))
	if len(msgs) > 0 {
		return fmt.Errorf("example request is invalid: %s", strings.Join(msgs, "; "))
	}
	res, err := s.plan(ctx, req)
	if err != nil {
		return fmt.Errorf("plan example basket: %w", err)
	}
	s.compare(ctx, req, res)
	return nil
}

func (s *Server) plan(
	parent context.Context, req basket.Request,
) (basket.Result, error) {
	ctx, cancel := context.WithTimeoutCause(parent, s.timeout, errBusy)
	defer cancel()
	return s.solve(ctx, requestKey(req), req, s.planner.Plan)
}

func (s *Server) failure(err error, req basket.Request) (int, string) {
	status, msg := s.explain(err, req)
	if status >= http.StatusInternalServerError {
		s.log.Error("failed to plan basket", "error", err)
	}
	return status, msg
}

func (s *Server) explain(err error, req basket.Request) (int, string) {
	switch {
	case errors.Is(err, errBatchSlow):
		return http.StatusServiceUnavailable,
			"Не успели посчитать все семьи. Разделите список на две части " +
				"и распечатайте их по очереди."
	case errors.Is(err, errBusy):
		return http.StatusServiceUnavailable,
			"Сервер сейчас занят. Попробуйте ещё раз через минуту."
	case errors.Is(err, context.Canceled):
		return http.StatusServiceUnavailable,
			"Запрос прервался. Попробуйте ещё раз."
	case len(req.Pinned) > 0 &&
		(errors.Is(err, basket.ErrInvalidRequest) || errors.Is(err, basket.ErrNoSolution)):
		return http.StatusBadRequest,
			"Блюда, которые вы оставили обязательно, не помещаются в эту сумму " +
				"или дают слишком много еды на неделю. Снимите отметку " +
				"«оставить» с части блюд."
	case errors.Is(err, basket.ErrInvalidRequest):
		return http.StatusBadRequest,
			"Не из чего собрать меню: слишком много блюд убрано или исключено. " +
				"Снимите часть отметок «не едим» или верните убранные блюда."
	case errors.Is(err, basket.ErrNoSolution):
		return http.StatusBadRequest,
			"Не получилось собрать корзину на эту сумму. Попробуйте увеличить сумму."
	default:
		return http.StatusInternalServerError,
			"Что-то пошло не так. Попробуйте ещё раз, а если ошибка " +
				"повторится, напишите нам."
	}
}

func (s *Server) render(
	w http.ResponseWriter, r *http.Request, status int, name string, data any,
) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		s.log.Error("failed to render template",
			"template", name, "path", r.URL.Path, "error", err)
		http.Error(w, "Что-то пошло не так.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
