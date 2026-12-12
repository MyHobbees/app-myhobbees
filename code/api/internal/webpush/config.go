package webpush

import (
	"os"
	"strings"
)

type Config struct {
	PublicKey  string
	PrivateKey string
	Subject    string
}

func ConfigFromEnv() Config {
	subject := strings.TrimSpace(os.Getenv("WEBPUSH_SUBJECT"))
	if subject == "" {
		subject = strings.TrimSpace(os.Getenv("APP_BASE_URL"))
	}
	return Config{
		PublicKey:  strings.TrimSpace(os.Getenv("WEBPUSH_VAPID_PUBLIC_KEY")),
		PrivateKey: strings.TrimSpace(os.Getenv("WEBPUSH_VAPID_PRIVATE_KEY")),
		Subject:    subject,
	}
}

func (c Config) subscriber() string {
	if rest, ok := strings.CutPrefix(c.Subject, "mailto:"); ok {
		return rest
	}
	if strings.HasPrefix(c.Subject, "https://") {
		return c.Subject
	}
	return ""
}

func (c Config) Enabled() bool {
	return c.PublicKey != "" && c.PrivateKey != "" && c.subscriber() != ""
}
