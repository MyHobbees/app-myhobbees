package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const webhookTolerance = 300 * time.Second

var ErrInvalidSignature = errors.New("invalid stripe webhook signature")

// VerifyWebhookSignature checks a Stripe-Signature header against payload and
// secret using Stripe's v1 signing scheme: HMAC-SHA256(secret, "<unix ts>."+payload),
// compared with the header's v1 value(s) via a constant-time comparison.
func VerifyWebhookSignature(payload []byte, sigHeader, secret string) error {
	var timestamp int64
	var signatures [][]byte

	for _, pair := range strings.Split(sigHeader, ",") {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "t":
			ts, err := strconv.ParseInt(parts[1], 10, 64)
			if err == nil {
				timestamp = ts
			}
		case "v1":
			sig, err := hex.DecodeString(parts[1])
			if err == nil {
				signatures = append(signatures, sig)
			}
		}
	}

	if timestamp == 0 || len(signatures) == 0 {
		return ErrInvalidSignature
	}
	if time.Since(time.Unix(timestamp, 0)) > webhookTolerance {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestamp)
	mac.Write(payload)
	expected := mac.Sum(nil)

	for _, sig := range signatures {
		if hmac.Equal(expected, sig) {
			return nil
		}
	}
	return ErrInvalidSignature
}

// SignTestPayload builds a valid Stripe-Signature header for payload using
// Stripe's v1 scheme. Exported for tests (in this package and others, e.g.
// internal/routes) that need to exercise signature-verified code paths
// without a real Stripe webhook delivery.
func SignTestPayload(payload []byte, secret string, ts time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts.Unix())
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts.Unix(), hex.EncodeToString(mac.Sum(nil)))
}

type EventEnvelope struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object json.RawMessage `json:"object"`
	} `json:"data"`
}

func ParseEventEnvelope(payload []byte) (*EventEnvelope, error) {
	var env EventEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, err
	}
	if env.ID == "" || env.Type == "" {
		return nil, errors.New("stripe event missing id or type")
	}
	return &env, nil
}
