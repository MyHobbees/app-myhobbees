package routes

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	forumMaxTitleLen         = 120
	forumMaxTopicBodyLen     = 5000
	forumMaxCommentLen       = 2000
	forumMaxImages           = 4
	forumMaxUploadBytes      = 10 * 1024 * 1024
	forumPageSize            = 20
	forumTopicsPerHour       = 10
	forumCommentsPerHour     = 60
	forumReportHideThreshold = 3
	forumMaxReportDetails    = 1000
)

var (
	errReplyParentMissing = errors.New("parent comment not found")
	errReplyTooDeep       = errors.New("replies are limited to one level")
)

var forumUploadExtensions = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

// --- Tagging ---

func resolveTopicTag(lastCompleted, lastShipped *int) *int {
	if lastCompleted != nil {
		return lastCompleted
	}
	return lastShipped
}

// --- Suspension ---

func suspensionActive(until *time.Time, now time.Time) bool {
	return until != nil && until.After(now)
}

// --- Rate limit ---

func rateLimitReached(count, limit int) bool {
	return count >= limit
}

// --- Reports ---

var forumReportReasons = map[string]bool{"spam": true, "inappropriate": true, "harassment": true, "other": true}

func reportReachesThreshold(openReports int) bool {
	return openReports >= forumReportHideThreshold
}

func validateReportInput(targetType string, targetID int, reason, details string) string {
	switch {
	case targetType != "topic" && targetType != "comment":
		return "targetType doit être \"topic\" ou \"comment\""
	case targetID <= 0:
		return "targetId invalide"
	case !forumReportReasons[reason]:
		return "reason invalide"
	case len([]rune(details)) > forumMaxReportDetails:
		return fmt.Sprintf("details limités à %d caractères", forumMaxReportDetails)
	}
	return ""
}

// --- Reply depth ---

type commentRef struct {
	TopicID  int
	ParentID *int
	Status   string
}

func checkReplyParent(parent *commentRef, topicID int) error {
	if parent == nil || parent.TopicID != topicID || parent.Status != "visible" {
		return errReplyParentMissing
	}
	if parent.ParentID != nil {
		return errReplyTooDeep
	}
	return nil
}

// --- Validation ---

func forumUploadPrefix(userID int) string {
	return fmt.Sprintf("forum/%d/", userID)
}

func ownedUploadKey(key string, userID int) bool {
	prefix := forumUploadPrefix(userID)
	return strings.HasPrefix(key, prefix) && len(key) > len(prefix) && !strings.Contains(key, "..")
}

func validateTopicInput(title, body string, imageKeys []string, userID int) string {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	switch {
	case title == "":
		return "Titre manquant"
	case len([]rune(title)) > forumMaxTitleLen:
		return "Titre trop long"
	case body == "":
		return "Texte manquant"
	case len([]rune(body)) > forumMaxTopicBodyLen:
		return "Texte trop long"
	case len(imageKeys) > forumMaxImages:
		return "4 images maximum"
	}
	for _, key := range imageKeys {
		if !ownedUploadKey(key, userID) {
			return "Image invalide"
		}
	}
	return ""
}

func validateCommentInput(body string, imageKey *string, userID int) string {
	body = strings.TrimSpace(body)
	switch {
	case body == "":
		return "Texte manquant"
	case len([]rune(body)) > forumMaxCommentLen:
		return "Texte trop long"
	case imageKey != nil && !ownedUploadKey(*imageKey, userID):
		return "Image invalide"
	}
	return ""
}

func validateUploadInput(contentType string, size int64) (string, string) {
	ext, ok := forumUploadExtensions[contentType]
	switch {
	case !ok:
		return "", "Format d'image non supporté (jpeg, png ou webp)"
	case size <= 0 || size > forumMaxUploadBytes:
		return "", "Image trop lourde (10 Mo maximum)"
	}
	return ext, ""
}

// --- Cursor ---

type forumCursor struct {
	Likes     int       `json:"l"`
	CreatedAt time.Time `json:"c"`
	ID        int       `json:"i"`
}

func encodeCursor(c forumCursor) string {
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(s string) (*forumCursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	var c forumCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.ID <= 0 || c.CreatedAt.IsZero() {
		return nil, errors.New("invalid cursor")
	}
	return &c, nil
}

// --- Comment tree ---

type forumAuthor struct {
	ID          int     `json:"id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"displayName"`
	AvatarKey   *string `json:"avatarKey"`
}

type forumCommentNode struct {
	ID         int                 `json:"id"`
	ParentID   *int                `json:"parentId"`
	Author     forumAuthor         `json:"author"`
	Body       string              `json:"body"`
	ImageKey   *string             `json:"imageKey"`
	ImageURL   string              `json:"imageUrl,omitempty"`
	Status     string              `json:"status"`
	LikesCount int                 `json:"likesCount"`
	LikedByMe  bool                `json:"likedByMe"`
	CreatedAt  time.Time           `json:"createdAt"`
	Replies    []*forumCommentNode `json:"replies"`
}

func buildCommentTree(flat []*forumCommentNode) []*forumCommentNode {
	byID := make(map[int]*forumCommentNode, len(flat))
	for _, c := range flat {
		c.Replies = []*forumCommentNode{}
		byID[c.ID] = c
	}
	roots := []*forumCommentNode{}
	for _, c := range flat {
		if c.ParentID == nil {
			roots = append(roots, c)
			continue
		}
		if parent, ok := byID[*c.ParentID]; ok {
			parent.Replies = append(parent.Replies, c)
		}
	}
	return roots
}
