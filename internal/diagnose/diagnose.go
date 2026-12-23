// Package diagnose turns raw signals into plain-language findings.
//
// Rules are ordered and deliberately simple. Thresholds are first guesses,
// to be tuned against real use on the target machine.
package diagnose

import (
	"fmt"
	"time"

	"visor/internal/state"
)

const (
	throttleTempC   = 95  // Tctl; Phoenix limit is ~100 °C
	hotTempC        = 85  // below this, low clocks aren't thermal
	lowClockRatio   = 0.6 // cur/max freq treated as "clocked down"
	cpuPressureBad  = 20  // PSI cpu some avg10 %
	cpuBusy         = 60  // % all cores
	memPressureBad  = 10  // PSI memory some avg10 %
	memUsedWarn     = 90  // %
	ioPressureWarn  = 20  // PSI io some avg10 %
	ioWaitWarn      = 15  // %
	gpuBusyWarn     = 80  // %
	drainBadW       = 20
	drainWarnW      = 12
	pinnedCorePct   = 90   // one process at ~100 % of a core
	pinnedTotalBelo = 30   // ...while the machine as a whole is mostly idle
	quotaWarn       = 0.80 // window fraction used
	quotaBad        = 0.95
	balanceWarnUSD  = 2.0
)

func Run(s *state.State) []state.Finding {
	var f []state.Finding
	add := func(level, area, format string, a ...any) {
		f = append(f, state.Finding{Level: level, Area: area, Text: fmt.Sprintf(format, a...)})
	}
	c, g, p := s.CPU, s.GPU, s.Power

	topCPU := "nothing in particular"
	if len(c.Top) > 0 {
		topCPU = fmt.Sprintf("%s (%.0f%%)", c.Top[0].Name, c.Top[0].CPU)
	}
	ratio := 1.0
	if c.MaxFreqMHz > 0 {
		ratio = float64(c.FreqMHz) / float64(c.MaxFreqMHz)
	}

	// CPU: most specific explanation first.
	switch {
	case c.TempC >= throttleTempC && c.Usage > 50 && ratio < lowClockRatio:
		add("bad", "cpu", "Thermal throttling: %.0f°C, clocks at %.0f%% of max. Top: %s", c.TempC, ratio*100, topCPU)
	case c.PSI.CPU > cpuPressureBad && c.Usage >= 50:
		add("bad", "cpu", "CPU saturated — tasks waiting %.0f%% of the time. Top: %s", c.PSI.CPU, topCPU)
	case c.PSI.CPU > cpuPressureBad:
		// Waiting on CPU while cores sit idle: a cgroup quota, not load.
		add("warn", "cpu", "Tasks wait on CPU %.0f%% of the time at only %.0f%% usage — a cgroup CPU limit?", c.PSI.CPU, c.Usage)
	case p.HasBattery && !p.OnAC && c.Usage > 40 && ratio < 0.5 && c.TempC < hotTempC:
		add("warn", "cpu", "Busy but clocked low on battery (EPP %s) — power-limited, not hot", c.EPP)
	case c.Usage > cpuBusy:
		add("warn", "cpu", "CPU busy %.0f%%. Top: %s", c.Usage, topCPU)
	}
	if len(c.Top) > 0 && c.Top[0].CPU > pinnedCorePct && c.Usage < pinnedTotalBelo {
		add("warn", "cpu", "%s is pinning one core (%.0f%%) — runaway loop?", c.Top[0].Name, c.Top[0].CPU)
	}

	// Memory / IO
	switch {
	case c.PSI.Mem > memPressureBad:
		add("bad", "mem", "Memory pressure %.0f%% — reclaiming/swapping (RAM %.0f%%, swap %d MB)", c.PSI.Mem, c.MemUsedPct, c.SwapUsedMB)
	case c.MemUsedPct > memUsedWarn:
		add("warn", "mem", "RAM %.0f%% used", c.MemUsedPct)
	}
	if c.PSI.IO > ioPressureWarn || c.IOWait > ioWaitWarn {
		add("warn", "io", "Disk-bound: IO pressure %.0f%%, iowait %.0f%%", c.PSI.IO, c.IOWait)
	}

	// GPU
	if g.Busy > gpuBusyWarn {
		top := ""
		if len(g.Top) > 0 {
			top = " — " + g.Top[0].Name
		}
		add("warn", "gpu", "GPU %.0f%% busy%s", g.Busy, top)
	}

	// Battery drain: blame whichever of CPU/GPU is busier.
	if !p.OnAC && p.DrawW > drainWarnW {
		culprit := topCPU
		if g.Busy > c.Usage && len(g.Top) > 0 {
			culprit = g.Top[0].Name + " (GPU)"
		}
		if p.DrawW > drainBadW {
			add("bad", "power", "Draining fast: %.1f W. Likely %s", p.DrawW, culprit)
		} else {
			add("warn", "power", "Elevated battery draw: %.1f W. Top: %s", p.DrawW, culprit)
		}
	}

	quota(s, add)

	// Network: the ladder already produced a verdict.
	if s.Net.Verdict != "" && s.Net.Verdict != "Online" {
		lvl := "bad"
		if s.Net.Online {
			lvl = "warn"
		}
		add(lvl, "net", "%s", s.Net.Verdict)
	}
	if s.TS.Available {
		if s.TS.Backend != "Running" {
			add("warn", "tailscale", "Tailscale is %s", s.TS.Backend)
		}
		for _, h := range s.TS.Health {
			add("warn", "tailscale", "%s", h)
		}
	}

	if len(f) == 0 {
		add("ok", "all", "Nothing looks wrong")
	}
	return f
}

// quota flags LLM windows that are nearly used up and low metered balances.
// A window that is over the limit says when it resets, since that is the
// only thing the user can act on.
func quota(s *state.State, add func(level, area, format string, a ...any)) {
	if !s.Quota.Available {
		return
	}
	now := time.Unix(s.Time, 0)
	for _, a := range s.Quota.Accounts {
		for _, w := range a.Windows {
			if w.LimitUSD != nil { // a spend budget, not a rate window
				continue
			}
			in := untilText(time.Unix(w.ResetsAt, 0).Sub(now))
			switch {
			case w.Status == "rejected" || w.Used >= 1:
				add("bad", "quota", "%s %s limit reached — resets in %s", a.Provider, w.Name, in)
			case w.Used >= quotaBad:
				add("bad", "quota", "%s %s window %.0f%% used — resets in %s", a.Provider, w.Name, w.Used*100, in)
			case w.Used >= quotaWarn:
				add("warn", "quota", "%s %s window %.0f%% used — resets in %s", a.Provider, w.Name, w.Used*100, in)
			}
		}
		if a.BalanceUSD != nil && *a.BalanceUSD < balanceWarnUSD {
			add("warn", "quota", "%s balance low: $%.2f", a.Provider, *a.BalanceUSD)
		}
	}
}

// untilText renders a duration as "2h 10m", "35m" or "3d 4h".
func untilText(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	d = d.Round(time.Minute)
	days, h, m := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
