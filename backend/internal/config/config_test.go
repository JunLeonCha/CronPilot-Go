package config

import "testing"

func TestConfiguration(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://app:dev@db/cronpilot"}
	load := func() (Config, error) { return From(func(k string) string { return base[k] }) }
	if c, e := load(); e != nil || c.Demo || c.Origin != "http://localhost:5173" {
		t.Fatal(c, e)
	}
	for _, tt := range []struct{ key, value string }{{"DEMO_MODE", "maybe"}, {"APP_ORIGIN", "https://example.com/path"}, {"APP_ORIGIN", "http://example.com"}, {"APP_ORIGIN", "https://example.com"}} {
		base[tt.key] = tt.value
		if _, e := load(); e == nil {
			t.Fatal("accepted invalid", tt)
		}
		delete(base, tt.key)
	}
	base["APP_ORIGIN"] = "https://example.com"
	base["COOKIE_SECURE"] = "true"
	if _, e := load(); e != nil {
		t.Fatal(e)
	}
}
