package collect

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"visor/internal/state"
)

const clkTck = 100 // USER_HZ; fixed at 100 on every Linux ABI that matters

// CPU samples CPU, memory and per-process load. It keeps the previous sample
// so usage is a real delta; the first call reports zero usage.
type CPU struct {
	prevTotal, prevIdle, prevIOW uint64
	prevProc                     map[int]uint64
	TopN                         int
}

func NewCPU() *CPU { return &CPU{prevProc: map[int]uint64{}, TopN: 8} }

// Collect samples now; intervalS is the time since the previous call.
func (c *CPU) Collect(intervalS float64) state.CPU {
	var s state.CPU
	total, idle, iow, cores := readProcStat()
	s.Cores = cores
	if c.prevTotal > 0 && total > c.prevTotal {
		dt := float64(total - c.prevTotal)
		s.Usage = 100 * (1 - float64(idle-c.prevIdle)/dt)
		s.IOWait = 100 * float64(iow-c.prevIOW) / dt
	}
	c.prevTotal, c.prevIdle, c.prevIOW = total, idle, iow

	freqs, _ := filepath.Glob(sys("devices/system/cpu/cpu[0-9]*/cpufreq/scaling_cur_freq"))
	var sum int64
	for _, f := range freqs {
		v, _ := readInt(f)
		sum += v
	}
	if len(freqs) > 0 {
		s.FreqMHz = sum / int64(len(freqs)) / 1000
	}
	cf := sys("devices/system/cpu/cpu0/cpufreq")
	if v, ok := readInt(cf + "/amd_pstate_max_freq"); ok {
		s.MaxFreqMHz = v / 1000
	} else if v, ok := readInt(cf + "/cpuinfo_max_freq"); ok {
		s.MaxFreqMHz = v / 1000
	}
	s.Driver = readStr(cf + "/scaling_driver")
	s.EPP = readStr(cf + "/energy_performance_preference")
	s.Profile = readStr(sys("firmware/acpi/platform_profile"))
	if d := hwmonByName("k10temp"); d != "" {
		if v, ok := readInt(d + "/temp1_input"); ok { // Tctl
			s.TempC = float64(v) / 1000
		}
	}
	s.PSI = state.PSI{CPU: psi("cpu"), Mem: psi("memory"), IO: psi("io")}
	s.MemUsedPct, s.SwapUsedMB = meminfo()
	s.Top = c.topProcs(intervalS)
	return s
}

func readProcStat() (total, idle, iowait uint64, cores int) {
	f, err := os.Open(proc("stat"))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "cpu "):
			// user nice system idle iowait irq softirq steal [guest guest_nice]
			// guest time is already included in user, so stop at steal.
			for i, v := range strings.Fields(line)[1:] {
				if i >= 8 {
					break
				}
				n, _ := strconv.ParseUint(v, 10, 64)
				total += n
				if i == 3 || i == 4 {
					idle += n
				}
				if i == 4 {
					iowait = n
				}
			}
		case strings.HasPrefix(line, "cpu"):
			cores++
		}
	}
	return
}

// psi returns the "some avg10" value of /proc/pressure/<res>.
func psi(res string) float64 {
	for _, f := range strings.Fields(readStr(proc("pressure", res))) {
		if v, ok := strings.CutPrefix(f, "avg10="); ok {
			n, _ := strconv.ParseFloat(v, 64)
			return n
		}
	}
	return 0
}

func meminfo() (usedPct float64, swapUsedMB int64) {
	f, err := os.Open(proc("meminfo"))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	m := map[string]int64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 2 {
			v, _ := strconv.ParseInt(fs[1], 10, 64)
			m[strings.TrimSuffix(fs[0], ":")] = v
		}
	}
	if m["MemTotal"] > 0 {
		usedPct = 100 * float64(m["MemTotal"]-m["MemAvailable"]) / float64(m["MemTotal"])
	}
	swapUsedMB = (m["SwapTotal"] - m["SwapFree"]) / 1024
	return
}

// parseStat extracts comm, utime+stime ticks and rss pages from /proc/<pid>/stat.
// comm may contain spaces and parentheses, so split on the last ')'.
func parseStat(st string) (name string, ticks uint64, rssPages int64, ok bool) {
	lp, rp := strings.IndexByte(st, '('), strings.LastIndexByte(st, ')')
	if lp < 0 || rp < lp || rp+2 > len(st) {
		return
	}
	fs := strings.Fields(st[rp+2:])
	if len(fs) < 22 {
		return
	}
	ut, _ := strconv.ParseUint(fs[11], 10, 64)
	stt, _ := strconv.ParseUint(fs[12], 10, 64)
	rssPages, _ = strconv.ParseInt(fs[21], 10, 64)
	return st[lp+1 : rp], ut + stt, rssPages, true
}

func (c *CPU) topProcs(intervalS float64) []state.Proc {
	dirs, _ := os.ReadDir(ProcRoot)
	cur := make(map[int]uint64, len(c.prevProc))
	var out []state.Proc
	page := int64(os.Getpagesize())
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(proc(d.Name(), "stat"))
		if err != nil {
			continue
		}
		name, ticks, rss, ok := parseStat(string(b))
		if !ok {
			continue
		}
		cur[pid] = ticks
		prev, seen := c.prevProc[pid]
		if !seen || intervalS <= 0 || ticks < prev {
			continue
		}
		pct := 100 * float64(ticks-prev) / clkTck / intervalS
		if pct > 0.05 {
			out = append(out, state.Proc{PID: pid, Name: name, CPU: pct, RSSMB: rss * page >> 20})
		}
	}
	c.prevProc = cur
	sort.Slice(out, func(i, j int) bool { return out[i].CPU > out[j].CPU })
	if len(out) > c.TopN {
		out = out[:c.TopN]
	}
	return out
}
