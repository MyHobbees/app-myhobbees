package webpush

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

type Subscription struct {
	ID       int
	UserID   int
	Endpoint string
	P256dh   string
	Auth     string
}

var ErrInvalidSubscription = errors.New("webpush: invalid subscription")

var pushServiceHosts = map[string]bool{
	"fcm.googleapis.com":                true,
	"updates.push.services.mozilla.com": true,
	"web.push.apple.com":                true,
}

const windowsPushSuffix = "notify.windows.com"

func Validate(endpoint, p256dh, auth string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || len(endpoint) > 2048 {
		return ErrInvalidSubscription
	}
	if p := u.Port(); p != "" && p != "443" {
		return ErrInvalidSubscription
	}
	if !allowedHost(u.Hostname()) {
		return ErrInvalidSubscription
	}
	if keyLen(p256dh) != 65 || keyLen(auth) != 16 {
		return ErrInvalidSubscription
	}
	return nil
}

func allowedHost(host string) bool {
	host = strings.ToLower(host)
	return pushServiceHosts[host] || strings.HasSuffix(host, "."+windowsPushSuffix)
}

func keyLen(s string) int {
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.StdEncoding, base64.RawStdEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return len(b)
		}
	}
	return -1
}
