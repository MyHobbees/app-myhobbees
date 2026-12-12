package routes

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/subscription"
)

const myShipmentsLimit = 20

type shipmentBoxJSON struct {
	Name  string `json:"name"`
	Theme string `json:"theme"`
	Level int    `json:"level"`
}

type myShipmentJSON struct {
	ID           string          `json:"id"`
	Box          shipmentBoxJSON `json:"box"`
	Status       string          `json:"status"`
	TrackingCode *string         `json:"trackingCode"`
	TrackingURL  *string         `json:"trackingUrl"`
	ShippedAt    *string         `json:"shippedAt"`
	CreatedAt    string          `json:"createdAt"`
}

type nextShipmentJSON struct {
	Date           string           `json:"date"`
	Box            *shipmentBoxJSON `json:"box"`
	ChangeDeadline string           `json:"changeDeadline"`
	CanChange      bool             `json:"canChange"`
}

type myShipmentsJSON struct {
	NextShipment *nextShipmentJSON `json:"nextShipment"`
	Shipments    []myShipmentJSON  `json:"shipments"`
}

func shipmentStatus(shippedAt *time.Time) string {
	if shippedAt != nil {
		return "shipped"
	}
	return "preparing"
}

func safeTrackingURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	return &trimmed
}

func buildNextShipment(s mySubscription, box *shipmentBoxJSON, now time.Time) *nextShipmentJSON {
	deadline := subscription.ChangeDeadline(s.currentPeriodEnd)
	return &nextShipmentJSON{
		Date:           formatTime(s.currentPeriodEnd),
		Box:            box,
		ChangeDeadline: formatTime(deadline),
		CanChange:      subscription.ValidateChange(s.theme, nil, s.currentPeriodEnd, now) == nil,
	}
}

func getMyShipments(w http.ResponseWriter, req *http.Request) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return
	}
	appUserID, err := strconv.ParseInt(principal.UserID, 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("app shipments: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
		return
	}

	result := myShipmentsJSON{Shipments: []myShipmentJSON{}}

	sub, err := loadMySubscription(req, principal.UserID)
	switch {
	case err == nil:
		var kind string
		if qerr := pool.QueryRow(req.Context(),
			`SELECT sp.kind FROM subscriptions s JOIN subscription_plans sp ON sp.id = s.subscription_plan_id WHERE s.id = $1`,
			sub.id).Scan(&kind); qerr != nil {
			log.Printf("app shipments: plan kind: %v", qerr)
			httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
			return
		}
		if kind == "app_only" {
			break
		}
		var box *shipmentBoxJSON
		if sub.theme != nil {
			level, _ := subscription.RenewalBoxLevel(sub.currentLevel, sub.override)
			var b shipmentBoxJSON
			qerr := pool.QueryRow(req.Context(),
				`SELECT name, theme, level FROM box_plans WHERE theme = $1 AND level = $2 AND active`,
				*sub.theme, level).Scan(&b.Name, &b.Theme, &b.Level)
			if qerr == nil {
				box = &b
			} else if !errors.Is(qerr, pgx.ErrNoRows) {
				log.Printf("app shipments: next box: %v", qerr)
				httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
				return
			}
		}
		result.NextShipment = buildNextShipment(sub, box, time.Now())
	case errors.Is(err, pgx.ErrNoRows):
	default:
		log.Printf("app shipments: load subscription: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT o.id, o.tracking_code, o.tracking_url, o.shipped_at, o.created_at,
			bp.name, bp.theme, bp.level
		FROM orders o
		JOIN app_users u ON u.customer_id = o.customer_id
		JOIN box_plans bp ON bp.id = o.box_plan_id
		WHERE u.id = $1
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $2`, appUserID, myShipmentsLimit)
	if err != nil {
		log.Printf("app shipments: query orders: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var code, rawURL *string
		var shippedAt *time.Time
		var createdAt time.Time
		var box shipmentBoxJSON
		var level int16
		if err := rows.Scan(&id, &code, &rawURL, &shippedAt, &createdAt, &box.Name, &box.Theme, &level); err != nil {
			log.Printf("app shipments: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
			return
		}
		box.Level = int(level)
		item := myShipmentJSON{
			ID:           strconv.FormatInt(id, 10),
			Box:          box,
			Status:       shipmentStatus(shippedAt),
			TrackingCode: code,
			TrackingURL:  safeTrackingURL(rawURL),
			CreatedAt:    formatTime(createdAt),
		}
		if shippedAt != nil {
			s := formatTime(*shippedAt)
			item.ShippedAt = &s
		}
		result.Shipments = append(result.Shipments, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("app shipments: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load shipments")
		return
	}

	httpjson.OK(w, http.StatusOK, result)
}
