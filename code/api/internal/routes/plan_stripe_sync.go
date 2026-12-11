package routes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
)

// --- Plan kinds ---

type planKind struct {
	table     string
	recurring bool
}

var (
	boxPlanKind          = planKind{table: "box_plans", recurring: false}
	subscriptionPlanKind = planKind{table: "subscription_plans", recurring: true}
)

type planStripeState struct {
	name       string
	priceCents int
	productID  string
	priceID    string
}

// --- Sync ---

// syncPlanToStripe creates the Product when missing and a new Price when the
// plan has none or its amount changed. Prices are immutable, so the previous
// one is returned in archivePriceID for the caller to archive once the row is
// committed.
func syncPlanToStripe(ctx context.Context, client *stripe.Client, kind planKind, prev, next planStripeState) (productID, priceID, archivePriceID string, err error) {
	productID = prev.productID
	priceID = prev.priceID
	newProduct := false

	if productID == "" {
		if productID, err = client.CreateProduct(ctx, next.name); err != nil {
			return "", "", "", err
		}
		newProduct = true
	} else if prev.name != next.name {
		if err = client.UpdateProductName(ctx, productID, next.name); err != nil {
			return "", "", "", err
		}
	}

	if priceID == "" || newProduct || prev.priceCents != next.priceCents {
		created, err := client.CreatePrice(ctx, productID, next.priceCents, kind.recurring)
		if err != nil {
			return "", "", "", err
		}
		if priceID != "" {
			archivePriceID = priceID
		}
		priceID = created
	}
	return productID, priceID, archivePriceID, nil
}

func storePlanStripeIDs(ctx context.Context, tx pgx.Tx, kind planKind, id int64, productID, priceID string) error {
	_, err := tx.Exec(ctx,
		fmt.Sprintf(`UPDATE %s SET stripe_product_id = $2, stripe_price_id = $3 WHERE id = $1`, kind.table),
		id, productID, priceID)
	return err
}

func archiveOldPrice(ctx context.Context, client *stripe.Client, priceID string) {
	if priceID == "" {
		return
	}
	if err := client.ArchivePrice(ctx, priceID); err != nil {
		log.Printf("stripe: archive price %s: %v", priceID, err)
	}
}

func selectPlanStripeState(ctx context.Context, tx pgx.Tx, kind planKind, id int64) (planStripeState, error) {
	var s planStripeState
	err := tx.QueryRow(ctx,
		fmt.Sprintf(`SELECT name, price_cents, stripe_product_id, stripe_price_id FROM %s WHERE id = $1 FOR UPDATE`, kind.table),
		id).Scan(&s.name, &s.priceCents, &s.productID, &s.priceID)
	return s, err
}

func stripeClientForPlans(w http.ResponseWriter) (*stripe.Client, bool) {
	client, err := stripe.FromEnv()
	if err != nil {
		if errors.Is(err, stripe.ErrNotConfigured) {
			httpjson.Error(w, http.StatusConflict, "Stripe non configuré")
			return nil, false
		}
		httpjson.Error(w, http.StatusBadGateway, err.Error())
		return nil, false
	}
	return client, true
}

func stripeSyncError(w http.ResponseWriter, err error) {
	log.Printf("stripe: plan sync: %v", err)
	httpjson.Error(w, http.StatusBadGateway, "Échec de la synchronisation Stripe : "+err.Error())
}

// --- Backfill ---

type planSyncFailure struct {
	Table string `json:"table"`
	ID    int64  `json:"id"`
	Error string `json:"error"`
}

type planSyncReport struct {
	Synced int               `json:"synced"`
	Failed []planSyncFailure `json:"failed"`
}

// SyncPlansToStripe is the one-off super-admin backfill: it pushes every plan
// whose Stripe product or price id is still empty. Rows already synced are
// left untouched, and a failing row does not block the others.
func SyncPlansToStripe(w http.ResponseWriter, req *http.Request) {
	client, ok := stripeClientForPlans(w)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("stripe-sync: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not sync plans")
		return
	}

	report := planSyncReport{Failed: []planSyncFailure{}}
	for _, kind := range []planKind{boxPlanKind, subscriptionPlanKind} {
		ids, err := unsyncedPlanIDs(req.Context(), pool, kind)
		if err != nil {
			log.Printf("stripe-sync: list %s: %v", kind.table, err)
			httpjson.Error(w, http.StatusBadGateway, "Could not sync plans")
			return
		}
		for _, id := range ids {
			if err := syncExistingPlan(req.Context(), pool, client, kind, id); err != nil {
				log.Printf("stripe-sync: %s %d: %v", kind.table, id, err)
				report.Failed = append(report.Failed, planSyncFailure{Table: kind.table, ID: id, Error: err.Error()})
				continue
			}
			report.Synced++
		}
	}

	httpjson.OK(w, http.StatusOK, report)
}

func unsyncedPlanIDs(ctx context.Context, pool *pgxpool.Pool, kind planKind) ([]int64, error) {
	rows, err := pool.Query(ctx,
		fmt.Sprintf(`SELECT id FROM %s WHERE stripe_product_id = '' OR stripe_price_id = '' ORDER BY id`, kind.table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func syncExistingPlan(ctx context.Context, pool *pgxpool.Pool, client *stripe.Client, kind planKind, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	state, err := selectPlanStripeState(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	productID, priceID, archive, err := syncPlanToStripe(ctx, client, kind, state, state)
	if err != nil {
		return err
	}
	if err := storePlanStripeIDs(ctx, tx, kind, id, productID, priceID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	archiveOldPrice(ctx, client, archive)
	return nil
}
