package browser

import (
	"context"
	"errors"
	"net/url"

	engine "github.com/jvaldesbit/timbreai-engine"
	shops "github.com/jvaldesbit/timbreai-engine/shop"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// known is the platform of a site whose search did not work as its file says.
type known struct {
	spec.Platform
	host  string       // where the home page answered
	alone *spec.Recipe // what the file reads without that search, when the page is enough to tell the platform
}

// beside keeps the file of the platform for everything but the search, which is the one of a recipe that was learned.
func (k *known) beside(r spec.Recipe) spec.Recipe {
	site := spec.BareDomain(hostOf(r.Site))
	if k == nil || !spec.OwnHost(site, k.host) {
		return r
	}
	if u, err := url.Parse(r.Search.URL); err == nil && spec.OwnHost(site, u.Hostname()) && k.Match(u.Path) {
		return r // its address already tells the platform
	}
	r.Platform, r.PlatformAt = k.Name, k.host
	return r
}

// finds tells whether the file of a platform finds something in a shop, for any of a few words. Nothing is asked when the file
// reads no search. What cannot be tried counts as working, as does a site that asks to wait: nothing says that it does not.
func (l *Learner) finds(ctx context.Context, p spec.Platform, r spec.Recipe, words []string) bool {
	host := spec.BareDomain(hostOf(r.Site))
	if r.CheckWith(host, l.Settings.Filled().SearchHosts) != nil {
		return true
	}
	web := *l.Fetch
	web.Max = 0 // an engine reads no more than what the file asks for
	core, err := engine.NewCore(shops.Shop{Fetch: &web, Settings: l.Settings}, spec.Rules{Toolsets: spec.RuleFiles().Toolsets, Platforms: []spec.Platform{p}})
	if err != nil { // such as one that answers reads of a toolset that only its engine has
		return true
	}
	// The recipe names the platform, so the search is the one of the file and needs no learner.
	for _, word := range words[:min(len(words), 7)] {
		res, err := engine.Searcher{Core: core}.Search(ctx, host, r, word)
		if l.Trace != nil {
			l.Trace("      ask the file of %s %q: %d, %v", p.Name, word, len(res.Items), err)
		}
		if len(res.Items) > 0 {
			return true
		}
		if err != nil && !spec.ErrNotFound.Is(err) { // some sites answer 404 when they find nothing
			var e *spec.Error
			return errors.As(err, &e) && e.Wait
		}
	}
	return false
}
