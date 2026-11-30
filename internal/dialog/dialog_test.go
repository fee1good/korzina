package dialog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/dataset"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

var testData = sync.OnceValues(func() (dataset.Data, error) {
	return dataset.Load(context.Background(), dataset.Paths{
		Catalog:   "../../data/catalog.json",
		Nutrients: "../../data/nutrients.csv",
		Norms:     "../../data/norms.yaml",
		Recipes:   "../../data/recipes.yaml",
	})
})

var testPlanner = sync.OnceValues(func() (*basket.Planner, error) {
	data, err := testData()
	if err != nil {
		return nil, err
	}
	return data.Planner()
})

func loadData(t *testing.T) dataset.Data {
	t.Helper()
	data, err := testData()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type recorder struct {
	mu   sync.Mutex
	next Planner
	reqs []basket.Request
	ress []basket.Result
}

func (r *recorder) Plan(ctx context.Context, req basket.Request) (basket.Result, error) {
	res, err := r.next.Plan(ctx, req)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, req)
	r.ress = append(r.ress, res)
	return res, err
}

func (r *recorder) lastResult(t *testing.T) basket.Result {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.ress) == 0 {
		t.Fatal("planner was not called")
	}
	return r.ress[len(r.ress)-1]
}

func (r *recorder) last(t *testing.T) basket.Request {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.reqs) == 0 {
		t.Fatal("planner was not called")
	}
	return r.reqs[len(r.reqs)-1]
}

type planFunc func(ctx context.Context, req basket.Request) (basket.Result, error)

func (f planFunc) Plan(ctx context.Context, req basket.Request) (basket.Result, error) {
	return f(ctx, req)
}

func fakeResult(req basket.Request) basket.Result {
	res := basket.Result{
		Budget: req.Budget,
		Total:  req.Budget - 100,
		Purchases: []basket.Purchase{
			{ItemID: "buckwheat_900", Name: "Гречка 900 г", Category: "buckwheat",
				Packs: 2, Price: 90, Cost: 180},
		},
	}
	for _, id := range []string{"pea_soup", "buckwheat_chicken", "oatmeal"} {
		if !slices.Contains(req.Removed, id) {
			res.Dishes = append(res.Dishes, basket.Dish{ID: id, Name: "Блюдо " + id, Portions: 7})
		}
	}
	for n := range nutrition.NumNutrients {
		res.Coverage = append(res.Coverage,
			basket.Coverage{Nutrient: n, Percent: 120, Target: 100})
	}
	return res
}

func newDialog(t *testing.T, p Planner, timeout time.Duration) *Dialog {
	t.Helper()
	data := loadData(t)
	d, err := New(Config{
		Planner:   p,
		Norms:     data.Norms,
		Recipes:   data.Recipes,
		Store:     data.Catalog.Meta.Store,
		PriceDate: data.Catalog.Meta.CapturedAt,
		Timeout:   timeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

type chat struct {
	t       *testing.T
	d       *Dialog
	s       Session
	replies []Reply
}

func (c *chat) send(u Update) []Reply {
	c.t.Helper()
	c.s, c.replies = c.d.Next(c.t.Context(), c.s, u)
	if len(c.replies) == 0 {
		c.t.Fatalf("no replies to %+v", u)
	}
	for _, r := range c.replies {
		if n := textLen(r.Text); n >= 4096 || r.Text == "" {
			c.t.Errorf("reply length %d, want in (0, 4096): %q", n, r.Text)
		}
		for _, row := range r.Buttons {
			for _, b := range row {
				if len(b.Data) > maxCallback || b.Data == "" || b.Text == "" {
					c.t.Errorf("bad button %+v", b)
				}
			}
		}
	}
	return c.replies
}

func (c *chat) say(text string) []Reply {
	c.t.Helper()
	return c.send(Update{Text: text})
}

func (c *chat) press(label string) []Reply {
	c.t.Helper()
	b, ok := find(c.replies, label)
	if !ok {
		c.t.Fatalf("no button %q in %s", label, dump(c.replies))
	}
	return c.send(Update{Data: b.Data})
}

func find(replies []Reply, label string) (Button, bool) {
	for _, r := range replies {
		for _, row := range r.Buttons {
			for _, b := range row {
				if b.Text == label {
					return b, true
				}
			}
		}
	}
	return Button{}, false
}

func buttons(replies []Reply, prefix string) []Button {
	var out []Button
	for _, r := range replies {
		for _, row := range r.Buttons {
			for _, b := range row {
				if strings.HasPrefix(b.Text, prefix) {
					out = append(out, b)
				}
			}
		}
	}
	return out
}

func dump(replies []Reply) string {
	var b strings.Builder
	for _, r := range replies {
		fmt.Fprintf(&b, "\n---\n%s\n%v", r.Text, r.Buttons)
	}
	return b.String()
}

func priceDay(t *testing.T) string {
	t.Helper()
	day, err := time.Parse(time.DateOnly, loadData(t).Catalog.Meta.CapturedAt)
	if err != nil {
		t.Fatal(err)
	}
	return day.Format("02.01.2006")
}

func mustContain(t *testing.T, r Reply, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(r.Text, s) {
			t.Errorf("reply does not contain %q:\n%s", s, r.Text)
		}
	}
}

func TestFullDialog(t *testing.T) {
	p, err := testPlanner()
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{next: p}
	c := &chat{t: t, d: newDialog(t, rec, 0)}

	got := c.say("/start")
	mustContain(t, got[0], "Здравствуйте", "На какую сумму")
	for _, v := range []string{"1000\u00a0₽", "2000\u00a0₽", "3000\u00a0₽", "5000\u00a0₽"} {
		if _, ok := find(got, v); !ok {
			t.Errorf("no budget button %q", v)
		}
	}

	got = c.press("3000\u00a0₽")
	if !got[0].Edit || c.s.Step != StepFamily || c.s.Budget != 3000 {
		t.Fatalf("after budget: step %v budget %v edit %v", c.s.Step, c.s.Budget, got[0].Edit)
	}
	c.press("Женщина")
	c.press("30-44 года")
	c.press("Ребёнок")
	c.press("7-10 лет")
	got = c.press("Ребёнок")
	if _, ok := find(got, "18-29 лет"); ok {
		t.Error("child ages must not offer adult groups")
	}
	got = c.press("11-14 лет")
	mustContain(t, got[0], "мальчик или девочка")
	got = c.press("Мальчик")
	mustContain(t, got[0], "1. женщина 30-44 года", "2. ребёнок 7-10 лет",
		"3. мальчик 11-14 лет")

	got = c.press("Готово")
	mustContain(t, got[0], "Сейчас едим всё")
	got = c.press("Рыба: есть")
	mustContain(t, got[0], "Не едим: рыба.")
	if _, ok := find(got, "Рыба: не едим"); !ok {
		t.Error("fish toggle did not switch on")
	}

	got = c.press("Посчитать корзину")
	if len(got) != 3 || c.s.Step != StepResult {
		t.Fatalf("result: %d replies, step %v, want 3 and result%s",
			len(got), c.s.Step, dump(got))
	}
	mustContain(t, got[0], "Корзина на неделю на 3000\u00a0₽", "Кальций", "Белки",
		"Покупки стоят", "%")
	mustContain(t, got[1], "Список покупок", "Пятёрочка", priceDay(t), "Итого")
	mustContain(t, got[2], "Меню на неделю", "1. ")

	req := rec.last(t)
	wantMembers := []nutrition.Member{
		{Sex: nutrition.Female, Age: 30},
		{Sex: nutrition.Female, Age: 7},
		{Sex: nutrition.Male, Age: 11},
	}
	if req.Budget != 3000 || !slices.Equal(req.Members, wantMembers) ||
		!slices.Equal(req.Exclude, []recipes.Tag{recipes.Fish}) {
		t.Errorf("request = %+v", req)
	}
	res := rec.lastResult(t)
	if res.Total > 3000 {
		t.Errorf("total %v over budget", res.Total)
	}

	removes := buttons(got, "Убрать: ")
	if len(removes) != len(res.Dishes) || len(removes) == 0 {
		t.Fatalf("remove buttons %d, dishes %d", len(removes), len(res.Dishes))
	}
	if _, ok := find(got[2:], "Начать заново"); !ok {
		t.Error("no restart button under the menu")
	}
	gone := strings.TrimPrefix(removes[0].Text, "Убрать: ")
	got = c.press(removes[0].Text)
	if len(got) != 3 {
		t.Fatalf("after remove: %d replies%s", len(got), dump(got))
	}
	if strings.Contains(got[2].Text, ". "+gone+":") {
		t.Errorf("removed dish %q is still in the menu:\n%s", gone, got[2].Text)
	}
	if want := strings.TrimPrefix(removes[0].Data, "rm:"); !slices.Equal(c.s.Removed,
		[]string{want}) || !slices.Equal(rec.last(t).Removed, []string{want}) {
		t.Errorf("removed = %v, request %v, want [%s]", c.s.Removed, rec.last(t).Removed, want)
	}

	got = c.press("Начать заново")
	if c.s.Step != StepBudget || len(c.s.Family) != 0 || c.s.Removed != nil {
		t.Errorf("restart left session %+v", c.s)
	}
	mustContain(t, got[0], "На какую сумму")
}

func TestTypedBudget(t *testing.T) {
	tests := []struct {
		text string
		want float64
		err  string
	}{
		{"3000", 3000, ""},
		{"2 500 ₽", 2500, ""},
		{"1500 руб.", 1500, ""},
		{"1200,50", 1200.5, ""},
		{"abc", 0, "Не понял сумму"},
		{"0", 0, "больше нуля"},
		{"-5", 0, "больше нуля"},
		{"1000000", 0, "слишком большая"},
	}
	d := newDialog(t, planFunc(nil), 0)
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			s, got := d.Next(t.Context(), Session{}, Update{Text: tt.text})
			if tt.err != "" {
				if s.Step != StepBudget {
					t.Errorf("step = %v, want budget", s.Step)
				}
				mustContain(t, got[0], tt.err, "На какую сумму")
				return
			}
			if s.Step != StepFamily || s.Budget != tt.want {
				t.Errorf("step %v budget %v, want family %v", s.Step, s.Budget, tt.want)
			}
			mustContain(t, got[0], "Кто будет есть")
		})
	}
}

func TestFamilyEditing(t *testing.T) {
	c := &chat{t: t, d: newDialog(t, planFunc(nil), 0)}
	c.say("/start@korzina_bot")
	c.press("1000\u00a0₽")

	got := c.press("Готово")
	mustContain(t, got[0], "Сначала добавьте хотя бы одного человека")
	if c.s.Step != StepFamily {
		t.Errorf("step = %v, want family", c.s.Step)
	}
	if _, ok := find(got, "Убрать последнего"); ok {
		t.Error("undo shown for an empty family")
	}

	c.press("Мужчина")
	got = c.press("Назад")
	if c.s.Step != StepFamily || len(c.s.Family) != 0 {
		t.Errorf("back: step %v family %v", c.s.Step, c.s.Family)
	}
	mustContain(t, got[0], "Кто будет есть")

	c.press("Мужчина")
	c.press("75 лет и старше")
	c.press("Женщина")
	c.press("18-29 лет")
	got = c.press("Убрать последнего")
	if len(c.s.Family) != 1 || c.s.Family[0].Kind != Man {
		t.Errorf("undo: family %v, want one man", c.s.Family)
	}
	mustContain(t, got[0], "1. мужчина 75 лет и старше")

	for range maxFamily - 1 {
		c.press("Ребёнок")
		c.press("1-2 года")
	}
	got = c.replies
	if _, ok := find(got, "Ребёнок"); ok {
		t.Errorf("family of %d still offers to add more", len(c.s.Family))
	}
	mustContain(t, got[0], fmt.Sprintf("Больше %d человек", maxFamily))
	s, _ := c.d.Next(t.Context(), c.s, Update{Data: "who:c"})
	if s.Step != StepFamily {
		t.Error("stale add button let the family grow past the limit")
	}
}

func TestTextAndStaleButtons(t *testing.T) {
	c := &chat{t: t, d: newDialog(t, planFunc(nil), 0)}
	c.say("/start")
	c.press("2000\u00a0₽")

	got := c.say("женщина 30")
	mustContain(t, got[0], "Нажмите одну из кнопок", "Кто будет есть")
	if c.s.Step != StepFamily {
		t.Errorf("text moved the dialog to %v", c.s.Step)
	}

	got = c.send(Update{Data: "calc"})
	mustContain(t, got[0], "Эта кнопка уже не работает", "Кто будет есть")
	if got[0].Edit {
		t.Error("stale button must not edit the old message")
	}
	got = c.send(Update{Data: "budget:5000"})
	mustContain(t, got[0], "Эта кнопка уже не работает")
	if c.s.Budget != 2000 {
		t.Errorf("stale budget button changed budget to %v", c.s.Budget)
	}
	for _, data := range []string{"age:999", "age:x", "ex:wine", "sex:x", "rm:", "nonsense"} {
		before := c.s
		c.send(Update{Data: data})
		if c.s.Step != before.Step || len(c.s.Family) != len(before.Family) {
			t.Errorf("%q changed the session", data)
		}
	}
	c.press("Женщина")
	adult := slices.IndexFunc(c.d.groups, func(g nutrition.AgeGroup) bool { return !g.Child })
	c.send(Update{Data: "age:0"})
	if c.s.Step != StepAge {
		t.Error("child age accepted for a woman")
	}
	c.send(Update{Data: fmt.Sprintf("age:%d", adult)})
	if c.s.Step != StepFamily || len(c.s.Family) != 1 {
		t.Errorf("adult age not accepted: %+v", c.s)
	}
}

func TestInvalidButtonsOnTheirStep(t *testing.T) {
	var calls int
	p := planFunc(func(_ context.Context, req basket.Request) (basket.Result, error) {
		calls++
		return fakeResult(req), nil
	})
	d := newDialog(t, p, 0)
	byS := slices.IndexFunc(d.groups, func(g nutrition.AgeGroup) bool {
		return g.Child && g.BySex
	})
	if byS < 0 {
		t.Fatal("no child age group split by sex")
	}
	woman := []Person{{Kind: Woman, Group: len(d.groups) - 1, Sex: nutrition.Female}}
	tests := []struct {
		name string
		s    Session
		data []string
	}{
		{"age", Session{Step: StepAge, Budget: 1000, Kind: Woman},
			[]string{"age:-1", "age:x", fmt.Sprintf("age:%d", len(d.groups)), "age:999"}},
		{"sex", Session{Step: StepSex, Budget: 1000, Kind: Child, Group: byS},
			[]string{"sex:x", "sex:", "sex:F"}},
		{"exclude", Session{Step: StepExclude, Budget: 1000, Family: woman},
			[]string{"ex:wine", "ex:"}},
		{"result", Session{Step: StepResult, Budget: 1000, Family: woman},
			[]string{"rm:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, data := range tt.data {
				s, got := d.Next(t.Context(), tt.s, Update{Data: data})
				if s.Step != tt.s.Step || len(s.Family) != len(tt.s.Family) ||
					len(s.Exclude) != 0 || len(s.Removed) != 0 {
					t.Errorf("%q changed the session to %+v", data, s)
				}
				mustContain(t, got[0], "Эта кнопка уже не работает")
			}
		})
	}
	if calls != 0 {
		t.Errorf("planner calls = %d, want 0", calls)
	}
}

func TestWaitsForFreeWorker(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	p := planFunc(func(_ context.Context, req basket.Request) (basket.Result, error) {
		close(started)
		<-release
		return fakeResult(req), nil
	})
	data := loadData(t)
	d, err := New(Config{Planner: p, Norms: data.Norms, Timeout: 50 * time.Millisecond, Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := Session{Step: StepExclude, Budget: 1000, Family: []Person{{Kind: Woman,
		Group: len(d.groups) - 1, Sex: nutrition.Female}}}
	wg.Go(func() { d.Next(context.Background(), s, Update{Data: dataCalc}) })
	<-started
	_, got := d.Next(t.Context(), s, Update{Data: dataCalc})
	close(release)
	wg.Wait()
	mustContain(t, got[0], "Попробуйте ещё раз через минуту")
}

func TestCanceledCalculation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	p := planFunc(func(ctx context.Context, _ basket.Request) (basket.Result, error) {
		cancel()
		return basket.Result{}, ctx.Err()
	})
	d := newDialog(t, p, 0)
	s := Session{Step: StepExclude, Budget: 1000, Family: []Person{{Kind: Woman,
		Group: len(d.groups) - 1, Sex: nutrition.Female}}}
	got, replies := d.Next(ctx, s, Update{Data: dataCalc})
	mustContain(t, replies[0], "Расчёт прервался")
	if got.Step != StepExclude {
		t.Errorf("step = %v, want exclude", got.Step)
	}
}

func TestHelpKeepsSession(t *testing.T) {
	c := &chat{t: t, d: newDialog(t, planFunc(nil), 0)}
	c.say("/start")
	c.press("3000\u00a0₽")
	before := c.s
	got := c.say("/help")
	if c.s.Step != before.Step || c.s.Budget != before.Budget {
		t.Errorf("help changed the session: %+v", c.s)
	}
	mustContain(t, got[0], "Как это работает", "/start", "не ест", "Убрать",
		"Пятёрочка", priceDay(t))
}

func TestRemoveDish(t *testing.T) {
	rec := &recorder{next: planFunc(func(_ context.Context, req basket.Request) (
		basket.Result, error,
	) {
		return fakeResult(req), nil
	})}
	c := &chat{t: t, d: newDialog(t, rec, 0)}
	c.say("/start")
	c.press("5000\u00a0₽")
	c.press("Мужчина")
	c.press("30-44 года")
	c.press("Готово")
	got := c.press("Посчитать корзину")
	mustContain(t, got[2], "Блюдо pea_soup: 7\u00a0порций")
	got = c.press("Убрать: Блюдо pea_soup")
	if strings.Contains(got[2].Text, "pea_soup") {
		t.Errorf("menu still has the removed dish:\n%s", got[2].Text)
	}
	c.press("Убрать: Блюдо oatmeal")
	if want := []string{"pea_soup", "oatmeal"}; !slices.Equal(rec.last(t).Removed, want) {
		t.Errorf("removed = %v, want %v", rec.last(t).Removed, want)
	}
	got = c.say("ещё")
	mustContain(t, got[0], "Корзина уже собрана")
}

func TestHowToCook(t *testing.T) {
	p := planFunc(func(_ context.Context, req basket.Request) (basket.Result, error) {
		return fakeResult(req), nil
	})
	c := &chat{t: t, d: newDialog(t, p, 0)}
	c.say("/start")
	c.press("5000\u00a0₽")
	c.press("Мужчина")
	c.press("30-44 года")
	c.press("Готово")
	got := c.press("Посчитать корзину")
	mustContain(t, got[2], "«Как готовить»")
	if hows := buttons(got, "Как готовить: "); len(hows) != 1 {
		t.Fatalf("how buttons = %v, want only pea_soup with a known recipe", hows)
	}
	if rows := got[2].Buttons; len(rows) < 2 || len(rows[0]) != 1 || len(rows[1]) != 1 ||
		rows[0][0].Text != "Как готовить: Блюдо pea_soup" ||
		rows[1][0].Text != "Убрать: Блюдо pea_soup" {
		t.Errorf("first dish rows = %v, want how and remove on separate rows", rows)
	}
	before := c.s
	got = c.press("Как готовить: Блюдо pea_soup")
	if len(got) != 1 || got[0].Edit || len(got[0].Buttons) != 0 {
		t.Fatalf("recipe replies:%s", dump(got))
	}
	mustContain(t, got[0], "Гороховый суп\nГотовить в кастрюле, 90\u00a0мин.",
		"На одну порцию взрослого:\n• ", "\n• горох 70 г\n",
		"Как готовить:\n1. Замочите горох в холодной воде на ночь, воду слейте.\n2. ")
	if c.s.Step != StepResult || !slices.Equal(c.s.Removed, before.Removed) {
		t.Errorf("recipe changed the session: %+v", c.s)
	}

	stale := Session{Step: StepBudget}
	next, got := c.d.Next(t.Context(), stale, Update{Data: "how:pea_soup"})
	if len(got) != 1 || next.Step != stale.Step {
		t.Fatalf("recipe from an old menu: session %+v, replies:%s", next, dump(got))
	}
	mustContain(t, got[0], "Гороховый суп\nГотовить в кастрюле")
	_, got = c.d.Next(t.Context(), before, Update{Data: "how:pizza"})
	mustContain(t, got[0], "Эта кнопка уже не работает.")
}

func TestPlannerFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"no solution", basket.ErrNoSolution, "сумму побольше"},
		{"invalid", fmt.Errorf("%w: every dish is excluded", basket.ErrInvalidRequest),
			"Не из чего собрать меню"},
		{"other", errors.New("boom"), "Что-то пошло не так"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fail := false
			p := planFunc(func(_ context.Context, req basket.Request) (basket.Result, error) {
				if fail {
					return basket.Result{}, tt.err
				}
				return fakeResult(req), nil
			})
			c := &chat{t: t, d: newDialog(t, p, 0)}
			c.say("/start")
			c.press("1000\u00a0₽")
			c.press("Женщина")
			c.press("45-64 года")
			c.press("Готово")
			fail = true
			got := c.press("Посчитать корзину")
			mustContain(t, got[0], tt.want)
			if c.s.Step != StepExclude {
				t.Errorf("step = %v, want exclude", c.s.Step)
			}
			if _, ok := find(got, "Начать заново"); !ok {
				t.Error("no restart button on failure")
			}

			fail = false
			c.send(Update{Data: "calc"})
			fail = true
			c.send(Update{Data: "rm:pea_soup"})
			mustContain(t, c.replies[0], tt.want)
			if c.s.Removed != nil || c.s.Step != StepResult {
				t.Errorf("failed remove changed session: %+v", c.s)
			}
		})
	}
}

func TestBusyPlanner(t *testing.T) {
	p := planFunc(func(ctx context.Context, _ basket.Request) (basket.Result, error) {
		<-ctx.Done()
		return basket.Result{}, fmt.Errorf("solve: %w", ctx.Err())
	})
	d := newDialog(t, p, 20*time.Millisecond)
	s := Session{Step: StepExclude, Budget: 1000, Family: []Person{{Kind: Woman, Group: 6,
		Sex: nutrition.Female}}}
	_, got := d.Next(t.Context(), s, Update{Data: "calc"})
	mustContain(t, got[0], "Попробуйте ещё раз через минуту")
}

func TestUpdateSlow(t *testing.T) {
	for data, want := range map[string]bool{
		"calc": true, "rm:pea_soup": true, "ex:fish": false, "": false, "rmx": false,
	} {
		if got := (Update{Data: data}).Slow(); got != want {
			t.Errorf("Slow(%q) = %v, want %v", data, got, want)
		}
	}
}

func TestDishButtonsFitCallbackData(t *testing.T) {
	for _, r := range loadData(t).Recipes {
		for _, prefix := range []string{dataRemove, dataHow} {
			if n := len(prefix + ":" + r.ID); n > maxCallback {
				t.Errorf("recipe %q: %s callback data %d bytes, limit %d",
					r.ID, prefix, n, maxCallback)
			}
		}
	}
}

func TestSplit(t *testing.T) {
	line := strings.Repeat("щ", 99) + "\n"
	long := strings.Repeat(line, 100)
	r := Reply{Text: long, Buttons: [][]Button{{restartButton()}}, Edit: true}
	parts := Split(r)
	if len(parts) < 3 {
		t.Fatalf("got %d parts, want at least 3", len(parts))
	}
	var joined strings.Builder
	for i, p := range parts {
		if n := textLen(p.Text); n > MaxText {
			t.Errorf("part %d has %d characters", i, n)
		}
		if (i == len(parts)-1) != (p.Buttons != nil) {
			t.Errorf("part %d buttons = %v", i, p.Buttons)
		}
		if p.Edit != (i == 0) {
			t.Errorf("part %d edit = %v", i, p.Edit)
		}
		joined.WriteString(p.Text + "\n")
	}
	if joined.String() != long {
		t.Error("split lost text")
	}

	single := strings.Repeat("я", 2*MaxText+10)
	parts = Split(Reply{Text: single})
	if len(parts) != 3 || textLen(parts[0].Text) != MaxText {
		t.Errorf("one long line split into %d parts", len(parts))
	}
	if got := Split(Reply{Text: "короткий"}); len(got) != 1 || got[0].Text != "короткий" {
		t.Errorf("short reply split: %v", got)
	}
}

func TestNewValidates(t *testing.T) {
	data := loadData(t)
	if _, err := New(Config{Norms: data.Norms}); err == nil {
		t.Error("nil planner accepted")
	}
	if _, err := New(Config{Planner: planFunc(nil)}); err == nil {
		t.Error("nil norms accepted")
	}
}

func TestShoppingGroupsAndCleansNames(t *testing.T) {
	d := newDialog(t, planFunc(func(context.Context, basket.Request) (basket.Result, error) {
		return basket.Result{}, nil
	}), time.Second)
	got := d.shopping(basket.Result{
		Total: 510,
		Purchases: []basket.Purchase{
			{Name: "Гречка ядрица 900г, 900 г", Category: "buckwheat",
				Packs: 2, PackSize: 900, PackUnit: "г", Price: 70, Cost: 140},
			{Name: "Морковь, Цена за 1 кг", Category: "carrot",
				Packs: 1, PackSize: 1000, PackUnit: "г", Price: 74, Cost: 74},
			{Name: "Яйцо куриное Галичское С1 10шт., 10 шт", Category: "eggs",
				Packs: 2, PackSize: 10, PackUnit: "шт", Price: 107, Cost: 214},
		},
	})
	text := strings.ReplaceAll(got.Text, " ", " ")
	want := "Овощи и фрукты:\n• Морковь: 1 кг, 74 ₽\n\n" +
		"Молочное и яйца:\n• Яйцо куриное Галичское С1: 20 шт. (2 уп. × 107 ₽) = 214 ₽\n\n" +
		"Крупы и бакалея:\n• Гречка ядрица 900 г: 2 уп. × 70 ₽ = 140 ₽\n"
	if !strings.Contains(text, want) {
		t.Errorf("shopping text:\n%s\nwant fragment:\n%s", text, want)
	}
}
