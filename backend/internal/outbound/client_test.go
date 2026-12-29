package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cronpilot/internal/domain"
)

type resolver struct {
	ips   []net.IPAddr
	txt   []string
	calls int
}

func (r *resolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	r.calls++
	return r.ips, nil
}
func (r *resolver) LookupTXT(context.Context, string) ([]string, error) { return r.txt, nil }
func TestPublicAddressPolicy(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "169.254.169.254", "100.100.100.200", "192.168.1.1", "172.31.1.1", "192.0.2.1", "198.19.0.1", "224.0.0.1", "240.0.0.1", "::1", "::", "::ffff:127.0.0.1", "fc00::1", "fe80::1", "ff02::1", "2001:db8::1", "2002:7f00:1::", "64:ff9b::7f00:1"} {
		if PublicIP(net.ParseIP(ip)) {
			t.Errorf("accepted %s", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if !PublicIP(net.ParseIP(ip)) {
			t.Errorf("blocked public %s", ip)
		}
	}
}
func TestDNSRebindingPinnedAndRechecked(t *testing.T) {
	r := &resolver{ips: []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}}}
	c := New(false)
	c.resolver = r
	var dialed string
	c.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = address
		return nil, errors.New("test dial")
	}
	c.connect(context.Background(), "tcp", "example.com:443")
	if dialed != "1.1.1.1:443" {
		t.Fatal("DNS answer not pinned", dialed)
	}
	dialed = ""
	r.ips = []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}
	_, err := c.connect(context.Background(), "tcp", "example.com:443")
	if !errors.Is(err, errBlocked) || dialed != "" || r.calls != 2 {
		t.Fatal("rebinding accepted")
	}
	r.ips = []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}, {IP: net.ParseIP("::1")}}
	_, err = c.connect(context.Background(), "tcp", "example.com:443")
	if !errors.Is(err, errBlocked) {
		t.Fatal("mixed answer accepted")
	}
}
func TestRedirectAndTimeoutTransport(t *testing.T) {
	// CheckRedirect is exercised with a local test-only transport; production dial remains strict.
	var calls int
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, "https://127.0.0.1/private", 302)
	}))
	defer s.Close()
	c := New(false)
	h := c.httpClient()
	h.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} // test fixture certificate only
	resp, err := h.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 || calls != 1 {
		t.Fatal("followed redirect")
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(50 * time.Millisecond) }))
	defer slow.Close()
	h.Timeout = 5 * time.Millisecond
	if resp, e := h.Get(slow.URL); e == nil {
		resp.Body.Close()
		t.Fatal("missing timeout")
	}
}
func TestDemoCannotLeakIntoProduction(t *testing.T) {
	s := domain.Schedule{URL: "https://demo.cronpilot.test/health", Method: "GET"}
	if New(false).Send(context.Background(), s, "e").ErrorCode != "SSRF_BLOCKED" {
		t.Fatal("demo allowed in production")
	}
	if New(true).Send(context.Background(), s, "e").HTTPStatus != 200 {
		t.Fatal("demo unusable")
	}
	s.URL = "https://demo.cronpilot.test/fail"
	if New(true).Send(context.Background(), s, "e").HTTPStatus != 500 {
		t.Fatal("failure fixture")
	}
}
func TestDNSChallenge(t *testing.T) {
	c := New(false)
	r := &resolver{ips: []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, txt: []string{"proof"}}
	c.resolver = r
	d := domain.Domain{Hostname: "example.com", Token: "proof"}
	if err := c.Verify(context.Background(), d, "dns"); err != nil {
		t.Fatal(err)
	}
	r.txt = []string{"wrong"}
	if c.Verify(context.Background(), d, "dns") == nil {
		t.Fatal("wrong token accepted")
	}
	r.txt = []string{"proof"}
	r.ips = []net.IPAddr{{IP: net.ParseIP("10.0.0.1")}}
	if c.Verify(context.Background(), d, "dns") == nil {
		t.Fatal("private DNS accepted")
	}
}
