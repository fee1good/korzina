package dialog

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

func (d *Dialog) prompt(s Session, note string) Reply {
	switch s.Step {
	case StepFamily:
		return d.familyPrompt(s, note)
	case StepAge:
		return withNote(d.agePrompt(s.Kind), note)
	case StepSex:
		return withNote(d.sexPrompt(s.Group), note)
	case StepExclude:
		return withNote(d.excludePrompt(s), note)
	case StepResult:
		return Reply{
			Text: strings.TrimSpace(note + "\nКорзина уже собрана. Чтобы посчитать " +
				"другую, нажмите «Начать заново»."),
			Buttons: [][]Button{{restartButton()}},
		}
	default:
		return d.budgetPrompt(false, note)
	}
}

func withNote(r Reply, note string) Reply {
	if note != "" {
		r.Text = note + "\n\n" + r.Text
	}
	return r
}

func (d *Dialog) budgetPrompt(greet bool, note string) Reply {
	var b strings.Builder
	if greet {
		b.WriteString("Здравствуйте! Я помогу потратить продуктовый сертификат " +
			"с пользой: подберу продукты на неделю, чтобы семье хватило " +
			"еды, белка и витаминов.\n\n")
	}
	if note != "" {
		b.WriteString(note + "\n\n")
	}
	b.WriteString("На какую сумму сертификат? Нажмите кнопку или напишите сумму числом.")
	row := make([]Button, 0, len(Budgets))
	for _, v := range Budgets {
		row = append(row, Button{
			Text: labels.Rub(float64(v)),
			Data: dataBudget + ":" + strconv.Itoa(v),
		})
	}
	return Reply{Text: b.String(), Buttons: [][]Button{row[:2], row[2:]}}
}

func (d *Dialog) familyPrompt(s Session, note string) Reply {
	var b strings.Builder
	if note != "" {
		b.WriteString(note + "\n\n")
	}
	fmt.Fprintf(&b, "Сумма: %s.\n\n", labels.Rub(s.Budget))
	if len(s.Family) == 0 {
		b.WriteString("Кто будет есть? Добавьте по очереди всех членов семьи.")
	} else {
		b.WriteString("Семья:\n")
		for i, p := range s.Family {
			fmt.Fprintf(&b, "%d. %s\n", i+1, d.personLabel(p))
		}
		if len(s.Family) >= maxFamily {
			fmt.Fprintf(&b, "\nБольше %d человек добавить нельзя.", maxFamily)
		} else {
			b.WriteString("\nДобавьте ещё человека или нажмите «Готово».")
		}
	}
	var rows [][]Button
	if len(s.Family) < maxFamily {
		rows = append(rows, []Button{
			{Text: "Женщина", Data: dataWho + ":" + string(Woman)},
			{Text: "Мужчина", Data: dataWho + ":" + string(Man)},
			{Text: "Ребёнок", Data: dataWho + ":" + string(Child)},
		})
	}
	last := []Button{{Text: "Готово", Data: dataDone}}
	if len(s.Family) > 0 {
		last = append([]Button{{Text: "Убрать последнего", Data: dataUndo}}, last...)
	}
	return Reply{Text: b.String(), Buttons: append(rows, last)}
}

func (d *Dialog) agePrompt(kind Kind) Reply {
	who := map[Kind]string{Woman: "женщине", Man: "мужчине", Child: "ребёнку"}[kind]
	var row []Button
	var rows [][]Button
	for i, g := range d.groups {
		if g.Child != (kind == Child) {
			continue
		}
		row = append(row, Button{Text: groupLabel(g), Data: dataAge + ":" + strconv.Itoa(i)})
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	rows = append(rows, []Button{{Text: "Назад", Data: dataBack}})
	return Reply{Text: "Сколько лет " + who + "?", Buttons: rows}
}

func (d *Dialog) sexPrompt(group int) Reply {
	return Reply{
		Text: fmt.Sprintf("Ребёнку %s. Это мальчик или девочка? "+
			"В этом возрасте нормы у них разные.", groupLabel(d.groups[group])),
		Buttons: [][]Button{
			{
				{Text: "Мальчик", Data: dataSex + ":" + string(nutrition.Male)},
				{Text: "Девочка", Data: dataSex + ":" + string(nutrition.Female)},
			},
			{{Text: "Назад", Data: dataBack}},
		},
	}
}

func (d *Dialog) excludePrompt(s Session) Reply {
	var rows [][]Button
	var off []string
	for _, t := range labels.Tags() {
		mark := "есть"
		if slices.Contains(s.Exclude, t.Tag) {
			mark = "не едим"
			off = append(off, t.Name)
		}
		rows = append(rows, []Button{{
			Text: fmt.Sprintf("%s: %s", capitalize(t.Name), mark),
			Data: dataExclude + ":" + string(t.Tag),
		}})
	}
	rows = append(rows, []Button{{Text: "Посчитать корзину", Data: dataCalc}})
	text := "Есть ли продукты, которые ваша семья не ест? Нажмите на них, " +
		"чтобы отметить. Нажмите ещё раз, чтобы снять отметку.\n\n"
	if len(off) == 0 {
		text += "Сейчас едим всё."
	} else {
		text += "Не едим: " + strings.Join(off, ", ") + "."
	}
	text += "\n\nКогда готово, нажмите «Посчитать корзину»."
	return Reply{Text: text, Buttons: rows}
}

func (d *Dialog) help() Reply {
	text := "Я собираю продуктовую корзину на неделю на сумму вашего сертификата.\n\n" +
		"Как это работает:\n" +
		"1. Выберите сумму сертификата или напишите её числом.\n" +
		"2. Добавьте всех, кто будет есть: взрослых и детей, с возрастом.\n" +
		"3. Отметьте продукты, которые ваша семья не ест.\n" +
		"4. Я пришлю, что купить, сколько это стоит и что из этого приготовить.\n\n" +
		"Продукты подобраны так, чтобы еды хватило на 7 дней и в ней было " +
		"достаточно белка, витаминов и минералов. Проценты показывают, " +
		"какую часть недельной нормы закрывает меню.\n\n" +
		"Под меню у каждого блюда есть кнопка «Как готовить» с рецептом. " +
		"Не нравится блюдо? Нажмите «Убрать», и я пересчитаю корзину.\n\n" +
		"Начать сначала: /start\n\n" +
		"Я не спрашиваю имён и телефонов. Ответы помню только сутки, " +
		"чтобы пересчитать корзину."
	if d.store != "" {
		text += "\n\nЦены: " + d.store + priceDate(d.priceDate, ", на ") + "."
	}
	return Reply{Text: text}
}

func (d *Dialog) resultReplies(s Session, res basket.Result) []Reply {
	var out []Reply
	for _, r := range []Reply{d.summary(s, res), d.shopping(res), d.menu(res)} {
		out = append(out, Split(r)...)
	}
	return out
}

func (d *Dialog) summary(s Session, res basket.Result) Reply {
	var b strings.Builder
	fmt.Fprintf(&b, "Корзина на неделю на %s\n", labels.Rub(res.Budget))
	people := make([]string, 0, len(s.Family))
	for _, p := range s.Family {
		people = append(people, d.personLabel(p))
	}
	fmt.Fprintf(&b, "Семья: %s\n", strings.Join(people, ", "))
	fmt.Fprintf(&b, "Покупки стоят %s, останется %s.\n",
		labels.Rub(res.Total), labels.Rub(math.Max(0, res.Budget-res.Total)))
	b.WriteString("\nСколько недельной нормы даёт меню:\n")
	for _, c := range res.Coverage {
		mark := "✓"
		tail := ""
		if c.Short() {
			mark = "✗"
			tail = ", не хватает"
		}
		fmt.Fprintf(&b, "%s %s: %s%%%s\n",
			mark, labels.NutrientOf(c.Nutrient).Name, labels.Percent(c), tail)
	}
	b.WriteString("\n✓ значит, что норма набрана: 100% и больше, " +
		"а для энергии 90% и больше.")
	if short := res.Shortfalls(); len(short) > 0 {
		names := make([]string, 0, len(short))
		for _, c := range short {
			names = append(names, strings.ToLower(labels.NutrientOf(c.Nutrient).Name))
		}
		fmt.Fprintf(&b, " На эту сумму не хватает: %s.", strings.Join(names, ", "))
	}
	return Reply{Text: b.String()}
}

func (d *Dialog) shopping(res basket.Result) Reply {
	var b strings.Builder
	b.WriteString("Список покупок")
	if d.store != "" {
		fmt.Fprintf(&b, " (%s%s)", d.store, priceDate(d.priceDate, ", цены на "))
	}
	b.WriteString(":\n")
	for _, sec := range labels.Sections(res.Purchases) {
		fmt.Fprintf(&b, "\n%s:\n", sec.Name)
		for _, p := range sec.Purchases {
			name := labels.ProductName(p.Name)
			if p.Packs == 1 {
				fmt.Fprintf(&b, "• %s: %s, %s\n", name, labels.Quantity(p), labels.Rub(p.Cost))
				continue
			}
			fmt.Fprintf(&b, "• %s: %s = %s\n", name, labels.Detail(p), labels.Rub(p.Cost))
		}
	}
	fmt.Fprintf(&b, "\nИтого: %s", labels.Rub(res.Total))
	return Reply{Text: b.String()}
}

func (d *Dialog) menu(res basket.Result) Reply {
	var b strings.Builder
	b.WriteString("Меню на неделю:\n")
	rows := make([][]Button, 0, len(res.Dishes)+1)
	for i, dish := range res.Dishes {
		fmt.Fprintf(&b, "%d. %s: %s\n", i+1, dish.Name, labels.Portions(dish.Portions))
		var row []Button
		if _, ok := d.recipes[dish.ID]; ok {
			if data := dataHow + ":" + dish.ID; len(data) <= maxCallback {
				row = append(row, Button{Text: "Как готовить: " + dish.Name, Data: data})
			}
		}
		if data := dataRemove + ":" + dish.ID; len(data) <= maxCallback {
			row = append(row, Button{Text: "Убрать: " + dish.Name, Data: data})
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	b.WriteString("\nКак приготовить блюдо, покажет кнопка «Как готовить». " +
		"Не нравится блюдо? Нажмите «Убрать», и я пересчитаю корзину без него.")
	rows = append(rows, []Button{restartButton()})
	return Reply{Text: b.String(), Buttons: rows}
}

func recipeReply(r recipes.Recipe) Reply {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s, %s.\n\nНа одну порцию взрослого:\n",
		r.Name, labels.Cookware(r.Cookware), labels.Minutes(r.Minutes))
	for _, in := range r.Ingredients {
		fmt.Fprintf(&b, "• %s %s г\n",
			strings.ToLower(labels.Category(in.Category)), labels.Grams(in.Grams))
	}
	b.WriteString("\nКак готовить:\n")
	for i, st := range r.Steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, st)
	}
	return Reply{Text: strings.TrimRight(b.String(), "\n")}
}

func (d *Dialog) personLabel(p Person) string {
	g := groupLabel(d.groups[p.Group])
	switch {
	case p.Kind == Woman:
		return "женщина " + g
	case p.Kind == Man:
		return "мужчина " + g
	case !d.groups[p.Group].BySex:
		return "ребёнок " + g
	case p.Sex == nutrition.Male:
		return "мальчик " + g
	default:
		return "девочка " + g
	}
}

func groupLabel(g nutrition.AgeGroup) string {
	if g.Open() {
		return fmt.Sprintf("%d %s и старше", g.From, labels.Plural(g.From, "год", "года", "лет"))
	}
	return fmt.Sprintf("%d-%d %s", g.From, g.To, labels.Plural(g.To, "год", "года", "лет"))
}

func capitalize(s string) string {
	for i := range s {
		if i > 0 {
			return strings.ToUpper(s[:i]) + s[i:]
		}
	}
	return strings.ToUpper(s)
}

func priceDate(iso, prefix string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return ""
	}
	return prefix + t.Format("02.01.2006")
}

func textLen(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}

func splitText(text string, limit int) []string {
	if textLen(text) <= limit {
		return []string{text}
	}
	var out []string
	var cur strings.Builder
	size := 0
	flush := func() {
		if s := strings.TrimRight(cur.String(), "\n"); s != "" {
			out = append(out, s)
		}
		cur.Reset()
		size = 0
	}
	for line := range strings.SplitAfterSeq(text, "\n") {
		for textLen(line) > limit {
			flush()
			head, rest := cutText(line, limit)
			out = append(out, head)
			line = rest
		}
		if size+textLen(line) > limit {
			flush()
		}
		cur.WriteString(line)
		size += textLen(line)
	}
	flush()
	return out
}

func cutText(s string, limit int) (string, string) {
	n := 0
	for i, r := range s {
		w := max(utf16.RuneLen(r), 1)
		if n+w > limit {
			return s[:i], s[i:]
		}
		n += w
	}
	return s, ""
}
