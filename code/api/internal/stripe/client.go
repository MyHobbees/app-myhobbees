// Package stripe is a minimal client for the Stripe REST API.
package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("stripe not configured")

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("stripe responded with status %d: %s", e.Status, e.Message)
}

type Client struct {
	secretKey string
	baseURL   string
	http      *http.Client
}

func FromEnv() (*Client, error) {
	secretKey := os.Getenv("STRIPE_SECRET_KEY")
	if secretKey == "" {
		return nil, ErrNotConfigured
	}
	baseURL := os.Getenv("STRIPE_API_BASE")
	if baseURL == "" {
		baseURL = "https://api.stripe.com"
	}
	return &Client{
		secretKey: secretKey,
		baseURL:   strings.TrimRight(baseURL, "/"),
		http:      &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, out any) error {
	return c.doVersioned(ctx, method, path, "", form, out)
}

func (c *Client) doVersioned(ctx context.Context, method, path, version string, form url.Values, out any) error {
	var body io.Reader = http.NoBody
	endpoint := c.baseURL + "/v1" + path
	if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	} else if len(form) > 0 {
		endpoint += "?" + form.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	if version != "" {
		req.Header.Set("Stripe-Version", version)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var errBody struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		raw, _ := io.ReadAll(res.Body)
		_ = json.Unmarshal(raw, &errBody)
		message := errBody.Error.Message
		if message == "" {
			message = string(raw)
		}
		return &APIError{Status: res.StatusCode, Message: message}
	}

	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

type CheckoutSession struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// CreateCheckoutSession stays mode-agnostic: the caller (routes.CreateCheckoutSession)
// builds the form since the param shape differs between one-off and subscription mode.
func (c *Client) CreateCheckoutSession(ctx context.Context, form url.Values) (*CheckoutSession, error) {
	var out CheckoutSession
	if err := c.do(ctx, http.MethodPost, "/checkout/sessions", form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

type SubscriptionItem struct {
	CurrentPeriodEnd int64 `json:"current_period_end"`
	Price            struct {
		ID string `json:"id"`
	} `json:"price"`
}

// Subscription mirrors both the GetSubscription API response and the
// data.object payload of customer.subscription.updated/.deleted webhook
// events, which share the same shape.
type Subscription struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Status   string `json:"status"`
	Items    struct {
		Data []SubscriptionItem `json:"data"`
	} `json:"items"`
}

func (c *Client) GetSubscription(ctx context.Context, id string) (*Subscription, error) {
	var out Subscription
	if err := c.do(ctx, http.MethodGet, "/subscriptions/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// --- Catalogue sync ---

type idOnly struct {
	ID string `json:"id"`
}

func (c *Client) CreateProduct(ctx context.Context, name string) (string, error) {
	form := url.Values{}
	form.Set("name", name)
	var out idOnly
	if err := c.do(ctx, http.MethodPost, "/products", form, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) UpdateProductName(ctx context.Context, productID, name string) error {
	form := url.Values{}
	form.Set("name", name)
	return c.do(ctx, http.MethodPost, "/products/"+url.PathEscape(productID), form, nil)
}

func (c *Client) CreatePrice(ctx context.Context, productID string, unitAmountCents int, recurring bool) (string, error) {
	form := url.Values{}
	form.Set("product", productID)
	form.Set("currency", "eur")
	form.Set("unit_amount", strconv.Itoa(unitAmountCents))
	if recurring {
		form.Set("recurring[interval]", "month")
	}
	var out idOnly
	if err := c.do(ctx, http.MethodPost, "/prices", form, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) ArchivePrice(ctx context.Context, priceID string) error {
	form := url.Values{}
	form.Set("active", "false")
	return c.do(ctx, http.MethodPost, "/prices/"+url.PathEscape(priceID), form, nil)
}

func (c *Client) ArchiveProduct(ctx context.Context, productID string) error {
	form := url.Values{}
	form.Set("active", "false")
	return c.do(ctx, http.MethodPost, "/products/"+url.PathEscape(productID), form, nil)
}
