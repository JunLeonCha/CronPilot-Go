package domain

import (
	"crypto/rand"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

const MaxTasks = 20
const MaxExecutionsPerHour = 100
const MaxAttempts = 3

func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("secure randomness unavailable")
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func ValidateHostname(host string) error {
	if host != strings.ToLower(host) || len(host) > 253 || len(host) < 3 || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return Fail("VALIDATION", "Indiquez un nom de domaine public en minuscules, sans protocole ni chemin.")
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return Fail("VALIDATION", "Nom de domaine invalide.")
		}
		for _, c := range label {
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return Fail("VALIDATION", "Nom de domaine invalide.")
			}
		}
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home", ".lan", ".test", ".invalid", ".example", ".onion"} {
		if strings.HasSuffix(host, suffix) && host != "demo.cronpilot.test" {
			return Fail("VALIDATION", "Ce domaine n’est pas une destination publique.")
		}
	}
	return nil
}

func ValidateURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" || (u.Port() != "" && u.Port() != "443") || len(raw) > 2048 {
		return nil, Fail("VALIDATION", "Utilisez une URL HTTPS sur le port 443, sans identifiants ni fragment.")
	}
	if err = ValidateHostname(u.Hostname()); err != nil {
		return nil, err
	}
	return u, nil
}

func ValidateSchedule(s Schedule, d Domain) error {
	if strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 120 {
		return Fail("VALIDATION", "Le nom doit contenir entre 1 et 120 caractères.")
	}
	if s.Method != "GET" && s.Method != "POST" {
		return Fail("VALIDATION", "Méthode autorisée : GET ou POST.")
	}
	switch s.IntervalSeconds {
	case 300, 900, 3600, 86400:
	default:
		return Fail("VALIDATION", "Choisissez une fréquence de 5, 15, 60 minutes ou 24 heures.")
	}
	u, err := ValidateURL(s.URL)
	if err != nil {
		return err
	}
	if d.ID != s.DomainID || d.WorkspaceID != s.WorkspaceID || d.VerifiedAt == nil || u.Hostname() != d.Hostname {
		return Fail("VALIDATION", "La destination doit correspondre exactement à un domaine vérifié de votre espace.")
	}
	return nil
}

// NextRun aligns schedules to UTC boundaries and always advances strictly.
func NextRun(now time.Time, intervalSeconds int) time.Time {
	d := time.Duration(intervalSeconds) * time.Second
	if d <= 0 {
		return now.UTC()
	}
	return now.UTC().Truncate(d).Add(d)
}

func RetryDelay(attemptCount int) time.Duration {
	switch attemptCount {
	case 1:
		return 30 * time.Second
	case 2:
		return 2 * time.Minute
	default:
		return 0
	}
}
func Retryable(r Result) bool {
	if r.ErrorCode != "" {
		return r.ErrorCode == "NETWORK_ERROR" || r.ErrorCode == "TIMEOUT"
	}
	return r.HTTPStatus == 408 || r.HTTPStatus == 429 || r.HTTPStatus >= 500
}
func Successful(r Result) bool { return r.ErrorCode == "" && r.HTTPStatus >= 200 && r.HTTPStatus < 300 }
