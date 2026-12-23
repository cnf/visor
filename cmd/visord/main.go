// visord collects system state and pushes it as newline-delimited JSON over a
// unix socket. Clients may send {"action":"...","arg":"..."} lines back.
//
//	visord           serve on $XDG_RUNTIME_DIR/visor.sock
//	visord -once     print one snapshot to stdout and exit
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"visor/internal/collect"
	"visor/internal/diagnose"
	"visor/internal/server"
	"visor/internal/state"
)

func main() {
	once := flag.Bool("once", false, "print one snapshot and exit")
	sock := flag.String("socket", "", "socket path (default $XDG_RUNTIME_DIR/visor.sock)")
	interval := flag.Duration("interval", time.Second, "fast sample interval (cpu/gpu/power)")
	slowEvery := flag.Duration("slow-interval", 10*time.Second, "network/tailscale check interval")
	quotaURL := flag.String("quota-url", os.Getenv("VISOR_QUOTA_URL"),
		"LLM quota endpoint, e.g. http://localhost:8080/admin/quota (default $VISOR_QUOTA_URL; empty = off)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d := newDaemon()
	d.quota = collect.NewQuota(*quotaURL)
	if *once {
		d.sample(0)
		d.refreshSlow(ctx)
		time.Sleep(*interval)
		b, _ := json.MarshalIndent(d.sample(interval.Seconds()), "", "  ")
		fmt.Println(string(b))
		return
	}
	if err := d.serve(ctx, *sock, *interval, *slowEvery); err != nil {
		slog.Error("visord", "err", err)
		os.Exit(1)
	}
}

type daemon struct {
	cpu  *collect.CPU
	gpu  *collect.GPU
	host string

	quota *collect.Quota // used only from the slow loop

	mu   sync.Mutex // guards net/ts/qs, written by the slow loop
	net  state.Net
	ts   state.Tailscale
	qs   state.Quota
	kick chan struct{}
}

func newDaemon() *daemon {
	host, _ := os.Hostname()
	return &daemon{cpu: collect.NewCPU(), gpu: collect.NewGPU(), host: host, kick: make(chan struct{}, 1)}
}

func (d *daemon) sample(dt float64) *state.State {
	s := &state.State{Type: "state", Time: time.Now().Unix(), Host: d.host,
		CPU: d.cpu.Collect(dt), GPU: d.gpu.Collect(), Power: collect.Power()}
	d.mu.Lock()
	s.Net, s.TS, s.Quota = d.net, d.ts, d.qs
	d.mu.Unlock()
	s.Findings = diagnose.Run(s)
	return s
}

// refreshSlow runs network, tailscale and quota checks. These can block for seconds,
// so they run on their own loop and never stall the fast stream.
func (d *daemon) refreshSlow(ctx context.Context) {
	var wg sync.WaitGroup
	var n state.Net
	var t state.Tailscale
	var q state.Quota
	wg.Add(3)
	go func() { defer wg.Done(); n = collect.CheckNet(ctx, collect.SysProber{}) }()
	go func() { defer wg.Done(); t = collect.Tailscale(ctx) }()
	go func() { defer wg.Done(); q = d.quota.Collect(ctx) }()
	wg.Wait()
	d.mu.Lock()
	d.net, d.ts, d.qs = n, t, q
	d.mu.Unlock()
}

func (d *daemon) kickSlow() {
	select {
	case d.kick <- struct{}{}:
	default:
	}
}

func (d *daemon) handle(ctx context.Context, action, arg string) (string, error) {
	if action == "refresh" {
		d.kickSlow()
		return "rechecking", nil
	}
	out, err := collect.TailscaleAction(ctx, action, arg)
	d.kickSlow() // reflect the change without waiting for the next tick
	return out, err
}

func socketPath(flagVal string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	rd := os.Getenv("XDG_RUNTIME_DIR")
	if rd == "" {
		return "", errors.New("XDG_RUNTIME_DIR unset; pass -socket")
	}
	return filepath.Join(rd, "visor.sock"), nil
}

func (d *daemon) serve(ctx context.Context, sockFlag string, interval, slowEvery time.Duration) error {
	path, err := socketPath(sockFlag)
	if err != nil {
		return err
	}
	_ = os.Remove(path) // stale socket from a previous crash
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	slog.Info("listening", "socket", path)

	srv := server.New(ln, d.handle)
	go func() {
		t := time.NewTicker(slowEvery)
		defer t.Stop()
		for {
			d.refreshSlow(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-d.kick:
			}
		}
	}()
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		last := time.Now()
		d.sample(0)
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				srv.Broadcast(d.sample(now.Sub(last).Seconds()))
				last = now
			}
		}
	}()
	return srv.Serve(ctx)
}
