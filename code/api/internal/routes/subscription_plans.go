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

type subscriptionPlanBody struct {
	Name       string `json:"name"`
	Frequency  string `json:"frequency"`
	PriceCents *int   `json:"price_cents"`
	Active     *bool  `json:"active"`
}

func (b subscriptionPlanBody) validate() string {
	if strings.TrimSpace(b.Name) == "" {
		return "Name is required"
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
	Frequency  string `json:"frequency"`
	PriceCents int    `json:"price_cents"`
	Active     bool   `json:"active"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

const subscriptionPlanColumns = `id, name, frequency, price_cents, active, created_at, updated_at`

func scanSubscriptionPlan(row pgx.Row) (subscriptionPlanJSON, error) {
	var p subscriptionPlanJSON
	var createdAt, updatedAt time.Time
	err := row.Scan(&p.ID, &p.Name, &p.Frequency, &p.PriceCents, &p.Active, &createdAt, &updatedAt)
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

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create subscription plan")
		return
	}

	plan, err := scanSubscriptionPlan(pool.QueryRow(req.Context(), `
		INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ($1, $2, $3, '', '', $4)
		RETURNING `+subscriptionPlanColumns,
		strings.TrimSpace(body.Name), body.Frequency, *body.PriceCents, active))
	if err != nil {
		log.Printf("subscription-plans: insert: %v", err)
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

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}

	plan, err := scanSubscriptionPlan(pool.QueryRow(req.Context(), `
		UPDATE subscription_plans
		SET name = $2, frequency = $3, price_cents = $4, active = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING `+subscriptionPlanColumns,
		id, strings.TrimSpace(body.Name), body.Frequency, *body.PriceCents, *body.Active))
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Subscription plan not found")
		return
	}
	if err != nil {
		log.Printf("subscription-plans: update: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription plan")
		return
	}

	httpjson.OK(w, http.StatusOK, plan)
}
