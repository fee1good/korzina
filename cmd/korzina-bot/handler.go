package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/fee1good/korzina/internal/dialog"
)

const slowNotice = "Считаю корзину, это займёт несколько секунд."

type sender interface {
	SendMessage(ctx context.Context, params *bot.SendMessageParams) (*models.Message, error)
	EditMessageText(
		ctx context.Context, params *bot.EditMessageTextParams,
	) (*models.Message, error)
	AnswerCallbackQuery(ctx context.Context, params *bot.AnswerCallbackQueryParams) (bool, error)
}

type handler struct {
	dialog *dialog.Dialog
	store  *dialog.Store
	log    *slog.Logger
}

type incoming struct {
	chat     int64
	message  int
	callback string
	update   dialog.Update
}

func (h *handler) handle(ctx context.Context, b *bot.Bot, upd *models.Update) {
	h.process(ctx, b, upd)
}

func (h *handler) process(ctx context.Context, out sender, upd *models.Update) {
	in, ok := parse(upd)
	if in.callback != "" {
		params := &bot.AnswerCallbackQueryParams{CallbackQueryID: in.callback}
		if in.update.Slow() {
			params.Text = slowNotice
		}
		if _, err := out.AnswerCallbackQuery(ctx, params); err != nil {
			h.log.Warn("failed to answer callback", "error", err)
		}
	}
	if !ok {
		return
	}
	h.store.Do(in.chat, func(s dialog.Session) dialog.Session {
		next, replies := h.dialog.Next(ctx, s, in.update)
		for i, r := range replies {
			h.send(ctx, out, in, r, i == 0)
		}
		return next
	})
}

func parse(upd *models.Update) (incoming, bool) {
	switch {
	case upd == nil:
		return incoming{}, false
	case upd.CallbackQuery != nil:
		q := upd.CallbackQuery
		in := incoming{callback: q.ID, update: dialog.Update{Data: q.Data}}
		switch {
		case q.Message.Message != nil:
			in.chat, in.message = q.Message.Message.Chat.ID, q.Message.Message.ID
		case q.Message.InaccessibleMessage != nil:
			in.chat = q.Message.InaccessibleMessage.Chat.ID
		default:
			return in, false
		}
		return in, q.Data != ""
	case upd.Message != nil && upd.Message.Text != "":
		return incoming{
			chat:   upd.Message.Chat.ID,
			update: dialog.Update{Text: upd.Message.Text},
		}, true
	}
	return incoming{}, false
}

func (h *handler) send(ctx context.Context, out sender, in incoming, r dialog.Reply, first bool) {
	if r.Edit && first && in.message != 0 {
		_, err := out.EditMessageText(ctx, &bot.EditMessageTextParams{
			ChatID:      in.chat,
			MessageID:   in.message,
			Text:        r.Text,
			ReplyMarkup: keyboard(r.Buttons),
		})
		if err == nil || notModified(err) {
			return
		}
		h.log.Debug("failed to edit message, sending a new one", "error", err)
	}
	if _, err := out.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      in.chat,
		Text:        r.Text,
		ReplyMarkup: keyboard(r.Buttons),
	}); err != nil {
		h.log.Warn("failed to send message", "error", err)
	}
}

func notModified(err error) bool {
	return errors.Is(err, bot.ErrorBadRequest) &&
		strings.Contains(err.Error(), "message is not modified")
}

func keyboard(rows [][]dialog.Button) models.ReplyMarkup {
	if len(rows) == 0 {
		return nil
	}
	kb := make([][]models.InlineKeyboardButton, 0, len(rows))
	for _, row := range rows {
		line := make([]models.InlineKeyboardButton, 0, len(row))
		for _, b := range row {
			line = append(line, models.InlineKeyboardButton{Text: b.Text, CallbackData: b.Data})
		}
		kb = append(kb, line)
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: kb}
}
