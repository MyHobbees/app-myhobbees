package routes

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const testBoxtalSecret = "whsec_test"

func signBoxtal(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func postBoxtalWebhook(body []byte, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/boxtal", bytes.NewReader(body))
	if signature != "" {
		req.Header.Set("x-bxt-signature", signature)
	}
	rec := httptest.NewRecorder()
	BoxtalWebhook(rec, req)
	return rec
}

func boxtalEventBody(t *testing.T, eventType, shippingOrderID string, payload map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id": "evt_bxt", "type": eventType, "shippingOrderId": shippingOrderID, "payload": payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func trackingPayload(status, number, url string) map[string]any {
	return map[string]any{"trackings": []map[string]any{{"status": status, "trackingNumber": number, "packageTrackingUrl": url}}}
}

func seedBoxtalOrder(t *testing.T, pool *pgxpool.Pool) (orderFixture, string) {
	t.Helper()
	f := seedPaidOrder(t, pool, "one_off", true)
	shippingID := uniqueID("BX_WH")
	if _, err := pool.Exec(context.Background(), `UPDATE orders SET shipping_order_id = $1 WHERE id = $2`, shippingID, f.orderID); err != nil {
		t.Fatal(err)
	}
	cleanupEmailLog(t, pool, f.orderID)
	return f, shippingID
}

func orderFulfillment(t *testing.T, pool *pgxpool.Pool, orderID int64) (label, code, url *string, shipped bool) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT label_url, tracking_code, tracking_url, shipped_at IS NOT NULL FROM orders WHERE id = $1`, orderID,
	).Scan(&label, &code, &url, &shipped); err != nil {
		t.Fatal(err)
	}
	return
}

func TestValidBoxtalSignature(t *testing.T) {
	body := []byte(`{"a":1}`)
	hexSig := signBoxtal(body, testBoxtalSecret)
	mac := hmac.New(sha256.New, []byte(testBoxtalSecret))
	mac.Write(body)
	b64 := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	cases := []struct {
		name, header, secret string
		body                 []byte
		want                 bool
	}{
		{"hex", hexSig, testBoxtalSecret, body, true},
		{"upper hex", strings.ToUpper(hexSig), testBoxtalSecret, body, true},
		{"prefixed", "sha256=" + hexSig, testBoxtalSecret, body, true},
		{"base64", b64, testBoxtalSecret, body, true},
		{"wrong secret", hexSig, "other", body, false},
		{"tampered body", hexSig, testBoxtalSecret, []byte(`{"a":2}`), false},
		{"missing header", "", testBoxtalSecret, body, false},
		{"garbage", "zzzz", testBoxtalSecret, body, false},
		{"empty secret", hexSig, "", body, false},
	}
	for _, c := range cases {
		if got := validBoxtalSignature(c.body, c.header, c.secret); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestBoxtalWebhook_InactiveWithoutSecret(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", "")
	body := []byte(`{"shippingOrderId":"X"}`)
	if rec := postBoxtalWebhook(body, signBoxtal(body, "")); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestBoxtalWebhook_RejectsBadSignature(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	body := []byte(`{"shippingOrderId":"X"}`)
	if rec := postBoxtalWebhook(body, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing signature: %d", rec.Code)
	}
	if rec := postBoxtalWebhook(body, signBoxtal(body, "wrong")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong signature: %d", rec.Code)
	}
}

func TestBoxtalWebhook_RejectsInvalidPayload(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	for _, body := range [][]byte{[]byte(`not json`), []byte(`{"type":"TRACKING_CHANGED"}`)} {
		if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", body, rec.Code)
		}
	}
}

func TestBoxtalWebhook_DocumentCreatedStoresLabel(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	pool := checkoutDBPool(t)
	f, shippingID := seedBoxtalOrder(t, pool)
	if _, err := pool.Exec(context.Background(), `UPDATE orders SET label_error = 'old' WHERE id = $1`, f.orderID); err != nil {
		t.Fatal(err)
	}

	body := boxtalEventBody(t, "DOCUMENT_CREATED", shippingID, map[string]any{
		"documents": []map[string]any{{"type": "LABEL", "format": "PDF_A4", "url": "https://label/wh"}},
	})
	if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	label, _, _, shipped := orderFulfillment(t, pool, f.orderID)
	if label == nil || *label != "https://label/wh" || shipped {
		t.Fatalf("label=%v shipped=%v", label, shipped)
	}
	var stored *string
	pool.QueryRow(context.Background(), `SELECT label_error FROM orders WHERE id = $1`, f.orderID).Scan(&stored)
	if stored != nil {
		t.Fatalf("label_error must be cleared, got %q", *stored)
	}
}

func TestBoxtalWebhook_TrackingAnnouncedStoresTrackingWithoutShipping(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	pool := checkoutDBPool(t)
	fake := useFakeMailer(t)
	f, shippingID := seedBoxtalOrder(t, pool)

	body := boxtalEventBody(t, "TRACKING_CHANGED", shippingID, trackingPayload("ANNOUNCED", "TRK1", "https://track/1"))
	if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d", rec.Code)
	}
	_, code, url, shipped := orderFulfillment(t, pool, f.orderID)
	if code == nil || *code != "TRK1" || url == nil || *url != "https://track/1" || shipped {
		t.Fatalf("code=%v url=%v shipped=%v", code, url, shipped)
	}
	if len(fake.Sent()) != 0 {
		t.Fatal("no shipping email before the parcel leaves")
	}
}

func TestBoxtalWebhook_InTransitMarksShippedNotifiesAndEmailsOnce(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	pool := checkoutDBPool(t)
	if _, err := pool.Exec(context.Background(), `SELECT 1 FROM notifications LIMIT 0`); err != nil {
		t.Skipf("notifications table missing: %v", err)
	}
	fake := useFakeMailer(t)
	f, shippingID := seedBoxtalOrder(t, pool)

	var userID int
	tag := uniqueID("whuser")
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Wh', $3, 'active', now()) RETURNING id
	`, f.customerID, tag+"@test.invalid", tag).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM app_users WHERE id = $1`, userID) })

	for _, status := range []string{"IN_TRANSIT", "DELIVERED"} {
		body := boxtalEventBody(t, "TRACKING_CHANGED", shippingID, trackingPayload(status, "TRK2", "https://track/2"))
		if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", status, rec.Code, rec.Body.String())
		}
	}
	_, code, _, shipped := orderFulfillment(t, pool, f.orderID)
	if code == nil || *code != "TRK2" || !shipped {
		t.Fatalf("code=%v shipped=%v", code, shipped)
	}
	var notes int
	var link *string
	pool.QueryRow(context.Background(),
		`SELECT COUNT(*), max(link) FROM notifications WHERE app_user_id = $1 AND type = 'shipment'`, userID).Scan(&notes, &link)
	if notes != 1 || link == nil || *link != "https://track/2" {
		t.Fatalf("expected one shipment notification linking the tracking, got %d %v", notes, link)
	}
	if msgs := fake.Sent(); len(msgs) != 1 || !strings.Contains(msgs[0].HTML, "https://track/2") {
		t.Fatalf("expected one shipping email with the tracking link, got %d", len(msgs))
	}
}

func TestBoxtalWebhook_AdminShippedFirstThenWebhookDoesNotNotifyTwice(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	pool := checkoutDBPool(t)
	if _, err := pool.Exec(context.Background(), `SELECT 1 FROM notifications LIMIT 0`); err != nil {
		t.Skipf("notifications table missing: %v", err)
	}
	useFakeMailer(t)
	f, shippingID := seedBoxtalOrder(t, pool)
	var userID int
	tag := uniqueID("whuser")
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Wh', $3, 'active', now()) RETURNING id
	`, f.customerID, tag+"@test.invalid", tag).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM app_users WHERE id = $1`, userID) })

	if rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/shipped"); rec.Code != http.StatusOK {
		t.Fatalf("shipped: %d", rec.Code)
	}
	body := boxtalEventBody(t, "TRACKING_CHANGED", shippingID, trackingPayload("IN_TRANSIT", "TRK3", "https://track/3"))
	if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d", rec.Code)
	}
	var notes int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM notifications WHERE app_user_id = $1 AND type = 'shipment'`, userID).Scan(&notes)
	if notes != 1 {
		t.Fatalf("expected 1 notification, got %d", notes)
	}
}

func TestBoxtalWebhook_UnknownShippingOrderIsIgnored(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	checkoutDBPool(t)
	body := boxtalEventBody(t, "TRACKING_CHANGED", uniqueID("BX_NONE"), trackingPayload("IN_TRANSIT", "T", "https://t"))
	if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestBoxtalWebhook_UnknownEventTypeIgnored(t *testing.T) {
	t.Setenv("BOXTAL_WEBHOOK_SECRET", testBoxtalSecret)
	pool := checkoutDBPool(t)
	f, shippingID := seedBoxtalOrder(t, pool)
	body := boxtalEventBody(t, "SOMETHING_ELSE", shippingID, nil)
	if rec := postBoxtalWebhook(body, signBoxtal(body, testBoxtalSecret)); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	label, code, _, shipped := orderFulfillment(t, pool, f.orderID)
	if label != nil || code != nil || shipped {
		t.Fatal("unknown event must not touch the order")
	}
}

func TestOrders_CreateLabel_WebhookLabelStoredDuringPollingStillSucceeds(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			w.Write([]byte(`{"content":{"id":"BX_RACE","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_RACE/shipping-document":
			pool.Exec(context.Background(), `UPDATE orders SET label_url = 'https://label/race' WHERE id = $1`, f.orderID)
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/race"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_RACE/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRKRACE","packageTrackingUrl":"https://track/race"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	if rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label"); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	_, code, _, _ := orderFulfillment(t, pool, f.orderID)
	if code == nil || *code != "TRKRACE" {
		t.Fatalf("tracking must be stored, got %v", code)
	}
}
