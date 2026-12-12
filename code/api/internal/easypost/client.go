// Package easypost is a minimal client for the EasyPost REST API.
package easypost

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
	"strconv"
	"time"
)

var (
	ErrNotConfigured = errors.New("easypost not configured")
	ErrNoRates       = errors.New("easypost returned no rates")
)

type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

func FromEnv() (*Client, error) {
	apiKey := os.Getenv("EASYPOST_API_KEY")
	if apiKey == "" {
		return nil, ErrNotConfigured
	}
	return &Client{
		apiKey:  apiKey,
		baseURL: "https://api.easypost.com",
		http:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func New(apiKey, baseURL string) *Client {
	return &Client{apiKey: apiKey, baseURL: baseURL, http: &http.Client{Timeout: 30 * time.Second}}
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

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+"/v2"+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.apiKey, "")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var errBody struct {
			Error struct {
				Message any `json:"message"`
			} `json:"error"`
		}
		raw, _ := io.ReadAll(res.Body)
		_ = json.Unmarshal(raw, &errBody)
		if errBody.Error.Message != nil {
			return fmt.Errorf("easypost responded with status %d: %v", res.StatusCode, errBody.Error.Message)
		}
		return fmt.Errorf("easypost responded with status %d: %s", res.StatusCode, string(raw))
	}

	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

type Address struct {
	Name    string `json:"name,omitempty"`
	Company string `json:"company,omitempty"`
	Street1 string `json:"street1"`
	Street2 string `json:"street2,omitempty"`
	City    string `json:"city"`
	State   string `json:"state,omitempty"`
	Zip     string `json:"zip"`
	Country string `json:"country"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
}

// Parcel dimensions are in inches and weight in ounces, as EasyPost expects.
type Parcel struct {
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Weight float64 `json:"weight"`
}

type Rate struct {
	ID       string `json:"id"`
	Rate     string `json:"rate"`
	Carrier  string `json:"carrier"`
	Service  string `json:"service"`
	Currency string `json:"currency"`
}

type Shipment struct {
	ID           string `json:"id"`
	TrackingCode string `json:"tracking_code"`
	Rates        []Rate `json:"rates"`
	PostageLabel *struct {
		LabelURL string `json:"label_url"`
	} `json:"postage_label"`
	Tracker *struct {
		PublicURL string `json:"public_url"`
	} `json:"tracker"`
}

func (s *Shipment) LabelURL() string {
	if s.PostageLabel == nil {
		return ""
	}
	return s.PostageLabel.LabelURL
}

func (s *Shipment) TrackingURL() string {
	if s.Tracker == nil {
		return ""
	}
	return s.Tracker.PublicURL
}

func (c *Client) CreateShipment(ctx context.Context, to, from Address, parcel Parcel) (*Shipment, error) {
	in := map[string]any{
		"shipment": map[string]any{
			"to_address":   to,
			"from_address": from,
			"parcel":       parcel,
		},
	}
	var out Shipment
	if err := c.do(ctx, http.MethodPost, "/shipments", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) BuyShipment(ctx context.Context, shipmentID, rateID string) (*Shipment, error) {
	in := map[string]any{"rate": map[string]string{"id": rateID}}
	var out Shipment
	if err := c.do(ctx, http.MethodPost, "/shipments/"+url.PathEscape(shipmentID)+"/buy", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetShipment(ctx context.Context, shipmentID string) (*Shipment, error) {
	var out Shipment
	if err := c.do(ctx, http.MethodGet, "/shipments/"+url.PathEscape(shipmentID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func LowestRate(rates []Rate) (Rate, error) {
	var best Rate
	bestPrice := -1.0
	for _, r := range rates {
		price, err := strconv.ParseFloat(r.Rate, 64)
		if err != nil {
			continue
		}
		if bestPrice < 0 || price < bestPrice {
			best, bestPrice = r, price
		}
	}
	if bestPrice < 0 {
		return Rate{}, ErrNoRates
	}
	return best, nil
}

// BuyLowestRate creates the shipment, buys its cheapest rate and returns the
// purchased shipment (label URL, tracking code, tracker URL).
func (c *Client) BuyLowestRate(ctx context.Context, to, from Address, parcel Parcel) (*Shipment, error) {
	created, err := c.CreateShipment(ctx, to, from, parcel)
	if err != nil {
		return nil, err
	}
	rate, err := LowestRate(created.Rates)
	if err != nil {
		return nil, err
	}
	bought, err := c.BuyShipment(ctx, created.ID, rate.ID)
	if err != nil {
		return nil, err
	}
	if bought.ID == "" {
		bought.ID = created.ID
	}
	return bought, nil
}
