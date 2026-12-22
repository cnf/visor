package diagnose

import (
	"strings"
	"testing"

	"visor/internal/state"
)

func base() state.State {
	return state.State{
		CPU:   state.CPU{Usage: 10, FreqMHz: 3000, MaxFreqMHz: 5000, TempC: 60, Top: []state.Proc{{Name: "firefox", CPU: 8}}},
		Power: state.Power{OnAC: true, HasBattery: true},
		Net:   state.Net{Verdict: "Online", Online: true},
	}
}

func TestRules(t *testing.T) {
	cases := []struct {
		name  string
		mod   func(*state.State)
		level string
		want  string // substring of the first finding
	}{
		{"idle", func(*state.State) {}, "ok", "Nothing looks wrong"},
		{"thermal", func(s *state.State) { s.CPU.TempC, s.CPU.Usage, s.CPU.FreqMHz = 97, 90, 2000 }, "bad", "Thermal throttling"},
		{"saturated", func(s *state.State) { s.CPU.PSI.CPU, s.CPU.Usage = 40, 95 }, "bad", "CPU saturated"},
		{"quota", func(s *state.State) { s.CPU.PSI.CPU = 40 }, "warn", "cgroup CPU limit"},
		{"power limited", func(s *state.State) { s.Power.OnAC, s.CPU.Usage, s.CPU.FreqMHz = false, 60, 1500 }, "warn", "power-limited"},
		{"pinned core", func(s *state.State) { s.CPU.Top[0].CPU = 99; s.CPU.Usage = 12 }, "warn", "pinning one core"},
		{"mem pressure", func(s *state.State) { s.CPU.PSI.Mem = 30 }, "bad", "Memory pressure"},
		{"drain gpu", func(s *state.State) {
			s.Power.OnAC, s.Power.DrawW, s.GPU.Busy = false, 25, 70
			s.GPU.Top = []state.GPUProc{{Name: "chromium"}}
		}, "bad", "chromium (GPU)"},
		{"captive", func(s *state.State) { s.Net = state.Net{Verdict: "Captive portal — log in via browser"} }, "bad", "Captive portal"},
		{"slow net", func(s *state.State) { s.Net.Verdict = "Online, but slow (300 ms)" }, "warn", "slow"},
		{"ts stopped", func(s *state.State) { s.TS = state.Tailscale{Available: true, Backend: "Stopped"} }, "warn", "Tailscale is Stopped"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := base()
			tc.mod(&s)
			f := Run(&s)
			if len(f) == 0 || f[0].Level != tc.level || !strings.Contains(f[0].Text, tc.want) {
				t.Fatalf("got %+v, want %s %q", f, tc.level, tc.want)
			}
		})
	}
}

// A desktop with no battery must never trigger battery rules.
func TestNoBatteryNoPowerRules(t *testing.T) {
	s := base()
	s.Power = state.Power{} // no AC supply reported, no battery
	s.CPU.Usage, s.CPU.FreqMHz = 60, 1500
	for _, f := range Run(&s) {
		if strings.Contains(f.Text, "battery") || f.Area == "power" {
			t.Fatalf("battery finding on a machine without one: %+v", f)
		}
	}
}
