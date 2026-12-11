package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
)

func TestBoxPlanBodyValidate(t *testing.T) {
	price := 2990
	negative := -1
	cases := []struct {
		name string
		body boxPlanBody
		ok   bool
	}{
		{"valid", boxPlanBody{Theme: "crochet", Level: 2, Name: "Box", PriceCents: &price}, true},
		{"missing theme", boxPlanBody{Level: 1, Name: "Box", PriceCents: &price}, false},
		{"unknown theme", boxPlanBody{Theme: "peinture", Level: 1, Name: "Box", PriceCents: &price}, false},
		{"level zero", boxPlanBody{Theme: "tricot", Level: 0, Name: "Box", PriceCents: &price}, false},
		{"level four", boxPlanBody{Theme: "tricot", Level: 4, Name: "Box", PriceCents: &price}, false},
		{"blank name", boxPlanBody{Theme: "tricot", Level: 1, Name: "  ", PriceCents: &price}, false},
		{"missing price", boxPlanBody{Theme: "tricot", Level: 1, Name: "Box"}, false},
		{"negative price", boxPlanBody{Theme: "tricot", Level: 1, Name: "Box", PriceCents: &negative}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.body.validate() == ""; got != c.ok {
				t.Fatalf("validate ok=%v, want %v", got, c.ok)
			}
		})
	}
}

func TestSubscriptionPlanBodyValidate(t *testing.T) {
	price := 3490
	cases := []struct {
		name string
		body subscriptionPlanBody
		ok   bool
	}{
		{"valid", subscriptionPlanBody{Name: "Abo", Kind: "box_app", Frequency: "monthly", PriceCents: &price}, true},
		{"blank name", subscriptionPlanBody{Name: "", Frequency: "monthly", PriceCents: &price}, false},
		{"bad frequency", subscriptionPlanBody{Name: "Abo", Kind: "box_app", Frequency: "weekly", PriceCents: &price}, false},
		{"missing price", subscriptionPlanBody{Name: "Abo", Kind: "box_app", Frequency: "monthly"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.body.validate() == ""; got != c.ok {
				t.Fatalf("validate ok=%v, want %v", got, c.ok)
			}
		})
	}
}

func testDBPort() string {
	if port := os.Getenv("TEST_DB_PORT"); port != "" {
		return port
	}
	return "5433"
}

func plansTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", testDBPort())
	t.Setenv("DB_NAME", "myhobbees_loc")
	t.Setenv("DB_USERNAME", "myhobbees")
	t.Setenv("DB_PASSWORD", "myhobbees")
	t.Setenv("DB_SSLMODE", "disable")

	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("local dev postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("local dev postgres unreachable: %v", err)
	}
	clean := func() error {
		if _, err := pool.Exec(ctx, `DELETE FROM box_plans`); err != nil {
			return err
		}
		_, err := pool.Exec(ctx, `DELETE FROM subscription_plans`)
		return err
	}
	if err := clean(); err != nil {
		t.Skipf("plans tables unavailable or referenced: %v", err)
	}
	t.Cleanup(func() { _ = clean() })
	return pool
}

func plansServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("JWT_SECRET", adminsTestJWTSecret)
	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Mount("/box-plans", BoxPlans())
	r.Mount("/subscription-plans", SubscriptionPlans())
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

func TestBoxPlansCRUD(t *testing.T) {
	plansTestPool(t)
	newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	if res := doJSON(t, http.MethodGet, srv.URL+"/box-plans", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", res.StatusCode)
	}

	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"level": 1, "name": "Box", "price_cents": 2990})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing theme: expected 400, got %d", res.StatusCode)
	}
	res = doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "crochet", "level": 4, "name": "Box", "price_cents": 2990})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("level 4: expected 400, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "crochet", "level": 2, "name": "Crochet intermediaire", "description": "desc", "price_cents": 2990})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", res.StatusCode)
	}
	var created boxPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.Slug != "crochet-niveau-2" || !created.Active || created.PriceCents != 2990 {
		t.Fatalf("unexpected created plan: %+v", created)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "crochet", "level": 2, "name": "Doublon", "price_cents": 1000})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate theme/level: expected 409, got %d", res.StatusCode)
	}

	url := srv.URL + "/box-plans/" + strconv.FormatInt(created.ID, 10)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "crochet", "level": 2, "name": "Renomme", "price_cents": 3190, "active": false})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", res.StatusCode)
	}
	var updated boxPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated.Name != "Renomme" || updated.PriceCents != 3190 || updated.Active {
		t.Fatalf("unexpected updated plan: %+v", updated)
	}

	res = doJSON(t, http.MethodPut, srv.URL+"/box-plans/9999", token, map[string]any{"theme": "tricot", "level": 1, "name": "X", "price_cents": 1, "active": true})
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("update unknown: expected 404, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodGet, srv.URL+"/box-plans", token, nil)
	var list []boxPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 1 || list[0].Active {
		t.Fatalf("admin list must include inactive plans, got %+v", list)
	}

	doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "crochet", "level": 2, "name": "Renomme", "price_cents": 3190, "active": true})
	res = doJSON(t, http.MethodDelete, url, token, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", res.StatusCode)
	}
	res = doJSON(t, http.MethodGet, srv.URL+"/box-plans", token, nil)
	list = nil
	_ = json.NewDecoder(res.Body).Decode(&list)
	if len(list) != 1 || list[0].Active {
		t.Fatalf("delete must deactivate, got %+v", list)
	}
}

func TestSubscriptionPlansCRUD(t *testing.T) {
	plansTestPool(t)
	newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "weekly", "price_cents": 3490})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad frequency: expected 400, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "Abo", "kind": "bogus", "frequency": "monthly", "price_cents": 3490})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad kind: expected 400, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "App", "kind": "app_only", "frequency": "monthly", "price_cents": 1000})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create app_only: expected 201, got %d", res.StatusCode)
	}
	if got := decodeJSON[subscriptionPlanJSON](t, res); got.Kind != "app_only" {
		t.Fatalf("expected kind app_only, got %+v", got)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 3490})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", res.StatusCode)
	}
	var created subscriptionPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}

	url := srv.URL + "/subscription-plans/" + strconv.FormatInt(created.ID, 10)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 3990, "active": true})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", res.StatusCode)
	}
	var updated subscriptionPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&updated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if updated.PriceCents != 3990 {
		t.Fatalf("price not updated: %+v", updated)
	}

	res = doJSON(t, http.MethodGet, srv.URL+"/subscription-plans", token, nil)
	var list []subscriptionPlanJSON
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 plans, got %d", len(list))
	}
}
