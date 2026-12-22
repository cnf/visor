package collect

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"visor/internal/state"
)

// Tailscale state comes from `tailscale status --json`. Moving to the Go
// LocalClient (tailscale.com/client/local) would drop the subprocess but adds
// a large dependency; the CLI is fine at a 10 s cadence.

type tsStatus struct {
	BackendState   string
	Health         []string
	CurrentTailnet *struct{ Name string }
	Self           struct {
		HostName     string
		TailscaleIPs []string
	}
	Peer map[string]struct {
		HostName       string
		DNSName        string
		OS             string
		TailscaleIPs   []string
		Online         bool
		ExitNode       bool
		ExitNodeOption bool
		Relay          string
		CurAddr        string
	}
}

func Tailscale(ctx context.Context) state.Tailscale {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return state.Tailscale{Error: "tailscale CLI not found"}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// status exits non-zero when stopped but still prints valid JSON.
	out, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if len(out) == 0 {
		msg := "no output"
		if err != nil {
			msg = shortErr(err)
		}
		return state.Tailscale{Error: msg}
	}
	return parseTailscale(out)
}

func parseTailscale(b []byte) state.Tailscale {
	var raw tsStatus
	if err := json.Unmarshal(b, &raw); err != nil {
		return state.Tailscale{Error: "bad status json: " + err.Error()}
	}
	s := state.Tailscale{Available: true, Backend: raw.BackendState, Health: raw.Health, Self: raw.Self.HostName}
	if len(raw.Self.TailscaleIPs) > 0 {
		s.SelfIP = raw.Self.TailscaleIPs[0]
	}
	if raw.CurrentTailnet != nil {
		s.Tailnet = raw.CurrentTailnet.Name
	}
	for _, p := range raw.Peer {
		name, _, _ := strings.Cut(p.DNSName, ".")
		if name == "" {
			name = p.HostName
		}
		peer := state.Peer{Name: name, OS: p.OS, Online: p.Online, ExitNode: p.ExitNode,
			ExitOption: p.ExitNodeOption, Relay: p.Relay, Direct: p.CurAddr != ""}
		if len(p.TailscaleIPs) > 0 {
			peer.IP = p.TailscaleIPs[0]
		}
		s.Peers = append(s.Peers, peer)
	}
	sort.Slice(s.Peers, func(i, j int) bool {
		a, b := s.Peers[i], s.Peers[j]
		if a.Online != b.Online {
			return a.Online
		}
		return a.Name < b.Name
	})
	return s
}

// TailscaleArgs maps a whitelisted action to a fixed argv. Nothing from the
// socket is ever passed through a shell.
func TailscaleArgs(action, arg string) ([]string, error) {
	switch action {
	case "ts-up":
		return []string{"up"}, nil
	case "ts-down":
		return []string{"down"}, nil
	case "ts-exit-node":
		if strings.HasPrefix(arg, "-") {
			return nil, fmt.Errorf("invalid peer %q", arg)
		}
		return []string{"set", "--exit-node=" + arg}, nil // empty clears it
	case "ts-ping":
		if arg == "" || strings.HasPrefix(arg, "-") {
			return nil, fmt.Errorf("invalid peer %q", arg)
		}
		return []string{"ping", "-c", "3", "--timeout", "2s", arg}, nil
	case "ts-netcheck":
		return []string{"netcheck"}, nil
	}
	return nil, fmt.Errorf("unknown action %q", action)
}

func TailscaleAction(ctx context.Context, action, arg string) (string, error) {
	args, err := TailscaleArgs(action, arg)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tailscale", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
