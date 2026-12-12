package routes

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

var subscriptionFrequencies = map[string]bool{
	"monthly": true,
}

var subscriptionKinds = map[string]bool{
	"box":      true,
	"box_app":  true,
	"app_only": true,
}

type subscriptionPlanBody struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Frequency  string `json:"frequency"`
	PriceCents *int   `json:"price_cents"`
	Active     *bool  `json:"active"`
}

func (b subscriptionPlanBody) validate() string {
	if strings.TrimSpace(b.Name) == "" {
		return "Name is required"
	}
	if !subscriptionKinds[b.Kind] {
		return "Invalid kind"
	}
	if !subscriptionFrequencies[b.Frequency] {
		return "Invalid frequency"
	}
	if b.PriceCents == nil || *b.PriceCents < 0 || *b.PriceCents > maxPriceCents {
		return "price_cents must be a non-negative integer"
	}
	return ""
}

type subscriptionPlanJSON struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Frequency  string `json:"frequency"`
	PriceCents int    `json:"price_cents"`
	Active     bool   `json:"active"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

const subscriptionPlanColumns = `id, name, kind, frequency, price_cents, active, created_at, updated_at`

func scanSubscriptionPlan(row pgx.Row) (subscriptionPlanJSON, error) {
	var p subscriptionPlanJSON
	var createdAt, updatedAt time.Time
	err := row.Scan(&p.ID, &p.Name, &p.Kind, &p.Frequency, &p.PriceCents, &p.Active, &createdAt, &updatedAt)
	p.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	p.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return p, err
}

func SubscriptionPlans() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listSubscriptionPlans)
	r.Post("/", createSubscriptionPlan)
	r.Put("/{id}", updateSubscriptionPlan)
	return r
}

func listSubscriptionPlans(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}

	rows, err := pool.Query(req.Context(), `SELECT `+subscriptionPlanColumns+` FROM subscription_plans ORDER BY id`)
	if err != nil {
		log.Printf("subscription-plans: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}
	defer rows.Close()

	plans := make([]subscriptionPlanJSON, 0)
	for rows.Next() {
		p, err := scanSubscriptionPlan(rows)
		if err != nil {
			log.Printf("subscription-plans: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
			return
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("subscription-plans: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}

	httpjson.OK(w, http.StatusOK, plans)
}

func createSubscriptionPlan(w http.ResponseWriter, req *http.Request) {
	var body subscriptionPlanBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	active := true
	if body.Active != nil {
		active = *body.Active
	}

	client, ok := stripeClientForPlans(w)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		log.Printf("subscription-plans: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	name := strings.TrimSpace(body.Name)
	plan, err := scanSubscriptionPlan(tx.QueryRow(req.Context(), `
		INSERT INTO subscription_plans (name, kind, frequency, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ($1, $2, $3, $4, '', '', $5)
		RETURNING `+subscriptionPlanColumns,
		name, body.Kind, body.Frequency, *body.PriceCents, active))
	if err != nil {
		log.Printf("subscription-plans: insert: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}

	productID, priceID, _, err := syncPlanToStripe(req.Context(), client, subscriptionPlanKind, planStripeState{}, planStripeState{name: name, priceCents: *body.PriceCents})
	if err != nil {
		stripeSyncError(w, err)
		return
	}
	if err := storePlanStripeIDs(req.Context(), tx, subscriptionPlanKind, plan.ID, productID, priceID); err != nil {
		log.Printf("subscription-plans: store stripe ids: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		log.Printf("subscription-plans: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}

	httpjson.OK(w, http.StatusCreated, plan)
}

func updateSubscriptionPlan(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid subscription plan id")
		return
	}
	var body subscriptionPlanBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	if body.Active == nil {
		httpjson.Error(w, http.StatusBadRequest, "active is required")
		return
	}

	client, ok := stripeClientForPlans(w)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		log.Printf("subscription-plans: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	prev, err := selectPlanStripeState(req.Context(), tx, subscriptionPlanKind, id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Subscription plan not found")
		return
	}
	if err != nil {
		log.Printf("subscription-plans: select: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}

	name := strings.TrimSpace(body.Name)
	plan, err := scanSubscriptionPlan(tx.QueryRow(req.Context(), `
		UPDATE subscription_plans
		SET name = $2, kind = $3, frequency = $4, price_cents = $5, active = $6, updated_at = NOW()
		WHERE id = $1
		RETURNING `+subscriptionPlanColumns,
		id, name, body.Kind, body.Frequency, *body.PriceCents, *body.Active))
	if err != nil {
		log.Printf("subscription-plans: update: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}

	productID, priceID, archive, err := syncPlanToStripe(req.Context(), client, subscriptionPlanKind, prev, planStripeState{name: name, priceCents: *body.PriceCents})
	if err != nil {
		stripeSyncError(w, err)
		return
	}
	if err := storePlanStripeIDs(req.Context(), tx, subscriptionPlanKind, id, productID, priceID); err != nil {
		log.Printf("subscription-plans: store stripe ids: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		log.Printf("subscription-plans: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}
	archiveOldPrice(req.Context(), client, archive)

	httpjson.OK(w, http.StatusOK, plan)
}
