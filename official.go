package engine

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/jvaldesbit/timbreai-engine/mapping"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

// official gives the rows of a site whose definition only lists its official pages, the short way to write one. Those
// pages may be of another office, so they are opened only because the list has them.
func official(t *mapping.Tools, s *mapping.Site, list []spec.DefinitionProcedure) *mapping.Site {
	rows, bookings := []any{}, false
	for _, p := range list {
		rows = append(rows, map[string]any{"name": p.Name, "url": p.URL, "summary": p.Summary, "source_url": p.Source})
		bookings = bookings || p.Booking != ""
	}
	chosen := func(given mapping.Scope) (spec.DefinitionProcedure, bool) {
		one, _ := given["procedure"].(map[string]any)
		i := slices.IndexFunc(list, func(p spec.DefinitionProcedure) bool { return p.URL == one["url"] && p.Name == one["name"] })
		if i < 0 {
			return spec.DefinitionProcedure{}, false
		}
		return list[i], true
	}
	s = s.With("procedures", func(context.Context, mapping.World, mapping.Scope) ([]any, error) { return rows, nil })
	s = s.With("procedure_page", func(ctx context.Context, w mapping.World, given mapping.Scope) ([]any, error) {
		p, ok := chosen(given)
		if !ok {
			return nil, spec.ErrNotFound
		}
		raw, err := w.Ask(ctx, mapping.Request{URL: sourceOf(p), Page: true, Keep: keep})
		if err != nil {
			return nil, err
		}
		lines, err := t.Lines(raw)
		if err != nil {
			return nil, spec.ErrActionFailed
		}
		out := []any{}
		for _, l := range lines {
			out = append(out, map[string]any{"text": l})
		}
		return out, nil
	})
	if !bookings {
		return s
	}
	return s.With("bookings", func(_ context.Context, _ mapping.World, given mapping.Scope) ([]any, error) {
		if p, ok := chosen(given); ok && p.Booking != "" {
			return []any{map[string]any{"booking_url": p.Booking}}, nil
		}
		return nil, nil
	})
}

// sourceOf is the page to read, which may explain the procedure better than the one where the person does it.
func sourceOf(p spec.DefinitionProcedure) string {
	if p.Source != "" {
		return p.Source
	}
	return p.URL
}

// open counts the official pages that answer. One that does not is still useful: the person opens it.
func (g *Core) open(ctx context.Context, list []spec.DefinitionProcedure) int {
	var wg sync.WaitGroup
	var good atomic.Int32
	slots := make(chan struct{}, 4)
	for _, p := range list {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if _, err := (world{g}).Ask(ctx, mapping.Request{URL: sourceOf(p), Page: true, Keep: keep}); err == nil {
				good.Add(1)
			}
		})
	}
	wg.Wait()
	return int(good.Load())
}
