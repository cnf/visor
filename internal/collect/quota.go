package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"visor/internal/state"
)

// Quota reads LLM usage from a router that serves /admin/quota (Arbiter).
// It is off unless a URL is configured. The previous good result is kept
// and flagged stale when a fetch fails, so a blip doesn't blank the panel.
type Quota struct {
	URL    string
	Client *http.Client
	// Every is the minimum time between fetches. The router only refreshes
	// its own numbers about once a minute, so polling it faster is waste.
	Every   time.Duration
	last    state.Quota
	fetched time.Time
	now     func() time.Time
}

func NewQuota(url string) *Quota {
	return &Quota{URL: url, Client: &http.Client{Timeout: 3 * time.Second}, Every: 30 * time.Second, now: time.Now}
}

func (q *Quota) Collect(ctx context.Context) state.Quota {
	if q == nil || q.URL == "" {
		return state.Quota{}
	}
	if !q.fetched.IsZero() && q.now().Sub(q.fetched) < q.Every {
		return q.last
	}
	q.fetched = q.now()
	s, err := q.fetch(ctx)
	if err != nil {
		if q.last.Available || q.last.Stale {
			q.last.Stale, q.last.Error = true, err.Error()
			return q.last
		}
		q.last = state.Quota{Error: err.Error()}
		return q.last
	}
	q.last = s
	return s
}

func (q *Quota) fetch(ctx context.Context) (state.Quota, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, q.URL, nil)
	if err != nil {
		return state.Quota{}, err
	}
	resp, err := q.Client.Do(req)
	if err != nil {
		return state.Quota{}, fmt.Errorf("unreachable: %s", shortErr(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return state.Quota{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return state.Quota{}, err
	}
	return parseQuota(b)
}

type rawQuota struct {
	GeneratedAt time.Time `json:"generated_at"`
	Credentials []struct {
		Provider   string   `json:"provider"`
		Credential string   `json:"credential"`
		Kind       string   `json:"kind"`
		Stale      bool     `json:"stale"`
		Limiting   string   `json:"limiting"`
		BalanceUSD *float64 `json:"balance_usd"`
		Windows    []struct {
			Name         string    `json:"name"`
			Used         float64   `json:"used"`
			Status       string    `json:"status"`
			ResetsAt     time.Time `json:"resets_at"`
			Expired      bool      `json:"expired"`
			LimitUSD     *float64  `json:"limit_usd"`
			RemainingUSD *float64  `json:"remaining_usd"`
		} `json:"windows"`
	} `json:"credentials"`
}

func parseQuota(b []byte) (state.Quota, error) {
	var raw rawQuota
	if err := json.Unmarshal(b, &raw); err != nil {
		return state.Quota{}, fmt.Errorf("bad quota json: %w", err)
	}
	s := state.Quota{Available: true, Updated: raw.GeneratedAt.Unix()}
	for _, c := range raw.Credentials {
		a := state.QuotaAccount{Provider: c.Provider, Label: credLabel(c.Credential),
			Kind: c.Kind, Stale: c.Stale, Limiting: c.Limiting, BalanceUSD: c.BalanceUSD}
		for _, w := range c.Windows {
			if w.Expired { // the window rolled over; its numbers no longer apply
				continue
			}
			a.Windows = append(a.Windows, state.QuotaWindow{Name: w.Name, Used: w.Used, Status: w.Status,
				ResetsAt: w.ResetsAt.Unix(), LimitUSD: w.LimitUSD, RemainingUSD: w.RemainingUSD})
		}
		s.Accounts = append(s.Accounts, a)
	}
	return s, nil
}

// credLabel turns a credential identifier into something safe to show:
// an account email if one is embedded, otherwise nothing. Key fragments
// (API key prefixes and the like) never reach the UI.
func credLabel(cred string) string {
	cred = strings.TrimSuffix(cred, ".json")
	if i := strings.LastIndexByte(cred, '-'); i >= 0 && strings.Contains(cred[i+1:], "@") {
		return cred[i+1:]
	}
	if strings.Contains(cred, "@") && !strings.ContainsAny(cred, " /") {
		return cred
	}
	return ""
}
