package routes

import (
	"log"
	"net/http"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

type publicBoxPlanJSON struct {
	ID          int64   `json:"id"`
	Theme       string  `json:"theme"`
	Level       int     `json:"level"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	PriceCents  int     `json:"price_cents"`
}

type publicSubscriptionPlanJSON struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Frequency  string `json:"frequency"`
	PriceCents int    `json:"price_cents"`
}

func ListPublicBoxPlans(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("public box-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT id, theme, level, name, slug, description, price_cents
		FROM box_plans
		WHERE active
		ORDER BY theme, level`)
	if err != nil {
		log.Printf("public box-plans: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}
	defer rows.Close()

	plans := make([]publicBoxPlanJSON, 0)
	for rows.Next() {
		var p publicBoxPlanJSON
		if err := rows.Scan(&p.ID, &p.Theme, &p.Level, &p.Name, &p.Slug, &p.Description, &p.PriceCents); err != nil {
			log.Printf("public box-plans: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
			return
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("public box-plans: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}

	httpjson.OK(w, http.StatusOK, plans)
}

func ListPublicSubscriptionPlans(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("public subscription-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT id, name, kind, frequency, price_cents
		FROM subscription_plans
		WHERE active
		ORDER BY id`)
	if err != nil {
		log.Printf("public subscription-plans: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}
	defer rows.Close()

	plans := make([]publicSubscriptionPlanJSON, 0)
	for rows.Next() {
		var p publicSubscriptionPlanJSON
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.Frequency, &p.PriceCents); err != nil {
			log.Printf("public subscription-plans: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
			return
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("public subscription-plans: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription plans")
		return
	}

	httpjson.OK(w, http.StatusOK, plans)
}
