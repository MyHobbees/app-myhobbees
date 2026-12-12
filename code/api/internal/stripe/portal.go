package stripe

import (
	"context"
	"net/http"
	"net/url"
)

type PortalSession struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func (c *Client) CreatePortalSession(ctx context.Context, customerID, returnURL string) (*PortalSession, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	if returnURL != "" {
		form.Set("return_url", returnURL)
	}
	var out PortalSession
	if err := c.do(ctx, http.MethodPost, "/billing_portal/sessions", form, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
