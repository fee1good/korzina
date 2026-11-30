package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/dialog"
	"github.com/fee1good/korzina/internal/nutrition"
)

func TestRunWithoutToken(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	err := run(t.Context(), []string{"--catalog", "missing.json"},
		func(string) string { return "" }, io.Discard, log)
	if !errors.Is(err, errNoToken) {
		t.Fatalf("run() = %v, want %v", err, errNoToken)
	}
	if !strings.Contains(err.Error(), "TELEGRAM_BOT_TOKEN") {
		t.Errorf("error %q does not name the variable", err)
	}
}

func TestParseArgsSolveLimit(t *testing.T) {
	opts, err := parseArgs([]string{"--solve-limit", "4s"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.solveLimit != 4*time.Second {
		t.Errorf("solveLimit = %v, want 4s", opts.solveLimit)
	}
}

func TestParseArgs(t *testing.T) {
	opts, err := parseArgs([]string{"--workers", "3", "--recipes", "r.yaml"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if opts.workers != 3 || opts.paths.Recipes != "r.yaml" ||
		opts.timeout != dialog.DefaultTimeout {
		t.Errorf("opts = %+v", opts)
	}
	for _, args := range [][]string{
		{"--workers", "0"}, {"extra"}, {"--nope"},
		{"--solve-limit", "-1s"}, {"--solve-limit", "30s", "--timeout", "20s"},
	} {
		if _, err := parseArgs(args, io.Discard); err == nil {
			t.Errorf("parseArgs(%v) accepted", args)
		}
	}
}

type call struct {
	method string
	chat   any
	msg    int
	text   string
	markup models.ReplyMarkup
}

type fakeSender struct {
	mu      sync.Mutex
	calls   []call
	editErr error
}

func (f *fakeSender) SendMessage(
	_ context.Context, p *bot.SendMessageParams,
) (*models.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{"send", p.ChatID, 0, p.Text, p.ReplyMarkup})
	return &models.Message{}, nil
}

func (f *fakeSender) EditMessageText(
	_ context.Context, p *bot.EditMessageTextParams,
) (*models.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{"edit", p.ChatID, p.MessageID, p.Text, p.ReplyMarkup})
	if f.editErr != nil {
		return nil, f.editErr
	}
	return &models.Message{}, nil
}

func (f *fakeSender) AnswerCallbackQuery(
	_ context.Context, p *bot.AnswerCallbackQueryParams,
) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call{"answer", p.CallbackQueryID, 0, p.Text, nil})
	return true, nil
}

func (f *fakeSender) take() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

type planFunc func(ctx context.Context, req basket.Request) (basket.Result, error)

func (f planFunc) Plan(ctx context.Context, req basket.Request) (basket.Result, error) {
	return f(ctx, req)
}

func newHandler(t *testing.T) *handler {
	t.Helper()
	norms, err := nutrition.LoadNorms("../../data/norms.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := planFunc(func(_ context.Context, req basket.Request) (basket.Result, error) {
		return basket.Result{
			Budget: req.Budget,
			Total:  req.Budget / 2,
			Dishes: []basket.Dish{{ID: "pea_soup", Name: "Гороховый суп", Portions: 7}},
		}, nil
	})
	d, err := dialog.New(dialog.Config{Planner: p, Norms: norms})
	if err != nil {
		t.Fatal(err)
	}
	return &handler{
		dialog: d,
		store:  dialog.NewStore(0, nil),
		log:    slog.New(slog.DiscardHandler),
	}
}

func message(chat int64, text string) *models.Update {
	return &models.Update{Message: &models.Message{ID: 1, Chat: models.Chat{ID: chat}, Text: text}}
}

func callback(chat int64, msg int, data string) *models.Update {
	return &models.Update{CallbackQuery: &models.CallbackQuery{
		ID:   "q1",
		Data: data,
		Message: models.MaybeInaccessibleMessage{
			Message: &models.Message{ID: msg, Chat: models.Chat{ID: chat}},
		},
	}}
}

func TestHandlerDialog(t *testing.T) {
	h := newHandler(t)
	out := &fakeSender{}

	h.process(t.Context(), out, message(42, "/start"))
	calls := out.take()
	if len(calls) != 1 || calls[0].method != "send" || calls[0].chat != int64(42) {
		t.Fatalf("/start calls = %+v", calls)
	}
	kb, ok := calls[0].markup.(*models.InlineKeyboardMarkup)
	if !ok || len(kb.InlineKeyboard) == 0 ||
		kb.InlineKeyboard[0][0].CallbackData != "budget:1000" {
		t.Fatalf("/start keyboard = %#v", calls[0].markup)
	}

	h.process(t.Context(), out, callback(42, 10, "budget:3000"))
	calls = out.take()
	if len(calls) != 2 || calls[0].method != "answer" || calls[0].text != "" ||
		calls[1].method != "edit" || calls[1].msg != 10 {
		t.Fatalf("budget calls = %+v", calls)
	}
	if !strings.Contains(calls[1].text, "Кто будет есть") {
		t.Errorf("budget edit text = %q", calls[1].text)
	}

	out.editErr = fmt.Errorf("%w, Bad Request: message is not modified", bot.ErrorBadRequest)
	h.process(t.Context(), out, callback(42, 10, "done"))
	calls = out.take()
	if len(calls) != 2 || calls[1].method != "edit" {
		t.Fatalf("unchanged edit must not send a copy, calls = %+v", calls)
	}

	out.editErr = errors.New("message is too old")
	h.process(t.Context(), out, callback(42, 10, "who:f"))
	calls = out.take()
	if len(calls) != 3 || calls[1].method != "edit" || calls[2].method != "send" {
		t.Fatalf("edit fallback calls = %+v", calls)
	}
	out.editErr = nil

	h.process(t.Context(), out, callback(42, 11, "age:6"))
	h.process(t.Context(), out, callback(42, 11, "done"))
	out.take()
	h.process(t.Context(), out, callback(42, 11, "calc"))
	calls = out.take()
	if len(calls) != 4 || calls[0].text != slowNotice {
		t.Fatalf("calc calls = %+v", calls)
	}
	for _, c := range calls[1:] {
		if c.method != "send" {
			t.Errorf("result must come as new messages, got %s", c.method)
		}
	}
	if kb, ok := calls[3].markup.(*models.InlineKeyboardMarkup); !ok ||
		kb.InlineKeyboard[0][0].CallbackData != "rm:pea_soup" {
		t.Errorf("menu keyboard = %#v", calls[3].markup)
	}
	if calls[1].markup != nil {
		t.Errorf("summary must have no keyboard, got %#v", calls[1].markup)
	}

	h.process(t.Context(), out, message(7, "/help"))
	calls = out.take()
	if len(calls) != 1 || calls[0].chat != int64(7) ||
		!strings.Contains(calls[0].text, "Как это работает") {
		t.Errorf("help calls = %+v", calls)
	}
}

func TestParseUpdate(t *testing.T) {
	inaccessible := &models.Update{CallbackQuery: &models.CallbackQuery{
		ID:   "q2",
		Data: "restart",
		Message: models.MaybeInaccessibleMessage{
			Type:                models.MaybeInaccessibleMessageTypeInaccessibleMessage,
			InaccessibleMessage: &models.InaccessibleMessage{Chat: models.Chat{ID: 5}},
		},
	}}
	in, ok := parse(inaccessible)
	if !ok || in.chat != 5 || in.message != 0 || in.callback != "q2" {
		t.Errorf("inaccessible = %+v, %v", in, ok)
	}

	noMessage := &models.Update{CallbackQuery: &models.CallbackQuery{ID: "q3", Data: "x"}}
	if in, ok := parse(noMessage); ok || in.callback != "q3" {
		t.Errorf("callback without message = %+v, %v", in, ok)
	}
	for _, upd := range []*models.Update{
		nil,
		{},
		{Message: &models.Message{Chat: models.Chat{ID: 1}}},
	} {
		if _, ok := parse(upd); ok {
			t.Errorf("parse(%+v) accepted", upd)
		}
	}
}

func TestHandlerAnswersCallbackWithoutChat(t *testing.T) {
	h := newHandler(t)
	out := &fakeSender{}
	h.process(t.Context(), out,
		&models.Update{CallbackQuery: &models.CallbackQuery{ID: "q9", Data: "calc"}})
	calls := out.take()
	if len(calls) != 1 || calls[0].method != "answer" {
		t.Errorf("calls = %+v", calls)
	}
}

func TestKeyboard(t *testing.T) {
	if keyboard(nil) != nil {
		t.Error("empty keyboard must be a nil interface")
	}
	rows := [][]dialog.Button{{{Text: "a", Data: "1"}, {Text: "b", Data: "2"}}}
	kb, ok := keyboard(rows).(*models.InlineKeyboardMarkup)
	if !ok || len(kb.InlineKeyboard) != 1 || len(kb.InlineKeyboard[0]) != 2 ||
		kb.InlineKeyboard[0][1].CallbackData != "2" {
		t.Errorf("keyboard = %#v", kb)
	}
}

func TestNewDialogServesRecipes(t *testing.T) {
	opts, err := parseArgs([]string{
		"--catalog", "../../data/catalog.json",
		"--nutrients", "../../data/nutrients.csv",
		"--norms", "../../data/norms.yaml",
		"--recipes", "../../data/recipes.yaml",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	d, err := newDialog(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	_, replies := d.Next(t.Context(), dialog.Session{}, dialog.Update{Data: "how:pea_soup"})
	if len(replies) != 1 || !strings.Contains(replies[0].Text, "Как готовить:\n1. ") {
		t.Fatalf("how:pea_soup replies = %+v, want the recipe steps", replies)
	}
}
