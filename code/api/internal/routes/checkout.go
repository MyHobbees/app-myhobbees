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

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
)

const (
	maxCartLines    = 10
	maxLineQuantity = 10
)

// Boxtal needs a shipping address, so Checkout must collect one.
var checkoutShippingCountries = []string{"FR", "BE", "LU", "CH"}

const (
	checkoutSubmitMessage   = "Paiement 100 % sécurisé par Stripe. Vous recevrez votre confirmation par e-mail."
	checkoutShippingMessage = "Nous livrons en France, en Belgique, au Luxembourg et en Suisse."
)

const (
	brandGreen = "#4e6e58"
	brandCream = "#fff7e5"
)

func applyCheckoutBranding(form url.Values, baseURL string) {
	form.Set("locale", "fr")
	form.Set("custom_text[submit][message]", checkoutSubmitMessage)
	form.Set("branding_settings[display_name]", "MyHobbees")
	form.Set("branding_settings[button_color]", brandGreen)
	form.Set("branding_settings[background_color]", brandCream)
	form.Set("branding_settings[border_style]", "rounded")
	form.Set("branding_settings[font_family]", "nunito")
	if strings.HasPrefix(baseURL, "https://") {
		form.Set("branding_settings[logo][type]", "url")
		form.Set("branding_settings[logo][url]", baseURL+"/logo-checkout.png")
		form.Set("branding_settings[icon][type]", "url")
		form.Set("branding_settings[icon][url]", baseURL+"/logo-checkout.png")
	}
}

type cartItemBody struct {
	BoxPlanID int64 `json:"box_plan_id"`
	Quantity  int   `json:"quantity"`
}

type checkoutBody struct {
	Type               string         `json:"type"`
	BoxPlanID          *int64         `json:"box_plan_id,omitempty"`
	Items              []cartItemBody `json:"items,omitempty"`
	SubscriptionPlanID *int64         `json:"subscription_plan_id,omitempty"`
}

func (b checkoutBody) cartItems() []cartItemBody {
	if b.Type == "one_off" && b.BoxPlanID != nil {
		return []cartItemBody{{BoxPlanID: *b.BoxPlanID, Quantity: 1}}
	}
	if b.Type != "cart" {
		return nil
	}
	return b.Items
}

func (b checkoutBody) valid() bool {
	switch b.Type {
	case "one_off":
		return b.BoxPlanID != nil
	case "cart":
		if len(b.Items) == 0 && b.SubscriptionPlanID == nil {
			return false
		}
		if len(b.Items) > maxCartLines {
			return false
		}
		seen := map[int64]bool{}
		for _, item := range b.Items {
			if item.Quantity < 1 || item.Quantity > maxLineQuantity || seen[item.BoxPlanID] {
				return false
			}
			seen[item.BoxPlanID] = true
		}
		return true
	case "subscription":
		return b.SubscriptionPlanID != nil
	default:
		return false
	}
}

func (b checkoutBody) subscriptionID() *int64 {
	if b.Type == "cart" || b.Type == "subscription" {
		return b.SubscriptionPlanID
	}
	return nil
}

type cartLine struct {
	BoxPlanID   int64
	Quantity    int
	UnitCents   int
	StripePrice string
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
	form.Set("success_url", baseURL+"/commande-succes?session_id={CHECKOUT_SESSION_ID}")
	form.Set("cancel_url", baseURL+"/commande-annulee")
	form.Set("automatic_tax[enabled]", "true")
	form.Set("billing_address_collection", "required")
	form.Set("allow_promotion_codes", "true")

	lines := make([]cartLine, 0, len(body.cartItems()))
	for _, item := range body.cartItems() {
		line := cartLine{BoxPlanID: item.BoxPlanID, Quantity: item.Quantity}
		err := pool.QueryRow(req.Context(),
			`SELECT stripe_price_id, price_cents FROM box_plans WHERE id = $1 AND active = true`,
			item.BoxPlanID,
		).Scan(&line.StripePrice, &line.UnitCents)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpjson.Error(w, http.StatusNotFound, "Formule introuvable")
				return
			}
			log.Printf("checkout: box plan lookup: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not create checkout session")
			return
		}
		lines = append(lines, line)
	}

	collectShipping := len(lines) > 0
	subscriptionPlanID := body.subscriptionID()
	idx := 0
	if subscriptionPlanID != nil {
		var priceID, kind string
		err := pool.QueryRow(req.Context(),
			`SELECT stripe_price_id, kind FROM subscription_plans WHERE id = $1 AND active = true`,
			*subscriptionPlanID,
		).Scan(&priceID, &kind)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				httpjson.Error(w, http.StatusNotFound, "Abonnement indisponible")
				return
			}
			log.Printf("checkout: subscription plan lookup: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not create checkout session")
			return
		}

		collectShipping = collectShipping || kind != "app_only"
		form.Set("mode", "subscription")
		form.Set("line_items[0][price]", priceID)
		form.Set("line_items[0][quantity]", "1")
		form.Set("metadata[subscription_plan_id]", strconv.FormatInt(*subscriptionPlanID, 10))
		form.Set("submit_type", "subscribe")
		idx = 1
	} else {
		form.Set("mode", "payment")
		form.Set("customer_creation", "always")
	}

	if len(lines) > 0 {
		encoded := make([]string, 0, len(lines))
		for _, line := range lines {
			n := strconv.Itoa(idx)
			form.Set("line_items["+n+"][price]", line.StripePrice)
			form.Set("line_items["+n+"][quantity]", strconv.Itoa(line.Quantity))
			encoded = append(encoded, strconv.FormatInt(line.BoxPlanID, 10)+":"+strconv.Itoa(line.Quantity)+":"+strconv.Itoa(line.UnitCents))
			idx++
		}
		form.Set("metadata[cart]", strings.Join(encoded, ","))
	}

	if collectShipping {
		for i, country := range checkoutShippingCountries {
			form.Set("shipping_address_collection[allowed_countries]["+strconv.Itoa(i)+"]", country)
		}
		form.Set("custom_text[shipping_address][message]", checkoutShippingMessage)
		form.Set("phone_number_collection[enabled]", "true")
	}
	applyCheckoutBranding(form, baseURL)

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
