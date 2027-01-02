package spec

import "math"

// Units are the ones that people write and read weights, lengths and areas in.
type Units string

const (
	Metric   Units = "metric"   // kg, cm, km. Also what an empty one means
	Imperial Units = "imperial" // lb, in, mi
)

func (u Units) known() bool { return u == "" || u == Metric || u == Imperial }

// units has how many of the first of its kind each one is, and what it is called for who uses the others.
var units = map[string]struct {
	kind     string
	size     float64
	imperial string
	metric   string
}{
	"g":  {"weight", 0.001, "oz", "g"},
	"kg": {"weight", 1, "lb", "kg"},
	"oz": {"weight", 0.028349523125, "oz", "g"},
	"lb": {"weight", 0.45359237, "lb", "kg"},
	"cm": {"length", 0.01, "in", "cm"},
	"m":  {"length", 1, "ft", "m"},
	"km": {"length", 1000, "mi", "km"},
	"in": {"length", 0.0254, "in", "cm"},
	"ft": {"length", 0.3048, "ft", "m"},
	"mi": {"length", 1609.344, "mi", "km"},

	"m2":   {"area", 1, "ft2", "m2"},
	"ft2":  {"area", 0.09290304, "ft2", "m2"},
	"ha":   {"area", 10000, "acre", "ha"},
	"acre": {"area", 4046.8564224, "acre", "ha"},
}

// Of gives the unit that takes the place of another for these people: lb for kg. One it does not know stays as it is.
func (u Units) Of(unit string) string {
	x, ok := units[unit]
	switch {
	case !ok:
		return unit
	case u == Imperial:
		return x.imperial
	}
	return x.metric
}

// Convert writes an amount in another unit: 2 kg are 4.409245 lb. It is false when one is unknown or they measure
// different things.
func Convert(amount float64, from, to string) (float64, bool) {
	a, ok := units[from]
	b, also := units[to]
	if from == to {
		return amount, ok
	}
	if !ok || !also || a.kind != b.kind {
		return 0, false
	}
	return math.Round(amount*a.size/b.size*1e6) / 1e6, true
}
