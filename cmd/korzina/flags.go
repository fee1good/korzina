package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/fee1good/korzina/internal/nutrition"
	"github.com/fee1good/korzina/internal/recipes"
)

type memberList struct {
	members []nutrition.Member
}

func (l *memberList) String() string {
	if l == nil {
		return ""
	}
	parts := make([]string, len(l.members))
	for i, m := range l.members {
		parts[i] = fmt.Sprintf("%s:%d", m.Sex, m.Age)
		if m.Activity != 0 {
			parts[i] += fmt.Sprintf(":%d", m.Activity)
		}
	}
	return strings.Join(parts, ",")
}

func (l *memberList) Set(s string) error {
	m, err := parseMember(s)
	if err != nil {
		return err
	}
	l.members = append(l.members, m)
	return nil
}

func parseMember(s string) (nutrition.Member, error) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return nutrition.Member{}, fmt.Errorf(
			"member %q: want sex:age[:activity]", s)
	}
	var m nutrition.Member
	switch sex := nutrition.Sex(strings.ToLower(parts[0])); sex {
	case nutrition.Female, nutrition.Male:
		m.Sex = sex
	default:
		return nutrition.Member{}, fmt.Errorf(
			"member %q: sex must be f or m", s)
	}
	age, err := strconv.Atoi(parts[1])
	if err != nil || age < 0 {
		return nutrition.Member{}, fmt.Errorf(
			"member %q: age must be a whole number of years", s)
	}
	m.Age = age
	if len(parts) == 3 {
		act, err := strconv.Atoi(parts[2])
		if err != nil || act <= 0 {
			return nutrition.Member{}, fmt.Errorf(
				"member %q: activity must be a positive group number", s)
		}
		m.Activity = act
	}
	return m, nil
}

type tagList struct {
	tags []recipes.Tag
}

func (l *tagList) String() string {
	if l == nil {
		return ""
	}
	parts := make([]string, len(l.tags))
	for i, t := range l.tags {
		parts[i] = string(t)
	}
	return strings.Join(parts, ",")
}

func (l *tagList) Set(s string) error {
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		t, ok := recipes.ParseTag(part)
		if !ok {
			return fmt.Errorf("unknown tag %q, want fish, meat, dairy or eggs", part)
		}
		if !slices.Contains(l.tags, t) {
			l.tags = append(l.tags, t)
		}
	}
	return nil
}

type idList struct {
	ids []string
}

func (l *idList) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(l.ids, ",")
}

func (l *idList) Set(s string) error {
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("%q: want dish ids separated by commas", s)
		}
		if !slices.Contains(l.ids, part) {
			l.ids = append(l.ids, part)
		}
	}
	return nil
}

type gramsMap struct {
	grams map[string]float64
}

func (g *gramsMap) String() string {
	if g == nil {
		return ""
	}
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(g.grams)) {
		parts = append(parts, k+":"+strconv.FormatFloat(g.grams[k], 'f', -1, 64))
	}
	return strings.Join(parts, ",")
}

func (g *gramsMap) Set(s string) error {
	key, val, ok := strings.Cut(s, ":")
	if !ok || key == "" {
		return fmt.Errorf("%q: want category:grams", s)
	}
	v, err := strconv.ParseFloat(val, 64)
	if err != nil || !(v >= 0) {
		return fmt.Errorf("%q: grams must be a non-negative number", s)
	}
	if g.grams == nil {
		g.grams = map[string]float64{}
	}
	g.grams[key] += v
	return nil
}

type countMap struct {
	counts map[string]int
}

func (c *countMap) String() string {
	if c == nil {
		return ""
	}
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(c.counts)) {
		parts = append(parts, k+":"+strconv.Itoa(c.counts[k]))
	}
	return strings.Join(parts, ",")
}

func (c *countMap) Set(s string) error {
	key, val, ok := strings.Cut(s, ":")
	if !ok || key == "" {
		return fmt.Errorf("%q: want dish_id:portions", s)
	}
	n, err := strconv.Atoi(val)
	if err != nil || n <= 0 {
		return fmt.Errorf("%q: portions must be a positive whole number", s)
	}
	if c.counts == nil {
		c.counts = map[string]int{}
	}
	c.counts[key] += n
	return nil
}
