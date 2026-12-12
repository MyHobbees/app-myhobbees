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
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/boxtal"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

var newBoxtalClient = boxtal.FromEnv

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
	Phone   string `json:"phone,omitempty"`
}

type orderDetailJSON struct {
	orderSummaryJSON
	LabelStatus     string       `json:"labelStatus"`
	LabelError      string       `json:"labelError,omitempty"`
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
	var stripeSubID, shippingOrderID, storedLabelError *string
	var ship addressRow
	var customerOrders int
	err = pool.QueryRow(req.Context(), `
		SELECT o.created_at, o.order_type, o.label_url, o.tracking_code, o.tracking_url, o.shipped_at, o.amount_cents, o.currency, o.tax_cents,
			o.shipping_line1, o.shipping_line2, o.shipping_postal_code, o.shipping_city, o.shipping_country, o.shipping_phone,
			o.shipping_order_id, o.label_error,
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
		&ship.Line1, &ship.Line2, &ship.Zip, &ship.City, &ship.Country, &ship.Phone,
		&shippingOrderID, &storedLabelError,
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
		LabelStatus:      labelStatus(row.LabelURL, shippingOrderID),
		LabelError:       pendingLabelError(row.LabelURL, shippingOrderID, ship, storedLabelError),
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

func labelStatus(labelURL, shippingOrderID *string) string {
	switch {
	case labelURL != nil:
		return "created"
	case shippingOrderID != nil:
		return "pending"
	default:
		return "none"
	}
}

func pendingLabelError(labelURL, shippingOrderID *string, ship addressRow, stored *string) string {
	if labelURL != nil {
		return ""
	}
	if shippingOrderID != nil {
		return strOrEmpty(stored)
	}
	switch {
	case ship.Line1 == nil || ship.Zip == nil || ship.City == nil || ship.Country == nil:
		return reasonAddressMissing
	case strings.TrimSpace(strOrEmpty(ship.Phone)) == "":
		return reasonPhoneMissing
	}
	return strOrEmpty(stored)
}

type addressRow struct {
	Line1, Line2, Zip, City, Country, Phone *string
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
	if a.Phone != nil {
		out.Phone = *a.Phone
	}
	return out
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const defaultBoxtalOfferCode = "POFR-ColissimoAccess"

var (
	labelPollAttempts = 5
	labelPollDelay    = 2 * time.Second
)

const labelRequestTimeout = 22 * time.Second

var errLabelNotReady = errors.New("label not ready")

func senderAddress() boxtal.Address {
	from := boxtal.Address{
		Type: "BUSINESS",
		Contact: boxtal.Contact{
			FirstName: "MyHobbees", LastName: "Expédition", Company: "MyHobbees",
		},
		Location: boxtal.Location{Street: "39 Avenue de la Muette", PostalCode: "95520", City: "Osny", CountryIsoCode: "FR"},
	}
	from.Contact.Email = os.Getenv("MAIL_REPLY_TO")
	if from.Contact.Email == "" {
		from.Contact.Email = os.Getenv("MAIL_FROM")
	}
	if raw := os.Getenv("BOXTAL_FROM_ADDRESS"); raw != "" {
		var override boxtal.Address
		if json.Unmarshal([]byte(raw), &override) == nil && override.Location.Street != "" {
			return override
		}
	}
	return from
}

func defaultParcel() boxtal.Parcel {
	parcel := boxtal.Parcel{Length: 30, Width: 23, Height: 10, Weight: 0.9}
	if raw := os.Getenv("BOXTAL_PARCEL"); raw != "" {
		var override boxtal.Parcel
		if json.Unmarshal([]byte(raw), &override) == nil && override.Weight > 0 {
			parcel = override
		}
	}
	return parcel
}

func boxtalOfferCode() string {
	if code := os.Getenv("BOXTAL_OFFER_CODE"); code != "" {
		return code
	}
	return defaultBoxtalOfferCode
}

func recipientAddress(name, line1, line2, zip, city, country, email, phone string) boxtal.Address {
	first, last := "", strings.TrimSpace(name)
	if i := strings.Index(last, " "); i > 0 {
		first, last = last[:i], strings.TrimSpace(last[i+1:])
	} else {
		first = last
	}
	street := line1
	if line2 != "" {
		street += " " + line2
	}
	return boxtal.Address{
		Type:     "RESIDENTIAL",
		Contact:  boxtal.Contact{FirstName: first, LastName: last, Email: email, Phone: phone},
		Location: boxtal.Location{Street: street, PostalCode: zip, City: city, CountryIsoCode: country},
	}
}

func waitForLabel(ctx context.Context, client *boxtal.Client, shippingOrderID string) (labelURL string, tracking boxtal.Tracking, err error) {
	for attempt := 0; attempt < labelPollAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", boxtal.Tracking{}, ctx.Err()
			case <-time.After(labelPollDelay):
			}
		}
		if labelURL == "" {
			docs, err := client.ShippingDocuments(ctx, shippingOrderID)
			if err != nil {
				return "", boxtal.Tracking{}, err
			}
			labelURL = boxtal.LabelURL(docs)
		}
		if labelURL == "" {
			continue
		}
		entries, err := client.Tracking(ctx, shippingOrderID)
		if err != nil {
			return "", boxtal.Tracking{}, err
		}
		if t, ok := boxtal.FirstTracking(entries); ok {
			return labelURL, t, nil
		}
	}
	if labelURL != "" {
		return labelURL, boxtal.Tracking{}, nil
	}
	return "", boxtal.Tracking{}, errLabelNotReady
}

type labelResult struct {
	LabelURL     string
	TrackingCode string
	TrackingURL  string
}

type labelError struct {
	Status  int
	Message string
	Err     error
	Reason  string
}

func (e *labelError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *labelError) Unwrap() error { return e.Err }

func labelFailure(status int, message string, err error) *labelError {
	return &labelError{Status: status, Message: message, Err: err}
}

func labelBlocked(status int, message, reason string, err error) *labelError {
	return &labelError{Status: status, Message: message, Err: err, Reason: reason}
}

const (
	reasonAddressMissing  = "Adresse de livraison manquante"
	reasonPhoneMissing    = "Téléphone du destinataire manquant"
	reasonBoxtalMissing   = "Boxtal non configuré"
	reasonBoxtalError     = "Boxtal a refusé ou n'a pas répondu, réessayez"
	reasonBoxtalCancelled = "Commande Boxtal annulée, relancez la création de l'étiquette"
)

func createOrderLabel(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), labelRequestTimeout)
	defer cancel()

	res, err := purchaseOrderLabel(ctx, id)
	if err != nil {
		var le *labelError
		if !errors.As(err, &le) {
			le = labelFailure(http.StatusBadGateway, "Could not create label", err)
		}
		if le.Status >= http.StatusInternalServerError && le.Err != nil {
			log.Printf("orders: label for order %d: %v", id, le.Err)
		}
		httpjson.Error(w, le.Status, le.Message)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{
		"ok":           true,
		"labelUrl":     res.LabelURL,
		"trackingCode": res.TrackingCode,
		"trackingUrl":  res.TrackingURL,
	})
}

func purchaseOrderLabel(ctx context.Context, id int64) (labelResult, error) {
	res, err := runLabelPurchase(ctx, id)
	var le *labelError
	if errors.As(err, &le) {
		recordLabelError(id, le.Reason)
	}
	return res, err
}

func recordLabelError(id int64, reason string) {
	if reason == "" {
		return
	}
	pool, err := db.Pool(context.Background())
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE orders SET label_error = $1 WHERE id = $2 AND label_url IS NULL`, reason, id); err != nil {
		log.Printf("orders: record label error for order %d: %v", id, err)
	}
}

func runLabelPurchase(ctx context.Context, id int64) (labelResult, error) {
	pool, err := db.Pool(ctx)
	if err != nil {
		return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("db pool: %w", err))
	}

	var shippingOrderID, labelURL, trackingCode *string
	var name, line1, line2, zip, city, country, phone, email *string
	var amountCents *int32
	err = pool.QueryRow(ctx, `
		SELECT o.shipping_order_id, o.label_url, o.tracking_code, o.shipping_name, o.shipping_line1, o.shipping_line2, o.shipping_postal_code,
			o.shipping_city, o.shipping_country, o.shipping_phone, c.email, o.amount_cents
		FROM orders o JOIN customers c ON c.id = o.customer_id
		WHERE o.id = $1
	`, id).Scan(&shippingOrderID, &labelURL, &trackingCode, &name, &line1, &line2, &zip, &city, &country, &phone, &email, &amountCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return labelResult{}, labelFailure(http.StatusNotFound, "Commande introuvable", nil)
	}
	if err != nil {
		return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("lookup: %w", err))
	}
	if shippingOrderID != nil && labelURL != nil && trackingCode != nil {
		return labelResult{}, labelFailure(http.StatusConflict, "Étiquette déjà créée", nil)
	}
	if shippingOrderID == nil && (line1 == nil || zip == nil || city == nil || country == nil) {
		return labelResult{}, labelBlocked(http.StatusConflict, reasonAddressMissing, reasonAddressMissing, nil)
	}
	if shippingOrderID == nil && strings.TrimSpace(strOrEmpty(phone)) == "" {
		return labelResult{}, labelBlocked(http.StatusConflict, reasonPhoneMissing, reasonPhoneMissing, nil)
	}

	client, err := newBoxtalClient()
	if err != nil {
		if errors.Is(err, boxtal.ErrNotConfigured) {
			return labelResult{}, labelBlocked(http.StatusConflict, reasonBoxtalMissing, reasonBoxtalMissing, nil)
		}
		return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("boxtal client: %w", err))
	}

	if shippingOrderID != nil && labelURL != nil {
		return refreshOrderTracking(ctx, pool, client, id, *shippingOrderID, *labelURL)
	}

	var shippingID string
	if shippingOrderID != nil {
		shippingID = *shippingOrderID
	} else {
		var declared float64
		if amountCents != nil {
			declared = float64(*amountCents) / 100
		}
		created, err := client.CreateShippingOrder(ctx, boxtal.OrderRequest{
			OfferCode:     boxtalOfferCode(),
			From:          senderAddress(),
			To:            recipientAddress(strOrEmpty(name), *line1, strOrEmpty(line2), *zip, *city, *country, strOrEmpty(email), strings.TrimSpace(strOrEmpty(phone))),
			Parcel:        defaultParcel(),
			DeclaredValue: declared,
			Currency:      "EUR",
			Description:   "Box créative MyHobbees",
			ExternalID:    "order-" + strconv.FormatInt(id, 10),
		})
		if err != nil {
			return labelResult{}, labelBlocked(http.StatusBadGateway, "Could not create label", reasonBoxtalError, fmt.Errorf("boxtal order: %w", err))
		}
		shippingID = created.ID

		tag, err := pool.Exec(ctx, `
			UPDATE orders SET shipping_order_id = $1, label_error = NULL WHERE id = $2 AND shipping_order_id IS NULL
		`, shippingID, id)
		if err != nil {
			cancelBoxtalOrder(client, id, shippingID)
			return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("store shipping order (boxtal %s): %w", shippingID, err))
		}
		if tag.RowsAffected() == 0 {
			cancelBoxtalOrder(client, id, shippingID)
			return labelResult{}, labelFailure(http.StatusConflict, "Étiquette déjà en cours de création", nil)
		}
	}

	label, tracking, err := waitForLabel(ctx, client, shippingID)
	if errors.Is(err, errLabelNotReady) {
		if boxtalOrderCancelled(ctx, client, shippingID) {
			if _, err := pool.Exec(ctx, `
				UPDATE orders SET shipping_order_id = NULL WHERE id = $1 AND label_url IS NULL AND shipping_order_id = $2
			`, id, shippingID); err != nil {
				return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("reset cancelled boxtal order %s: %w", shippingID, err))
			}
			return labelResult{}, labelBlocked(http.StatusConflict, reasonBoxtalCancelled, reasonBoxtalCancelled, nil)
		}
		pool.Exec(ctx, `UPDATE orders SET label_error = NULL WHERE id = $1 AND label_url IS NULL`, id)
		return labelResult{}, labelFailure(http.StatusConflict, "Étiquette en cours de génération, réessayez dans quelques instants", nil)
	}
	if err != nil {
		return labelResult{}, labelBlocked(http.StatusBadGateway, "Could not create label", reasonBoxtalError, fmt.Errorf("boxtal label (boxtal %s): %w", shippingID, err))
	}

	tag, err := pool.Exec(ctx, `
		UPDATE orders SET tracking_code = COALESCE($1, tracking_code), tracking_url = COALESCE($2, tracking_url), label_url = $3, label_error = NULL
		WHERE id = $4 AND (label_url IS NULL OR label_url = $3)
	`, nullIfEmpty(tracking.TrackingNumber), nullIfEmpty(tracking.PackageTrackingURL), label, id)
	if err != nil {
		return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("store label (boxtal %s): %w", shippingID, err))
	}
	if tag.RowsAffected() == 0 {
		return labelResult{}, labelFailure(http.StatusConflict, "Étiquette déjà créée", nil)
	}

	return labelResult{LabelURL: label, TrackingCode: tracking.TrackingNumber, TrackingURL: tracking.PackageTrackingURL}, nil
}

func boxtalOrderCancelled(ctx context.Context, client *boxtal.Client, shippingOrderID string) bool {
	order, err := client.GetShippingOrder(ctx, shippingOrderID)
	if err != nil {
		log.Printf("orders: boxtal order status %s: %v", shippingOrderID, err)
		return false
	}
	return strings.EqualFold(order.Status, "CANCELLED")
}

func refreshOrderTracking(ctx context.Context, pool *pgxpool.Pool, client *boxtal.Client, id int64, shippingID, label string) (labelResult, error) {
	entries, err := client.Tracking(ctx, shippingID)
	if err != nil {
		return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("boxtal tracking (boxtal %s): %w", shippingID, err))
	}
	var tracking boxtal.Tracking
	if t, ok := boxtal.FirstTracking(entries); ok {
		tracking = t
		if _, err := pool.Exec(ctx, `
			UPDATE orders SET tracking_code = $1, tracking_url = $2 WHERE id = $3 AND tracking_code IS NULL
		`, tracking.TrackingNumber, nullIfEmpty(tracking.PackageTrackingURL), id); err != nil {
			return labelResult{}, labelFailure(http.StatusBadGateway, "Could not create label", fmt.Errorf("store tracking (boxtal %s): %w", shippingID, err))
		}
	}
	return labelResult{LabelURL: label, TrackingCode: tracking.TrackingNumber, TrackingURL: tracking.PackageTrackingURL}, nil
}

func cancelBoxtalOrder(client *boxtal.Client, orderID int64, shippingOrderID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := client.CancelShippingOrder(ctx, shippingOrderID); err != nil {
		log.Printf("orders: cancel duplicate boxtal order %s for order %d: %v", shippingOrderID, orderID, err)
	}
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
	newlyShipped, err := markShipped(req.Context(), pool, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpjson.Error(w, http.StatusNotFound, "Commande introuvable")
			return
		}
		log.Printf("orders: mark shipped %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update order")
		return
	}
	afterOrderShipped(req.Context(), pool, id, newlyShipped)
	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

type execer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func markShipped(ctx context.Context, q execer, id int64) (bool, error) {
	var newly bool
	err := q.QueryRow(ctx, `
		UPDATE orders o SET shipped_at = COALESCE(o.shipped_at, now())
		FROM (SELECT id, shipped_at IS NULL AS was_pending FROM orders WHERE id = $1 FOR UPDATE) prev
		WHERE o.id = prev.id
		RETURNING prev.was_pending
	`, id).Scan(&newly)
	return newly, err
}
