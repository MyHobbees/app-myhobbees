package routes

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const autoLabelBudget = 18 * time.Second

func autoLabelEnabled() bool {
	return os.Getenv("BOXTAL_AUTO_LABEL") == "true"
}

func skipsAutoLabel(eventType string, raw json.RawMessage) bool {
	if eventType != "invoice.paid" {
		return false
	}
	var invoice invoicePayload
	return json.Unmarshal(raw, &invoice) == nil && invoice.BillingReason == "subscription_create"
}

func autoPurchaseLabelsAfterWebhookCommit(ctx context.Context, pool *pgxpool.Pool, eventType string, raw json.RawMessage) {
	if !autoLabelEnabled() || skipsAutoLabel(eventType, raw) {
		return
	}
	budgetCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), autoLabelBudget)
	defer cancel()
	for _, id := range webhookOrderIDs(budgetCtx, pool, eventType, raw) {
		autoPurchaseLabel(budgetCtx, id)
	}
}

func autoPurchaseLabel(ctx context.Context, orderID int64) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("auto label: order %d: panic: %v", orderID, r)
		}
	}()
	_, err := purchaseOrderLabel(ctx, orderID)
	if err == nil {
		log.Printf("auto label: order %d: label purchased", orderID)
		return
	}
	var le *labelError
	if errors.As(err, &le) {
		log.Printf("auto label: order %d skipped or failed (%d): %v", orderID, le.Status, le)
		return
	}
	log.Printf("auto label: order %d failed: %v", orderID, err)
}
