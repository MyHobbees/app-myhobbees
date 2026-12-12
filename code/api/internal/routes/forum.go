package routes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/media"
)

type forumTag struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Theme string `json:"theme"`
	Level int    `json:"level"`
}

type forumImage struct {
	Key string `json:"key"`
	URL string `json:"url,omitempty"`
}

type forumTopic struct {
	ID            int          `json:"id"`
	Title         string       `json:"title"`
	Body          string       `json:"body"`
	Status        string       `json:"status"`
	IsPinned      bool         `json:"isPinned"`
	IsStaff       bool         `json:"isStaff"`
	LikesCount    int          `json:"likesCount"`
	CommentsCount int          `json:"commentsCount"`
	LikedByMe     bool         `json:"likedByMe"`
	CreatedAt     time.Time    `json:"createdAt"`
	Tag           *forumTag    `json:"tag"`
	Author        forumAuthor  `json:"author"`
	Images        []forumImage `json:"images"`
}

func Forum() chi.Router {
	r := chi.NewRouter()

	r.Get("/topics", listForumTopics)
	r.Post("/topics", createForumTopic)
	r.Get("/topics/{id}", getForumTopic)
	r.Delete("/topics/{id}", deleteForumTopic)
	r.Post("/topics/{id}/comments", createForumComment)
	r.Delete("/comments/{id}", deleteForumComment)
	r.Put("/likes", func(w http.ResponseWriter, req *http.Request) { setForumLike(w, req, true) })
	r.Delete("/likes", func(w http.ResponseWriter, req *http.Request) { setForumLike(w, req, false) })
	r.Post("/reports", createForumReport)
	r.Post("/uploads", presignForumUpload)

	return r
}

// --- Request context ---

func forumUserID(w http.ResponseWriter, req *http.Request) (int, bool) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return 0, false
	}
	id, err := strconv.Atoi(principal.UserID)
	if err != nil {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid token")
		return 0, false
	}
	return id, true
}

func forumPool(w http.ResponseWriter, req *http.Request) (*pgxpool.Pool, bool) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("forum: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Base de données indisponible")
		return nil, false
	}
	return pool, true
}

func forumServerError(w http.ResponseWriter, what string, err error) {
	log.Printf("forum: %s: %v", what, err)
	httpjson.Error(w, http.StatusInternalServerError, "Erreur serveur")
}

func forumWriter(w http.ResponseWriter, req *http.Request) (int, *pgxpool.Pool, bool) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return 0, nil, false
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return 0, nil, false
	}
	var until *time.Time
	err := pool.QueryRow(req.Context(), `SELECT suspended_until FROM app_users WHERE id = $1`, userID).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid token")
		return 0, nil, false
	}
	if err != nil {
		forumServerError(w, "load user", err)
		return 0, nil, false
	}
	if suspensionActive(until, time.Now()) {
		httpjson.OK(w, http.StatusForbidden, map[string]any{
			"error":          "Compte suspendu",
			"suspendedUntil": until,
		})
		return 0, nil, false
	}
	return userID, pool, true
}

func decodeForumBody(w http.ResponseWriter, req *http.Request, dst any) bool {
	if err := json.NewDecoder(req.Body).Decode(dst); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return false
	}
	return true
}

func forumPathID(w http.ResponseWriter, req *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil || id <= 0 {
		httpjson.Error(w, http.StatusNotFound, "Introuvable")
		return 0, false
	}
	return id, true
}

func forumImageURLer(ctx context.Context) func(key string) string {
	client, err := media.FromEnv(ctx)
	if err != nil {
		return func(string) string { return "" }
	}
	return func(key string) string {
		url, err := client.ImagePublicURL(key)
		if err != nil {
			return ""
		}
		return url
	}
}

// --- Topics ---

const forumTopicSelect = `
	SELECT t.id, t.title, t.body, t.status, t.is_pinned, t.is_staff, t.likes_count, t.comments_count, t.created_at,
	       bp.id, bp.name, bp.theme, bp.level,
	       u.id, u.username, u.display_name, u.avatar_key,
	       COALESCE((SELECT array_agg(i.s3_key ORDER BY i.position) FROM forum_topic_images i WHERE i.topic_id = t.id), '{}'),
	       EXISTS (SELECT 1 FROM forum_likes l WHERE l.app_user_id = $1 AND l.target_type = 'topic' AND l.target_id = t.id)
	FROM forum_topics t
	JOIN app_users u ON u.id = t.author_id
	LEFT JOIN box_plans bp ON bp.id = t.box_plan_id`

func scanForumTopic(row pgx.Row, imageURL func(string) string) (forumTopic, error) {
	var (
		t                 forumTopic
		tagID, tagLevel   *int
		tagName, tagTheme *string
		keys              []string
	)
	err := row.Scan(&t.ID, &t.Title, &t.Body, &t.Status, &t.IsPinned, &t.IsStaff, &t.LikesCount, &t.CommentsCount, &t.CreatedAt,
		&tagID, &tagName, &tagTheme, &tagLevel,
		&t.Author.ID, &t.Author.Username, &t.Author.DisplayName, &t.Author.AvatarKey,
		&keys, &t.LikedByMe)
	if err != nil {
		return t, err
	}
	if tagID != nil {
		t.Tag = &forumTag{ID: *tagID, Name: *tagName, Theme: *tagTheme, Level: *tagLevel}
	}
	t.Images = make([]forumImage, 0, len(keys))
	for _, key := range keys {
		t.Images = append(t.Images, forumImage{Key: key, URL: imageURL(key)})
	}
	return t, nil
}

func listForumTopics(w http.ResponseWriter, req *http.Request) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return
	}

	query := req.URL.Query()
	sort := query.Get("sort")
	if sort == "" {
		sort = "recent"
	}
	if sort != "recent" && sort != "popular" {
		httpjson.Error(w, http.StatusBadRequest, "sort doit être \"recent\" ou \"popular\"")
		return
	}
	cursor, err := decodeCursor(query.Get("cursor"))
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "cursor invalide")
		return
	}

	sql := forumTopicSelect + ` WHERE (t.status = 'visible' OR t.author_id = $1)`
	args := []any{userID}
	if raw := query.Get("tag"); raw != "" {
		tag, err := strconv.Atoi(raw)
		if err != nil {
			httpjson.Error(w, http.StatusBadRequest, "tag invalide")
			return
		}
		args = append(args, tag)
		sql += fmt.Sprintf(` AND t.box_plan_id = $%d`, len(args))
	}
	if query.Get("mine") == "true" {
		sql += ` AND t.author_id = $1`
	}
	if cursor != nil {
		if sort == "popular" {
			args = append(args, cursor.Likes, cursor.CreatedAt, cursor.ID)
			sql += fmt.Sprintf(` AND (t.likes_count, t.created_at, t.id) < ($%d, $%d, $%d)`, len(args)-2, len(args)-1, len(args))
		} else {
			args = append(args, cursor.CreatedAt, cursor.ID)
			sql += fmt.Sprintf(` AND (t.created_at, t.id) < ($%d, $%d)`, len(args)-1, len(args))
		}
	}
	if sort == "popular" {
		sql += ` ORDER BY t.likes_count DESC, t.created_at DESC, t.id DESC`
	} else {
		sql += ` ORDER BY t.created_at DESC, t.id DESC`
	}
	args = append(args, forumPageSize+1)
	sql += fmt.Sprintf(` LIMIT $%d`, len(args))

	rows, err := pool.Query(req.Context(), sql, args...)
	if err != nil {
		forumServerError(w, "list topics", err)
		return
	}
	defer rows.Close()

	imageURL := forumImageURLer(req.Context())
	topics := []forumTopic{}
	for rows.Next() {
		t, err := scanForumTopic(rows, imageURL)
		if err != nil {
			forumServerError(w, "scan topic", err)
			return
		}
		topics = append(topics, t)
	}
	if err := rows.Err(); err != nil {
		forumServerError(w, "list topics", err)
		return
	}

	var nextCursor *string
	if len(topics) > forumPageSize {
		topics = topics[:forumPageSize]
		last := topics[len(topics)-1]
		encoded := encodeCursor(forumCursor{Likes: last.LikesCount, CreatedAt: last.CreatedAt, ID: last.ID})
		nextCursor = &encoded
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"items": topics, "nextCursor": nextCursor})
}

func getForumTopic(w http.ResponseWriter, req *http.Request) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return
	}
	topicID, ok := forumPathID(w, req)
	if !ok {
		return
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return
	}

	imageURL := forumImageURLer(req.Context())
	topic, err := scanForumTopic(pool.QueryRow(req.Context(),
		forumTopicSelect+` WHERE t.id = $2 AND (t.status = 'visible' OR t.author_id = $1)`, userID, topicID), imageURL)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Sujet introuvable")
		return
	}
	if err != nil {
		forumServerError(w, "get topic", err)
		return
	}

	rows, err := pool.Query(req.Context(), `
		SELECT c.id, c.parent_id, c.body, c.image_key, c.status, c.likes_count, c.created_at,
		       u.id, u.username, u.display_name, u.avatar_key,
		       EXISTS (SELECT 1 FROM forum_likes l WHERE l.app_user_id = $1 AND l.target_type = 'comment' AND l.target_id = c.id)
		FROM forum_comments c
		JOIN app_users u ON u.id = c.author_id
		WHERE c.topic_id = $2 AND (c.status = 'visible' OR c.author_id = $1
			OR c.id IN (SELECT r.parent_id FROM forum_comments r WHERE r.topic_id = $2 AND r.status = 'visible' AND r.parent_id IS NOT NULL))
		ORDER BY c.created_at, c.id`, userID, topicID)
	if err != nil {
		forumServerError(w, "list comments", err)
		return
	}
	defer rows.Close()

	flat := []*forumCommentNode{}
	for rows.Next() {
		c := &forumCommentNode{}
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Body, &c.ImageKey, &c.Status, &c.LikesCount, &c.CreatedAt,
			&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &c.Author.AvatarKey, &c.LikedByMe); err != nil {
			forumServerError(w, "scan comment", err)
			return
		}
		if c.Status != "visible" && c.Author.ID != userID {
			c.Body, c.ImageKey, c.Author = "", nil, forumAuthor{}
		}
		if c.ImageKey != nil {
			c.ImageURL = imageURL(*c.ImageKey)
		}
		flat = append(flat, c)
	}
	if err := rows.Err(); err != nil {
		forumServerError(w, "list comments", err)
		return
	}

	httpjson.OK(w, http.StatusOK, map[string]any{"topic": topic, "comments": buildCommentTree(flat)})
}

func createForumTopic(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := forumWriter(w, req)
	if !ok {
		return
	}

	var body struct {
		Title     string   `json:"title"`
		Body      string   `json:"body"`
		ImageKeys []string `json:"imageKeys"`
		BoxPlanID *int     `json:"boxPlanId"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	if msg := validateTopicInput(body.Title, body.Body, body.ImageKeys, userID); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}

	ctx := req.Context()
	if tooMany, err := recentCount(ctx, pool, `forum_topics`, userID, forumTopicsPerHour); err != nil {
		forumServerError(w, "topic rate limit", err)
		return
	} else if tooMany {
		httpjson.Error(w, http.StatusTooManyRequests, "Trop de sujets publiés, réessaie plus tard")
		return
	}

	var tag *int
	if body.BoxPlanID != nil {
		owns, err := userOwnsBox(ctx, pool, userID, *body.BoxPlanID)
		if err != nil {
			forumServerError(w, "box ownership", err)
			return
		}
		if !owns {
			httpjson.Error(w, http.StatusBadRequest, "Cette box ne fait pas partie de tes box")
			return
		}
		tag = body.BoxPlanID
	} else {
		var err error
		if tag, err = automaticTopicTag(ctx, pool, userID); err != nil {
			forumServerError(w, "automatic tag", err)
			return
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		forumServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var topicID int
	if err := tx.QueryRow(ctx, `
		INSERT INTO forum_topics (author_id, title, body, box_plan_id)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, strings.TrimSpace(body.Title), strings.TrimSpace(body.Body), tag).Scan(&topicID); err != nil {
		forumServerError(w, "insert topic", err)
		return
	}
	for i, key := range body.ImageKeys {
		if _, err := tx.Exec(ctx, `INSERT INTO forum_topic_images (topic_id, s3_key, position) VALUES ($1, $2, $3)`, topicID, key, i+1); err != nil {
			forumServerError(w, "insert topic image", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		forumServerError(w, "commit", err)
		return
	}

	topic, err := scanForumTopic(pool.QueryRow(ctx, forumTopicSelect+` WHERE t.id = $2`, userID, topicID), forumImageURLer(ctx))
	if err != nil {
		forumServerError(w, "reload topic", err)
		return
	}
	httpjson.OK(w, http.StatusCreated, topic)
}

func deleteForumTopic(w http.ResponseWriter, req *http.Request) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return
	}
	topicID, ok := forumPathID(w, req)
	if !ok {
		return
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return
	}

	tag, err := pool.Exec(req.Context(), `
		UPDATE forum_topics SET status = 'deleted', updated_at = NOW()
		WHERE id = $1 AND author_id = $2 AND status = 'visible'`, topicID, userID)
	if err != nil {
		forumServerError(w, "delete topic", err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusNotFound, "Sujet introuvable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Comments ---

func createForumComment(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := forumWriter(w, req)
	if !ok {
		return
	}
	topicID, ok := forumPathID(w, req)
	if !ok {
		return
	}

	var body struct {
		Body     string  `json:"body"`
		ParentID *int    `json:"parentId"`
		ImageKey *string `json:"imageKey"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	if msg := validateCommentInput(body.Body, body.ImageKey, userID); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}

	ctx := req.Context()
	var topicStatus string
	var topicAuthor int
	err := pool.QueryRow(ctx, `SELECT status, author_id FROM forum_topics WHERE id = $1`, topicID).Scan(&topicStatus, &topicAuthor)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && topicStatus != "visible") {
		httpjson.Error(w, http.StatusNotFound, "Sujet introuvable")
		return
	}
	if err != nil {
		forumServerError(w, "load topic", err)
		return
	}

	var parentAuthor *int
	if body.ParentID != nil {
		var parent *commentRef
		ref := commentRef{}
		var authorID int
		err := pool.QueryRow(ctx, `SELECT topic_id, parent_id, status, author_id FROM forum_comments WHERE id = $1`, *body.ParentID).
			Scan(&ref.TopicID, &ref.ParentID, &ref.Status, &authorID)
		if err == nil {
			parent = &ref
			parentAuthor = &authorID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			forumServerError(w, "load parent", err)
			return
		}
		switch checkReplyParent(parent, topicID) {
		case errReplyParentMissing:
			httpjson.Error(w, http.StatusNotFound, "Commentaire parent introuvable")
			return
		case errReplyTooDeep:
			httpjson.Error(w, http.StatusBadRequest, "On ne peut répondre qu'à un commentaire de premier niveau")
			return
		}
	}

	if tooMany, err := recentCount(ctx, pool, `forum_comments`, userID, forumCommentsPerHour); err != nil {
		forumServerError(w, "comment rate limit", err)
		return
	} else if tooMany {
		httpjson.Error(w, http.StatusTooManyRequests, "Trop de commentaires publiés, réessaie plus tard")
		return
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		forumServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var commentID int
	if err := tx.QueryRow(ctx, `
		INSERT INTO forum_comments (topic_id, author_id, parent_id, body, image_key)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, topicID, userID, body.ParentID, strings.TrimSpace(body.Body), body.ImageKey).Scan(&commentID); err != nil {
		forumServerError(w, "insert comment", err)
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE forum_topics SET comments_count = comments_count + 1 WHERE id = $1`, topicID); err != nil {
		forumServerError(w, "count comment", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		forumServerError(w, "commit", err)
		return
	}
	notifyComment(ctx, pool, userID, topicID, topicAuthor, parentAuthor, body.Body)

	node := &forumCommentNode{Replies: []*forumCommentNode{}}
	err = pool.QueryRow(ctx, `
		SELECT c.id, c.parent_id, c.body, c.image_key, c.status, c.likes_count, c.created_at,
		       u.id, u.username, u.display_name, u.avatar_key
		FROM forum_comments c JOIN app_users u ON u.id = c.author_id WHERE c.id = $1`, commentID).
		Scan(&node.ID, &node.ParentID, &node.Body, &node.ImageKey, &node.Status, &node.LikesCount, &node.CreatedAt,
			&node.Author.ID, &node.Author.Username, &node.Author.DisplayName, &node.Author.AvatarKey)
	if err != nil {
		forumServerError(w, "reload comment", err)
		return
	}
	if node.ImageKey != nil {
		node.ImageURL = forumImageURLer(ctx)(*node.ImageKey)
	}
	httpjson.OK(w, http.StatusCreated, node)
}

func deleteForumComment(w http.ResponseWriter, req *http.Request) {
	userID, ok := forumUserID(w, req)
	if !ok {
		return
	}
	commentID, ok := forumPathID(w, req)
	if !ok {
		return
	}
	pool, ok := forumPool(w, req)
	if !ok {
		return
	}

	ctx := req.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		forumServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var topicID int
	err = tx.QueryRow(ctx, `
		UPDATE forum_comments SET status = 'deleted'
		WHERE id = $1 AND author_id = $2 AND status = 'visible' RETURNING topic_id`, commentID, userID).Scan(&topicID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Commentaire introuvable")
		return
	}
	if err != nil {
		forumServerError(w, "delete comment", err)
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE forum_topics SET comments_count = GREATEST(comments_count - 1, 0) WHERE id = $1`, topicID); err != nil {
		forumServerError(w, "count comment", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		forumServerError(w, "commit", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Likes ---

func setForumLike(w http.ResponseWriter, req *http.Request, liked bool) {
	userID, pool, ok := forumWriter(w, req)
	if !ok {
		return
	}

	var body struct {
		TargetType string `json:"targetType"`
		TargetID   int    `json:"targetId"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	var table string
	switch body.TargetType {
	case "topic":
		table = "forum_topics"
	case "comment":
		table = "forum_comments"
	default:
		httpjson.Error(w, http.StatusBadRequest, "targetType doit être \"topic\" ou \"comment\"")
		return
	}

	ctx := req.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		forumServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var visible bool
	var authorID, likeTopicID int
	visibleSQL := `SELECT status = 'visible', author_id, id FROM forum_topics WHERE id = $1 FOR UPDATE`
	if body.TargetType == "comment" {
		visibleSQL = `SELECT c.status = 'visible' AND t.status = 'visible', c.author_id, c.topic_id FROM forum_comments c
			JOIN forum_topics t ON t.id = c.topic_id WHERE c.id = $1 FOR UPDATE OF c`
	}
	err = tx.QueryRow(ctx, visibleSQL, body.TargetID).Scan(&visible, &authorID, &likeTopicID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !visible) {
		httpjson.Error(w, http.StatusNotFound, "Contenu introuvable")
		return
	}
	if err != nil {
		forumServerError(w, "load target", err)
		return
	}

	var changed int64
	if liked {
		tag, err := tx.Exec(ctx, `
			INSERT INTO forum_likes (app_user_id, target_type, target_id) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, userID, body.TargetType, body.TargetID)
		if err != nil {
			forumServerError(w, "insert like", err)
			return
		}
		changed = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `
			DELETE FROM forum_likes WHERE app_user_id = $1 AND target_type = $2 AND target_id = $3`,
			userID, body.TargetType, body.TargetID)
		if err != nil {
			forumServerError(w, "delete like", err)
			return
		}
		changed = tag.RowsAffected()
	}

	delta := int(changed)
	if !liked {
		delta = -delta
	}
	var likes int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`UPDATE %s SET likes_count = likes_count + $2 WHERE id = $1 RETURNING likes_count`, table),
		body.TargetID, delta).Scan(&likes); err != nil {
		forumServerError(w, "count like", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		forumServerError(w, "commit", err)
		return
	}
	if liked && changed == 1 {
		notifyLike(ctx, pool, userID, authorID, body.TargetType, body.TargetID, likeTopicID)
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"liked": liked, "likesCount": likes})
}

// --- Reports ---

func createForumReport(w http.ResponseWriter, req *http.Request) {
	userID, pool, ok := forumWriter(w, req)
	if !ok {
		return
	}

	var body struct {
		TargetType string `json:"targetType"`
		TargetID   int    `json:"targetId"`
		Reason     string `json:"reason"`
		Details    string `json:"details"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	details := strings.TrimSpace(body.Details)
	if msg := validateReportInput(body.TargetType, body.TargetID, body.Reason, details); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}

	ctx := req.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		forumServerError(w, "begin", err)
		return
	}
	defer tx.Rollback(ctx)

	table := "forum_topics"
	targetSQL := `SELECT author_id, status = 'visible', 0 FROM forum_topics WHERE id = $1 FOR UPDATE`
	if body.TargetType == "comment" {
		table = "forum_comments"
		targetSQL = `SELECT c.author_id, c.status = 'visible' AND t.status = 'visible', c.topic_id FROM forum_comments c
			JOIN forum_topics t ON t.id = c.topic_id WHERE c.id = $1 FOR UPDATE OF c`
	}
	var authorID, commentTopicID int
	var visible bool
	err = tx.QueryRow(ctx, targetSQL, body.TargetID).Scan(&authorID, &visible, &commentTopicID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !visible) {
		httpjson.Error(w, http.StatusNotFound, "Contenu introuvable")
		return
	}
	if err != nil {
		forumServerError(w, "load target", err)
		return
	}
	if authorID == userID {
		httpjson.Error(w, http.StatusForbidden, "Vous ne pouvez pas signaler votre propre contenu")
		return
	}

	var detailsArg *string
	if details != "" {
		detailsArg = &details
	}
	inserted, err := tx.Exec(ctx, `
		INSERT INTO forum_reports (reporter_id, target_type, target_id, reason, details)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (reporter_id, target_type, target_id) DO NOTHING`,
		userID, body.TargetType, body.TargetID, body.Reason, detailsArg)
	if err != nil {
		forumServerError(w, "insert report", err)
		return
	}
	if inserted.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusConflict, "Contenu déjà signalé")
		return
	}

	var open int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT reporter_id) FROM forum_reports
		WHERE target_type = $1 AND target_id = $2 AND status = 'open'
		AND created_at > COALESCE((SELECT MAX(created_at) FROM moderation_actions
			WHERE target_type = $1 AND target_id = $2 AND action = 'restore'), '-infinity')`, body.TargetType, body.TargetID).Scan(&open); err != nil {
		forumServerError(w, "count reports", err)
		return
	}
	autoHidden := false
	if reportReachesThreshold(open) {
		hidden, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET status = 'hidden' WHERE id = $1 AND status = 'visible'`, table), body.TargetID)
		if err != nil {
			forumServerError(w, "hide target", err)
			return
		}
		if hidden.RowsAffected() > 0 {
			autoHidden = true
			if _, err := tx.Exec(ctx, `
				INSERT INTO moderation_actions (admin_id, action, target_type, target_id, reason)
				VALUES (NULL, 'hide', $1, $2, $3)`, body.TargetType, body.TargetID,
				fmt.Sprintf("auto: %d signalements", forumReportHideThreshold)); err != nil {
				forumServerError(w, "log auto hide", err)
				return
			}
			if body.TargetType == "comment" {
				if _, err := tx.Exec(ctx, `UPDATE forum_topics SET comments_count = GREATEST(comments_count - 1, 0) WHERE id = $1`, commentTopicID); err != nil {
					forumServerError(w, "count comment", err)
					return
				}
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		forumServerError(w, "commit", err)
		return
	}
	if autoHidden {
		notifyContentModerated(ctx, pool, "hide", body.TargetType, body.TargetID)
	}
	httpjson.OK(w, http.StatusCreated, map[string]any{"reported": true})
}

// --- Uploads ---

func presignForumUpload(w http.ResponseWriter, req *http.Request) {
	userID, _, ok := forumWriter(w, req)
	if !ok {
		return
	}

	var body struct {
		ContentType string `json:"contentType"`
		Size        int64  `json:"size"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	ext, msg := validateUploadInput(body.ContentType, body.Size)
	if msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}

	client, ok := mediaClient(w, req)
	if !ok {
		return
	}
	suffix := make([]byte, 16)
	if _, err := rand.Read(suffix); err != nil {
		forumServerError(w, "random key", err)
		return
	}
	key := fmt.Sprintf("%s%s.%s", forumUploadPrefix(userID), hex.EncodeToString(suffix), ext)

	uploadURL, expiresAt, err := client.PresignImageUpload(req.Context(), key, body.ContentType, body.Size)
	if err != nil {
		if errors.Is(err, media.ErrNotConfigured) {
			httpjson.Error(w, http.StatusBadGateway, "Stockage média non configuré")
			return
		}
		httpjson.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	response := map[string]any{"key": key, "url": uploadURL, "expiresAt": expiresAt, "contentType": body.ContentType}
	if readURL, err := client.ImagePublicURL(key); err == nil {
		response["readUrl"] = readURL
	}
	httpjson.OK(w, http.StatusOK, response)
}

// --- Queries ---

func recentCount(ctx context.Context, pool *pgxpool.Pool, table string, userID, limit int) (bool, error) {
	var count int
	err := pool.QueryRow(ctx, fmt.Sprintf(
		`SELECT COUNT(*) FROM %s WHERE author_id = $1 AND created_at > NOW() - INTERVAL '1 hour'`, table), userID).Scan(&count)
	return rateLimitReached(count, limit), err
}

func automaticTopicTag(ctx context.Context, pool *pgxpool.Pool, userID int) (*int, error) {
	completed, err := optionalInt(ctx, pool, `
		SELECT t.box_plan_id FROM tutorial_progress tp JOIN tutorials t ON t.id = tp.tutorial_id
		WHERE tp.app_user_id = $1 AND tp.completed_at IS NOT NULL
		ORDER BY tp.completed_at DESC LIMIT 1`, userID)
	if err != nil {
		return nil, err
	}
	shipped, err := optionalInt(ctx, pool, `
		SELECT COALESCE((SELECT oi.box_plan_id FROM order_items oi WHERE oi.order_id = o.id ORDER BY oi.id LIMIT 1), o.box_plan_id)
		FROM orders o JOIN app_users u ON u.customer_id = o.customer_id
		WHERE u.id = $1 AND o.shipped_at IS NOT NULL
		ORDER BY o.shipped_at DESC, o.id DESC LIMIT 1`, userID)
	if err != nil {
		return nil, err
	}
	return resolveTopicTag(completed, shipped), nil
}

func userOwnsBox(ctx context.Context, pool *pgxpool.Pool, userID, boxPlanID int) (bool, error) {
	var owns bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM orders o JOIN app_users u ON u.customer_id = o.customer_id
			WHERE u.id = $1 AND (o.box_plan_id = $2
				OR EXISTS (SELECT 1 FROM order_items oi WHERE oi.order_id = o.id AND oi.box_plan_id = $2))
		) OR EXISTS (
			SELECT 1 FROM tutorial_progress tp JOIN tutorials t ON t.id = tp.tutorial_id
			WHERE tp.app_user_id = $1 AND t.box_plan_id = $2
		)`, userID, boxPlanID).Scan(&owns)
	return owns, err
}

func optionalInt(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) (*int, error) {
	var v int
	err := pool.QueryRow(ctx, sql, args...).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}
