package routes

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

type customerSummaryJSON struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Email       string `json:"email,omitempty"`
	CreatedAt   string `json:"createdAt"`
	OrdersCount int    `json:"ordersCount"`
	AmountSpent money  `json:"amountSpent"`
}

type customerOrderJSON struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	ProcessedAt       string   `json:"processedAt"`
	FinancialStatus   string   `json:"financialStatus"`
	FulfillmentStatus string   `json:"fulfillmentStatus"`
	Total             money    `json:"total"`
	Tags              []string `json:"tags"`
}

type customerDetailJSON struct {
	customerSummaryJSON
	Address *addressJSON        `json:"address,omitempty"`
	Orders  []customerOrderJSON `json:"orders"`
}

const customerSummarySelect = `
	SELECT c.id, c.name, c.shipping_name, c.email, c.created_at,
		count(o.id), COALESCE(sum(o.amount_cents), 0), max(o.currency)
	FROM customers c LEFT JOIN orders o ON o.customer_id = c.id
`

func scanCustomerSummary(row pgx.Row) (customerSummaryJSON, error) {
	var id int64
	var name, shippingName, currency *string
	var email string
	var createdAt time.Time
	var count int
	var spent int64
	if err := row.Scan(&id, &name, &shippingName, &email, &createdAt, &count, &spent, &currency); err != nil {
		return customerSummaryJSON{}, err
	}
	cents := int32(spent)
	return customerSummaryJSON{
		ID:          strconv.FormatInt(id, 10),
		Name:        customerDisplayName(name, shippingName, email),
		Email:       email,
		CreatedAt:   formatTime(createdAt),
		OrdersCount: count,
		AmountSpent: toMoney(&cents, currency),
	}, nil
}

// Customers is only ever mounted inside app.go's protected /v1 group.
func Customers() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listCustomers)
	r.Get("/{id}", getCustomer)
	return r
}

func listCustomers(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("customers: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customers")
		return
	}

	rows, err := pool.Query(req.Context(), customerSummarySelect+`GROUP BY c.id ORDER BY c.created_at DESC, c.id DESC LIMIT 200`)
	if err != nil {
		log.Printf("customers: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customers")
		return
	}
	defer rows.Close()

	customers := make([]customerSummaryJSON, 0)
	for rows.Next() {
		c, err := scanCustomerSummary(rows)
		if err != nil {
			log.Printf("customers: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load customers")
			return
		}
		customers = append(customers, c)
	}
	if err := rows.Err(); err != nil {
		log.Printf("customers: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customers")
		return
	}

	httpjson.OK(w, http.StatusOK, customers)
}

func getCustomer(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil || id < 1 {
		httpjson.Error(w, http.StatusNotFound, "Client introuvable")
		return
	}
	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("customers: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
		return
	}

	summary, err := scanCustomerSummary(pool.QueryRow(ctx, customerSummarySelect+`WHERE c.id = $1 GROUP BY c.id`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Client introuvable")
		return
	}
	if err != nil {
		log.Printf("customers: detail: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
		return
	}

	var addr addressRow
	if err := pool.QueryRow(ctx, `
		SELECT shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_country FROM customers WHERE id = $1
	`, id).Scan(&addr.Line1, &addr.Line2, &addr.Zip, &addr.City, &addr.Country); err != nil {
		log.Printf("customers: address: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
		return
	}

	rows, err := pool.Query(ctx, `
		SELECT id, created_at, order_type, label_url, shipped_at, amount_cents, currency
		FROM orders WHERE customer_id = $1 ORDER BY created_at DESC, id DESC
	`, id)
	if err != nil {
		log.Printf("customers: orders query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
		return
	}
	defer rows.Close()

	orders := make([]customerOrderJSON, 0)
	for rows.Next() {
		var oid int64
		var createdAt time.Time
		var orderType string
		var labelURL, currency *string
		var shippedAt *time.Time
		var cents *int32
		if err := rows.Scan(&oid, &createdAt, &orderType, &labelURL, &shippedAt, &cents, &currency); err != nil {
			log.Printf("customers: orders scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
			return
		}
		orders = append(orders, customerOrderJSON{
			ID:                strconv.FormatInt(oid, 10),
			Name:              orderName(oid),
			ProcessedAt:       formatTime(createdAt),
			FinancialStatus:   "PAID",
			FulfillmentStatus: fulfillmentStatus(shippedAt),
			Total:             toMoney(cents, currency),
			Tags:              orderTags(orderType, labelURL, shippedAt),
		})
	}
	if err := rows.Err(); err != nil {
		log.Printf("customers: orders rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load customer")
		return
	}

	httpjson.OK(w, http.StatusOK, customerDetailJSON{customerSummaryJSON: summary, Address: addr.toJSON(), Orders: orders})
}
