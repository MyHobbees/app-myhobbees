package routes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/easypost"
	"github.com/myhobbees/api/internal/httpjson"
)

var newEasyPostClient = easypost.FromEnv

type money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

func toMoney(cents *int32, currency *string) money {
	var c int32
	if cents != nil {
		c = *cents
	}
	cur := "EUR"
	if currency != nil && *currency != "" {
		cur = upper(*currency)
	}
	return money{Amount: fmt.Sprintf("%d.%02d", c/100, c%100), Currency: cur}
}

func upper(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'a' && ch <= 'z' {
			b[i] = ch - 32
		}
	}
	return string(b)
}

func orderTags(orderType string, labelURL *string, shippedAt *time.Time) []string {
	tags := []string{}
	if orderType == "subscription" {
		tags = append(tags, "subscription")
	}
	if labelURL != nil && shippedAt == nil {
		tags = append(tags, "en-preparation")
	}
	return tags
}

func fulfillmentStatus(shippedAt *time.Time) string {
	if shippedAt != nil {
		return "FULFILLED"
	}
	return "UNFULFILLED"
}

func orderName(id int64) string { return "#" + strconv.FormatInt(id, 10) }

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseID(w http.ResponseWriter, req *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil || id < 1 {
		httpjson.Error(w, http.StatusNotFound, "Commande introuvable")
		return 0, false
	}
	return id, true
}

type orderSummaryJSON struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	ProcessedAt       string   `json:"processedAt"`
	Tags              []string `json:"tags"`
	FinancialStatus   string   `json:"financialStatus"`
	FulfillmentStatus string   `json:"fulfillmentStatus"`
	Customer          *struct {
		Name  string `json:"name"`
		Email string `json:"email,omitempty"`
	} `json:"customer,omitempty"`
	ItemsCount         int      `json:"itemsCount"`
	Total              money    `json:"total"`
	OrderType          string   `json:"orderType"`
	SubscriptionStatus string   `json:"subscriptionStatus,omitempty"`
	Box                *boxJSON `json:"box,omitempty"`
	ShippedAt          string   `json:"shippedAt,omitempty"`
	TrackingCode       string   `json:"trackingCode,omitempty"`
	TrackingURL        string   `json:"trackingUrl,omitempty"`
	LabelURL           string   `json:"labelUrl,omitempty"`
}

type boxJSON struct {
	Name  string `json:"name"`
	Theme string `json:"theme"`
	Level int    `json:"level"`
	Count int    `json:"count"`
}

type orderRow struct {
	ID                 int64
	CreatedAt          time.Time
	OrderType          string
	LabelURL           *string
	TrackingCode       *string
	TrackingURL        *string
	ShippedAt          *time.Time
	Cents              *int32
	TaxCents           *int32
	Currency           *string
	CustomerName       *string
	ShippingName       *string
	Email              string
	SubscriptionStatus *string
	BoxName            string
	BoxTheme           string
	BoxLevel           int16
	BoxCount           int64
	LatestOfSub        bool
}

type addressJSON struct {
	Line1   string `json:"line1,omitempty"`
	Line2   string `json:"line2,omitempty"`
	Zip     string `json:"zip,omitempty"`
	City    string `json:"city,omitempty"`
	Country string `json:"country,omitempty"`
}

type orderDetailJSON struct {
	orderSummaryJSON
	ContractID      string       `json:"contractId,omitempty"`
	PaymentGateways []string     `json:"paymentGateways"`
	CustomerID      string       `json:"customerId,omitempty"`
	CustomerOrders  int          `json:"customerOrders,omitempty"`
	Address         *addressJSON `json:"address,omitempty"`
	Subtotal        money        `json:"subtotal"`
	ShippingTotal   money        `json:"shippingTotal"`
	TaxTotal        money        `json:"taxTotal"`
	LineItems       []struct {
		Title     string `json:"title"`
		Quantity  int    `json:"quantity"`
		UnitPrice money  `json:"unitPrice"`
	} `json:"lineItems"`
	Fulfillments []struct {
		CreatedAt       string `json:"createdAt"`
		TrackingNumber  string `json:"trackingNumber,omitempty"`
		TrackingCompany string `json:"trackingCompany,omitempty"`
	} `json:"fulfillments"`
}

// Orders is only ever mounted inside app.go's protected /v1 group.
func Orders() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listOrders)
	r.Get("/{id}", getOrder)
	r.Post("/{id}/label", createOrderLabel)
	r.Post("/{id}/shipped", markOrderShipped)
	return r
}

func listOrders(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("orders: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load orders")
		return
	}

	orderType := req.URL.Query().Get("type")
	if orderType != "" && orderType != "one_off" && orderType != "subscription" {
		httpjson.Error(w, http.StatusBadRequest, "Invalid type")
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT o.id, o.created_at, o.order_type, o.label_url, o.tracking_code, o.tracking_url, o.shipped_at, o.amount_cents, o.currency, o.tax_cents,
			c.name, c.shipping_name, c.email, s.status, bp.name, bp.theme, bp.level,
			COALESCE((SELECT sum(quantity) FROM order_items WHERE order_id = o.id), 1),
			GREATEST((SELECT count(*) FROM order_items WHERE order_id = o.id), 1),
			(o.subscription_id IS NOT NULL AND o.id = (SELECT id FROM orders WHERE subscription_id = o.subscription_id ORDER BY created_at DESC, id DESC LIMIT 1))
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		JOIN box_plans bp ON bp.id = o.box_plan_id
		LEFT JOIN subscriptions s ON s.id = o.subscription_id
		WHERE ($1 = '' OR o.order_type = $1)
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT 200
	`, orderType)
	if err != nil {
		log.Printf("orders: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load orders")
		return
	}
	defer rows.Close()

	orders := make([]orderSummaryJSON, 0)
	for rows.Next() {
		var row orderRow
		var itemsCount int64
		if err := rows.Scan(&row.ID, &row.CreatedAt, &row.OrderType, &row.LabelURL, &row.TrackingCode, &row.TrackingURL, &row.ShippedAt, &row.Cents, &row.Currency, &row.TaxCents,
			&row.CustomerName, &row.ShippingName, &row.Email, &row.SubscriptionStatus, &row.BoxName, &row.BoxTheme, &row.BoxLevel, &itemsCount, &row.BoxCount, &row.LatestOfSub); err != nil {
			log.Printf("orders: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load orders")
			return
		}
		summary := buildOrderSummary(row)
		summary.ItemsCount = int(itemsCount)
		orders = append(orders, summary)
	}
	if err := rows.Err(); err != nil {
		log.Printf("orders: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load orders")
		return
	}

	httpjson.OK(w, http.StatusOK, orders)
}

func customerDisplayName(name, shippingName *string, email string) string {
	switch {
	case name != nil && *name != "":
		return *name
	case shippingName != nil && *shippingName != "":
		return *shippingName
	default:
		return email
	}
}

func financialStatus(subscriptionStatus *string, latestOfSubscription bool) string {
	if latestOfSubscription && subscriptionStatus != nil && (*subscriptionStatus == "past_due" || *subscriptionStatus == "unpaid") {
		return "PAYMENT_FAILED"
	}
	return "PAID"
}

func buildOrderSummary(r orderRow) orderSummaryJSON {
	s := orderSummaryJSON{
		ID:                 strconv.FormatInt(r.ID, 10),
		Name:               orderName(r.ID),
		ProcessedAt:        formatTime(r.CreatedAt),
		Tags:               orderTags(r.OrderType, r.LabelURL, r.ShippedAt),
		FinancialStatus:    financialStatus(r.SubscriptionStatus, r.LatestOfSub),
		FulfillmentStatus:  fulfillmentStatus(r.ShippedAt),
		ItemsCount:         1,
		Total:              toMoney(r.Cents, r.Currency),
		OrderType:          r.OrderType,
		SubscriptionStatus: strOrEmpty(r.SubscriptionStatus),
		Box:                &boxJSON{Name: r.BoxName, Theme: r.BoxTheme, Level: int(r.BoxLevel), Count: int(r.BoxCount)},
		TrackingCode:       strOrEmpty(r.TrackingCode),
		TrackingURL:        strOrEmpty(r.TrackingURL),
		LabelURL:           strOrEmpty(r.LabelURL),
	}
	if r.ShippedAt != nil {
		s.ShippedAt = formatTime(*r.ShippedAt)
	}
	s.Customer = &struct {
		Name  string `json:"name"`
		Email string `json:"email,omitempty"`
	}{Name: customerDisplayName(r.CustomerName, r.ShippingName, r.Email), Email: r.Email}
	return s
}

func getOrder(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("orders: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load order")
		return
	}

	var row orderRow
	var customerID int64
	var stripeSubID *string
	var ship addressRow
	var customerOrders int
	err = pool.QueryRow(req.Context(), `
		SELECT o.created_at, o.order_type, o.label_url, o.tracking_code, o.tracking_url, o.shipped_at, o.amount_cents, o.currency, o.tax_cents,
			o.shipping_line1, o.shipping_line2, o.shipping_postal_code, o.shipping_city, o.shipping_country,
			c.id, c.name, c.shipping_name, c.email, bp.name, bp.theme, bp.level, s.stripe_subscription_id, s.status,
			(SELECT count(*) FROM orders WHERE customer_id = c.id),
			GREATEST((SELECT count(*) FROM order_items WHERE order_id = o.id), 1),
			(o.subscription_id IS NOT NULL AND o.id = (SELECT id FROM orders WHERE subscription_id = o.subscription_id ORDER BY created_at DESC, id DESC LIMIT 1))
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		JOIN box_plans bp ON bp.id = o.box_plan_id
		LEFT JOIN subscriptions s ON s.id = o.subscription_id
		WHERE o.id = $1
	`, id).Scan(&row.CreatedAt, &row.OrderType, &row.LabelURL, &row.TrackingCode, &row.TrackingURL, &row.ShippedAt, &row.Cents, &row.Currency, &row.TaxCents,
		&ship.Line1, &ship.Line2, &ship.Zip, &ship.City, &ship.Country,
		&customerID, &row.CustomerName, &row.ShippingName, &row.Email, &row.BoxName, &row.BoxTheme, &row.BoxLevel, &stripeSubID, &row.SubscriptionStatus, &customerOrders, &row.BoxCount, &row.LatestOfSub)
	row.ID = id
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Commande introuvable")
		return
	}
	if err != nil {
		log.Printf("orders: detail: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load order")
		return
	}
	total := toMoney(row.Cents, row.Currency)
	detail := orderDetailJSON{
		orderSummaryJSON: buildOrderSummary(row),
		PaymentGateways:  []string{"stripe"},
		CustomerID:       strconv.FormatInt(customerID, 10),
		CustomerOrders:   customerOrders,
		Address:          ship.toJSON(),
		Subtotal:         total,
		ShippingTotal:    money{Amount: "0.00", Currency: total.Currency},
		TaxTotal:         toMoney(row.TaxCents, row.Currency),
	}
	if stripeSubID != nil {
		detail.ContractID = *stripeSubID
	}
	itemRows, err := pool.Query(req.Context(), `
		SELECT bp.name, oi.quantity, oi.unit_price_cents
		FROM order_items oi JOIN box_plans bp ON bp.id = oi.box_plan_id
		WHERE oi.order_id = $1
		ORDER BY oi.id
	`, id)
	if err != nil {
		log.Printf("orders: items: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load order")
		return
	}
	defer itemRows.Close()
	itemsCount := 0
	for itemRows.Next() {
		var title string
		var quantity, unitCents int32
		if err := itemRows.Scan(&title, &quantity, &unitCents); err != nil {
			log.Printf("orders: items scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load order")
			return
		}
		detail.LineItems = append(detail.LineItems, struct {
			Title     string `json:"title"`
			Quantity  int    `json:"quantity"`
			UnitPrice money  `json:"unitPrice"`
		}{Title: title, Quantity: int(quantity), UnitPrice: toMoney(&unitCents, row.Currency)})
		itemsCount += int(quantity)
	}
	if err := itemRows.Err(); err != nil {
		log.Printf("orders: items rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load order")
		return
	}
	if len(detail.LineItems) == 0 {
		detail.LineItems = append(detail.LineItems, struct {
			Title     string `json:"title"`
			Quantity  int    `json:"quantity"`
			UnitPrice money  `json:"unitPrice"`
		}{Title: row.BoxName, Quantity: 1, UnitPrice: total})
	} else {
		detail.ItemsCount = itemsCount
	}
	detail.Fulfillments = []struct {
		CreatedAt       string `json:"createdAt"`
		TrackingNumber  string `json:"trackingNumber,omitempty"`
		TrackingCompany string `json:"trackingCompany,omitempty"`
	}{}
	if row.ShippedAt != nil {
		f := struct {
			CreatedAt       string `json:"createdAt"`
			TrackingNumber  string `json:"trackingNumber,omitempty"`
			TrackingCompany string `json:"trackingCompany,omitempty"`
		}{CreatedAt: formatTime(*row.ShippedAt)}
		if row.TrackingCode != nil {
			f.TrackingNumber = *row.TrackingCode
		}
		detail.Fulfillments = append(detail.Fulfillments, f)
	}
	httpjson.OK(w, http.StatusOK, detail)
}

type addressRow struct {
	Line1, Line2, Zip, City, Country *string
}

func (a addressRow) toJSON() *addressJSON {
	if a.Line1 == nil {
		return nil
	}
	out := &addressJSON{Line1: *a.Line1}
	if a.Line2 != nil {
		out.Line2 = *a.Line2
	}
	if a.Zip != nil {
		out.Zip = *a.Zip
	}
	if a.City != nil {
		out.City = *a.City
	}
	if a.Country != nil {
		out.Country = *a.Country
	}
	return out
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func senderAddress() (easypost.Address, bool) {
	var from easypost.Address
	raw := os.Getenv("EASYPOST_FROM_ADDRESS")
	if raw == "" || json.Unmarshal([]byte(raw), &from) != nil || from.Street1 == "" {
		return easypost.Address{}, false
	}
	return from, true
}

func defaultParcel() easypost.Parcel {
	parcel := easypost.Parcel{Length: 12, Width: 9, Height: 4, Weight: 32}
	if raw := os.Getenv("EASYPOST_PARCEL"); raw != "" {
		var override easypost.Parcel
		if json.Unmarshal([]byte(raw), &override) == nil && override.Weight > 0 {
			parcel = override
		}
	}
	return parcel
}

func createOrderLabel(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	ctx := req.Context()

	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("orders: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create label")
		return
	}

	var shipmentID *string
	var name, line1, line2, zip, city, state, country, email *string
	err = pool.QueryRow(ctx, `
		SELECT o.easypost_shipment_id, o.shipping_name, o.shipping_line1, o.shipping_line2, o.shipping_postal_code,
			o.shipping_city, o.shipping_state, o.shipping_country, c.email
		FROM orders o JOIN customers c ON c.id = o.customer_id
		WHERE o.id = $1
	`, id).Scan(&shipmentID, &name, &line1, &line2, &zip, &city, &state, &country, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Commande introuvable")
		return
	}
	if err != nil {
		log.Printf("orders: label lookup: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create label")
		return
	}
	if shipmentID != nil {
		httpjson.Error(w, http.StatusConflict, "Étiquette déjà créée")
		return
	}
	if line1 == nil || zip == nil || city == nil || country == nil {
		httpjson.Error(w, http.StatusConflict, "Adresse de livraison manquante")
		return
	}

	from, ok := senderAddress()
	if !ok {
		httpjson.Error(w, http.StatusConflict, "Adresse expéditeur non configurée")
		return
	}
	client, err := newEasyPostClient()
	if err != nil {
		if errors.Is(err, easypost.ErrNotConfigured) {
			httpjson.Error(w, http.StatusConflict, "EasyPost non configuré")
			return
		}
		log.Printf("orders: easypost client: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create label")
		return
	}

	to := easypost.Address{
		Name: strOrEmpty(name), Street1: *line1, Street2: strOrEmpty(line2), City: *city,
		State: strOrEmpty(state), Zip: *zip, Country: *country, Email: strOrEmpty(email),
	}
	shipment, err := client.BuyLowestRate(ctx, to, from, defaultParcel())
	if err != nil {
		log.Printf("orders: easypost label for order %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create label")
		return
	}

	tag, err := pool.Exec(ctx, `
		UPDATE orders SET easypost_shipment_id = $1, tracking_code = $2, tracking_url = $3, label_url = $4
		WHERE id = $5 AND easypost_shipment_id IS NULL
	`, shipment.ID, nullIfEmpty(shipment.TrackingCode), nullIfEmpty(shipment.TrackingURL()), nullIfEmpty(shipment.LabelURL()), id)
	if err != nil {
		log.Printf("orders: store label for order %d (shipment %s): %v", id, shipment.ID, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not create label")
		return
	}
	if tag.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusConflict, "Étiquette déjà créée")
		return
	}

	httpjson.OK(w, http.StatusOK, map[string]any{
		"ok":           true,
		"labelUrl":     shipment.LabelURL(),
		"trackingCode": shipment.TrackingCode,
		"trackingUrl":  shipment.TrackingURL(),
	})
}

func markOrderShipped(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("orders: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update order")
		return
	}
	if err := markShipped(req.Context(), pool, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpjson.Error(w, http.StatusNotFound, "Commande introuvable")
			return
		}
		log.Printf("orders: mark shipped %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update order")
		return
	}
	sendOrderShippedEmail(req.Context(), pool, id)
	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

type execer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func markShipped(ctx context.Context, q execer, id int64) error {
	var out int64
	return q.QueryRow(ctx,
		`UPDATE orders SET shipped_at = COALESCE(shipped_at, now()) WHERE id = $1 RETURNING id`, id,
	).Scan(&out)
}
