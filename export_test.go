package engine

import (
	"reflect"
	"sync"
	"testing"

	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// Almost all it takes to make an engine is to compile its rules, close to a second with the race detector, and the tests make
// hundreds of engines. NewForTest and NewCoreForTest give what New and NewCore do, with the rules that come with the engine
// compiled once for each settings. Engines only read those rules, which many goroutines of one engine share anyway. Nothing
// else is shared: each engine has its own sites, kept pages and learned shops.
//
// Any other rules or settings, and the tests of how an engine is made, go through New.

// usual are the settings that tests repeat.
type usual struct{ country, language, city, profile string }

func (u usual) settings() spec.Settings {
	return spec.Settings{Country: u.country, Language: u.language, DefaultCity: u.city, AgentProfile: u.profile}
}

var compiled sync.Map // usual → func() (*Core, error)

// NewCoreForTest is NewCore(s, spec.RuleFiles()).
func NewCoreForTest(s shop.Shop) (*Core, error) {
	key := usual{s.Settings.Country, s.Settings.Language, s.Settings.DefaultCity, s.Settings.AgentProfile}
	if _, other := s.Fetch.(named); other || !reflect.DeepEqual(s.Settings, key.settings()) {
		return NewCore(s, spec.RuleFiles())
	}
	first, _ := compiled.LoadOrStore(key, sync.OnceValues(func() (*Core, error) {
		return NewCore(shop.Shop{Settings: key.settings()}, spec.RuleFiles())
	}))
	made, err := first.(func() (*Core, error))()
	if err != nil {
		return nil, err
	}
	s.Settings = made.settings.Filled() // a copy
	g := &Core{Shop: s, pages: map[string]page{}, Now: made.Now, base: made.base, settings: s.Settings}
	g.Product = g.product
	return g, g.Load(spec.RuleFiles(), nil)
}

// NewForTest is New.
func NewForTest(opts ...Option) (*Engine, error) {
	o := options{sender: fetch.New()}
	for _, f := range opts {
		f(&o)
	}
	if o.rules != nil {
		return New(opts...)
	}
	core, err := NewCoreForTest(shop.Shop{Fetch: o.sender, Settings: o.settings})
	if err != nil {
		return nil, err
	}
	core.Browser = o.watcher
	rules, learner := spec.RuleFiles(), settled(o.learner, core.settings)
	if x, ok := learner.(spec.LearnerForPlatforms); ok {
		learner = x.ForPlatforms(rules.Platforms)
	}
	return &Engine{core: core, learner: learner, rules: rules, learned: map[string]spec.Recipe{}, missed: map[string]missed{}}, nil
}

// If this fails, New or NewCore changed and the two above did not.
func TestTheEnginesOfTheTestsAreLikeTheOthers(t *testing.T) {
	t.Parallel()
	set := []Option{WithSettings(spec.Settings{Country: "MX", Language: "es"}), WithSender(fetch.New())}
	a, err := New(set...)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewForTest(set...)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewForTest(set...)
	if err != nil {
		t.Fatal(err)
	}
	if b.core == c.core || b.core.base != c.core.base || b.core.state.Load().rules != b.core.base {
		t.Error("two engines share more than their rules, or not even that")
	}
	if !reflect.DeepEqual(a.core.settings, b.core.settings) || !reflect.DeepEqual(a.core.Settings, b.core.Settings) || a.core.base.asWas != b.core.base.asWas {
		t.Error("they have other settings or other rules")
	}
	for _, x := range [][2]reflect.Value{{reflect.ValueOf(a).Elem(), reflect.ValueOf(b).Elem()}, {reflect.ValueOf(a.core).Elem(), reflect.ValueOf(b.core).Elem()}, {reflect.ValueOf(a.core.Shop), reflect.ValueOf(b.core.Shop)}} {
		for i := range x[0].NumField() {
			if x[0].Field(i).IsZero() != x[1].Field(i).IsZero() {
				t.Error("only one of them has", x[0].Type().Field(i).Name)
			}
		}
	}
}
