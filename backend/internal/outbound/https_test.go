package outbound

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cronpilot/internal/domain"
)

// tlsFixture exercises the production Send/Verify path, including TLS certificate
// verification. Only the DNS resolver, dial destination and trusted test CA differ.
func tlsFixture(t *testing.T, handler http.Handler) (*Client, *httptest.Server) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture.example.com"}, DNSNames: []string{"fixture.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	pair, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	t.Cleanup(server.Close)
	c := New(false)
	c.roots = x509.NewCertPool()
	if !c.roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("test CA rejected")
	}
	c.resolver = &resolver{ips: []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}}
	c.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || address != "8.8.8.8:443" {
			t.Errorf("production did not pin public DNS: %s %s", network, address)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	return c, server
}

func TestHTTPSDeliveryStableIdempotencyAndPrivateBody(t *testing.T) {
	var calls atomic.Int32
	const secret = "CONFIDENTIAL-RESPONSE-NOT-TO-RETAIN"
	const occurrence = "c1f248b1-8ca7-4d19-beb4-fc466d628502"
	c, _ := tlsFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "fixture.example.com" || r.TLS == nil {
			t.Error("TLS/Host not preserved")
		}
		if r.Header.Get("Idempotency-Key") != occurrence {
			t.Error("idempotency key missing or changed")
		}
		if r.Header.Get("User-Agent") != "CronPilot/1.0" {
			t.Error("missing user agent")
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(500)
		} else {
			w.WriteHeader(200)
		}
		_, _ = w.Write([]byte(secret))
	}))
	schedule := domain.Schedule{URL: "https://fixture.example.com/health", Method: "POST"}
	for _, want := range []int{500, 200} {
		result := c.Send(context.Background(), schedule, occurrence)
		if result.HTTPStatus != want || result.ErrorCode != "" {
			t.Fatalf("delivery %+v, want %d", result, want)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), secret) {
			t.Fatal("response body leaked into stored result")
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestHTTPSRedirectRefusedBySend(t *testing.T) {
	var calls atomic.Int32
	c, _ := tlsFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "https://127.0.0.1/metadata", 302)
	}))
	result := c.Send(context.Background(), domain.Schedule{URL: "https://fixture.example.com/redirect", Method: "GET"}, "occurrence")
	if result.HTTPStatus != 302 || result.ErrorCode != "REDIRECT_BLOCKED" || calls.Load() != 1 {
		t.Fatalf("redirect followed or misclassified: %+v calls=%d", result, calls.Load())
	}
}

func TestHTTPSChallengeUsesExactWellKnownFile(t *testing.T) {
	const token = "workspace-bound-random-proof"
	c, _ := tlsFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/.well-known/cronpilot-verification" {
			t.Error("incorrect verification endpoint")
		}
		_, _ = w.Write([]byte(token + "\n"))
	}))
	d := domain.Domain{Hostname: "fixture.example.com", Token: token}
	if err := c.Verify(context.Background(), d, "https"); err != nil {
		t.Fatal(err)
	}
	d.Token = "wrong-proof"
	if c.Verify(context.Background(), d, "https") == nil {
		t.Fatal("accepted incorrect proof")
	}
}

func TestHTTPSRequestTimeoutClassifiedBySend(t *testing.T) {
	c, _ := tlsFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(40 * time.Millisecond); w.WriteHeader(200) }))
	c.timeout = 10 * time.Millisecond
	result := c.Send(context.Background(), domain.Schedule{URL: "https://fixture.example.com/slow", Method: "GET"}, "occurrence")
	if result.HTTPStatus != 0 || result.ErrorCode != "TIMEOUT" {
		t.Fatalf("timeout misclassified: %+v", result)
	}
}

func TestHTTPSInvalidStatusCannotPoisonPersistedAttempt(t *testing.T) {
	c, _ := tlsFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(999) }))
	result := c.Send(context.Background(), domain.Schedule{URL: "https://fixture.example.com/invalid", Method: "GET"}, "occurrence")
	if result.HTTPStatus != 0 || result.ErrorCode != "INVALID_HTTP_STATUS" {
		t.Fatalf("invalid HTTP status leaked into attempt: %+v", result)
	}
}
