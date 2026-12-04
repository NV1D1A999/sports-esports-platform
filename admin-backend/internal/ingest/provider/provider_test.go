package provider

import (
	"context"
	"testing"
)

// No key, no provider, unknown slug: all fall back to Noop — empty
// results + not_configured, never an error and never fake data.
func TestNewFallsBackToNoop(t *testing.T) {
	ctx := context.Background()
	cases := []Config{
		{},
		{Provider: "noop"},
		{Provider: "theoddsapi"},               // no key
		{Provider: "theoddsapi", APIKey: "  "}, // blank key
		{Provider: "does-not-exist"},
	}
	for _, cfg := range cases {
		a := New(cfg)
		if a.Status().Configured {
			t.Fatalf("provider %q should be not_configured", cfg.Provider)
		}
		events, err := a.ListEvents(ctx)
		if err != nil || len(events) != 0 {
			t.Fatalf("ListEvents: got %d events, err %v", len(events), err)
		}
		odds, err := a.GetOdds(ctx, "some-event")
		if err != nil || len(odds) != 0 {
			t.Fatalf("GetOdds: got %d odds, err %v", len(odds), err)
		}
		score, err := a.GetScores(ctx, "some-event")
		if err != nil || score != nil {
			t.Fatalf("GetScores: got %+v, err %v", score, err)
		}
	}
}

func TestNewTheOddsAPIWithKeyIsConfigured(t *testing.T) {
	a := New(Config{Provider: "theoddsapi", APIKey: "test-key"})
	if a.Name() != "theoddsapi" || !a.Status().Configured {
		t.Fatalf("expected configured theoddsapi, got %+v", a.Status())
	}
}
