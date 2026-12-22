package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"visor/internal/state"
)

func TestBroadcastAndAction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := New(ln, func(_ context.Context, a, arg string) (string, error) {
		if a == "fail" {
			return "", errors.New("nope")
		}
		return a + ":" + arg, nil
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	// A state broadcast before the client connects is replayed on connect.
	srv.Broadcast(&state.State{Type: "state", Host: "first"})

	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	r := bufio.NewScanner(c)

	next := func() map[string]any {
		t.Helper()
		if !r.Scan() {
			t.Fatalf("read: %v", r.Err())
		}
		var m map[string]any
		if err := json.Unmarshal(r.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := next(); m["host"] != "first" {
		t.Fatalf("replay: %v", m)
	}

	_, _ = c.Write([]byte("not json\n{\"action\":\"ts-ping\",\"arg\":\"x\"}\n{\"action\":\"fail\"}\n"))
	got := map[string]map[string]any{}
	for len(got) < 2 {
		m := next()
		if m["type"] == "result" {
			got[m["action"].(string)] = m
		}
	}
	if r := got["ts-ping"]; r["ok"] != true || r["output"] != "ts-ping:x" {
		t.Fatalf("ping result %v", r)
	}
	if r := got["fail"]; r["ok"] != false || r["output"] != "nope" {
		t.Fatalf("fail result %v", r)
	}

	srv.Broadcast(&state.State{Type: "state", Host: "second"})
	if m := next(); m["host"] != "second" {
		t.Fatalf("broadcast: %v", m)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
}
