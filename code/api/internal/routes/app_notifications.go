package routes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/notifications"
)

const notificationsPageSize = 20

type notificationCursor struct {
	ID int `json:"i"`
}

func encodeNotificationCursor(id int) string {
	raw, _ := json.Marshal(notificationCursor{ID: id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeNotificationCursor(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, err
	}
	var c notificationCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return 0, err
	}
	if c.ID <= 0 {
		return 0, errors.New("invalid cursor")
	}
	return c.ID, nil
}

// --- Handlers ---

func listMyNotifications(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	cursor, err := decodeNotificationCursor(req.URL.Query().Get("cursor"))
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "cursor invalide")
		return
	}
	ctx := req.Context()
	items, next, err := notifications.List(ctx, pool, userID, cursor, notificationsPageSize)
	if err != nil {
		notificationsServerError(w, "list", err)
		return
	}
	unread, err := notifications.UnreadCount(ctx, pool, userID)
	if err != nil {
		notificationsServerError(w, "unread count", err)
		return
	}
	var nextCursor *string
	if next > 0 {
		encoded := encodeNotificationCursor(next)
		nextCursor = &encoded
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"items": items, "nextCursor": nextCursor, "unreadCount": unread})
}

type markNotificationsReadBody struct {
	IDs []int `json:"ids"`
	All bool  `json:"all"`
}

func markMyNotificationsRead(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	var body markNotificationsReadBody
	if !decodeForumBody(w, req, &body) {
		return
	}
	if !body.All && len(body.IDs) == 0 {
		httpjson.Error(w, http.StatusBadRequest, "ids ou all requis")
		return
	}
	ctx := req.Context()
	if err := notifications.MarkRead(ctx, pool, userID, body.IDs, body.All); err != nil {
		notificationsServerError(w, "mark read", err)
		return
	}
	unread, err := notifications.UnreadCount(ctx, pool, userID)
	if err != nil {
		notificationsServerError(w, "unread count", err)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"unreadCount": unread})
}

func getMyNotificationPreferences(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	prefs, err := notifications.GetPreferences(req.Context(), pool, userID)
	if err != nil {
		notificationsServerError(w, "get preferences", err)
		return
	}
	httpjson.OK(w, http.StatusOK, prefs)
}

func putMyNotificationPreferences(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := notificationsRequest(w, req)
	if !ok {
		return
	}
	var body struct {
		Shipment  *bool `json:"shipment"`
		Community *bool `json:"community"`
		Reminders *bool `json:"reminders"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	if body.Shipment == nil && body.Community == nil && body.Reminders == nil {
		httpjson.Error(w, http.StatusBadRequest, "Au moins une préférence est requise")
		return
	}
	prefs, err := notifications.SetPreferences(req.Context(), pool, userID, notifications.PreferencesUpdate{
		Shipment: body.Shipment, Community: body.Community, Reminders: body.Reminders,
	})
	if err != nil {
		notificationsServerError(w, "set preferences", err)
		return
	}
	httpjson.OK(w, http.StatusOK, prefs)
}

func notificationsRequest(w http.ResponseWriter, req *http.Request) (int, *pgxpool.Pool, bool) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return 0, nil, false
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return 0, nil, false
	}
	return userID, pool, true
}

func notificationsServerError(w http.ResponseWriter, what string, err error) {
	log.Printf("notifications: %s: %v", what, err)
	httpjson.Error(w, http.StatusInternalServerError, "Erreur serveur")
}

// --- Producers ---

func notifyBestEffort(ctx context.Context, pool *pgxpool.Pool, userID int, t notifications.Type, p notifications.Payload) {
	if _, err := notifications.Notify(context.WithoutCancel(ctx), pool, userID, t, p); err != nil {
		log.Printf("notifications: notify user %d (%s): %v", userID, t, err)
	}
}

func appUserDisplayName(ctx context.Context, pool *pgxpool.Pool, userID int) string {
	var name string
	if err := pool.QueryRow(ctx, `SELECT display_name FROM app_users WHERE id = $1`, userID).Scan(&name); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("notifications: load display name: %v", err)
		}
		return "Quelqu'un"
	}
	return name
}

type replyRecipient struct {
	UserID    int
	ToComment bool
}

func replyRecipients(actor, topicAuthor int, parentAuthor *int) []replyRecipient {
	out := []replyRecipient{}
	if parentAuthor != nil && *parentAuthor != actor {
		out = append(out, replyRecipient{UserID: *parentAuthor, ToComment: true})
	}
	if topicAuthor != actor && (parentAuthor == nil || *parentAuthor != topicAuthor) {
		out = append(out, replyRecipient{UserID: topicAuthor})
	}
	return out
}

func likeRecipient(actor, author int) (int, bool) {
	return author, author != actor
}

func notifyComment(ctx context.Context, pool *pgxpool.Pool, actor, topicID, topicAuthor int, parentAuthor *int, text string) {
	recipients := replyRecipients(actor, topicAuthor, parentAuthor)
	if len(recipients) == 0 {
		return
	}
	name := appUserDisplayName(ctx, pool, actor)
	for _, r := range recipients {
		notifyBestEffort(ctx, pool, r.UserID, notifications.TypeForumReply, notifications.Reply(name, topicID, r.ToComment, text))
	}
}

func notifyLike(ctx context.Context, pool *pgxpool.Pool, actor, author int, targetType string, targetID, topicID int) {
	recipient, ok := likeRecipient(actor, author)
	if !ok {
		return
	}
	name := appUserDisplayName(ctx, pool, actor)
	notifyBestEffort(ctx, pool, recipient, notifications.TypeForumLike, notifications.Like(name, targetType, targetID, topicID))
}

func notifyNewBadges(ctx context.Context, pool *pgxpool.Pool, userID int, badges []gamification.Badge) {
	for _, b := range badges {
		notifyBestEffort(ctx, pool, userID, notifications.TypeBadge, notifications.Badge(b.Title, b.Description))
	}
}

func notifyContentModerated(ctx context.Context, pool *pgxpool.Pool, action, targetType string, targetID int) {
	query := `SELECT author_id, id, title FROM forum_topics WHERE id = $1`
	if targetType == "comment" {
		query = `SELECT author_id, topic_id, body FROM forum_comments WHERE id = $1`
	}
	var authorID, topicID int
	var text string
	if err := pool.QueryRow(ctx, query, targetID).Scan(&authorID, &topicID, &text); err != nil {
		log.Printf("notifications: load moderated content: %v", err)
		return
	}
	payload := notifications.ContentHidden(topicID, text)
	if action == "delete" {
		payload = notifications.ContentDeleted(text)
	}
	notifyBestEffort(ctx, pool, authorID, notifications.TypeModeration, payload)
}

func notifyModerationAction(ctx context.Context, pool *pgxpool.Pool, b moderationActionRequest) {
	switch b.Action {
	case "hide", "delete":
		notifyContentModerated(ctx, pool, b.Action, b.TargetType, b.TargetID)
	case "suspend":
		notifyBestEffort(ctx, pool, b.TargetID, notifications.TypeModeration, notifications.Suspended(b.Days))
	case "unsuspend":
		notifyBestEffort(ctx, pool, b.TargetID, notifications.TypeModeration, notifications.Unsuspended())
	}
}
