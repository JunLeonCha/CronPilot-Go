// Package outbound is the HTTPS egress boundary. DNS results are checked and
// pinned to the dialed address; the HTTP client cannot resolve the name again.
package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"cronpilot/internal/domain"
)

type Resolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
	LookupTXT(context.Context, string) ([]string, error)
}
type Client struct {
	demo     bool
	resolver Resolver
	dial     func(context.Context, string, string) (net.Conn, error)
	timeout  time.Duration
	roots    *x509.CertPool
}

func New(demo bool) *Client {
	d := &net.Dialer{Timeout: 5 * time.Second}
	return &Client{demo: demo, resolver: net.DefaultResolver, dial: d.DialContext, timeout: 10 * time.Second}
}

var errBlocked = errors.New("destination blocked")

var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func PublicIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	if a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a) {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func (c *Client) connect(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errBlocked
	}
	if domain.ValidateHostname(host) != nil {
		return nil, errBlocked
	}
	ips, err := c.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errBlocked
	}
	// Refuse the entire answer if even one address is unsafe (including mixed A/AAAA).
	for _, ip := range ips {
		if !PublicIP(ip.IP) {
			return nil, errBlocked
		}
	}
	var last error
	for _, ip := range ips {
		conn, e := c.dial(ctx, "tcp", net.JoinHostPort(ip.IP.String(), "443"))
		if e == nil {
			return conn, nil
		}
		last = e
	}
	return nil, last
}

func (c *Client) httpClient() *http.Client {
	return &http.Client{Timeout: c.timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{
		Proxy: nil, DialContext: c.connect, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: c.roots},
		DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: c.timeout, MaxResponseHeaderBytes: 16384,
	}}
}

func (c *Client) Send(ctx context.Context, s domain.Schedule, executionID string) domain.Result {
	start := time.Now()
	u, err := domain.ValidateURL(s.URL)
	if err != nil {
		return domain.Result{ErrorCode: "SSRF_BLOCKED"}
	}
	if u.Hostname() == "demo.cronpilot.test" {
		if !c.demo {
			return domain.Result{ErrorCode: "SSRF_BLOCKED"}
		}
		switch u.Path {
		case "/fail":
			return domain.Result{HTTPStatus: 500, DurationMS: 145}
		case "/redirect":
			return domain.Result{HTTPStatus: 302, DurationMS: 8, ErrorCode: "REDIRECT_BLOCKED"}
		default:
			return domain.Result{HTTPStatus: 200, DurationMS: 84}
		}
	}
	req, err := http.NewRequestWithContext(ctx, s.Method, u.String(), nil)
	if err != nil {
		return domain.Result{ErrorCode: "INVALID_REQUEST"}
	}
	req.Header.Set("Idempotency-Key", executionID)
	req.Header.Set("User-Agent", "CronPilot/1.0")
	resp, err := c.httpClient().Do(req)
	r := domain.Result{DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		r.ErrorCode = "NETWORK_ERROR"
		if errors.Is(err, errBlocked) {
			r.ErrorCode = "SSRF_BLOCKED"
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			r.ErrorCode = "TIMEOUT"
		}
		return r
	}
	defer resp.Body.Close()
	if resp.StatusCode < 100 || resp.StatusCode > 599 {
		return domain.Result{DurationMS: r.DurationMS, ErrorCode: "INVALID_HTTP_STATUS"}
	}
	r.HTTPStatus = resp.StatusCode
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		r.ErrorCode = "REDIRECT_BLOCKED"
	}
	return r
}

func (c *Client) Verify(ctx context.Context, d domain.Domain, method string) error {
	if err := domain.ValidateHostname(d.Hostname); err != nil {
		return err
	}
	if d.Hostname == "demo.cronpilot.test" {
		if c.demo {
			return nil
		}
		return domain.Fail("VALIDATION", "La destination de démonstration est désactivée.")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	switch method {
	case "dns":
		ips, err := c.resolver.LookupIPAddr(ctx, d.Hostname)
		if err != nil || len(ips) == 0 {
			return domain.Fail("VALIDATION", "Le domaine doit résoudre vers une adresse publique.")
		}
		for _, ip := range ips {
			if !PublicIP(ip.IP) {
				return domain.Fail("VALIDATION", "La résolution du domaine contient une adresse non publique.")
			}
		}
		tokens, err := c.resolver.LookupTXT(ctx, "_cronpilot."+d.Hostname)
		if err == nil {
			for _, token := range tokens {
				if token == d.Token {
					return nil
				}
			}
		}
	case "https":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+d.Hostname+"/.well-known/cronpilot-verification", nil)
		resp, err := c.httpClient().Do(req)
		if err == nil {
			defer resp.Body.Close()
			body, e := io.ReadAll(io.LimitReader(resp.Body, 4097))
			if e == nil && resp.StatusCode == 200 && len(body) <= 4096 && strings.TrimSpace(string(body)) == d.Token {
				return nil
			}
		}
	default:
		return domain.Fail("VALIDATION", "Choisissez la vérification DNS ou HTTPS.")
	}
	return domain.Fail("VALIDATION", "Challenge introuvable. Vérifiez le contenu et attendez la propagation DNS avant de réessayer.")
}
