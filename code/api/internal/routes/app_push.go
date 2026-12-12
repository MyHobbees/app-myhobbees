package routes

import (
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/webpush"
)

func registerPushRoutes(r chi.Router) {
	r.Get("/push-config", getPushConfig)
	r.Post("/push-subscriptions", postPushSubscription)
	r.Delete("/push-subscriptions", deletePushSubscription)
}

type pushSubscriptionBody struct {
	Endpoint string `json:"endpoint"`
	Platform string `json:"platform"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func getPushConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := webpush.ConfigFromEnv()
	if !cfg.Enabled() {
		httpjson.OK(w, http.StatusOK, map[string]any{"enabled": false, "publicKey": nil})
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"enabled": true, "publicKey": cfg.PublicKey})
}

func postPushSubscription(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	var body pushSubscriptionBody
	if !decodeForumBody(w, req, &body) {
		return
	}
	if body.Platform != "" && body.Platform != "web" {
		httpjson.Error(w, http.StatusBadRequest, "Plateforme non prise en charge")
		return
	}
	endpoint := strings.TrimSpace(body.Endpoint)
	if err := webpush.Validate(endpoint, body.Keys.P256dh, body.Keys.Auth); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Abonnement push invalide")
		return
	}
	if !webpush.ConfigFromEnv().Enabled() {
		httpjson.Error(w, http.StatusServiceUnavailable, "Notifications push indisponibles")
		return
	}
	if err := webpush.Save(req.Context(), pool, userID, endpoint, body.Keys.P256dh, body.Keys.Auth); err != nil {
		log.Printf("push: save subscription: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Erreur serveur")
		return
	}
	httpjson.OK(w, http.StatusCreated, map[string]bool{"subscribed": true})
}

func deletePushSubscription(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	var body pushSubscriptionBody
	if !decodeForumBody(w, req, &body) {
		return
	}
	endpoint := strings.TrimSpace(body.Endpoint)
	if endpoint == "" {
		httpjson.Error(w, http.StatusBadRequest, "endpoint requis")
		return
	}
	if err := webpush.Delete(req.Context(), pool, userID, endpoint); err != nil {
		log.Printf("push: delete subscription: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Erreur serveur")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
