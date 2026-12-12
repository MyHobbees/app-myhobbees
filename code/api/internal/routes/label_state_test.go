package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
)

func orderLabelState(t *testing.T, orderID int64) (status, reason string) {
	t.Helper()
	rec := serve(Orders(), http.MethodGet, "/"+strconv.FormatInt(orderID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	var d orderDetailJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d.LabelStatus, d.LabelError
}

func TestOrders_LabelState_NoneWithDerivedReasons(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	set := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), sql, f.orderID); err != nil {
			t.Fatal(err)
		}
	}

	if status, reason := orderLabelState(t, f.orderID); status != "none" || reason != "" {
		t.Fatalf("ready: %q %q", status, reason)
	}
	set(`UPDATE orders SET shipping_phone = NULL WHERE id = $1`)
	if status, reason := orderLabelState(t, f.orderID); status != "none" || reason != reasonPhoneMissing {
		t.Fatalf("no phone: %q %q", status, reason)
	}
	set(`UPDATE orders SET shipping_line1 = NULL WHERE id = $1`)
	if status, reason := orderLabelState(t, f.orderID); status != "none" || reason != reasonAddressMissing {
		t.Fatalf("no address: %q %q", status, reason)
	}
}

func TestOrders_LabelState_BoxtalFailureRecordedThenRetryClearsIt(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	var creates atomic.Int32
	fail := true
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			if fail {
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"errors":[{"code":"Boom","message":"down"}]}`))
				return
			}
			w.Write([]byte(`{"content":{"id":"BX_RETRY","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_RETRY/shipping-document":
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/retry"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_RETRY/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRKR","packageTrackingUrl":"https://track/r"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"

	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
	if status, reason := orderLabelState(t, f.orderID); status != "none" || reason != reasonBoxtalError {
		t.Fatalf("after failure: %q %q", status, reason)
	}

	fail = false
	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusOK {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body.String())
	}
	if status, reason := orderLabelState(t, f.orderID); status != "created" || reason != "" {
		t.Fatalf("after retry: %q %q", status, reason)
	}
	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusConflict {
		t.Fatalf("third call must not buy again, got %d", rec.Code)
	}
	if creates.Load() != 2 {
		t.Fatalf("expected 2 create calls (1 failed, 1 ok), got %d", creates.Load())
	}
}

func TestOrders_LabelState_PendingKeepsRecordedErrorAndRetryResumesWithoutSecondPurchase(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	if _, err := pool.Exec(context.Background(),
		`UPDATE orders SET shipping_order_id = 'BX_PEND', label_error = 'stale' WHERE id = $1`, f.orderID); err != nil {
		t.Fatal(err)
	}
	var creates atomic.Int32
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
		case r.URL.Path == boxtalPrefix+"/BX_PEND/shipping-document":
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/pend"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_PEND/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRKP","packageTrackingUrl":"https://track/p"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	if status, reason := orderLabelState(t, f.orderID); status != "pending" || reason != "stale" {
		t.Fatalf("pending: %q %q", status, reason)
	}
	if rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label"); rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body.String())
	}
	if creates.Load() != 0 {
		t.Fatal("resume must not create a second Boxtal order")
	}
	if status, _ := orderLabelState(t, f.orderID); status != "created" {
		t.Fatalf("status %q", status)
	}
}

func TestOrders_AutoLabelFailureIsRecordedForTheBackOffice(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, true)
	pi, body := oneOffPaymentEvent(t, "+33612345678")
	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d", rec.Code)
	}
	pool := checkoutDBPool(t)
	var reason *string
	if err := pool.QueryRow(context.Background(),
		`SELECT label_error FROM orders WHERE stripe_payment_intent_id = $1`, pi).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason == nil || *reason != reasonBoxtalError {
		t.Fatalf("label_error = %v", reason)
	}
}
