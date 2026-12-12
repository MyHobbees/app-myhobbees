package routes

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/media"
)

const (
	avatarMaxBytes      = 5 * 1024 * 1024
	displayNameMaxLen   = 60
	msgUsernameRule     = "Le nom d'utilisateur doit faire 3 à 30 caractères : lettres, chiffres, « . » et « _ »"
	msgUsernameTaken    = "Ce nom d'utilisateur est déjà pris"
	msgDisplayNameRule  = "Le nom affiché est requis (60 caractères maximum)"
	msgAvatarFormatRule = "Format d'image non supporté (jpeg, png ou webp)"
	msgAvatarSizeRule   = "Image trop lourde (5 Mo maximum)"
	msgAvatarKeyInvalid = "Image invalide"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._]{3,30}$`)

func validateUsername(username string) bool {
	return usernamePattern.MatchString(username)
}

func validateDisplayName(name string) bool {
	n := len([]rune(name))
	return n >= 1 && n <= displayNameMaxLen
}

func validateAvatarUpload(contentType string, size int64) (string, string) {
	ext, ok := forumUploadExtensions[contentType]
	switch {
	case !ok:
		return "", msgAvatarFormatRule
	case size <= 0 || size > avatarMaxBytes:
		return "", msgAvatarSizeRule
	}
	return ext, ""
}

func avatarKeyPrefix(userID int64) string {
	return fmt.Sprintf("avatars/%d/", userID)
}

func ownedAvatarKey(key string, userID int64) bool {
	prefix := avatarKeyPrefix(userID)
	return strings.HasPrefix(key, prefix) && len(key) > len(prefix) && !strings.Contains(key, "..")
}

type appProfileResponse struct {
	appUserProfile
	AvatarURL string `json:"avatarUrl"`
}

func appProfileUserID(w http.ResponseWriter, req *http.Request) (int64, bool) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return 0, false
	}
	id, err := strconv.ParseInt(principal.UserID, 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
		return 0, false
	}
	return id, true
}

func writeAppProfile(w http.ResponseWriter, req *http.Request, p appProfileResponse) {
	if p.AvatarKey != nil {
		if client, err := media.FromEnv(req.Context()); err == nil {
			if url, err := client.ImagePublicURL(*p.AvatarKey); err == nil {
				p.AvatarURL = url
			}
		}
	}
	httpjson.OK(w, http.StatusOK, p)
}

func GetMyProfile(w http.ResponseWriter, req *http.Request) {
	userID, ok := appProfileUserID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	var p appProfileResponse
	err = pool.QueryRow(req.Context(), `
		SELECT id::text, email, display_name, username, avatar_key FROM app_users WHERE id = $1
	`, userID).Scan(&p.ID, &p.Email, &p.DisplayName, &p.Username, &p.AvatarKey)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
		return
	}
	if err != nil {
		log.Printf("app profile: load: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load profile")
		return
	}
	writeAppProfile(w, req, p)
}

func UpdateMyProfile(w http.ResponseWriter, req *http.Request) {
	userID, ok := appProfileUserID(w, req)
	if !ok {
		return
	}
	var body struct {
		DisplayName string `json:"displayName"`
		Username    string `json:"username"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	body.DisplayName = strings.TrimSpace(body.DisplayName)
	body.Username = strings.TrimSpace(body.Username)
	if !validateDisplayName(body.DisplayName) {
		httpjson.Error(w, http.StatusBadRequest, msgDisplayNameRule)
		return
	}
	if !validateUsername(body.Username) {
		httpjson.Error(w, http.StatusBadRequest, msgUsernameRule)
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	var p appProfileResponse
	err = pool.QueryRow(req.Context(), `
		UPDATE app_users SET display_name = $2, username = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id::text, email, display_name, username, avatar_key
	`, userID, body.DisplayName, body.Username).Scan(&p.ID, &p.Email, &p.DisplayName, &p.Username, &p.AvatarKey)
	if isUniqueViolation(err) {
		httpjson.Error(w, http.StatusConflict, msgUsernameTaken)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
		return
	}
	if err != nil {
		log.Printf("app profile: update: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update profile")
		return
	}
	writeAppProfile(w, req, p)
}

func PresignMyAvatar(w http.ResponseWriter, req *http.Request) {
	userID, ok := appProfileUserID(w, req)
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
	ext, msg := validateAvatarUpload(body.ContentType, body.Size)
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
		log.Printf("app profile: random key: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not prepare upload")
		return
	}
	key := fmt.Sprintf("%s%s.%s", avatarKeyPrefix(userID), hex.EncodeToString(suffix), ext)

	uploadURL, expiresAt, err := client.PresignImageUpload(req.Context(), key, body.ContentType, body.Size)
	if err != nil {
		if errors.Is(err, media.ErrNotConfigured) {
			httpjson.Error(w, http.StatusBadGateway, "Stockage média non configuré")
			return
		}
		log.Printf("app profile: presign: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not prepare upload")
		return
	}
	response := map[string]any{"key": key, "url": uploadURL, "expiresAt": expiresAt, "contentType": body.ContentType}
	if readURL, err := client.ImagePublicURL(key); err == nil {
		response["readUrl"] = readURL
	}
	httpjson.OK(w, http.StatusOK, response)
}

func CompleteMyAvatar(w http.ResponseWriter, req *http.Request) {
	userID, ok := appProfileUserID(w, req)
	if !ok {
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	if !decodeForumBody(w, req, &body) {
		return
	}
	if !ownedAvatarKey(body.Key, userID) {
		httpjson.Error(w, http.StatusBadRequest, msgAvatarKeyInvalid)
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	var p appProfileResponse
	err = pool.QueryRow(req.Context(), `
		UPDATE app_users SET avatar_key = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id::text, email, display_name, username, avatar_key
	`, userID, body.Key).Scan(&p.ID, &p.Email, &p.DisplayName, &p.Username, &p.AvatarKey)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
		return
	}
	if err != nil {
		log.Printf("app profile: avatar complete: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update avatar")
		return
	}
	writeAppProfile(w, req, p)
}
