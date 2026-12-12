package routes

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

const maxPriceCents = 100000000

var boxPlanThemes = map[string]bool{
	"crochet":  true,
	"tricot":   true,
	"broderie": true,
	"macrame":  true,
	"couture":  true,
	"peinture": true,
}

type boxPlanBody struct {
	Theme       string  `json:"theme"`
	Level       int     `json:"level"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PriceCents  *int    `json:"price_cents"`
	Active      *bool   `json:"active"`
}

func (b boxPlanBody) validate() string {
	if !boxPlanThemes[b.Theme] {
		return "Invalid theme"
	}
	if b.Level < 1 || b.Level > 3 {
		return "Level must be between 1 and 3"
	}
	if strings.TrimSpace(b.Name) == "" {
		return "Name is required"
	}
	if b.PriceCents == nil || *b.PriceCents < 0 || *b.PriceCents > maxPriceCents {
		return "price_cents must be a non-negative integer"
	}
	return ""
}

func (b boxPlanBody) slug() string {
	return fmt.Sprintf("%s-niveau-%d", b.Theme, b.Level)
}

type boxPlanJSON struct {
	ID          int64   `json:"id"`
	Theme       string  `json:"theme"`
	Level       int     `json:"level"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	PriceCents  int     `json:"price_cents"`
	Active      bool    `json:"active"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

const boxPlanColumns = `id, theme, level, name, slug, description, price_cents, active, created_at, updated_at`

func scanBoxPlan(row pgx.Row) (boxPlanJSON, error) {
	var p boxPlanJSON
	var createdAt, updatedAt time.Time
	err := row.Scan(&p.ID, &p.Theme, &p.Level, &p.Name, &p.Slug, &p.Description, &p.PriceCents, &p.Active, &createdAt, &updatedAt)
	p.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	p.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return p, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func BoxPlans() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listBoxPlans)
	r.Post("/", createBoxPlan)
	r.Put("/{id}", updateBoxPlan)
	r.Delete("/{id}", deleteBoxPlan)
	r.Get("/{id}/tutorials", ListBoxPlanTutorials)
	r.Put("/{id}/tutorials/order", ReorderBoxPlanTutorials)
	r.Get("/{id}/ratings", listBoxRatings)
	return r
}

func listBoxPlans(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("box-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}

	rows, err := pool.Query(req.Context(), `SELECT `+boxPlanColumns+` FROM box_plans ORDER BY theme, level`)
	if err != nil {
		log.Printf("box-plans: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}
	defer rows.Close()

	plans := make([]boxPlanJSON, 0)
	for rows.Next() {
		p, err := scanBoxPlan(rows)
		if err != nil {
			log.Printf("box-plans: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
			return
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("box-plans: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load box plans")
		return
	}

	httpjson.OK(w, http.StatusOK, plans)
}

func createBoxPlan(w http.ResponseWriter, req *http.Request) {
	var body boxPlanBody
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
		log.Printf("box-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create box plan")
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		log.Printf("box-plans: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create box plan")
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	name := strings.TrimSpace(body.Name)
	plan, err := scanBoxPlan(tx.QueryRow(req.Context(), `
		INSERT INTO box_plans (theme, level, name, slug, description, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ($1, $2, $3, $4, $5, $6, '', '', $7)
		RETURNING `+boxPlanColumns,
		body.Theme, body.Level, name, body.slug(), body.Description, *body.PriceCents, active))
	if isUniqueViolation(err) {
		httpjson.Error(w, http.StatusConflict, "A box plan already exists for this theme and level")
		return
	}
	if err != nil {
		log.Printf("box-plans: insert: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create box plan")
		return
	}

	productID, priceID, _, err := syncPlanToStripe(req.Context(), client, boxPlanKind, planStripeState{}, planStripeState{name: name, priceCents: *body.PriceCents})
	if err != nil {
		stripeSyncError(w, err)
		return
	}
	if err := storePlanStripeIDs(req.Context(), tx, boxPlanKind, plan.ID, productID, priceID); err != nil {
		log.Printf("box-plans: store stripe ids: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create box plan")
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		log.Printf("box-plans: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create box plan")
		return
	}

	httpjson.OK(w, http.StatusCreated, plan)
}

func updateBoxPlan(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid box plan id")
		return
	}
	var body boxPlanBody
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
		log.Printf("box-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		log.Printf("box-plans: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	prev, err := selectPlanStripeState(req.Context(), tx, boxPlanKind, id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}
	if err != nil {
		log.Printf("box-plans: select: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}

	name := strings.TrimSpace(body.Name)
	plan, err := scanBoxPlan(tx.QueryRow(req.Context(), `
		UPDATE box_plans
		SET theme = $2, level = $3, name = $4, slug = $5, description = $6, price_cents = $7, active = $8, updated_at = NOW()
		WHERE id = $1
		RETURNING `+boxPlanColumns,
		id, body.Theme, body.Level, name, body.slug(), body.Description, *body.PriceCents, *body.Active))
	if isUniqueViolation(err) {
		httpjson.Error(w, http.StatusConflict, "A box plan already exists for this theme and level")
		return
	}
	if err != nil {
		log.Printf("box-plans: update: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}

	productID, priceID, archive, err := syncPlanToStripe(req.Context(), client, boxPlanKind, prev, planStripeState{name: name, priceCents: *body.PriceCents})
	if err != nil {
		stripeSyncError(w, err)
		return
	}
	if err := storePlanStripeIDs(req.Context(), tx, boxPlanKind, id, productID, priceID); err != nil {
		log.Printf("box-plans: store stripe ids: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		log.Printf("box-plans: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update box plan")
		return
	}
	archiveOldPrice(req.Context(), client, archive)

	httpjson.OK(w, http.StatusOK, plan)
}

func deleteBoxPlan(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid box plan id")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("box-plans: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not deactivate box plan")
		return
	}

	tag, err := pool.Exec(req.Context(), `UPDATE box_plans SET active = FALSE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		log.Printf("box-plans: deactivate: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not deactivate box plan")
		return
	}
	if tag.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
