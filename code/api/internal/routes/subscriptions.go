package routes

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

type subscriptionJSON struct {
	ID               string  `json:"id"`
	Status           string  `json:"status"`
	Mode             string  `json:"mode"`
	Theme            *string `json:"theme"`
	CurrentLevel     *int    `json:"currentLevel"`
	CurrentPeriodEnd string  `json:"currentPeriodEnd"`
	CreatedAt        string  `json:"createdAt"`
	Customer         struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"customer"`
	Plan struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	} `json:"plan"`
}

var subscriptionStatuses = map[string]bool{
	"active": true, "trialing": true, "past_due": true, "unpaid": true,
	"canceled": true, "incomplete": true, "incomplete_expired": true, "paused": true,
}

// Subscriptions is only ever mounted inside app.go's protected /v1 group.
func Subscriptions() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listSubscriptions)
	return r
}

func listSubscriptions(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("subscriptions: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscriptions")
		return
	}

	status := req.URL.Query().Get("status")
	if status != "" && !subscriptionStatuses[status] {
		httpjson.Error(w, http.StatusBadRequest, "Invalid status")
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT s.id, s.status, s.theme, s.current_level, s.current_period_end, s.created_at,
			c.name, c.shipping_name, c.email, sp.name, sp.kind
		FROM subscriptions s
		JOIN customers c ON c.id = s.customer_id
		JOIN subscription_plans sp ON sp.id = s.subscription_plan_id
		WHERE ($1 = '' OR s.status = $1)
		ORDER BY s.created_at DESC, s.id DESC
		LIMIT 200
	`, status)
	if err != nil {
		log.Printf("subscriptions: query: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscriptions")
		return
	}
	defer rows.Close()

	subscriptions := make([]subscriptionJSON, 0)
	for rows.Next() {
		var id int64
		var subStatus, email, planName, planKind string
		var theme, name, shippingName *string
		var level int16
		var periodEnd, createdAt time.Time
		if err := rows.Scan(&id, &subStatus, &theme, &level, &periodEnd, &createdAt, &name, &shippingName, &email, &planName, &planKind); err != nil {
			log.Printf("subscriptions: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load subscriptions")
			return
		}
		s := subscriptionJSON{
			ID:               strconv.FormatInt(id, 10),
			Status:           subStatus,
			Mode:             "discovery",
			Theme:            theme,
			CurrentPeriodEnd: formatTime(periodEnd),
			CreatedAt:        formatTime(createdAt),
		}
		if theme != nil {
			s.Mode = "theme"
			l := int(level)
			s.CurrentLevel = &l
		}
		s.Customer.Name = customerDisplayName(name, shippingName, email)
		s.Customer.Email = email
		s.Plan.Name = planName
		s.Plan.Kind = planKind
		subscriptions = append(subscriptions, s)
	}
	if err := rows.Err(); err != nil {
		log.Printf("subscriptions: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load subscriptions")
		return
	}

	httpjson.OK(w, http.StatusOK, subscriptions)
}
