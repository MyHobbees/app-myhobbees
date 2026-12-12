package stripe

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

const promoAPIVersion = "2025-09-30.clover"

type PromoCodeInput struct {
	Code           string
	PercentOff     float64
	AmountOffCents int
	MaxRedemptions int
	ExpiresAt      int64
}

type PromoCoupon struct {
	ID         string   `json:"id"`
	PercentOff *float64 `json:"percent_off"`
	AmountOff  *int     `json:"amount_off"`
	Currency   string   `json:"currency"`
}

type PromoCode struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	Active         bool   `json:"active"`
	ExpiresAt      *int64 `json:"expires_at"`
	MaxRedemptions *int   `json:"max_redemptions"`
	TimesRedeemed  int    `json:"times_redeemed"`
	Created        int64  `json:"created"`
	Promotion      struct {
		Coupon PromoCoupon `json:"coupon"`
	} `json:"promotion"`
}

func (c *Client) CreatePromoCode(ctx context.Context, in PromoCodeInput) (*PromoCode, error) {
	couponForm := url.Values{}
	couponForm.Set("duration", "once")
	if in.PercentOff > 0 {
		couponForm.Set("percent_off", strconv.FormatFloat(in.PercentOff, 'f', -1, 64))
	} else {
		couponForm.Set("amount_off", strconv.Itoa(in.AmountOffCents))
		couponForm.Set("currency", "eur")
	}
	var coupon idOnly
	if err := c.doVersioned(ctx, http.MethodPost, "/coupons", promoAPIVersion, couponForm, &coupon); err != nil {
		return nil, err
	}

	form := url.Values{}
	form.Set("promotion[type]", "coupon")
	form.Set("promotion[coupon]", coupon.ID)
	form.Set("code", in.Code)
	if in.MaxRedemptions > 0 {
		form.Set("max_redemptions", strconv.Itoa(in.MaxRedemptions))
	}
	if in.ExpiresAt > 0 {
		form.Set("expires_at", strconv.FormatInt(in.ExpiresAt, 10))
	}
	form.Set("expand[]", "promotion.coupon")
	var out PromoCode
	if err := c.doVersioned(ctx, http.MethodPost, "/promotion_codes", promoAPIVersion, form, &out); err != nil {
		_ = c.doVersioned(ctx, http.MethodDelete, "/coupons/"+url.PathEscape(coupon.ID), promoAPIVersion, nil, nil)
		return nil, err
	}
	return &out, nil
}

const (
	promoPageSize = 100
	promoMaxPages = 10
)

func (c *Client) ListPromoCodes(ctx context.Context) ([]PromoCode, error) {
	var all []PromoCode
	startingAfter := ""
	for page := 0; page < promoMaxPages; page++ {
		form := url.Values{}
		form.Set("limit", strconv.Itoa(promoPageSize))
		form.Set("expand[]", "data.promotion.coupon")
		if startingAfter != "" {
			form.Set("starting_after", startingAfter)
		}
		var out struct {
			Data    []PromoCode `json:"data"`
			HasMore bool        `json:"has_more"`
		}
		if err := c.doVersioned(ctx, http.MethodGet, "/promotion_codes", promoAPIVersion, form, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Data...)
		if !out.HasMore || len(out.Data) == 0 {
			break
		}
		startingAfter = out.Data[len(out.Data)-1].ID
	}
	return all, nil
}

func (c *Client) DisablePromoCode(ctx context.Context, id string) (*PromoCode, error) {
	form := url.Values{}
	form.Set("active", "false")
	form.Set("expand[]", "promotion.coupon")
	var out PromoCode
	if err := c.doVersioned(ctx, http.MethodPost, "/promotion_codes/"+url.PathEscape(id), promoAPIVersion, form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
