package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// theOddsAPI is the ProviderAdapter implementation for The Odds API
// (https://the-odds-api.com), the real adapter Sharpline already uses.
// It is only constructed when ODDS_API_KEY is set (see New); without a
// key the caller gets the Noop adapter instead, so this code never runs
// unauthenticated and never fabricates a price.
//
// Live behaviour is untested in this repo: no key has ever been bought
// for this project (user decision 2026-12-04: 0 yuan, do not buy). The
// mapping below follows the provider's v4 shapes as documented; the
// first live call must be verified against a real key before any odds
// from it are shown to users.
//
// Endpoints used:
//   GET /v4/sports/{sport_key}/odds?apiKey&regions=eu&markets=h2h,spreads,totals&oddsFormat=decimal
//   GET /v4/sports/{sport_key}/scores?apiKey&daysFrom=3
// The provider's own last_update is used as ObservedAt throughout;
// the receipt time is never substituted for it.

const defaultTheOddsAPIBaseURL = "https://api.the-odds-api.com"

type theOddsAPI struct {
	apiKey    string
	baseURL   string
	sportKeys []string
	client    *http.Client
}

func newTheOddsAPI(cfg Config) Adapter {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		base = defaultTheOddsAPIBaseURL
	}
	return &theOddsAPI{
		apiKey:    cfg.APIKey,
		baseURL:   strings.TrimRight(base, "/"),
		sportKeys: cfg.SportKeys,
		client:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *theOddsAPI) Name() string { return "theoddsapi" }

func (a *theOddsAPI) Status() ProviderStatus {
	return ProviderStatus{Name: "theoddsapi", Configured: true, Reason: ""}
}

// oddsResponse is the v4 /odds row (only the fields we map).
type oddsResponse struct {
	ID         string    `json:"id"`
	SportKey   string    `json:"sport_key"`
	SportTitle string    `json:"sport_title"`
	Commence   time.Time `json:"commence_time"`
	HomeTeam   string    `json:"home_team"`
	AwayTeam   string    `json:"away_team"`
	Bookmakers []struct {
		Key        string    `json:"key"`
		Title      string    `json:"title"`
		LastUpdate time.Time `json:"last_update"`
		Markets    []struct {
			Key        string    `json:"key"`
			LastUpdate time.Time `json:"last_update"`
			Outcomes   []struct {
				Name  string  `json:"name"`
				Price float64 `json:"price"`
			} `json:"outcomes"`
		} `json:"markets"`
	} `json:"bookmakers"`
}

func (a *theOddsAPI) getJSON(ctx context.Context, path string, dst any) error {
	u, err := url.Parse(a.baseURL + path)
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("apiKey", a.apiKey)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the-odds-api: HTTP %d for %s", resp.StatusCode, path)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func (a *theOddsAPI) ListEvents(ctx context.Context) ([]Event, error) {
	out := []Event{}
	for _, key := range a.sportKeys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		var rows []oddsResponse
		path := fmt.Sprintf("/v4/sports/%s/odds?regions=eu&markets=h2h&oddsFormat=decimal",
			url.PathEscape(key))
		if err := a.getJSON(ctx, path, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			ev := Event{
				ExternalID: r.ID,
				Title:      r.HomeTeam + " vs " + r.AwayTeam,
				Kind:       "sports",
				HomeTeam:   r.HomeTeam,
				AwayTeam:   r.AwayTeam,
				League:     r.SportTitle,
				StartsAt:   r.Commence,
			}
			if len(r.Bookmakers) > 0 && !r.Bookmakers[0].LastUpdate.IsZero() {
				ev.ObservedAt = r.Bookmakers[0].LastUpdate
			} else {
				ev.ObservedAt = r.Commence
			}
			out = append(out, ev)
		}
	}
	return out, nil
}

func (a *theOddsAPI) GetOdds(ctx context.Context, externalEventID string) ([]Odds, error) {
	out := []Odds{}
	for _, key := range a.sportKeys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		var rows []oddsResponse
		path := fmt.Sprintf("/v4/sports/%s/odds?regions=eu&markets=h2h,spreads,totals&oddsFormat=decimal",
			url.PathEscape(key))
		if err := a.getJSON(ctx, path, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ID != externalEventID {
				continue
			}
			for _, b := range r.Bookmakers {
				for _, m := range b.Markets {
					for _, o := range m.Outcomes {
						if o.Price <= 1 {
							continue
						}
						obs := m.LastUpdate
						if obs.IsZero() {
							obs = b.LastUpdate
						}
						out = append(out, Odds{
							ExternalID:  r.ID,
							Market:      b.Title + " " + m.Key,
							MarketType:  m.Key,
							Selection:   o.Name,
							DecimalOdds: o.Price,
							ObservedAt:  obs,
						})
					}
				}
			}
			return out, nil
		}
	}
	return out, nil
}

// scoresResponse is the v4 /scores row. It carries only the overall
// score — map/period detail is not supplied by this endpoint, so those
// fields stay nil (callers must omit them, never fill 0).
type scoresResponse struct {
	ID        string    `json:"id"`
	Commence  time.Time `json:"commence_time"`
	Completed bool      `json:"completed"`
	HomeTeam  string    `json:"home_team"`
	AwayTeam  string    `json:"away_team"`
	Scores    []struct {
		Name  string `json:"name"`
		Score string `json:"score"`
	} `json:"scores"`
	LastUpdate time.Time `json:"last_update"`
}

func (a *theOddsAPI) GetScores(ctx context.Context, externalEventID string) (*Score, error) {
	for _, key := range a.sportKeys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		var rows []scoresResponse
		path := fmt.Sprintf("/v4/sports/%s/scores?daysFrom=3", url.PathEscape(key))
		if err := a.getJSON(ctx, path, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ID != externalEventID {
				continue
			}
			s := &Score{ExternalID: r.ID, Completed: r.Completed, ObservedAt: r.LastUpdate}
			for _, sc := range r.Scores {
				var v int
				if _, err := fmt.Sscanf(sc.Score, "%d", &v); err != nil {
					continue
				}
				if sc.Name == r.HomeTeam {
					vv := v
					s.HomeScore = &vv
				} else if sc.Name == r.AwayTeam {
					vv := v
					s.AwayScore = &vv
				}
			}
			return s, nil
		}
	}
	return nil, nil
}
