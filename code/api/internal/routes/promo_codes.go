package routes

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
)

const (
	maxPromoRedemptions = 1000000
	maxPromoAmountCents = 100000000
)

var promoCodePattern = regexp.MustCompile(`^[A-Z0-9-]{3,40}$`)

type promoCodeBody struct {
	Code           string   `json:"code"`
	PercentOff     *float64 `json:"percent_off"`
	AmountOffCents *int     `json:"amount_off_cents"`
	MaxRedemptions *int     `json:"max_redemptions"`
	ExpiresAt      *string  `json:"expires_at"`
}

func (b promoCodeBody) validate(now time.Time) (stripe.PromoCodeInput, string) {
	in := stripe.PromoCodeInput{Code: strings.ToUpper(strings.TrimSpace(b.Code))}
	if !promoCodePattern.MatchString(in.Code) {
		return in, "Code must be 3-40 characters: letters, digits and dashes"
	}
	if (b.PercentOff == nil) == (b.AmountOffCents == nil) {
		return in, "Provide exactly one of percent_off or amount_off_cents"
	}
	if b.PercentOff != nil {
		if *b.PercentOff <= 0 || *b.PercentOff > 100 {
			return in, "percent_off must be between 0 (excluded) and 100"
		}
		if math.Abs(*b.PercentOff*100-math.Round(*b.PercentOff*100)) > 1e-9 {
			return in, "percent_off must have at most 2 decimals"
		}
		in.PercentOff = *b.PercentOff
	} else {
		if *b.AmountOffCents < 1 || *b.AmountOffCents > maxPromoAmountCents {
			return in, "amount_off_cents must be a positive integer"
		}
		in.AmountOffCents = *b.AmountOffCents
	}
	if b.MaxRedemptions != nil {
		if *b.MaxRedemptions < 1 || *b.MaxRedemptions > maxPromoRedemptions {
			return in, "max_redemptions must be a positive integer"
		}
		in.MaxRedemptions = *b.MaxRedemptions
	}
	if b.ExpiresAt != nil && strings.TrimSpace(*b.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, *b.ExpiresAt)
		if err != nil {
			return in, "expires_at must be an RFC 3339 date"
		}
		if !t.After(now) {
			return in, "expires_at must be in the future"
		}
		in.ExpiresAt = t.Unix()
	}
	return in, ""
}

type promoCodeJSON struct {
	ID             string   `json:"id"`
	Code           string   `json:"code"`
	Active         bool     `json:"active"`
	PercentOff     *float64 `json:"percent_off"`
	AmountOffCents *int     `json:"amount_off_cents"`
	MaxRedemptions *int     `json:"max_redemptions"`
	TimesRedeemed  int      `json:"times_redeemed"`
	ExpiresAt      *string  `json:"expires_at"`
	CreatedAt      string   `json:"created_at"`
}

func toPromoCodeJSON(p stripe.PromoCode) promoCodeJSON {
	out := promoCodeJSON{
		ID:             p.ID,
		Code:           p.Code,
		Active:         p.Active,
		PercentOff:     p.Promotion.Coupon.PercentOff,
		AmountOffCents: p.Promotion.Coupon.AmountOff,
		MaxRedemptions: p.MaxRedemptions,
		TimesRedeemed:  p.TimesRedeemed,
		CreatedAt:      time.Unix(p.Created, 0).UTC().Format(time.RFC3339),
	}
	if p.ExpiresAt != nil {
		s := time.Unix(*p.ExpiresAt, 0).UTC().Format(time.RFC3339)
		out.ExpiresAt = &s
	}
	return out
}

func PromoCodes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listPromoCodes)
	r.Post("/", createPromoCode)
	r.Delete("/{id}", disablePromoCode)
	return r
}

func listPromoCodes(w http.ResponseWriter, req *http.Request) {
	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}
	codes, err := client.ListPromoCodes(req.Context())
	if err != nil {
		log.Printf("promo-codes: list: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Échec de la lecture des codes Stripe : "+err.Error())
		return
	}
	out := make([]promoCodeJSON, 0, len(codes))
	for _, c := range codes {
		out = append(out, toPromoCodeJSON(c))
	}
	httpjson.OK(w, http.StatusOK, out)
}

func createPromoCode(w http.ResponseWriter, req *http.Request) {
	var body promoCodeBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	input, msg := body.validate(time.Now())
	if msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}
	created, err := client.CreatePromoCode(req.Context(), input)
	if err != nil {
		log.Printf("promo-codes: create: %v", err)
		var apiErr *stripe.APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest && strings.Contains(apiErr.Message, "already exists") {
			httpjson.Error(w, http.StatusConflict, "Ce code existe déjà")
			return
		}
		httpjson.Error(w, http.StatusBadGateway, "Échec de la création du code Stripe : "+err.Error())
		return
	}
	httpjson.OK(w, http.StatusCreated, toPromoCodeJSON(*created))
}

func disablePromoCode(w http.ResponseWriter, req *http.Request) {
	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}
	updated, err := client.DisablePromoCode(req.Context(), chi.URLParam(req, "id"))
	if err != nil {
		log.Printf("promo-codes: disable: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Échec de la désactivation du code Stripe : "+err.Error())
		return
	}
	httpjson.OK(w, http.StatusOK, toPromoCodeJSON(*updated))
}
