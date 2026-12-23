package collect

import (
	"context"
	"strings"
	"testing"

	"visor/internal/state"
)

type fakeProber struct {
	iface   string
	gwOK    bool
	arpOK   bool
	dnsOK   bool
	inetOK  bool
	inetRTT float64
	code    int
}

func (f fakeProber) DefaultRoute() (string, string) { return f.iface, "192.168.1.1" }
func (f fakeProber) Neighbor(string) bool           { return f.arpOK }
func (f fakeProber) TCP(_ context.Context, addr string) state.Check {
	if addr == inetAddr {
		return state.Check{OK: f.inetOK, RTTms: f.inetRTT}
	}
	return state.Check{OK: f.gwOK}
}
func (f fakeProber) DNS(context.Context, string) state.Check { return state.Check{OK: f.dnsOK} }
func (f fakeProber) HTTP(context.Context, string) (int, string, state.Check) {
	return f.code, "http://portal.example/login", state.Check{}
}

func TestCheckNetLadder(t *testing.T) {
	up := fakeProber{iface: "wlp1s0", gwOK: true, dnsOK: true, inetOK: true, inetRTT: 20, code: 204}
	cases := []struct {
		name    string
		mod     func(*fakeProber)
		verdict string
		online  bool
	}{
		{"online", func(*fakeProber) {}, "Online", true},
		{"gateway filtered is not fatal", func(p *fakeProber) { p.gwOK = false }, "Online", true},
		{"slow", func(p *fakeProber) { p.inetRTT = 300 }, "Online, but slow (300 ms to 1.1.1.1)", true},
		{"no route", func(p *fakeProber) { p.iface = "" }, "No default route — not connected", false},
		{"dns broken", func(p *fakeProber) { p.dnsOK = false }, "Internet reachable by IP, but DNS is broken", false},
		{"lan only", func(p *fakeProber) { p.dnsOK, p.inetOK = false, false }, "Local network only — no internet", false},
		{"no route out", func(p *fakeProber) { p.inetOK = false }, "DNS answers but no route to the internet", false},
		{"captive", func(p *fakeProber) { p.code = 302 }, "Captive portal — log in via browser", false},
		{"http blocked", func(p *fakeProber) { p.code = 0 }, "TCP works but HTTP fails (proxy/firewall?)", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := up
			tc.mod(&p)
			s := CheckNet(context.Background(), p)
			if s.Verdict != tc.verdict || s.Online != tc.online {
				t.Fatalf("got %q online=%v, want %q online=%v", s.Verdict, s.Online, tc.verdict, tc.online)
			}
		})
	}
}

// The gateway step must never read "failed" while traffic is clearly
// passing through it.
func TestGatewayStep(t *testing.T) {
	up := fakeProber{iface: "wlp1s0", dnsOK: true, inetOK: true, inetRTT: 20, code: 204}
	cases := []struct {
		name   string
		mod    func(*fakeProber)
		ok     bool
		detail string
	}{
		{"answers tcp", func(p *fakeProber) { p.gwOK = true }, true, ""},
		{"silent but in arp", func(p *fakeProber) { p.arpOK = true }, true, "arp"},
		{"silent, not in arp, internet works", func(*fakeProber) {}, true, "forwarding"},
		{"silent and nothing beyond", func(p *fakeProber) { p.dnsOK, p.inetOK = false, false }, false, "no answer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := up
			tc.mod(&p)
			gw := CheckNet(context.Background(), p).Checks[1]
			if gw.Name != "gateway" || gw.OK != tc.ok || gw.Detail != tc.detail {
				t.Fatalf("got %+v, want ok=%v detail=%q", gw, tc.ok, tc.detail)
			}
		})
	}
}

func TestARPResolved(t *testing.T) {
	arp := `IP address       HW type     Flags       HW address            Mask     Device
192.168.1.201    0x1         0x0         00:00:00:00:00:00     *        wlp1s0
192.168.1.1      0x1         0x2         78:45:58:d1:48:cb     *        wlp1s0
`
	if !arpResolved(strings.NewReader(arp), "192.168.1.1") {
		t.Error("resolved gateway not found")
	}
	if arpResolved(strings.NewReader(arp), "192.168.1.201") {
		t.Error("incomplete entry counted as resolved")
	}
	if arpResolved(strings.NewReader(arp), "10.0.0.1") {
		t.Error("missing entry counted as resolved")
	}
}
