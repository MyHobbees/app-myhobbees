package routes

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/media"
)

const (
	tutorialVideoTTL    = 4 * time.Hour
	tutorialDownloadTTL = 24 * time.Hour

	statusNotStarted = "not_started"
	statusInProgress = "in_progress"
	statusCompleted  = "completed"
)

var errTutorialNotFound = errors.New("tutorial not found")

type catalogueTheme struct {
	Theme string `json:"theme"`
}

type catalogueBoxPlan struct {
	ID          int          `json:"id"`
	Theme       string       `json:"theme"`
	Level       int          `json:"level"`
	Slug        string       `json:"slug"`
	Name        string       `json:"name"`
	Description *string      `json:"description"`
	MyRating    *myBoxRating `json:"myRating"`
}

type myBoxRating struct {
	Stars   int     `json:"stars"`
	Comment *string `json:"comment"`
}

type catalogueTutorial struct {
	ID          int     `json:"id"`
	BoxPlanID   int     `json:"boxPlanId"`
	Position    int     `json:"position"`
	Title       string  `json:"title"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	DurationSec *int    `json:"durationSec"`
	XP          int     `json:"xp"`
	StepsCount  int     `json:"stepsCount"`
	Status      string  `json:"status"`
}

type catalogueResponse struct {
	Locked    bool                `json:"locked"`
	Themes    []catalogueTheme    `json:"themes"`
	BoxPlans  []catalogueBoxPlan  `json:"boxPlans"`
	Tutorials []catalogueTutorial `json:"tutorials"`
}

type tutorialStep struct {
	ID            int     `json:"id"`
	Position      int     `json:"position"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	VideoStartSec *int    `json:"videoStartSec"`
	Completed     bool    `json:"completed"`
}

type tutorialMaterial struct {
	ID       int    `json:"id"`
	Position int    `json:"position"`
	Label    string `json:"label"`
}

type tutorialProgress struct {
	Status           string     `json:"status"`
	CompletedStepIDs []int64    `json:"completedStepIds"`
	StartedAt        *time.Time `json:"startedAt"`
	CompletedAt      *time.Time `json:"completedAt"`
}

type signedVideo struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type tutorialDetail struct {
	ID          int                `json:"id"`
	BoxPlanID   int                `json:"boxPlanId"`
	Position    int                `json:"position"`
	Title       string             `json:"title"`
	Slug        string             `json:"slug"`
	Description *string            `json:"description"`
	DurationSec *int               `json:"durationSec"`
	XP          int                `json:"xp"`
	Steps       []tutorialStep     `json:"steps"`
	Materials   []tutorialMaterial `json:"materials"`
	Progress    tutorialProgress   `json:"progress"`
	Video       *signedVideo       `json:"video"`
}

func progressStatus(hasRow bool, completedAt *time.Time) string {
	switch {
	case completedAt != nil:
		return statusCompleted
	case hasRow:
		return statusInProgress
	default:
		return statusNotStarted
	}
}

func readyVideoKey(keyMP4, assetStatus *string) string {
	if keyMP4 == nil || assetStatus == nil || *assetStatus != "ready" {
		return ""
	}
	return *keyMP4
}

func GetCatalogue(w http.ResponseWriter, req *http.Request) {
	userID, ok := appUserID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("catalogue: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	access, ok := loadAccess(w, req.Context(), pool, userID)
	if !ok {
		return
	}
	resp, err := loadCatalogue(req.Context(), pool, userID)
	if err != nil {
		log.Printf("catalogue: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load catalogue")
		return
	}
	resp.Locked = !access.HasAccess
	httpjson.OK(w, http.StatusOK, resp)
}

func GetTutorial(w http.ResponseWriter, req *http.Request) {
	userID, tutorialID, pool, ok := tutorialRequest(w, req)
	if !ok {
		return
	}
	detail, videoKey, err := loadTutorial(req.Context(), pool, userID, tutorialID)
	if errors.Is(err, errTutorialNotFound) {
		httpjson.Error(w, http.StatusNotFound, "Tutorial not found")
		return
	}
	if err != nil {
		log.Printf("tutorial: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load tutorial")
		return
	}
	if videoKey != "" {
		client, ok := mediaClient(w, req)
		if !ok {
			return
		}
		url, expiresAt, err := client.SignVideoURL(videoKey, tutorialVideoTTL)
		if err != nil {
			writeSignError(w, err)
			return
		}
		detail.Video = &signedVideo{URL: url, ExpiresAt: expiresAt}
	}
	httpjson.OK(w, http.StatusOK, detail)
}

func GetTutorialDownload(w http.ResponseWriter, req *http.Request) {
	_, tutorialID, pool, ok := tutorialRequest(w, req)
	if !ok {
		return
	}
	videoKey, err := loadTutorialVideoKey(req.Context(), pool, tutorialID)
	if errors.Is(err, errTutorialNotFound) || (err == nil && videoKey == "") {
		httpjson.Error(w, http.StatusNotFound, "Tutorial video not found")
		return
	}
	if err != nil {
		log.Printf("tutorial download: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load tutorial")
		return
	}
	client, ok := mediaClient(w, req)
	if !ok {
		return
	}
	url, expiresAt, err := client.SignVideoURL(videoKey, tutorialDownloadTTL)
	if err != nil {
		writeSignError(w, err)
		return
	}
	httpjson.OK(w, http.StatusOK, signedVideo{URL: url, ExpiresAt: expiresAt})
}

func writeSignError(w http.ResponseWriter, err error) {
	if errors.Is(err, media.ErrNotConfigured) {
		httpjson.Error(w, http.StatusBadGateway, "Video signing not configured")
		return
	}
	log.Printf("tutorial: sign video: %v", err)
	httpjson.Error(w, http.StatusBadGateway, "Could not sign video URL")
}

func tutorialRequest(w http.ResponseWriter, req *http.Request) (int, int, querier, bool) {
	userID, ok := appUserID(w, req)
	if !ok {
		return 0, 0, nil, false
	}
	parsedID, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 32)
	if err != nil {
		httpjson.Error(w, http.StatusNotFound, "Tutorial not found")
		return 0, 0, nil, false
	}
	tutorialID := int(parsedID)
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("tutorial: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return 0, 0, nil, false
	}
	access, ok := loadAccess(w, req.Context(), pool, userID)
	if !ok {
		return 0, 0, nil, false
	}
	if !access.HasAccess {
		httpjson.Error(w, http.StatusForbidden, "Catalogue access required")
		return 0, 0, nil, false
	}
	return userID, tutorialID, pool, true
}

func loadAccess(w http.ResponseWriter, ctx context.Context, q querier, userID int) (entitlements.Access, bool) {
	access, err := entitlements.CatalogueAccess(ctx, q, int64(userID))
	if errors.Is(err, entitlements.ErrAppUserNotFound) {
		httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
		return access, false
	}
	if err != nil {
		log.Printf("catalogue access: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not compute catalogue access")
		return access, false
	}
	return access, true
}

func loadCatalogue(ctx context.Context, q querier, userID int) (catalogueResponse, error) {
	resp := catalogueResponse{
		Themes:    []catalogueTheme{},
		BoxPlans:  []catalogueBoxPlan{},
		Tutorials: []catalogueTutorial{},
	}

	boxRows, err := q.Query(ctx, `
		SELECT bp.id, bp.theme, bp.level, bp.slug, bp.name, bp.description, br.stars, br.comment
		FROM box_plans bp
		LEFT JOIN box_ratings br ON br.box_plan_id = bp.id AND br.app_user_id = $1
		WHERE EXISTS (SELECT 1 FROM tutorials t WHERE t.box_plan_id = bp.id AND t.status = 'published')
		ORDER BY bp.theme, bp.level
	`, userID)
	if err != nil {
		return resp, err
	}
	defer boxRows.Close()
	seen := map[string]bool{}
	for boxRows.Next() {
		var (
			b             catalogueBoxPlan
			stars         *int
			ratingComment *string
		)
		if err := boxRows.Scan(&b.ID, &b.Theme, &b.Level, &b.Slug, &b.Name, &b.Description, &stars, &ratingComment); err != nil {
			return resp, err
		}
		if stars != nil {
			b.MyRating = &myBoxRating{Stars: *stars, Comment: ratingComment}
		}
		if !seen[b.Theme] {
			seen[b.Theme] = true
			resp.Themes = append(resp.Themes, catalogueTheme{Theme: b.Theme})
		}
		resp.BoxPlans = append(resp.BoxPlans, b)
	}
	if err := boxRows.Err(); err != nil {
		return resp, err
	}

	rows, err := q.Query(ctx, `
		SELECT t.id, t.box_plan_id, t.position, t.title, t.slug, t.description, t.duration_sec, t.xp,
		       (SELECT COUNT(*) FROM tutorial_steps s WHERE s.tutorial_id = t.id),
		       tp.app_user_id IS NOT NULL, tp.completed_at
		FROM tutorials t
		LEFT JOIN tutorial_progress tp ON tp.tutorial_id = t.id AND tp.app_user_id = $1
		WHERE t.status = 'published'
		ORDER BY t.box_plan_id, t.position
	`, userID)
	if err != nil {
		return resp, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			t           catalogueTutorial
			hasProgress bool
			completedAt *time.Time
		)
		if err := rows.Scan(&t.ID, &t.BoxPlanID, &t.Position, &t.Title, &t.Slug, &t.Description,
			&t.DurationSec, &t.XP, &t.StepsCount, &hasProgress, &completedAt); err != nil {
			return resp, err
		}
		t.Status = progressStatus(hasProgress, completedAt)
		resp.Tutorials = append(resp.Tutorials, t)
	}
	return resp, rows.Err()
}

func loadTutorial(ctx context.Context, q querier, userID, tutorialID int) (tutorialDetail, string, error) {
	d := tutorialDetail{Steps: []tutorialStep{}, Materials: []tutorialMaterial{}}
	var (
		keyMP4      *string
		assetStatus *string
	)
	err := q.QueryRow(ctx, `
		SELECT t.id, t.box_plan_id, t.position, t.title, t.slug, t.description, t.duration_sec, t.xp,
		       va.s3_key_mp4, va.status
		FROM tutorials t
		LEFT JOIN video_assets va ON va.id = t.video_asset_id
		WHERE t.id = $1 AND t.status = 'published'
	`, tutorialID).Scan(&d.ID, &d.BoxPlanID, &d.Position, &d.Title, &d.Slug, &d.Description,
		&d.DurationSec, &d.XP, &keyMP4, &assetStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, "", errTutorialNotFound
	}
	if err != nil {
		return d, "", err
	}

	hasProgress := true
	d.Progress = tutorialProgress{CompletedStepIDs: []int64{}}
	err = q.QueryRow(ctx, `
		SELECT completed_step_ids, started_at, completed_at
		FROM tutorial_progress WHERE app_user_id = $1 AND tutorial_id = $2
	`, userID, tutorialID).Scan(&d.Progress.CompletedStepIDs, &d.Progress.StartedAt, &d.Progress.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		hasProgress = false
	} else if err != nil {
		return d, "", err
	}
	d.Progress.Status = progressStatus(hasProgress, d.Progress.CompletedAt)
	done := map[int64]bool{}
	for _, id := range d.Progress.CompletedStepIDs {
		done[id] = true
	}

	stepRows, err := q.Query(ctx, `
		SELECT id, position, title, description, video_start_sec
		FROM tutorial_steps WHERE tutorial_id = $1 ORDER BY position
	`, tutorialID)
	if err != nil {
		return d, "", err
	}
	defer stepRows.Close()
	for stepRows.Next() {
		var s tutorialStep
		if err := stepRows.Scan(&s.ID, &s.Position, &s.Title, &s.Description, &s.VideoStartSec); err != nil {
			return d, "", err
		}
		s.Completed = done[int64(s.ID)]
		d.Steps = append(d.Steps, s)
	}
	if err := stepRows.Err(); err != nil {
		return d, "", err
	}

	matRows, err := q.Query(ctx, `
		SELECT id, position, label FROM tutorial_materials WHERE tutorial_id = $1 ORDER BY position
	`, tutorialID)
	if err != nil {
		return d, "", err
	}
	defer matRows.Close()
	for matRows.Next() {
		var m tutorialMaterial
		if err := matRows.Scan(&m.ID, &m.Position, &m.Label); err != nil {
			return d, "", err
		}
		d.Materials = append(d.Materials, m)
	}
	if err := matRows.Err(); err != nil {
		return d, "", err
	}

	return d, readyVideoKey(keyMP4, assetStatus), nil
}

func loadTutorialVideoKey(ctx context.Context, q querier, tutorialID int) (string, error) {
	var (
		keyMP4      *string
		assetStatus *string
	)
	err := q.QueryRow(ctx, `
		SELECT va.s3_key_mp4, va.status
		FROM tutorials t
		LEFT JOIN video_assets va ON va.id = t.video_asset_id
		WHERE t.id = $1 AND t.status = 'published'
	`, tutorialID).Scan(&keyMP4, &assetStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errTutorialNotFound
	}
	if err != nil {
		return "", err
	}
	return readyVideoKey(keyMP4, assetStatus), nil
}
