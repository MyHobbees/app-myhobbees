// Package boxtal is a minimal client for the Boxtal Shipping API v3.1.
// The wire format comes from community clients and is unverified against the
// official documentation; see aidd_docs/memory/integration.md.
package boxtal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	productionBaseURL = "https://api.boxtal.com"
	sandboxBaseURL    = "https://api.boxtal.build"
	apiPrefix         = "/shipping/v3.1"
)

var ErrNotConfigured = errors.New("boxtal not configured")

var notReadyCodes = map[string]bool{
	"NoShippingDocumentException":     true,
	"NoPackageTrackingFoundException": true,
	"UnexpectedException":             true,
}

type Client struct {
	accessKey string
	secretKey string
	baseURL   string
	http      *http.Client
}

// FromEnv targets the sandbox unless BOXTAL_ENV=production, so that nothing is
// ever bought by default.
func FromEnv() (*Client, error) {
	accessKey := os.Getenv("BOXTAL_ACCESS_KEY")
	secretKey := os.Getenv("BOXTAL_SECRET_KEY")
	if accessKey == "" || secretKey == "" {
		return nil, ErrNotConfigured
	}
	baseURL := sandboxBaseURL
	if os.Getenv("BOXTAL_ENV") == "production" {
		baseURL = productionBaseURL
	}
	return New(accessKey, secretKey, baseURL), nil
}

func New(accessKey, secretKey, baseURL string) *Client {
	return &Client{accessKey: accessKey, secretKey: secretKey, baseURL: baseURL, http: &http.Client{Timeout: 30 * time.Second}}
}

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("boxtal responded with status %d: %s %s", e.Status, e.Code, e.Message)
}

func (e *APIError) notReady() bool {
	return e.Status == http.StatusUnprocessableEntity && notReadyCodes[e.Code]
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+apiPrefix+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.accessKey, c.secretKey)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return parseAPIError(res.StatusCode, raw)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func parseAPIError(status int, raw []byte) *APIError {
	apiErr := &APIError{Status: status}
	var env struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Errors  []struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &env) == nil {
		apiErr.Code, apiErr.Message = env.Code, env.Message
		if len(env.Errors) > 0 {
			apiErr.Code, apiErr.Message = env.Errors[0].Code, env.Errors[0].Message
		}
	}
	if apiErr.Code == "" && apiErr.Message == "" {
		apiErr.Message = strings.TrimSpace(string(raw))
	}
	return apiErr
}

type Contact struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Company   string `json:"company,omitempty"`
}

type Location struct {
	Street         string `json:"street"`
	Number         string `json:"number,omitempty"`
	PostalCode     string `json:"postalCode"`
	City           string `json:"city"`
	CountryIsoCode string `json:"countryIsoCode"`
}

type Address struct {
	Type     string   `json:"type"`
	Contact  Contact  `json:"contact"`
	Location Location `json:"location"`
}

// Parcel dimensions are in centimetres and weight in kilograms.
type Parcel struct {
	Weight float64 `json:"weight"`
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type OrderRequest struct {
	OfferCode     string
	From          Address
	To            Address
	Parcel        Parcel
	DeclaredValue float64
	Currency      string
	Description   string
	ExternalID    string
}

type ShippingOrder struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type Document struct {
	Type   string `json:"type"`
	Format string `json:"format"`
	URL    string `json:"url"`
}

type Tracking struct {
	TrackingNumber     string `json:"trackingNumber"`
	PackageTrackingURL string `json:"packageTrackingUrl"`
	Status             string `json:"status"`
}

func (c *Client) CreateShippingOrder(ctx context.Context, r OrderRequest) (*ShippingOrder, error) {
	currency := r.Currency
	if currency == "" {
		currency = "EUR"
	}
	in := map[string]any{
		"shippingOfferCode": r.OfferCode,
		"labelType":         "PDF_A4",
		"insured":           false,
		"shipment": map[string]any{
			"externalId":  r.ExternalID,
			"fromAddress": r.From,
			"toAddress":   r.To,
			"packages": []map[string]any{{
				"type":   "PARCEL",
				"weight": r.Parcel.Weight,
				"length": r.Parcel.Length,
				"width":  r.Parcel.Width,
				"height": r.Parcel.Height,
				"value":  map[string]any{"value": r.DeclaredValue, "currency": currency},
				"content": map[string]any{
					"id":          "40",
					"description": r.Description,
				},
			}},
		},
	}
	var out struct {
		Content ShippingOrder `json:"content"`
	}
	if err := c.do(ctx, http.MethodPost, "/shipping-order", in, &out); err != nil {
		return nil, err
	}
	if out.Content.ID == "" {
		return nil, errors.New("boxtal returned no shipping order id")
	}
	return &out.Content, nil
}

// ShippingDocuments returns no documents (and no error) while the label is not ready.
func (c *Client) ShippingDocuments(ctx context.Context, orderID string) ([]Document, error) {
	var out struct {
		Content []Document `json:"content"`
	}
	err := c.do(ctx, http.MethodGet, "/shipping-order/"+url.PathEscape(orderID)+"/shipping-document", nil, &out)
	if notReady(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return out.Content, nil
}

// Tracking returns no entries (and no error) while tracking is not available.
func (c *Client) Tracking(ctx context.Context, orderID string) ([]Tracking, error) {
	var out struct {
		Content []Tracking `json:"content"`
	}
	err := c.do(ctx, http.MethodGet, "/shipping-order/"+url.PathEscape(orderID)+"/tracking", nil, &out)
	if notReady(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return out.Content, nil
}

func (c *Client) CancelShippingOrder(ctx context.Context, orderID string) error {
	return c.do(ctx, http.MethodDelete, "/shipping-order/"+url.PathEscape(orderID), nil, nil)
}

func notReady(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.notReady()
}

func LabelURL(docs []Document) string {
	for _, d := range docs {
		if strings.EqualFold(d.Type, "LABEL") && d.URL != "" {
			return d.URL
		}
	}
	return ""
}

func FirstTracking(entries []Tracking) (Tracking, bool) {
	for _, t := range entries {
		if t.TrackingNumber != "" {
			return t, true
		}
	}
	return Tracking{}, false
}
