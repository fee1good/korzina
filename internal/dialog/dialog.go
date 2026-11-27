package dialog

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

const (
	DefaultTimeout = 20 * time.Second
	DefaultWorkers = 2

	MaxText     = 4000
	maxCallback = 64
	maxBudget   = 100000
	maxFamily   = 12
)

var Budgets = []int{1000, 2000, 3000, 5000}

const (
	dataBudget  = "budget"
	dataWho     = "who"
	dataAge     = "age"
	dataSex     = "sex"
	dataBack    = "back"
	dataUndo    = "undo"
	dataDone    = "done"
	dataExclude = "ex"
	dataCalc    = "calc"
	dataRemove  = "rm"
	dataHow     = "how"
	dataRestart = "restart"
)

var errBusy = errors.New("planner is busy")

type Step int

const (
	StepBudget Step = iota
	StepFamily
	StepAge
	StepSex
	StepExclude
	StepResult
)

type Kind string

const (
	Woman Kind = "f"
	Man   Kind = "m"
	Child Kind = "c"
)

type Person struct {
	Kind  Kind
	Group int
	Sex   nutrition.Sex
}

type Session struct {
	Step    Step
	Budget  float64
	Family  []Person
	Kind    Kind
	Group   int
	Exclude []recipes.Tag
	Removed []string
}

type Update struct {
	Text string
	Data string
}

func (u Update) Slow() bool {
	return u.Data == dataCalc || strings.HasPrefix(u.Data, dataRemove+":")
}

type Button struct {
	Text string
	Data string
}

type Reply struct {
	Text    string
	Buttons [][]Button
	Edit    bool
}

type Planner interface {
	Plan(ctx context.Context, req basket.Request) (basket.Result, error)
}

type Config struct {
	Planner   Planner
	Norms     *nutrition.Norms
	Recipes   []recipes.Recipe
	Store     string
	PriceDate string
	Timeout   time.Duration
	Workers   int
}

type Dialog struct {
	planner   Planner
	groups    []nutrition.AgeGroup
	recipes   map[string]recipes.Recipe
	store     string
	priceDate string
	timeout   time.Duration
	slots     chan struct{}
}

func New(cfg Config) (*Dialog, error) {
	if cfg.Planner == nil {
		return nil, errors.New("dialog: nil planner")
	}
	if cfg.Norms == nil {
		return nil, errors.New("dialog: nil norms")
	}
	d := &Dialog{
		planner:   cfg.Planner,
		groups:    cfg.Norms.AgeGroups(),
		recipes:   make(map[string]recipes.Recipe, len(cfg.Recipes)),
		store:     cfg.Store,
		priceDate: cfg.PriceDate,
		timeout:   cfg.Timeout,
		slots:     make(chan struct{}, max(cfg.Workers, 1)),
	}
	if d.timeout <= 0 {
		d.timeout = DefaultTimeout
	}
	for _, r := range cfg.Recipes {
		d.recipes[r.ID] = r
	}
	if !slices.ContainsFunc(d.groups, func(g nutrition.AgeGroup) bool { return g.Child }) ||
		!slices.ContainsFunc(d.groups, func(g nutrition.AgeGroup) bool { return !g.Child }) {
		return nil, errors.New("dialog: norms need both child and adult age groups")
	}
	return d, nil
}

func (d *Dialog) Next(ctx context.Context, s Session, u Update) (Session, []Reply) {
	text := strings.TrimSpace(u.Text)
	switch command(text) {
	case "/start":
		return Session{}, []Reply{d.budgetPrompt(true, "")}
	case "/help":
		return s, []Reply{d.help()}
	}
	if u.Data == dataRestart {
		return Session{}, []Reply{d.budgetPrompt(true, "")}
	}
	if u.Data != "" {
		return d.onButton(ctx, s, u.Data)
	}
	return d.onText(s, text)
}

func command(text string) string {
	if !strings.HasPrefix(text, "/") {
		return ""
	}
	cmd, _, _ := strings.Cut(text, " ")
	cmd, _, _ = strings.Cut(cmd, "@")
	return strings.ToLower(cmd)
}

func (d *Dialog) onText(s Session, text string) (Session, []Reply) {
	if s.Step != StepBudget {
		return s, []Reply{d.prompt(s, "Нажмите одну из кнопок ниже.")}
	}
	budget, msg := parseBudget(text)
	if msg != "" {
		return s, []Reply{d.budgetPrompt(false, msg)}
	}
	s.Budget = budget
	s.Step = StepFamily
	return s, []Reply{d.familyPrompt(s, "")}
}

func (d *Dialog) onButton(ctx context.Context, s Session, data string) (Session, []Reply) {
	key, val, _ := strings.Cut(data, ":")
	next, reply, ok := d.wizard(s, key, val)
	if ok {
		reply.Edit = true
		return next, []Reply{reply}
	}
	switch {
	case key == dataCalc && s.Step == StepExclude:
		s.Removed = nil
		replies, err := d.result(ctx, s)
		if err != nil {
			return s, []Reply{d.failure(err)}
		}
		s.Step = StepResult
		return s, replies
	case key == dataRemove && s.Step == StepResult && val != "":
		next := s
		if !slices.Contains(s.Removed, val) {
			next.Removed = append(slices.Clip(s.Removed), val)
		}
		replies, err := d.result(ctx, next)
		if err != nil {
			return s, []Reply{d.failure(err)}
		}
		return next, replies
	case key == dataHow && s.Step == StepResult:
		if r, ok := d.recipes[val]; ok {
			return s, []Reply{recipeReply(r)}
		}
	}
	return s, []Reply{d.prompt(s, "Эта кнопка уже не работает.")}
}

func (d *Dialog) wizard(s Session, key, val string) (Session, Reply, bool) {
	switch {
	case key == dataBudget && s.Step == StepBudget:
		budget, msg := parseBudget(val)
		if msg != "" {
			return s, Reply{}, false
		}
		s.Budget = budget
		s.Step = StepFamily
		return s, d.familyPrompt(s, ""), true

	case key == dataWho && s.Step == StepFamily:
		kind := Kind(val)
		if kind != Woman && kind != Man && kind != Child || len(s.Family) >= maxFamily {
			return s, Reply{}, false
		}
		s.Kind = kind
		s.Step = StepAge
		return s, d.agePrompt(kind), true

	case key == dataAge && s.Step == StepAge:
		i, err := strconv.Atoi(val)
		if err != nil || i < 0 || i >= len(d.groups) ||
			d.groups[i].Child != (s.Kind == Child) {
			return s, Reply{}, false
		}
		if d.groups[i].BySex {
			s.Group = i
			s.Step = StepSex
			return s, d.sexPrompt(i), true
		}
		sex := nutrition.Sex(s.Kind)
		if s.Kind == Child {
			sex = nutrition.Female
		}
		s = d.add(s, Person{Kind: s.Kind, Group: i, Sex: sex})
		return s, d.familyPrompt(s, ""), true

	case key == dataSex && s.Step == StepSex:
		sex := nutrition.Sex(val)
		if sex != nutrition.Male && sex != nutrition.Female {
			return s, Reply{}, false
		}
		s = d.add(s, Person{Kind: Child, Group: s.Group, Sex: sex})
		return s, d.familyPrompt(s, ""), true

	case key == dataBack && (s.Step == StepAge || s.Step == StepSex):
		s.Step = StepFamily
		return s, d.familyPrompt(s, ""), true

	case key == dataUndo && s.Step == StepFamily && len(s.Family) > 0:
		s.Family = slices.Clone(s.Family[:len(s.Family)-1])
		return s, d.familyPrompt(s, ""), true

	case key == dataDone && s.Step == StepFamily:
		if len(s.Family) == 0 {
			return s, d.familyPrompt(s, "Сначала добавьте хотя бы одного человека."), true
		}
		s.Step = StepExclude
		return s, d.excludePrompt(s), true

	case key == dataExclude && s.Step == StepExclude:
		tag, ok := recipes.ParseTag(val)
		if !ok {
			return s, Reply{}, false
		}
		if slices.Contains(s.Exclude, tag) {
			s.Exclude = slices.DeleteFunc(slices.Clone(s.Exclude),
				func(t recipes.Tag) bool { return t == tag })
		} else {
			s.Exclude = append(slices.Clip(s.Exclude), tag)
		}
		return s, d.excludePrompt(s), true
	}
	return s, Reply{}, false
}

func (d *Dialog) add(s Session, p Person) Session {
	s.Family = append(slices.Clip(s.Family), p)
	s.Step = StepFamily
	s.Kind = ""
	s.Group = 0
	return s
}

func parseBudget(text string) (float64, string) {
	clean := strings.NewReplacer(" ", "", "\u00a0", "", "₽", "", "рублей", "",
		"руб", "", "р", "", ",", ".").Replace(strings.ToLower(text))
	if clean == "" {
		return 0, "Напишите сумму сертификата числом, например 3000."
	}
	v, err := strconv.ParseFloat(clean, 64)
	switch {
	case err != nil || math.IsNaN(v) || math.IsInf(v, 0):
		return 0, "Не понял сумму. Напишите её числом, например 3000."
	case v < 1:
		return 0, "Сумма должна быть больше нуля."
	case v > maxBudget:
		return 0, "Сумма слишком большая: не больше " + labels.Rub(maxBudget) + "."
	}
	return math.Round(v*100) / 100, ""
}

func (d *Dialog) members(family []Person) []nutrition.Member {
	out := make([]nutrition.Member, 0, len(family))
	for _, p := range family {
		out = append(out, nutrition.Member{Sex: p.Sex, Age: d.groups[p.Group].From})
	}
	return out
}

func (d *Dialog) result(ctx context.Context, s Session) ([]Reply, error) {
	req := basket.Request{
		Budget:  s.Budget,
		Members: d.members(s.Family),
		Exclude: slices.Clone(s.Exclude),
		Removed: slices.Clone(s.Removed),
	}
	ctx, cancel := context.WithTimeoutCause(ctx, d.timeout, errBusy)
	defer cancel()
	select {
	case d.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	defer func() { <-d.slots }()
	res, err := d.planner.Plan(ctx, req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		return nil, err
	}
	return d.resultReplies(s, res), nil
}

func (d *Dialog) failure(err error) Reply {
	var msg string
	switch {
	case errors.Is(err, errBusy):
		msg = "Сейчас много запросов, не успели посчитать. Попробуйте ещё раз через минуту."
	case errors.Is(err, context.Canceled):
		msg = "Расчёт прервался. Попробуйте ещё раз."
	case errors.Is(err, basket.ErrInvalidRequest):
		msg = "Не из чего собрать меню: слишком много блюд убрано или исключено. " +
			"Начните заново и отметьте меньше продуктов в «не едим»."
	case errors.Is(err, basket.ErrNoSolution):
		msg = "Не получилось собрать корзину на эту сумму. " +
			"Начните заново и попробуйте сумму побольше."
	default:
		msg = "Что-то пошло не так. Попробуйте ещё раз чуть позже."
	}
	return Reply{Text: msg, Buttons: [][]Button{{restartButton()}}}
}

func restartButton() Button {
	return Button{Text: "Начать заново", Data: dataRestart}
}

func Split(r Reply) []Reply {
	parts := splitText(r.Text, MaxText)
	if len(parts) <= 1 {
		return []Reply{r}
	}
	out := make([]Reply, len(parts))
	for i, p := range parts {
		out[i] = Reply{Text: p}
	}
	out[0].Edit = r.Edit
	out[len(out)-1].Buttons = r.Buttons
	return out
}
