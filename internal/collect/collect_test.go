package collect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStat(t *testing.T) {
	// comm with spaces and a ')' — must split on the last ')'.
	line := "1234 (Web Content (x)) S 1 2 3 4 5 6 7 8 9 10 150 50 0 0 20 0 30 0 100 2000000 512 18446744073709551615"
	name, ticks, rss, ok := parseStat(line)
	if !ok || name != "Web Content (x)" || ticks != 200 || rss != 512 {
		t.Fatalf("got %q %d %d %v", name, ticks, rss, ok)
	}
	if _, _, _, ok := parseStat("garbage"); ok {
		t.Fatal("garbage parsed")
	}
}

func TestParseRoute(t *testing.T) {
	route := `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
wlp1s0	00000000	0101A8C0	0003	0	0	600	00000000	0	0	0
enp0s1	00000000	FE01A8C0	0003	0	0	100	00000000	0	0	0
wlp1s0	0001A8C0	00000000	0001	0	0	600	00FFFFFF	0	0	0
`
	iface, gw := parseRoute(strings.NewReader(route))
	if iface != "enp0s1" || gw != "192.168.1.254" {
		t.Fatalf("got %s %s, want lowest metric enp0s1 192.168.1.254", iface, gw)
	}
}

func TestParseFdinfo(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "fdinfo")
	body := "pos:\t0\ndrm-driver:\tamdgpu\ndrm-client-id:\t42\n" +
		"drm-memory-vram:\t1024 KiB\ndrm-memory-gtt:\t2 MiB\n" +
		"drm-engine-gfx:\t1000 ns\ndrm-engine-compute:\t500 ns\ndrm-engine-dma:\t99 ns\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	id, eng, mem := parseFdinfo(p)
	if id != "42" || eng != 1500 || mem != 1024+2048 {
		t.Fatalf("got %s %d %d", id, eng, mem)
	}
}

func TestParseTailscale(t *testing.T) {
	js := `{"BackendState":"Running","Health":["x"],"CurrentTailnet":{"Name":"me.ts.net"},
	"Self":{"HostName":"hydra","TailscaleIPs":["100.1.1.1"]},
	"Peer":{"a":{"DNSName":"zed.me.ts.net.","Online":false,"TailscaleIPs":["100.1.1.3"]},
	        "b":{"DNSName":"dionysus.me.ts.net.","Online":true,"ExitNodeOption":true,"CurAddr":"1.2.3.4:41641","TailscaleIPs":["100.1.1.2"]},
	        "c":{"HostName":"phone","Online":true,"Relay":"ams"}}}`
	s := parseTailscale([]byte(js))
	if !s.Available || s.Backend != "Running" || s.Self != "hydra" || s.Tailnet != "me.ts.net" {
		t.Fatalf("header wrong: %+v", s)
	}
	var names []string
	for _, p := range s.Peers {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "dionysus,phone,zed" {
		t.Fatalf("order %v, want online first then name", names)
	}
	if !s.Peers[0].Direct || !s.Peers[0].ExitOption || s.Peers[1].Direct || s.Peers[1].Relay != "ams" {
		t.Fatalf("peer fields wrong: %+v", s.Peers)
	}
}

func TestTailscaleArgsWhitelist(t *testing.T) {
	ok := map[[2]string]string{
		{"ts-exit-node", "dionysus"}: "set --exit-node=dionysus",
		{"ts-exit-node", ""}:         "set --exit-node=",
		{"ts-ping", "dionysus"}:      "ping -c 3 --timeout 2s dionysus",
	}
	for in, want := range ok {
		got, err := TailscaleArgs(in[0], in[1])
		if err != nil || strings.Join(got, " ") != want {
			t.Errorf("%v: got %v %v", in, got, err)
		}
	}
	for _, bad := range [][2]string{{"rm", ""}, {"ts-ping", ""}, {"ts-ping", "--help"}, {"ts-exit-node", "-x"}} {
		if _, err := TailscaleArgs(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// TestCPUFixture runs the CPU collector against a fake procfs/sysfs.
func TestCPUFixture(t *testing.T) {
	root := t.TempDir()
	w := func(p, s string) {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ProcRoot, SysRoot = root+"/proc", root+"/sys"
	t.Cleanup(func() { ProcRoot, SysRoot = "/proc", "/sys" })

	w("proc/meminfo", "MemTotal: 1000 kB\nMemAvailable: 250 kB\nSwapTotal: 4096 kB\nSwapFree: 2048 kB\n")
	w("proc/pressure/cpu", "some avg10=12.50 avg60=1 avg300=0 total=1\nfull avg10=0 avg60=0 avg300=0 total=0\n")
	w("sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq", "2000000")
	w("sys/devices/system/cpu/cpu1/cpufreq/scaling_cur_freq", "4000000")
	w("sys/devices/system/cpu/cpu0/cpufreq/amd_pstate_max_freq", "5000000")
	w("sys/class/hwmon/hwmon5/name", "k10temp")
	w("sys/class/hwmon/hwmon5/temp1_input", "71500")
	stat := func(user, idle, procTicks string) {
		w("proc/stat", "cpu  "+user+" 0 0 "+idle+" 0 0 0 0 0 0\ncpu0 0\ncpu1 0\n")
		w("proc/77/stat", "77 (burn) R 1 1 1 0 0 0 0 0 0 0 "+procTicks+" 0 0 0 20 0 1 0 1 1 10")
	}

	c := NewCPU()
	stat("100", "100", "0")
	c.Collect(0)
	stat("150", "150", "100") // 50% busy; proc used 100 ticks = 1 s of CPU
	s := c.Collect(1)

	if s.Cores != 2 || s.Usage != 50 || s.FreqMHz != 3000 || s.MaxFreqMHz != 5000 || s.TempC != 71.5 {
		t.Fatalf("cpu %+v", s)
	}
	if s.PSI.CPU != 12.5 || s.MemUsedPct != 75 || s.SwapUsedMB != 2 {
		t.Fatalf("psi/mem %+v", s)
	}
	if len(s.Top) != 1 || s.Top[0].Name != "burn" || s.Top[0].CPU != 100 {
		t.Fatalf("top %+v", s.Top)
	}
}
