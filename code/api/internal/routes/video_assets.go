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
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/media"
)

const (
	maxVideoSizeBytes       = int64(2) << 30
	multipartThresholdBytes = int64(100) << 20
	multipartPartSizeBytes  = int64(100) << 20
	maxVideoFilenameLength  = 255
)

var videoContentTypes = map[string][]string{
	"video/mp4":       {".mp4"},
	"video/quicktime": {".mov"},
}

type videoStorage interface {
	PresignUpload(ctx context.Context, bucketKind, objectKey string) (string, time.Time, error)
	CreateVideoMultipart(ctx context.Context, objectKey, contentType string) (string, error)
	PresignVideoPart(ctx context.Context, objectKey, uploadID string, partNumber int32) (string, time.Time, error)
	CompleteVideoMultipart(ctx context.Context, objectKey, uploadID string, parts []media.CompletedPart) error
	AbortVideoMultipart(ctx context.Context, objectKey, uploadID string) error
	VideoObjectSize(ctx context.Context, objectKey string) (int64, error)
	SignVideoURL(objectKey string, ttl time.Duration) (string, time.Time, error)
}

var newVideoStorage = func(ctx context.Context) (videoStorage, error) {
	return media.FromEnv(ctx)
}

type videoAssetJSON struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	SizeBytes *int64 `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
}

type videoAssetRow struct {
	videoAssetJSON
	key string
}

const videoAssetColumns = `id, status, size_bytes, created_at, s3_key_source`

func scanVideoAsset(row pgx.Row) (videoAssetRow, error) {
	var a videoAssetRow
	var createdAt time.Time
	err := row.Scan(&a.ID, &a.Status, &a.SizeBytes, &createdAt, &a.key)
	a.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return a, err
}

type createVideoAssetBody struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

func (b createVideoAssetBody) validate() string {
	name := strings.TrimSpace(b.Filename)
	if name == "" || len(name) > maxVideoFilenameLength {
		return "Nom de fichier invalide"
	}
	extensions, ok := videoContentTypes[b.ContentType]
	if !ok {
		return "Type de fichier non supporté (video/mp4 ou video/quicktime uniquement)"
	}
	ext := strings.ToLower(path.Ext(name))
	matches := false
	for _, e := range extensions {
		if ext == e {
			matches = true
		}
	}
	if !matches {
		return "L'extension du fichier ne correspond pas à son type"
	}
	if b.SizeBytes <= 0 {
		return "Taille du fichier invalide"
	}
	if b.SizeBytes > maxVideoSizeBytes {
		return "Fichier trop volumineux (2 Go maximum)"
	}
	return ""
}

func sanitizeVideoFilename(name string) string {
	var sb strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteRune('_')
		}
	}
	return sb.String()
}

func newVideoObjectKey(filename string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("videos/%s/%s", hex.EncodeToString(buf), sanitizeVideoFilename(filename)), nil
}

type videoUploadJSON struct {
	Mode      string    `json:"mode"`
	URL       string    `json:"url,omitempty"`
	UploadID  string    `json:"uploadId,omitempty"`
	PartSize  int64     `json:"partSize,omitempty"`
	PartCount int32     `json:"partCount,omitempty"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func VideoAssets() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listVideoAssets)
	r.Post("/", createVideoAsset)
	r.Post("/{id}/parts", presignVideoPart)
	r.Post("/{id}/complete", completeVideoAsset)
	r.Post("/{id}/fail", failVideoAsset)
	r.Get("/{id}/preview-url", previewVideoAsset)
	return r
}

func videoStorageOrError(w http.ResponseWriter, req *http.Request) (videoStorage, bool) {
	storage, err := newVideoStorage(req.Context())
	if err != nil {
		if errors.Is(err, media.ErrNotConfigured) {
			httpjson.Error(w, http.StatusBadGateway, "Stockage média non configuré")
			return nil, false
		}
		log.Printf("video-assets: storage: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Stockage média indisponible")
		return nil, false
	}
	return storage, true
}

func storageError(w http.ResponseWriter, err error, action string) {
	if errors.Is(err, media.ErrNotConfigured) {
		httpjson.Error(w, http.StatusBadGateway, "Stockage média non configuré")
		return
	}
	log.Printf("video-assets: %s: %v", action, err)
	httpjson.Error(w, http.StatusBadGateway, "Erreur du stockage média")
}

func createVideoAsset(w http.ResponseWriter, req *http.Request) {
	var body createVideoAssetBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}

	storage, ok := videoStorageOrError(w, req)
	if !ok {
		return
	}
	key, err := newVideoObjectKey(body.Filename)
	if err != nil {
		log.Printf("video-assets: key: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Impossible de créer la vidéo")
		return
	}

	upload := videoUploadJSON{Mode: "single"}
	if body.SizeBytes > multipartThresholdBytes {
		upload, err = prepareMultipart(req.Context(), storage, key, body.ContentType, body.SizeBytes)
	} else {
		upload.URL, upload.ExpiresAt, err = storage.PresignUpload(req.Context(), "video", key)
	}
	if err != nil {
		storageError(w, err, "presign")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("video-assets: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de créer la vidéo")
		return
	}
	asset, err := scanVideoAsset(pool.QueryRow(req.Context(),
		`INSERT INTO video_assets (s3_key_source) VALUES ($1) RETURNING `+videoAssetColumns, key))
	if err != nil {
		log.Printf("video-assets: insert: %v", err)
		if upload.UploadID != "" {
			_ = storage.AbortVideoMultipart(req.Context(), key, upload.UploadID)
		}
		httpjson.Error(w, http.StatusBadGateway, "Impossible de créer la vidéo")
		return
	}

	httpjson.OK(w, http.StatusCreated, map[string]any{"asset": asset.videoAssetJSON, "upload": upload})
}

func prepareMultipart(ctx context.Context, storage videoStorage, key, contentType string, size int64) (videoUploadJSON, error) {
	uploadID, err := storage.CreateVideoMultipart(ctx, key, contentType)
	if err != nil {
		return videoUploadJSON{}, err
	}
	count := int32((size + multipartPartSizeBytes - 1) / multipartPartSizeBytes)
	return videoUploadJSON{Mode: "multipart", UploadID: uploadID, PartSize: multipartPartSizeBytes, PartCount: count, ExpiresAt: time.Now().Add(72 * time.Hour)}, nil
}

func loadVideoAsset(w http.ResponseWriter, req *http.Request) (videoAssetRow, bool) {
	id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpjson.Error(w, http.StatusBadRequest, "Identifiant invalide")
		return videoAssetRow{}, false
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("video-assets: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de charger la vidéo")
		return videoAssetRow{}, false
	}
	asset, err := scanVideoAsset(pool.QueryRow(req.Context(), `SELECT `+videoAssetColumns+` FROM video_assets WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Vidéo introuvable")
		return videoAssetRow{}, false
	}
	if err != nil {
		log.Printf("video-assets: load: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de charger la vidéo")
		return videoAssetRow{}, false
	}
	return asset, true
}

type completePartBody struct {
	PartNumber int32  `json:"partNumber"`
	ETag       string `json:"etag"`
}

type completeVideoAssetBody struct {
	UploadID string             `json:"uploadId"`
	Parts    []completePartBody `json:"parts"`
}

func (b completeVideoAssetBody) validate() string {
	if b.UploadID == "" {
		if len(b.Parts) > 0 {
			return "uploadId manquant"
		}
		return ""
	}
	if len(b.Parts) == 0 {
		return "Parts manquantes"
	}
	prev := int32(0)
	for _, p := range b.Parts {
		if p.PartNumber <= prev || p.ETag == "" {
			return "Parts invalides"
		}
		prev = p.PartNumber
	}
	return ""
}

func presignVideoPart(w http.ResponseWriter, req *http.Request) {
	var body struct {
		UploadID   string `json:"uploadId"`
		PartNumber int32  `json:"partNumber"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.UploadID == "" {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	maxParts := int32((maxVideoSizeBytes + multipartPartSizeBytes - 1) / multipartPartSizeBytes)
	if body.PartNumber < 1 || body.PartNumber > maxParts {
		httpjson.Error(w, http.StatusBadRequest, "Numéro de partie invalide")
		return
	}
	asset, ok := loadVideoAsset(w, req)
	if !ok {
		return
	}
	if asset.Status != "uploading" {
		httpjson.Error(w, http.StatusConflict, "Cette vidéo n'est plus en cours d'envoi")
		return
	}
	storage, ok := videoStorageOrError(w, req)
	if !ok {
		return
	}
	url, expiresAt, err := storage.PresignVideoPart(req.Context(), asset.key, body.UploadID, body.PartNumber)
	if err != nil {
		storageError(w, err, "presign part")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"url": url, "expiresAt": expiresAt})
}

func markVideoAssetFailed(ctx context.Context, id int64) error {
	pool, err := db.Pool(ctx)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE video_assets SET status = 'failed' WHERE id = $1 AND status = 'uploading'`, id)
	return err
}

func completeVideoAsset(w http.ResponseWriter, req *http.Request) {
	var body completeVideoAssetBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	asset, ok := loadVideoAsset(w, req)
	if !ok {
		return
	}
	if asset.Status == "ready" {
		httpjson.OK(w, http.StatusOK, asset.videoAssetJSON)
		return
	}
	if asset.Status != "uploading" {
		httpjson.Error(w, http.StatusConflict, "Cette vidéo n'est plus en cours d'envoi")
		return
	}

	storage, ok := videoStorageOrError(w, req)
	if !ok {
		return
	}
	if body.UploadID != "" {
		parts := make([]media.CompletedPart, len(body.Parts))
		for i, p := range body.Parts {
			parts[i] = media.CompletedPart{PartNumber: p.PartNumber, ETag: p.ETag}
		}
		if err := storage.CompleteVideoMultipart(req.Context(), asset.key, body.UploadID, parts); err != nil {
			storageError(w, err, "complete multipart")
			return
		}
	}

	size, err := storage.VideoObjectSize(req.Context(), asset.key)
	if errors.Is(err, media.ErrObjectNotFound) {
		httpjson.Error(w, http.StatusConflict, "Fichier introuvable sur le stockage, l'envoi n'est pas terminé")
		return
	}
	if err != nil {
		storageError(w, err, "head")
		return
	}
	if size <= 0 || size > maxVideoSizeBytes {
		if err := markVideoAssetFailed(req.Context(), asset.ID); err != nil {
			log.Printf("video-assets: mark failed: %v", err)
		}
		httpjson.Error(w, http.StatusUnprocessableEntity, "Taille du fichier invalide")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("video-assets: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de finaliser la vidéo")
		return
	}
	updated, err := scanVideoAsset(pool.QueryRow(req.Context(),
		`UPDATE video_assets SET status = 'ready', size_bytes = $2 WHERE id = $1 AND status = 'uploading' RETURNING `+videoAssetColumns,
		asset.ID, size))
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusConflict, "Cette vidéo n'est plus en cours d'envoi")
		return
	}
	if err != nil {
		log.Printf("video-assets: ready: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de finaliser la vidéo")
		return
	}
	httpjson.OK(w, http.StatusOK, updated.videoAssetJSON)
}

func failVideoAsset(w http.ResponseWriter, req *http.Request) {
	var body struct {
		UploadID string `json:"uploadId"`
	}
	if req.Body != nil {
		_ = json.NewDecoder(req.Body).Decode(&body)
	}
	asset, ok := loadVideoAsset(w, req)
	if !ok {
		return
	}
	if asset.Status == "ready" {
		httpjson.Error(w, http.StatusConflict, "Cette vidéo est déjà prête")
		return
	}
	if asset.Status == "uploading" {
		if err := markVideoAssetFailed(req.Context(), asset.ID); err != nil {
			log.Printf("video-assets: mark failed: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Impossible de mettre à jour la vidéo")
			return
		}
		asset.Status = "failed"
	}
	if body.UploadID != "" {
		storage, err := newVideoStorage(req.Context())
		if err != nil {
			log.Printf("video-assets: storage for abort: %v", err)
		} else if err := storage.AbortVideoMultipart(req.Context(), asset.key, body.UploadID); err != nil {
			log.Printf("video-assets: abort multipart: %v", err)
		}
	}
	httpjson.OK(w, http.StatusOK, asset.videoAssetJSON)
}

func previewVideoAsset(w http.ResponseWriter, req *http.Request) {
	asset, ok := loadVideoAsset(w, req)
	if !ok {
		return
	}
	if asset.Status != "ready" {
		httpjson.Error(w, http.StatusConflict, "La vidéo n'est pas prête")
		return
	}
	storage, ok := videoStorageOrError(w, req)
	if !ok {
		return
	}
	url, expiresAt, err := storage.SignVideoURL(asset.key, videoURLTTL)
	if err != nil {
		storageError(w, err, "sign")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"url": url, "expiresAt": expiresAt})
}

type videoAssetListItem struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	Filename  string `json:"filename"`
	SizeBytes *int64 `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
}

func listVideoAssets(w http.ResponseWriter, req *http.Request) {
	status := req.URL.Query().Get("status")
	if status != "" && status != "uploading" && status != "ready" && status != "failed" {
		httpjson.Error(w, http.StatusBadRequest, "Statut invalide")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("video-assets: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de charger les vidéos")
		return
	}
	rows, err := pool.Query(req.Context(), `
		SELECT id, status, s3_key_source, size_bytes, created_at
		FROM video_assets
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC, id DESC
		LIMIT 200`, status)
	if err != nil {
		log.Printf("video-assets: list: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de charger les vidéos")
		return
	}
	defer rows.Close()
	out := []videoAssetListItem{}
	for rows.Next() {
		var item videoAssetListItem
		var key string
		var createdAt time.Time
		if err := rows.Scan(&item.ID, &item.Status, &key, &item.SizeBytes, &createdAt); err != nil {
			log.Printf("video-assets: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Impossible de charger les vidéos")
			return
		}
		item.Filename = path.Base(key)
		item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		log.Printf("video-assets: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Impossible de charger les vidéos")
		return
	}
	httpjson.OK(w, http.StatusOK, out)
}
