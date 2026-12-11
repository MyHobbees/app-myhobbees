package routes

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
)

var checkoutThemes = map[string]bool{
	"crochet":  true,
	"tricot":   true,
	"broderie": true,
	"macrame":  true,
}

// EasyPost needs a shipping address, so Checkout must collect one.
var checkoutShippingCountries = []string{"FR", "BE", "LU", "CH"}

type checkoutBody struct {
	Type      string  `json:"type"`
	BoxPlanID *int64  `json:"box_plan_id,omitempty"`
	Theme     *string `json:"theme,omitempty"`
}

func (b checkoutBody) valid() bool {
	switch b.Type {
	case "one_off":
		return b.BoxPlanID != nil
	case "subscription":
		if b.Theme == nil {
			return true
		}
		return checkoutThemes[*b.Theme]
	default:
		return false
	}
}

// CreateCheckoutSession is mounted directly inside app.go's public section:
// a visitor who isn't logged in must be able to buy a box or subscribe.
func CreateCheckoutSession(w http.ResponseWriter, req *http.Request) {
	var body checkoutBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || !body.valid() {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}

	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("checkout: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create checkout session")
		return
	}

	baseURL := strings.TrimRight(os.Getenv("WWW_SHOP_BASE_URL"), "/")
	form := url.Values{}
	form.Set("line_items[0][quantity]", "1")
	form.Set("success_url", baseURL+"/commande-succes?session_id={CHECKOUT_SESSION_ID}")
	form.Set("cancel_url", baseURL+"/commande-annulee")
	form.Set("automatic_tax[enabled]", "true")
	for i, country := range checkoutShippingCountries {
		form.Set("shipping_address_collection[allowed_countries]["+strconv.Itoa(i)+"]", country)
	}

	switch body.Type {
	case "one_off":
		var priceID string
		err := pool.QueryRow(req.Context(),
			`SELECT stripe_price_id FROM box_plans WHERE id = $1 AND active = true`,
			*body.BoxPlanID,
		).Scan(&priceID)
		if err != nil {
			httpjson.Error(w, http.StatusNotFound, "Formule introuvable")
			return
		}

		form.Set("mode", "payment")
		form.Set("line_items[0][price]", priceID)
		form.Set("customer_creation", "always")
		form.Set("metadata[box_plan_id]", strconv.FormatInt(*body.BoxPlanID, 10))

	case "subscription":
		var priceID string
		err := pool.QueryRow(req.Context(),
			`SELECT stripe_price_id FROM subscription_plans WHERE active = true LIMIT 1`,
		).Scan(&priceID)
		if err != nil {
			httpjson.Error(w, http.StatusNotFound, "Abonnement indisponible")
			return
		}

		form.Set("mode", "subscription")
		form.Set("line_items[0][price]", priceID)
		if body.Theme != nil {
			form.Set("metadata[theme]", *body.Theme)
		}
	}

	session, err := client.CreateCheckoutSession(req.Context(), form)
	if err != nil {
		log.Printf("checkout: create session: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create checkout session")
		return
	}

	httpjson.OK(w, http.StatusOK, map[string]string{"url": session.URL})
}

func stripeClientOrError(w http.ResponseWriter) (*stripe.Client, bool) {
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
