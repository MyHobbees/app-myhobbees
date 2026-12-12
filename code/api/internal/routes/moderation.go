package routes

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

const (
	moderationMaxSuspendDays = 365
	moderationMaxReasonLen   = 500
	moderationListLimit      = 50
	moderationReportsLimit   = 200
)

type moderationAuthor struct {
	ID             int        `json:"id"`
	Username       string     `json:"username"`
	DisplayName    string     `json:"displayName"`
	SuspendedUntil *time.Time `json:"suspendedUntil"`
}

type moderationContent struct {
	TargetType string           `json:"targetType"`
	TargetID   int              `json:"targetId"`
	TopicID    int              `json:"topicId"`
	Title      *string          `json:"title"`
	Body       string           `json:"body"`
	Status     string           `json:"status"`
	CreatedAt  time.Time        `json:"createdAt"`
	Restorable bool             `json:"restorable"`
	Author     moderationAuthor `json:"author"`
}

type moderationReasonCount struct {
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

type moderationReportGroup struct {
	moderationContent
	ReportCount     int                     `json:"reportCount"`
	Reasons         []moderationReasonCount `json:"reasons"`
	FirstReportedAt time.Time               `json:"firstReportedAt"`
	LastReportedAt  time.Time               `json:"lastReportedAt"`
}

type moderationActionJSON struct {
	ID         int       `json:"id"`
	AdminID    *int      `json:"adminId"`
	AdminEmail *string   `json:"adminEmail"`
	Action     string    `json:"action"`
	TargetType string    `json:"targetType"`
	TargetID   int       `json:"targetId"`
	Reason     *string   `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

const moderationContentColumns = `
	x.target_type, x.target_id, x.topic_id, x.title, x.body, x.status, x.created_at,
	x.status <> 'visible' AND COALESCE((
		SELECT m.action FROM moderation_actions m
		WHERE m.target_type = x.target_type AND m.target_id = x.target_id AND m.action IN ('hide', 'delete', 'restore')
		ORDER BY m.id DESC LIMIT 1), 'restore') <> 'restore',
	u.id, u.username, u.display_name, u.suspended_until`

const moderationContentFrom = `
	FROM (
		SELECT 'topic' AS target_type, id AS target_id, id AS topic_id, title, body, status, created_at, author_id FROM forum_topics
		UNION ALL
		SELECT 'comment', id, topic_id, NULL, body, status, created_at, author_id FROM forum_comments
	) x
	JOIN app_users u ON u.id = x.author_id`

const moderationContentSelect = `SELECT ` + moderationContentColumns + moderationContentFrom

func (c *moderationContent) scanDest() []any {
	return []any{&c.TargetType, &c.TargetID, &c.TopicID, &c.Title, &c.Body, &c.Status, &c.CreatedAt, &c.Restorable,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &c.Author.SuspendedUntil}
}

func Moderation() chi.Router {
	r := chi.NewRouter()

	r.Get("/reports", listModerationReports)
	r.Get("/feed", listModerationFeed)
	r.Get("/topics/{id}", getModerationTopic)
	r.Get("/users/{id}", getModerationUser)
	r.Get("/actions", listModerationActions)
	r.Post("/actions", applyModerationAction)

	return r
}

func moderationPool(w http.ResponseWriter, req *http.Request) (*pgxpool.Pool, bool) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("moderation: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Base de données indisponible")
		return nil, false
	}
	return pool, true
}

func moderationServerError(w http.ResponseWriter, what string, err error) {
	log.Printf("moderation: %s: %v", what, err)
	httpjson.Error(w, http.StatusInternalServerError, "Erreur serveur")
}

func moderationLimit(req *http.Request) int {
	n, err := strconv.Atoi(req.URL.Query().Get("limit"))
	if err != nil || n < 1 || n > 200 {
		return moderationListLimit
	}
	return n
}

func moderationPathID(w http.ResponseWriter, req *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || id < 1 {
		httpjson.Error(w, http.StatusBadRequest, "Identifiant invalide")
		return 0, false
	}
	return id, true
}

// --- Reports queue ---

func listModerationReports(w http.ResponseWriter, req *http.Request) {
	status := req.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	if status != "open" && status != "actioned" && status != "dismissed" {
		httpjson.Error(w, http.StatusBadRequest, "Statut invalide")
		return
	}
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	ctx := req.Context()

	rows, err := pool.Query(ctx, `
		WITH g AS (
			SELECT target_type, target_id, COUNT(*) AS n, MIN(created_at) AS first_at, MAX(created_at) AS last_at, ARRAY_AGG(reason) AS reasons
			FROM forum_reports
			WHERE status = $1
			GROUP BY target_type, target_id
		)
		SELECT `+moderationContentColumns+`, g.n, g.first_at, g.last_at, g.reasons `+moderationContentFrom+`
		JOIN g ON g.target_type = x.target_type AND g.target_id = x.target_id
		ORDER BY g.last_at DESC, x.target_id DESC
		LIMIT $2`, status, moderationReportsLimit)
	if err != nil {
		moderationServerError(w, "list reports", err)
		return
	}
	defer rows.Close()
	items := []moderationReportGroup{}
	for rows.Next() {
		var g moderationReportGroup
		var reasons []string
		if err := rows.Scan(append(g.scanDest(), &g.ReportCount, &g.FirstReportedAt, &g.LastReportedAt, &reasons)...); err != nil {
			moderationServerError(w, "scan reports", err)
			return
		}
		g.Reasons = []moderationReasonCount{}
		index := map[string]int{}
		for _, reason := range reasons {
			if i, seen := index[reason]; seen {
				g.Reasons[i].Count++
				continue
			}
			index[reason] = len(g.Reasons)
			g.Reasons = append(g.Reasons, moderationReasonCount{Reason: reason, Count: 1})
		}
		items = append(items, g)
	}
	if err := rows.Err(); err != nil {
		moderationServerError(w, "list reports", err)
		return
	}

	var openCount int
	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (SELECT DISTINCT target_type, target_id FROM forum_reports WHERE status = 'open') r
		WHERE (r.target_type = 'topic' AND EXISTS (SELECT 1 FROM forum_topics WHERE id = r.target_id))
		   OR (r.target_type = 'comment' AND EXISTS (SELECT 1 FROM forum_comments WHERE id = r.target_id))`).Scan(&openCount)
	if err != nil {
		moderationServerError(w, "count open reports", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"items": items, "openCount": openCount})
}

// --- Feed ---

func listModerationFeed(w http.ResponseWriter, req *http.Request) {
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	rows, err := pool.Query(req.Context(), moderationContentSelect+` ORDER BY x.created_at DESC, x.target_id DESC LIMIT $1`, moderationLimit(req))
	if err != nil {
		moderationServerError(w, "feed", err)
		return
	}
	defer rows.Close()
	items := []moderationContent{}
	for rows.Next() {
		var c moderationContent
		if err := rows.Scan(c.scanDest()...); err != nil {
			moderationServerError(w, "scan feed", err)
			return
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		moderationServerError(w, "feed", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"items": items})
}

// --- Topic thread ---

func getModerationTopic(w http.ResponseWriter, req *http.Request) {
	topicID, ok := moderationPathID(w, req)
	if !ok {
		return
	}
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	ctx := req.Context()

	var topic moderationContent
	err := pool.QueryRow(ctx, moderationContentSelect+` WHERE x.target_type = 'topic' AND x.target_id = $1`, topicID).Scan(topic.scanDest()...)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Sujet introuvable")
		return
	}
	if err != nil {
		moderationServerError(w, "load topic", err)
		return
	}

	rows, err := pool.Query(ctx, moderationContentSelect+` WHERE x.target_type = 'comment' AND x.topic_id = $1 ORDER BY x.created_at, x.target_id`, topicID)
	if err != nil {
		moderationServerError(w, "load comments", err)
		return
	}
	defer rows.Close()
	comments := []moderationContent{}
	for rows.Next() {
		var c moderationContent
		if err := rows.Scan(c.scanDest()...); err != nil {
			moderationServerError(w, "scan comments", err)
			return
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		moderationServerError(w, "load comments", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"topic": topic, "comments": comments})
}

// --- Member history ---

func getModerationUser(w http.ResponseWriter, req *http.Request) {
	userID, ok := moderationPathID(w, req)
	if !ok {
		return
	}
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	ctx := req.Context()

	var user struct {
		moderationAuthor
		Email     string    `json:"email"`
		CreatedAt time.Time `json:"createdAt"`
	}
	err := pool.QueryRow(ctx, `SELECT id, username, display_name, suspended_until, email, created_at FROM app_users WHERE id = $1`, userID).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.SuspendedUntil, &user.Email, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Membre introuvable")
		return
	}
	if err != nil {
		moderationServerError(w, "load user", err)
		return
	}

	contentRows, err := pool.Query(ctx, moderationContentSelect+` WHERE u.id = $1 ORDER BY x.created_at DESC, x.target_id DESC LIMIT 100`, userID)
	if err != nil {
		moderationServerError(w, "load user content", err)
		return
	}
	defer contentRows.Close()
	content := []moderationContent{}
	for contentRows.Next() {
		var c moderationContent
		if err := contentRows.Scan(c.scanDest()...); err != nil {
			moderationServerError(w, "scan user content", err)
			return
		}
		content = append(content, c)
	}
	if err := contentRows.Err(); err != nil {
		moderationServerError(w, "load user content", err)
		return
	}

	reportRows, err := pool.Query(ctx, `
		SELECT r.id, r.target_type, r.target_id, r.reason, r.details, r.status, r.created_at
		FROM forum_reports r
		WHERE (r.target_type = 'topic' AND r.target_id IN (SELECT id FROM forum_topics WHERE author_id = $1))
		   OR (r.target_type = 'comment' AND r.target_id IN (SELECT id FROM forum_comments WHERE author_id = $1))
		ORDER BY r.created_at DESC
		LIMIT 100`, userID)
	if err != nil {
		moderationServerError(w, "load user reports", err)
		return
	}
	defer reportRows.Close()
	type reportJSON struct {
		ID         int       `json:"id"`
		TargetType string    `json:"targetType"`
		TargetID   int       `json:"targetId"`
		Reason     string    `json:"reason"`
		Details    *string   `json:"details"`
		Status     string    `json:"status"`
		CreatedAt  time.Time `json:"createdAt"`
	}
	reports := []reportJSON{}
	for reportRows.Next() {
		var r reportJSON
		if err := reportRows.Scan(&r.ID, &r.TargetType, &r.TargetID, &r.Reason, &r.Details, &r.Status, &r.CreatedAt); err != nil {
			moderationServerError(w, "scan user reports", err)
			return
		}
		reports = append(reports, r)
	}
	if err := reportRows.Err(); err != nil {
		moderationServerError(w, "load user reports", err)
		return
	}

	sanctions, err := queryModerationActions(ctx, pool, `WHERE m.target_type = 'user' AND m.target_id = $1`, userID, 100)
	if err != nil {
		moderationServerError(w, "load sanctions", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"user": user, "content": content, "reports": reports, "sanctions": sanctions})
}

// --- History ---

func queryModerationActions(ctx context.Context, pool *pgxpool.Pool, where string, arg any, limit int) ([]moderationActionJSON, error) {
	args := []any{}
	if arg != nil {
		args = append(args, arg)
	}
	args = append(args, limit)
	rows, err := pool.Query(ctx, `
		SELECT m.id, m.admin_id, a.email, m.action, m.target_type, m.target_id, m.reason, m.created_at
		FROM moderation_actions m
		LEFT JOIN admins a ON a.id = m.admin_id `+where+`
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []moderationActionJSON{}
	for rows.Next() {
		var a moderationActionJSON
		if err := rows.Scan(&a.ID, &a.AdminID, &a.AdminEmail, &a.Action, &a.TargetType, &a.TargetID, &a.Reason, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func listModerationActions(w http.ResponseWriter, req *http.Request) {
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	where, arg := "", any(nil)
	if t := req.URL.Query().Get("targetType"); t != "" {
		id, err := strconv.Atoi(req.URL.Query().Get("targetId"))
		if err != nil || (t != "topic" && t != "comment" && t != "user") {
			httpjson.Error(w, http.StatusBadRequest, "Cible invalide")
			return
		}
		where = `WHERE m.target_type = '` + t + `' AND m.target_id = $1`
		arg = id
	}
	items, err := queryModerationActions(req.Context(), pool, where, arg, moderationLimit(req))
	if err != nil {
		moderationServerError(w, "list actions", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"items": items})
}

// --- Actions ---

type moderationActionRequest struct {
	Action     string `json:"action"`
	TargetType string `json:"targetType"`
	TargetID   int    `json:"targetId"`
	Reason     string `json:"reason"`
	Days       int    `json:"days"`
}

func validateModerationAction(b moderationActionRequest) string {
	switch b.Action {
	case "hide", "delete", "restore", "dismiss_reports":
		if b.TargetType != "topic" && b.TargetType != "comment" {
			return "Cible invalide pour cette action"
		}
	case "suspend", "unsuspend":
		if b.TargetType != "user" {
			return "Cible invalide pour cette action"
		}
	default:
		return "Action invalide"
	}
	if b.TargetID < 1 {
		return "Identifiant de cible invalide"
	}
	if b.Reason == "" {
		return "Motif requis"
	}
	if len(b.Reason) > moderationMaxReasonLen {
		return "Motif trop long"
	}
	if b.Action == "suspend" && (b.Days < 1 || b.Days > moderationMaxSuspendDays) {
		return "Durée de suspension invalide"
	}
	return ""
}

func applyModerationAction(w http.ResponseWriter, req *http.Request) {
	principal, ok := auth.PrincipalFrom(req.Context())
	adminID, err := strconv.Atoi(principal.Subject)
	if !ok || err != nil {
		httpjson.Error(w, http.StatusForbidden, "Forbidden")
		return
	}
	var body moderationActionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<16)).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps de requête invalide")
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if msg := validateModerationAction(body); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	pool, ok := moderationPool(w, req)
	if !ok {
		return
	}
	ctx := req.Context()

	tx, err := pool.Begin(ctx)
	if err != nil {
		moderationServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admins WHERE id = $1)`, adminID).Scan(&exists); err != nil {
		moderationServerError(w, "verify admin", err)
		return
	}
	if !exists {
		httpjson.Error(w, http.StatusForbidden, "Forbidden")
		return
	}

	status, msg, err := runModerationAction(ctx, tx, adminID, body)
	if err != nil {
		moderationServerError(w, body.Action, err)
		return
	}
	if status != http.StatusOK {
		httpjson.Error(w, status, msg)
		return
	}

	var created moderationActionJSON
	err = tx.QueryRow(ctx, `
		INSERT INTO moderation_actions (admin_id, action, target_type, target_id, reason)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, admin_id, action, target_type, target_id, reason, created_at`,
		adminID, body.Action, body.TargetType, body.TargetID, body.Reason).
		Scan(&created.ID, &created.AdminID, &created.Action, &created.TargetType, &created.TargetID, &created.Reason, &created.CreatedAt)
	if err != nil {
		moderationServerError(w, "record action", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		moderationServerError(w, "commit", err)
		return
	}
	notifyModerationAction(ctx, pool, body)
	httpjson.OK(w, http.StatusOK, created)
}

func runModerationAction(ctx context.Context, tx pgx.Tx, adminID int, b moderationActionRequest) (int, string, error) {
	switch b.Action {
	case "suspend":
		tag, err := tx.Exec(ctx, `UPDATE app_users SET suspended_until = NOW() + make_interval(days => $2), updated_at = NOW() WHERE id = $1`, b.TargetID, b.Days)
		return affected(tag, err, "Membre introuvable")
	case "unsuspend":
		tag, err := tx.Exec(ctx, `UPDATE app_users SET suspended_until = NULL, updated_at = NOW() WHERE id = $1 AND suspended_until > NOW()`, b.TargetID)
		if err == nil && tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_users WHERE id = $1)`, b.TargetID).Scan(&exists); err != nil {
				return 0, "", err
			}
			if exists {
				return http.StatusConflict, "Le membre n'est pas suspendu", nil
			}
		}
		return affected(tag, err, "Membre introuvable")
	case "dismiss_reports":
		tag, err := tx.Exec(ctx, `
			UPDATE forum_reports SET status = 'dismissed', handled_by = $3, handled_at = NOW()
			WHERE target_type = $1 AND target_id = $2 AND status = 'open'`, b.TargetType, b.TargetID, adminID)
		return affected(tag, err, "Aucun signalement ouvert")
	}
	return setModerationStatus(ctx, tx, adminID, b)
}

func affected(tag pgconn.CommandTag, err error, notFound string) (int, string, error) {
	if err != nil {
		return 0, "", err
	}
	if tag.RowsAffected() == 0 {
		return http.StatusNotFound, notFound, nil
	}
	return http.StatusOK, "", nil
}

func setModerationStatus(ctx context.Context, tx pgx.Tx, adminID int, b moderationActionRequest) (int, string, error) {
	table := "forum_topics"
	if b.TargetType == "comment" {
		table = "forum_comments"
	}
	var current string
	var topicID int
	topicExpr := "id"
	if b.TargetType == "comment" {
		topicExpr = "topic_id"
	}
	err := tx.QueryRow(ctx, `SELECT status, `+topicExpr+` FROM `+table+` WHERE id = $1 FOR UPDATE`, b.TargetID).Scan(&current, &topicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "Contenu introuvable", nil
	}
	if err != nil {
		return 0, "", err
	}

	next := map[string]string{"hide": "hidden", "delete": "deleted", "restore": "visible"}[b.Action]
	if current == next {
		return http.StatusConflict, "Contenu déjà dans cet état", nil
	}
	if b.Action == "hide" && current != "visible" {
		return http.StatusConflict, "Seul un contenu visible peut être masqué", nil
	}
	if b.Action == "restore" {
		var last string
		err := tx.QueryRow(ctx, `
			SELECT action FROM moderation_actions
			WHERE target_type = $1 AND target_id = $2 AND action IN ('hide', 'delete', 'restore')
			ORDER BY id DESC LIMIT 1`, b.TargetType, b.TargetID).Scan(&last)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && last == "restore") {
			return http.StatusConflict, "Contenu non modéré, rétablissement impossible", nil
		}
		if err != nil {
			return 0, "", err
		}
	}

	extra := ""
	if b.TargetType == "topic" {
		extra = ", updated_at = NOW()"
	}
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET status = $2`+extra+` WHERE id = $1`, b.TargetID, next); err != nil {
		return 0, "", err
	}

	if b.TargetType == "comment" {
		delta := 0
		if current == "visible" {
			delta = -1
		} else if next == "visible" {
			delta = 1
		}
		if delta != 0 {
			if _, err := tx.Exec(ctx, `UPDATE forum_topics SET comments_count = GREATEST(comments_count + $2, 0) WHERE id = $1`, topicID, delta); err != nil {
				return 0, "", err
			}
		}
	}

	if b.Action != "restore" {
		if _, err := tx.Exec(ctx, `
			UPDATE forum_reports SET status = 'actioned', handled_by = $3, handled_at = NOW()
			WHERE target_type = $1 AND target_id = $2 AND status = 'open'`, b.TargetType, b.TargetID, adminID); err != nil {
			return 0, "", err
		}
		if b.TargetType == "topic" {
			if _, err := tx.Exec(ctx, `
				UPDATE forum_reports SET status = 'actioned', handled_by = $2, handled_at = NOW()
				WHERE target_type = 'comment' AND status = 'open'
				  AND target_id IN (SELECT id FROM forum_comments WHERE topic_id = $1)`, b.TargetID, adminID); err != nil {
				return 0, "", err
			}
		}
	}
	return http.StatusOK, "", nil
}
