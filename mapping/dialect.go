package mapping

import (
	"slices"
	"time"

	"github.com/expr-lang/expr"

	"github.com/jvaldesbit/timbreai-engine/internal/money"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// dialect is how expressions are compiled: the same functions for all, the ones that depend on where the people of an
// engine live, and the ones that depend on where a site is. Nothing in it changes once it is made.
type dialect struct {
	functions []expr.Option
	zone      *time.Location
	country   string      // of the engine
	site      money.Place // how the site writes its prices: as the country of the engine, unless its definition says other
}

func dialectOf(s spec.Settings) *dialect {
	s = s.Filled()
	return dialectAt(s.Zone, s.Country, money.Of(s.Country, ""))
}

func dialectAt(zone *time.Location, country string, site money.Place) *dialect {
	return &dialect{slices.Concat(functions, placed(zone, hourIn(country), money.Of(country, ""), site), registered), zone, country, site}
}

// at is the same dialect for a site of another country or with another currency. What is empty stays as it was.
func (lang *dialect) at(country, code string) (*dialect, error) {
	if country == "" && code == "" {
		return lang, nil
	}
	if err := spec.CheckPlace(country, code, ""); err != nil {
		return nil, err
	}
	if country == "" {
		country = lang.country
	}
	return dialectAt(lang.zone, lang.country, money.Of(country, code)), nil
}

func (lang *dialect) today(now time.Time) string { return now.In(lang.zone).Format(time.DateOnly) }

// anHour shows how to write one there.
func (lang *dialect) anHour() string {
	return time.Date(1, 1, 1, 19, 30, 0, 0, time.UTC).Format(hourIn(lang.country))
}
