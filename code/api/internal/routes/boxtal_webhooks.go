package routes

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/boxtal"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

const (
	boxtalSignatureHeader   = "x-bxt-signature"
	boxtalWebhookBodyLimit  = 1 << 20
	boxtalEventDocument     = "DOCUMENT_CREATED"
	boxtalEventTracking     = "TRACKING_CHANGED"
	boxtalWebhookNotEnabled = "Not found"
)

var boxtalShippedStatuses = map[string]bool{
	"SHIPPED":                       true,
	"IN_TRANSIT":                    true,
	"OUT_FOR_DELIVERY":              true,
	"FAILED_ATTEMPT":                true,
	"REACHED_DELIVERY_PICKUP_POINT": true,
	"DELIVERED":                     true,
}

type boxtalWebhookEvent struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	ShippingOrderID string `json:"shippingOrderId"`
	Payload         struct {
		Documents []boxtal.Document `json:"documents"`
		Trackings []boxtal.Tracking `json:"trackings"`
	} `json:"payload"`
}

func validBoxtalSignature(body []byte, header, secret string) bool {
	header = strings.TrimSpace(header)
	header = strings.TrimPrefix(strings.TrimPrefix(header, "sha256="), "SHA256=")
	if header == "" || secret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)
	if provided, err := hex.DecodeString(header); err == nil && hmac.Equal(provided, expected) {
		return true
	}
	provided, err := base64.StdEncoding.DecodeString(header)
	return err == nil && hmac.Equal(provided, expected)
}

func BoxtalWebhook(w http.ResponseWriter, req *http.Request) {
	secret := os.Getenv("BOXTAL_WEBHOOK_SECRET")
	if secret == "" {
		httpjson.Error(w, http.StatusNotFound, boxtalWebhookNotEnabled)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, boxtalWebhookBodyLimit))
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if !validBoxtalSignature(body, req.Header.Get(boxtalSignatureHeader), secret) {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid signature")
		return
	}
	var event boxtalWebhookEvent
	if err := json.Unmarshal(body, &event); err != nil || event.ShippingOrderID == "" {
		httpjson.Error(w, http.StatusBadRequest, "Invalid payload")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("boxtal webhook: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}
	if err := applyBoxtalEvent(req.Context(), pool, event); err != nil {
		log.Printf("boxtal webhook: event %s (%s): %v", event.ID, event.Type, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

func applyBoxtalEvent(ctx context.Context, pool *pgxpool.Pool, event boxtalWebhookEvent) error {
	var orderID int64
	err := pool.QueryRow(ctx, `SELECT id FROM orders WHERE shipping_order_id = $1`, event.ShippingOrderID).Scan(&orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("boxtal webhook: no order for shipping order %s, ignored", event.ShippingOrderID)
		return nil
	}
	if err != nil {
		return err
	}
	switch event.Type {
	case boxtalEventDocument:
		return applyBoxtalDocument(ctx, pool, orderID, event.Payload.Documents)
	case boxtalEventTracking:
		return applyBoxtalTracking(ctx, pool, orderID, event.Payload.Trackings)
	}
	return nil
}

func applyBoxtalDocument(ctx context.Context, pool *pgxpool.Pool, orderID int64, docs []boxtal.Document) error {
	label := boxtal.LabelURL(docs)
	if label == "" {
		return nil
	}
	_, err := pool.Exec(ctx, `UPDATE orders SET label_url = $1, label_error = NULL WHERE id = $2`, label, orderID)
	return err
}

func applyBoxtalTracking(ctx context.Context, pool *pgxpool.Pool, orderID int64, entries []boxtal.Tracking) error {
	if t, ok := boxtal.FirstTracking(entries); ok {
		if _, err := pool.Exec(ctx, `
			UPDATE orders SET tracking_code = $1, tracking_url = COALESCE($2, tracking_url) WHERE id = $3
		`, t.TrackingNumber, nullIfEmpty(t.PackageTrackingURL), orderID); err != nil {
			return err
		}
	}
	if !anyShippedStatus(entries) {
		return nil
	}
	newly, err := markShipped(ctx, pool, orderID)
	if err != nil {
		return err
	}
	afterOrderShipped(ctx, pool, orderID, newly)
	return nil
}

func anyShippedStatus(entries []boxtal.Tracking) bool {
	for _, t := range entries {
		if boxtalShippedStatuses[strings.ToUpper(t.Status)] {
			return true
		}
	}
	return false
}
