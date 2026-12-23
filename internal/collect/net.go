package collect

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"visor/internal/state"
)

// Prober performs the network probes. It is an interface so the ladder logic
// can be tested without a network.
type Prober interface {
	DefaultRoute() (iface, gw string)
	TCP(ctx context.Context, addr string) state.Check
	DNS(ctx context.Context, host string) state.Check
	// Neighbor reports whether ip has a resolved entry in the ARP table.
	Neighbor(ip string) bool
	// HTTP fetches the portal-check URL without following redirects and
	// returns the status code.
	HTTP(ctx context.Context, url string) (code int, location string, c state.Check)
}

const (
	portalHost = "connectivitycheck.gstatic.com"
	portalURL  = "http://" + portalHost + "/generate_204"
	inetAddr   = "1.1.1.1:443"
	slowRTTms  = 150
)

// CheckNet walks link → gateway → DNS → internet → captive portal. The first
// layer that fails is the verdict, so "DNS broken" is distinguishable from
// "offline".
func CheckNet(ctx context.Context, p Prober) state.Net {
	s := state.Net{Updated: time.Now().Unix()}
	s.Iface, s.Gateway = p.DefaultRoute()
	add := func(name string, c state.Check) bool {
		c.Name = name
		s.Checks = append(s.Checks, c)
		return c.OK
	}
	done := func(v string, online bool) state.Net { s.Verdict, s.Online = v, online; return s }

	if !add("link", state.Check{OK: s.Iface != "", Detail: s.Iface}) {
		return done("No default route — not connected", false)
	}

	// Gateway: TCP to DNS, then HTTP. Refused counts as reachable. Many
	// routers silently drop these, so fall back to the kernel's ARP table:
	// a resolved neighbour entry means the router answered at link level.
	tctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	gw := p.TCP(tctx, net.JoinHostPort(s.Gateway, "53"))
	if !gw.OK {
		gw = p.TCP(tctx, net.JoinHostPort(s.Gateway, "80"))
	}
	cancel()
	if !gw.OK && p.Neighbor(s.Gateway) {
		gw = state.Check{OK: true, Detail: "arp"}
	}
	if !gw.OK {
		gw.Detail = "no answer"
	}
	add("gateway", gw)
	gwIdx := len(s.Checks) - 1
	// Anything that reached past the router proves the router works.
	provenByLater := func() {
		if !s.Checks[gwIdx].OK {
			s.Checks[gwIdx] = state.Check{Name: "gateway", OK: true, Detail: "forwarding"}
		}
	}

	tctx, cancel = context.WithTimeout(ctx, 2*time.Second)
	dnsOK := add("dns", p.DNS(tctx, portalHost))
	cancel()

	tctx, cancel = context.WithTimeout(ctx, 2*time.Second)
	inet := p.TCP(tctx, inetAddr)
	cancel()
	if !add("internet", inet) {
		if dnsOK {
			return done("DNS answers but no route to the internet", false)
		}
		return done("Local network only — no internet", false)
	}
	provenByLater()
	if !dnsOK {
		return done("Internet reachable by IP, but DNS is broken", false)
	}

	tctx, cancel = context.WithTimeout(ctx, 3*time.Second)
	code, loc, hc := p.HTTP(tctx, portalURL)
	cancel()
	if code == 0 {
		add("http", hc)
		return done("TCP works but HTTP fails (proxy/firewall?)", false)
	}
	hc.OK = code == http.StatusNoContent
	if !hc.OK {
		hc.Detail = strings.TrimSpace(fmt.Sprintf("HTTP %d %s", code, loc))
		add("captive", hc)
		return done("Captive portal — log in via browser", false)
	}
	add("captive", hc)

	if inet.RTTms > slowRTTms {
		return done(fmt.Sprintf("Online, but slow (%.0f ms to 1.1.1.1)", inet.RTTms), true)
	}
	return done("Online", true)
}

// SysProber is the real Prober.
type SysProber struct{}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	return s
}

// DefaultRoute reads the lowest-metric IPv4 default route.
func (SysProber) DefaultRoute() (iface, gw string) {
	f, err := os.Open(proc("net/route"))
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	return parseRoute(f)
}

func (SysProber) Neighbor(ip string) bool {
	f, err := os.Open(proc("net/arp"))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return arpResolved(f, ip)
}

// arpResolved reports whether /proc/net/arp has ip with ATF_COM (0x2) set
// and a non-zero hardware address, i.e. the neighbour actually replied.
func arpResolved(r io.Reader, ip string) bool {
	sc := bufio.NewScanner(r)
	sc.Scan() // header
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 4 || fs[0] != ip {
			continue
		}
		var flags uint64
		if _, err := fmt.Sscanf(fs[2], "0x%x", &flags); err != nil {
			return false
		}
		return flags&0x2 != 0 && fs[3] != "00:00:00:00:00:00"
	}
	return false
}

func parseRoute(f io.Reader) (iface, gw string) {
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	best := uint64(1<<63 - 1)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 8 || fs[1] != "00000000" || fs[7] != "00000000" {
			continue
		}
		var metric uint64
		if _, err := fmt.Sscan(fs[6], &metric); err != nil || metric >= best {
			continue
		}
		b, err := hex.DecodeString(fs[2])
		if err != nil || len(b) != 4 {
			continue
		}
		best, iface = metric, fs[0]
		gw = net.IPv4(b[3], b[2], b[1], b[0]).String() // little-endian
	}
	return
}

// TCP measures connect RTT; needs no ICMP privileges. A refusal proves the
// host answered, so it counts as OK.
func (SysProber) TCP(ctx context.Context, addr string) state.Check {
	var d net.Dialer
	t := time.Now()
	c, err := d.DialContext(ctx, "tcp", addr)
	rtt := ms(time.Since(t))
	if err == nil {
		_ = c.Close()
		return state.Check{OK: true, RTTms: rtt}
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return state.Check{OK: true, RTTms: rtt, Detail: "refused (host up)"}
	}
	return state.Check{Detail: shortErr(err)}
}

func (SysProber) DNS(ctx context.Context, host string) state.Check {
	t := time.Now()
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	c := state.Check{OK: err == nil && len(addrs) > 0, RTTms: ms(time.Since(t))}
	if err != nil {
		c.Detail = shortErr(err)
	}
	return c
}

func (SysProber) HTTP(ctx context.Context, url string) (int, string, state.Check) {
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", state.Check{Detail: shortErr(err)}
	}
	t := time.Now()
	resp, err := cl.Do(req)
	c := state.Check{RTTms: ms(time.Since(t))}
	if err != nil {
		c.Detail = shortErr(err)
		return 0, "", c
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location"), c
}
