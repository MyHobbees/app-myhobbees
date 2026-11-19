package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const testSecret = "whsec_test_secret"

func signPayload(payload []byte, secret string, ts time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts.Unix())
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts.Unix(), hex.EncodeToString(mac.Sum(nil)))
}

func TestVerifyWebhookSignature_Valid(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	header := signPayload(payload, testSecret, time.Now())

	if err := VerifyWebhookSignature(payload, header, testSecret); err != nil {
		t.Fatalf("expected valid signature, got %v", err)
	}
}

func TestVerifyWebhookSignature_TamperedPayload(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	header := signPayload(payload, testSecret, time.Now())

	tampered := []byte(`{"id":"evt_1","type":"checkout.session.completedX"}`)
	if err := VerifyWebhookSignature(tampered, header, testSecret); err == nil {
		t.Fatal("expected tampered payload to fail verification")
	}
}

func TestVerifyWebhookSignature_ExpiredTimestamp(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	header := signPayload(payload, testSecret, time.Now().Add(-400*time.Second))

	if err := VerifyWebhookSignature(payload, header, testSecret); err == nil {
		t.Fatal("expected expired timestamp to fail verification")
	}
}

func TestVerifyWebhookSignature_MalformedHeader(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)

	cases := []string{
		"",
		"v1=deadbeef",
		"t=1234567890",
		"garbage",
	}
	for _, header := range cases {
		if err := VerifyWebhookSignature(payload, header, testSecret); err == nil {
			t.Fatalf("expected malformed header %q to fail verification", header)
		}
	}
}

func TestVerifyWebhookSignature_WrongSecret(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed"}`)
	header := signPayload(payload, "whsec_other_secret", time.Now())

	if err := VerifyWebhookSignature(payload, header, testSecret); err == nil {
		t.Fatal("expected mismatched secret to fail verification")
	}
}

func TestParseEventEnvelope(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","mode":"payment"}}}`)

	env, err := ParseEventEnvelope(payload)
	if err != nil {
		t.Fatalf("ParseEventEnvelope: %v", err)
	}
	if env.ID != "evt_1" || env.Type != "checkout.session.completed" {
		t.Fatalf("unexpected envelope: %+v", env)
	}

	var obj struct {
		ID   string `json:"id"`
		Mode string `json:"mode"`
	}
	if err := json.Unmarshal(env.Data.Object, &obj); err != nil {
		t.Fatalf("decode object: %v", err)
	}
	if obj.ID != "cs_1" || obj.Mode != "payment" {
		t.Fatalf("unexpected object: %+v", obj)
	}
}
