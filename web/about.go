package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/fee1good/korzina/internal/basket"
	"github.com/fee1good/korzina/internal/labels"
	"github.com/fee1good/korzina/internal/nutrition"
)

var exampleQuery = formState{
	Budget: "3000",
	Members: []memberRow{
		{Sex: "f", Age: "30", Activity: "1"},
		{Sex: "m", Age: "9", Activity: "1"},
		{Sex: "f", Age: "5", Activity: "1"},
	},
}.query()

var ruMonths = [...]string{
	"январь", "февраль", "март", "апрель", "май", "июнь",
	"июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь",
}

type siteView struct {
	Store     string
	PriceDate string
}

type aboutView struct {
	Store         string
	Source        string
	PriceDate     string
	PriceRule     string
	RosstatPeriod string
	MaxRepeat     int
	Nutrients     []string
}

func (s *Server) site() siteView {
	return siteView{Store: s.store, PriceDate: ruDate(s.priceDate)}
}

func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	v := aboutView{
		Store:         s.store,
		Source:        s.source,
		PriceDate:     ruDate(s.priceDate),
		PriceRule:     s.priceRule,
		RosstatPeriod: ruMonth(s.rosstat),
		MaxRepeat:     basket.DefaultMaxRepeat,
	}
	for n := range nutrition.NumNutrients {
		v.Nutrients = append(v.Nutrients, lowerFirst(labels.NutrientOf(n).Name))
	}
	s.render(w, r, http.StatusOK, "about", v)
}

func ruMonth(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return ruMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}
