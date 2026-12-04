// Package provider is the seam between this backend and an authorised
// odds/scores source, modelled on Sharpline's ProviderAdapter.
//
// Rules (hard, user decision 2026-12-04):
//   - Odds and scores may ONLY come from an authorised data provider.
//     Manual entry is disabled (see handlers.ManualEntryDisabled, HTTP 410).
//   - No provider configured -> the Noop adapter: empty results +
//     status "not_configured", never an error, never invented data.
//   - There is deliberately NO synthetic / random market-maker in this
//     package. Sharpline ships one for local demos; this platform must
//     never display synthetic odds as if they were real, so the random
//     generator was not ported. A local dev fixture, if ever needed,
//     belongs behind an explicit test-only flag, not in this package.
//   - API keys live only in environment variables (ODDS_API_KEY) and
//     are never written to the database, logs or frontend.
package provider

import (
	"context"
	"strings"
	"time"
)

// ProviderStatus describes whether a provider is usable right now.
type ProviderStatus struct {
	// Name is the provider slug, e.g. "theoddsapi" or "noop".
	Name string `json:"name"`
	// Configured is false when no usable credentials / endpoint exist.
	Configured bool `json:"configured"`
	// Reason explains a not_configured state, e.g. "missing ODDS_API_KEY".
	Reason string `json:"reason"`
}

// Event is one contest as returned by a provider. IDs are the
// provider's own external IDs; they are never invented here.
type Event struct {
	ExternalID string    `json:"external_id"`
	Title      string    `json:"title"`
	Kind       string    `json:"kind"` // sports | esports
	Status     string    `json:"status"`
	HomeTeam   string    `json:"home_team"`
	AwayTeam   string    `json:"away_team"`
	League     string    `json:"league"`
	StartsAt   time.Time `json:"starts_at"`
	// ObservedAt is the provider's own observation instant for this
	// row, never the moment we received the payload.
	ObservedAt time.Time `json:"observed_at"`
}

// Score is one provider-supplied score snapshot. Every field is a
// pointer: absent means "the provider did not supply it", and callers
// must omit it rather than fill 0.
type Score struct {
	ExternalID   string         `json:"external_id"`
	HomeScore    *int           `json:"home_score,omitempty"`
	AwayScore    *int           `json:"away_score,omitempty"`
	HomeMapScore *int           `json:"home_map_score,omitempty"`
	AwayMapScore *int           `json:"away_map_score,omitempty"`
	CurrentMap   *string        `json:"current_map,omitempty"`
	PeriodScores map[string]any `json:"period_scores,omitempty"`
	HomeRedCards *int           `json:"home_red_cards,omitempty"`
	AwayRedCards *int           `json:"away_red_cards,omitempty"`
	HomeCorners  *int           `json:"home_corners,omitempty"`
	AwayCorners  *int           `json:"away_corners,omitempty"`
	Completed    bool           `json:"completed"`
	ObservedAt   time.Time      `json:"observed_at"`
}

// Odds is one provider-supplied price. DecimalOdds must be > 1;
// ObservedAt is the provider's own instant for this price.
type Odds struct {
	ExternalID  string    `json:"external_id"`
	Market      string    `json:"market"`
	MarketType  string    `json:"market_type"`
	Selection   string    `json:"selection"`
	DecimalOdds float64   `json:"decimal_odds"`
	ObservedAt  time.Time `json:"observed_at"`
}

// Adapter is the single seam every provider implements. Nothing
// downstream of this interface may tell which provider produced a row.
type Adapter interface {
	Name() string
	Status() ProviderStatus
	// ListEvents returns the provider's upcoming/live contests for
	// the sports configured on the adapter. Empty when the provider
	// has nothing to report — never invented fixtures.
	ListEvents(ctx context.Context) ([]Event, error)
	// GetOdds returns the latest prices for one provider event.
	// Empty when the provider prices nothing for it.
	GetOdds(ctx context.Context, externalEventID string) ([]Odds, error)
	// GetScores returns the latest score snapshot for one provider
	// event. A nil score (nil error) means "no score supplied".
	GetScores(ctx context.Context, externalEventID string) (*Score, error)
}

// Config is assembled from environment variables only (see
// config.Load). APIKey is never logged or persisted.
type Config struct {
	// Provider slug: "" | "noop" | "theoddsapi".
	Provider string
	APIKey   string
	// BaseURL overrides the provider default (tests / mirrors).
	BaseURL string
	// SportKeys limits ListEvents to these provider sport keys.
	// Empty means "nothing configured": ListEvents returns empty.
	SportKeys []string
}

// New picks the adapter for cfg. No key, no provider, unknown slug:
// all fall back to Noop — empty results + not_configured, never an
// error at startup and never fake data.
func New(cfg Config) Adapter {
	name := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch name {
	case "theoddsapi":
		if strings.TrimSpace(cfg.APIKey) == "" {
			return &noop{name: "theoddsapi", reason: "missing ODDS_API_KEY"}
		}
		return newTheOddsAPI(cfg)
	case "", "noop", "none":
		return &noop{name: "noop", reason: "no data provider configured"}
	default:
		return &noop{name: name, reason: "unknown provider, falling back to no data source"}
	}
}

// noop is the no-data-source adapter: every call returns empty.
type noop struct {
	name   string
	reason string
}

func (n *noop) Name() string { return n.name }

func (n *noop) Status() ProviderStatus {
	return ProviderStatus{Name: n.name, Configured: false, Reason: n.reason}
}

func (n *noop) ListEvents(ctx context.Context) ([]Event, error) {
	return []Event{}, nil
}

func (n *noop) GetOdds(ctx context.Context, externalEventID string) ([]Odds, error) {
	return []Odds{}, nil
}

func (n *noop) GetScores(ctx context.Context, externalEventID string) (*Score, error) {
	return nil, nil
}
