package collect

import (
	"context"
	"testing"

	"visor/internal/state"
)

type fakeProber struct {
	iface   string
	gwOK    bool
	dnsOK   bool
	inetOK  bool
	inetRTT float64
	code    int
}

func (f fakeProber) DefaultRoute() (string, string) { return f.iface, "192.168.1.1" }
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
