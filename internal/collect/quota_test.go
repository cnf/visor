package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Shape served by Arbiter's /admin/quota, with made-up identities.
const quotaJSON = `{"generated_at":"2026-12-23T12:55:18.519214241Z","headline":{"provider":"claude","credential":"claude-0000-me@example.com.json","window":"5h","used":0.09,"remaining":0.91,"resets_at":"2026-12-23T14:20:00Z"},"credentials":[{"provider":"claude","credential":"claude-0000-me@example.com.json","upstream":"claude","kind":"subscription","observed_at":"2026-12-23T12:03:30.062943628Z","polled_at":"2026-12-23T12:54:33.877269012Z","stale":false,"limiting":"5h","windows":[{"name":"5h","used":0.09,"remaining":0.91,"status":"allowed","resets_at":"2026-12-23T14:20:00Z","expired":false},{"name":"7d","used":0.08,"remaining":0.92,"status":"allowed","resets_at":"2026-12-28T05:00:00Z","expired":false},{"name":"old","used":1,"expired":true}]},{"provider":"openrouter","credential":"openrouter-key-1","upstream":"openrouter","kind":"metered","observed_at":"2026-12-23T12:54:33.964635572Z","polled_at":"2026-12-23T12:54:34.052780579Z","stale":false,"balance_usd":11.515221055000012,"usage_today_usd":0.002899928,"windows":[{"name":"daily","used":0.0004142754285714201,"remaining":0.9995857245714286,"resets_at":"2026-12-24T00:00:00Z","expired":false,"limit_usd":7,"remaining_usd":6.997100072}]}]}`

func TestParseQuota(t *testing.T) {
	q, err := parseQuota([]byte(quotaJSON))
	if err != nil {
		t.Fatal(err)
	}
	if !q.Available || len(q.Accounts) != 2 {
		t.Fatalf("got %+v", q)
	}
	c, o := q.Accounts[0], q.Accounts[1]
	if c.Provider != "claude" || c.Label != "me@example.com" || c.Kind != "subscription" || c.Limiting != "5h" {
		t.Fatalf("claude %+v", c)
	}
	if len(c.Windows) != 2 || c.Windows[0].Name != "5h" || c.Windows[0].Used != 0.09 {
		t.Fatalf("claude windows (expired must be dropped) %+v", c.Windows)
	}
	if want := time.Date(2026, 12, 23, 14, 20, 0, 0, time.UTC).Unix(); c.Windows[0].ResetsAt != want {
		t.Fatalf("resets_at %d, want %d", c.Windows[0].ResetsAt, want)
	}
	if o.Label != "" {
		t.Fatalf("non-email credential leaked into label: %q", o.Label)
	}
	if o.BalanceUSD == nil || *o.BalanceUSD < 11.5 || o.Windows[0].RemainingUSD == nil || *o.Windows[0].LimitUSD != 7 {
		t.Fatalf("openrouter %+v", o)
	}
}

func TestCredLabel(t *testing.T) {
	for in, want := range map[string]string{
		"claude-0000-me@example.com.json": "me@example.com",
		"openrouter-key-2":                "",
		"me@example.com":                  "me@example.com",
		"some/path/file.json":             "",
	} {
		if got := credLabel(in); got != want {
			t.Errorf("credLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuotaCollect(t *testing.T) {
	var fail atomic.Bool
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(quotaJSON))
	}))
	defer srv.Close()

	now := time.Unix(1000, 0)
	q := NewQuota(srv.URL)
	q.now = func() time.Time { return now }
	ctx := context.Background()

	if s := q.Collect(ctx); !s.Available || s.Stale || len(s.Accounts) != 2 {
		t.Fatalf("first: %+v", s)
	}
	// Within Every: served from cache, no request.
	now = now.Add(10 * time.Second)
	q.Collect(ctx)
	if hits.Load() != 1 {
		t.Fatalf("throttle: %d requests", hits.Load())
	}
	// A failure keeps the last numbers, flagged stale.
	fail.Store(true)
	now = now.Add(time.Minute)
	if s := q.Collect(ctx); !s.Stale || s.Error != "HTTP 502" || len(s.Accounts) != 2 {
		t.Fatalf("stale: %+v", s)
	}
	// Recovery clears the flag.
	fail.Store(false)
	now = now.Add(time.Minute)
	if s := q.Collect(ctx); s.Stale || s.Error != "" {
		t.Fatalf("recovered: %+v", s)
	}
	// Unconfigured is silent.
	if s := NewQuota("").Collect(ctx); s.Available || s.Error != "" {
		t.Fatalf("off: %+v", s)
	}
}
