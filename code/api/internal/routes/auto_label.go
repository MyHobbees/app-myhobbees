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

const autoLabelTimeout = 15 * time.Second

func autoLabelEnabled() bool {
	return os.Getenv("BOXTAL_AUTO_LABEL") == "true"
}

func autoPurchaseLabelsAfterWebhookCommit(ctx context.Context, pool *pgxpool.Pool, eventType string, raw json.RawMessage) {
	if !autoLabelEnabled() {
		return
	}
	detached := context.WithoutCancel(ctx)
	lookupCtx, cancel := context.WithTimeout(detached, autoLabelTimeout)
	ids := webhookOrderIDs(lookupCtx, pool, eventType, raw)
	cancel()
	for _, id := range ids {
		autoPurchaseLabel(detached, id)
	}
}

func autoPurchaseLabel(parent context.Context, orderID int64) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("auto label: order %d: panic: %v", orderID, r)
		}
	}()
	ctx, cancel := context.WithTimeout(parent, autoLabelTimeout)
	defer cancel()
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
