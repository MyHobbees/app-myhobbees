package routes

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

const checkoutEnabledKey = "checkout_enabled"

type checkoutSettingJSON struct {
	CheckoutEnabled bool `json:"checkout_enabled"`
}

func readCheckoutEnabled(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var value string
	err := pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, checkoutEnabledKey).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return value == "true", nil
}

func GetPublicSettings(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("public settings: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load settings")
		return
	}

	enabled, err := readCheckoutEnabled(req.Context(), pool)
	if err != nil {
		log.Printf("public settings: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load settings")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	httpjson.OK(w, http.StatusOK, checkoutSettingJSON{CheckoutEnabled: enabled})
}

var UpdateCheckoutSetting http.Handler = requireLiveSuperAdmin(http.HandlerFunc(updateCheckoutSetting))

func updateCheckoutSetting(w http.ResponseWriter, req *http.Request) {
	var body struct {
		CheckoutEnabled *bool `json:"checkout_enabled"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.CheckoutEnabled == nil {
		httpjson.Error(w, http.StatusBadRequest, "checkout_enabled (boolean) is required")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("update checkout setting: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update settings")
		return
	}

	value := "false"
	if *body.CheckoutEnabled {
		value = "true"
	}
	if _, err := pool.Exec(req.Context(), `
		INSERT INTO app_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
		checkoutEnabledKey, value); err != nil {
		log.Printf("update checkout setting: exec: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update settings")
		return
	}

	httpjson.OK(w, http.StatusOK, checkoutSettingJSON{CheckoutEnabled: *body.CheckoutEnabled})
}
