package collect

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"visor/internal/state"
)

// GPU samples an amdgpu device and per-process usage from DRM fdinfo (the
// source nvtop uses). Only processes we may ptrace are visible: our own user's.
type GPU struct {
	dev, hwmon string
	prevEng    map[string]uint64 // pid/drm-client-id -> engine ns
	prevTime   time.Time
	TopN       int
}

func NewGPU() *GPU {
	g := &GPU{prevEng: map[string]uint64{}, hwmon: hwmonByName("amdgpu"), TopN: 6}
	if cards, _ := filepath.Glob(sys("class/drm/card[0-9]*/device/gpu_busy_percent")); len(cards) > 0 {
		g.dev = filepath.Dir(cards[0])
	}
	return g
}

func (g *GPU) Collect() state.GPU {
	var s state.GPU
	if g.dev != "" {
		v, _ := readInt(g.dev + "/gpu_busy_percent")
		s.Busy = float64(v)
		v, _ = readInt(g.dev + "/mem_info_gtt_used")
		s.GTTMB = v >> 20
		v, _ = readInt(g.dev + "/mem_info_vram_used")
		s.VRAMMB = v >> 20
	}
	if g.hwmon != "" {
		if v, ok := readInt(g.hwmon + "/temp1_input"); ok {
			s.TempC = float64(v) / 1000
		}
		if v, ok := readInt(g.hwmon + "/power1_input"); ok {
			s.PowerW = float64(v) / 1e6
		} else if v, ok := readInt(g.hwmon + "/power1_average"); ok {
			s.PowerW = float64(v) / 1e6
		}
		if v, ok := readInt(g.hwmon + "/freq1_input"); ok {
			s.SclkMHz = v / 1e6
		}
	}
	s.Top = g.procs(time.Now())
	return s
}

func (g *GPU) procs(now time.Time) []state.GPUProc {
	dt := now.Sub(g.prevTime).Nanoseconds()
	cur := map[string]uint64{}
	byPID := map[int]*state.GPUProc{}

	dirs, _ := os.ReadDir(ProcRoot)
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		fds, err := os.ReadDir(proc(d.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(proc(d.Name(), "fd", fd.Name()))
			if err != nil || !strings.HasPrefix(link, "/dev/dri/") {
				continue
			}
			id, eng, memKiB := parseFdinfo(proc(d.Name(), "fdinfo", fd.Name()))
			if id == "" {
				continue
			}
			// Several fds (and, after fork, several pids) can share one client.
			// Count each client once per pid.
			key := d.Name() + "/" + id
			if _, dup := cur[key]; dup {
				continue
			}
			cur[key] = eng
			p := byPID[pid]
			if p == nil {
				p = &state.GPUProc{PID: pid, Name: readStr(proc(d.Name(), "comm"))}
				byPID[pid] = p
			}
			p.MemMB += memKiB >> 10
			if prev, ok := g.prevEng[key]; ok && dt > 0 && eng >= prev {
				p.Busy += 100 * float64(eng-prev) / float64(dt)
			}
		}
	}
	g.prevEng, g.prevTime = cur, now

	var out []state.GPUProc
	for _, p := range byPID {
		if p.Busy > 0.1 || p.MemMB > 50 {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Busy != out[j].Busy {
			return out[i].Busy > out[j].Busy
		}
		return out[i].MemMB > out[j].MemMB
	})
	if len(out) > g.TopN {
		out = out[:g.TopN]
	}
	return out
}

// parseFdinfo returns the DRM client id, gfx+compute engine ns and memory in KiB.
func parseFdinfo(path string) (id string, engNs uint64, memKiB int64) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		fs := strings.Fields(v)
		if len(fs) == 0 {
			continue
		}
		switch k {
		case "drm-client-id":
			id = fs[0]
		case "drm-engine-gfx", "drm-engine-compute":
			n, _ := strconv.ParseUint(fs[0], 10, 64)
			engNs += n
		case "drm-memory-gtt", "drm-memory-vram":
			n, _ := strconv.ParseInt(fs[0], 10, 64)
			if len(fs) > 1 {
				switch fs[1] {
				case "MiB":
					n <<= 10
				case "GiB":
					n <<= 20
				}
			}
			memKiB += n
		}
	}
	return
}
