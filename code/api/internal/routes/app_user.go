package routes

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/subscription"
)

// App is only ever mounted inside app.go's protected /v1/app group, which
// already applies auth.AppMiddleware; it must not re-apply it here (see
// routes.Example()'s own doc comment for the double-auth-check finding this
// mirrors).
func App() chi.Router {
	r := chi.NewRouter()

	r.Get("/me", func(w http.ResponseWriter, req *http.Request) {
		principal, ok := auth.AppPrincipalFrom(req.Context())
		if !ok {
			httpjson.Error(w, http.StatusUnauthorized, "No principal")
			return
		}
		appUserID, err := strconv.ParseInt(principal.UserID, 10, 64)
		if err != nil {
			httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
			return
		}
		pool, err := db.Pool(req.Context())
		if err != nil {
			httpjson.Error(w, http.StatusInternalServerError, "Database unavailable")
			return
		}
		access, err := entitlements.CatalogueAccess(req.Context(), pool, appUserID)
		if errors.Is(err, entitlements.ErrAppUserNotFound) {
			httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
			return
		}
		if err != nil {
			httpjson.Error(w, http.StatusInternalServerError, "Could not compute catalogue access")
			return
		}
		httpjson.OK(w, http.StatusOK, map[string]any{
			"userId":          principal.UserID,
			"email":           principal.Email,
			"catalogueAccess": access,
		})
	})

	r.Mount("/forum", Forum())
	r.Post("/tutorials/{id}/steps/{stepId}/complete", CompleteTutorialStep)
	r.Get("/me/progress", GetMyProgress)
	r.Put("/box-plans/{id}/rating", PutMyBoxRating)
	r.Post("/me/password", ChangeMyPassword)
	r.Get("/me/profile", GetMyProfile)
	r.Patch("/me", UpdateMyProfile)
	r.Post("/me/avatar", PresignMyAvatar)
	r.Put("/me/avatar/complete", CompleteMyAvatar)

	r.Post("/billing-portal", AppCustomerPortalSession)

	r.Get("/catalogue", GetCatalogue)
	r.Get("/tutorials/{id}", GetTutorial)
	r.Get("/tutorials/{id}/download", GetTutorialDownload)
	r.Get("/notifications", listMyNotifications)
	r.Post("/notifications/read", markMyNotificationsRead)
	r.Get("/me/notification-preferences", getMyNotificationPreferences)
	r.Put("/me/notification-preferences", putMyNotificationPreferences)
	registerPushRoutes(r)
	r.Get("/me/subscription", getMySubscription)
	r.Get("/me/shipments", getMyShipments)
	r.Put("/me/subscription/next-box", putMyNextBox)

	return r
}

type mySubscriptionJSON struct {
	Theme             *string `json:"theme"`
	CurrentLevel      int     `json:"current_level"`
	NextShipmentDate  string  `json:"next_shipment_date"`
	NextLevelOverride *int    `json:"next_level_override"`
	ChangeDeadline    string  `json:"change_deadline"`
}

type mySubscription struct {
	id               int64
	theme            *string
	currentLevel     int
	currentPeriodEnd time.Time
	override         *int
}

func (s mySubscription) json() mySubscriptionJSON {
	return mySubscriptionJSON{
		Theme:             s.theme,
		CurrentLevel:      s.currentLevel,
		NextShipmentDate:  s.currentPeriodEnd.UTC().Format(time.RFC3339),
		NextLevelOverride: s.override,
		ChangeDeadline:    subscription.ChangeDeadline(s.currentPeriodEnd).UTC().Format(time.RFC3339),
	}
}

func loadMySubscription(req *http.Request, userID string) (mySubscription, error) {
	var s mySubscription
	id, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		return s, pgx.ErrNoRows
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		return s, err
	}
	err = pool.QueryRow(req.Context(), `
		SELECT s.id, s.theme, s.current_level, s.current_period_end, s.next_level_override
		FROM subscriptions s
		JOIN app_users u ON u.customer_id = s.customer_id
		WHERE u.id = $1 AND s.status IN ('active', 'trialing')
		ORDER BY s.current_period_end DESC
		LIMIT 1`, id).Scan(&s.id, &s.theme, &s.currentLevel, &s.currentPeriodEnd, &s.override)
	return s, err
}

func getMySubscription(w http.ResponseWriter, req *http.Request) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return
	}
	s, err := loadMySubscription(req, principal.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "No active subscription")
		return
	}
	if err != nil {
		log.Printf("app: load subscription: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription")
		return
	}
	httpjson.OK(w, http.StatusOK, s.json())
}

func putMyNextBox(w http.ResponseWriter, req *http.Request) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return
	}
	var body struct {
		Level *int `json:"level"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	s, err := loadMySubscription(req, principal.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "No active subscription")
		return
	}
	if err != nil {
		log.Printf("app: load subscription: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscription")
		return
	}
	switch verr := subscription.ValidateChange(s.theme, body.Level, s.currentPeriodEnd, time.Now()); {
	case errors.Is(verr, subscription.ErrNoTheme):
		httpjson.Error(w, http.StatusConflict, "Difficulty cannot be chosen without a theme")
		return
	case errors.Is(verr, subscription.ErrInvalidLevel):
		httpjson.Error(w, http.StatusBadRequest, "Level must be between 1 and 3")
		return
	case errors.Is(verr, subscription.ErrDeadlinePassed):
		httpjson.Error(w, http.StatusConflict, "Change deadline passed")
		return
	}
	pool, err := db.Pool(req.Context())
	if err == nil {
		_, err = pool.Exec(req.Context(),
			`UPDATE subscriptions SET next_level_override = $1, updated_at = NOW() WHERE id = $2`,
			body.Level, s.id)
	}
	if err != nil {
		log.Printf("app: update next level: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update subscription")
		return
	}
	s.override = body.Level
	httpjson.OK(w, http.StatusOK, s.json())
}
