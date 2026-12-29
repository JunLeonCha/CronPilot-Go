package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL, Origin, Addr string
	Demo, Secure              bool
}

func Load() (Config, error) { return From(os.Getenv) }
func From(get func(string) string) (Config, error) {
	c := Config{DatabaseURL: get("DATABASE_URL"), Origin: get("APP_ORIGIN"), Addr: get("HTTP_ADDR")}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if c.Origin == "" {
		c.Origin = "http://localhost:5173"
	}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	u, e := url.Parse(c.Origin)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return c, fmt.Errorf("APP_ORIGIN must be an absolute HTTP(S) origin")
	}
	c.Origin = strings.TrimRight(c.Origin, "/")
	for _, field := range []struct {
		name   string
		target *bool
	}{{"DEMO_MODE", &c.Demo}, {"COOKIE_SECURE", &c.Secure}} {
		v := get(field.name)
		if v != "" {
			b, e := strconv.ParseBool(v)
			if e != nil {
				return c, fmt.Errorf("%s must be true or false", field.name)
			}
			*field.target = b
		}
	}
	if u.Scheme == "https" && !c.Secure {
		return c, fmt.Errorf("COOKIE_SECURE=true is required for HTTPS")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return c, fmt.Errorf("HTTP is only allowed on localhost; configure HTTPS and COOKIE_SECURE")
	}
	return c, nil
}
