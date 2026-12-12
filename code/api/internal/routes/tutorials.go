package routes

import (
	"context"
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

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
)

const (
	maxTutorialSteps     = 100
	maxTutorialMaterials = 100
	maxTutorialXP        = 100000
	positionShift        = 1000

	tutorialLockNamespace int32 = 68
)

type tutorialStepBody struct {
	ID            *int    `json:"id"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	VideoStartSec *int    `json:"videoStartSec"`
}

type tutorialMaterialBody struct {
	Label string `json:"label"`
}

type tutorialBody struct {
	BoxPlanID    int                    `json:"boxPlanId"`
	Title        string                 `json:"title"`
	Description  *string                `json:"description"`
	DurationSec  *int                   `json:"durationSec"`
	XP           int                    `json:"xp"`
	VideoAssetID *int                   `json:"videoAssetId"`
	Steps        []tutorialStepBody     `json:"steps"`
	Materials    []tutorialMaterialBody `json:"materials"`
}

func (b *tutorialBody) validate() string {
	b.Title = strings.TrimSpace(b.Title)
	if b.Title == "" {
		return "Le titre est obligatoire"
	}
	if b.XP < 0 || b.XP > maxTutorialXP {
		return "Les points doivent être un entier positif"
	}
	if b.DurationSec != nil && *b.DurationSec < 0 {
		return "La durée est invalide"
	}
	if len(b.Steps) > maxTutorialSteps {
		return "Trop d'étapes"
	}
	if len(b.Materials) > maxTutorialMaterials {
		return "Trop d'éléments de matériel"
	}
	seen := map[int]bool{}
	for i := range b.Steps {
		s := &b.Steps[i]
		s.Title = strings.TrimSpace(s.Title)
		if s.Title == "" {
			return fmt.Sprintf("Le titre de l'étape %d est obligatoire", i+1)
		}
		if s.VideoStartSec != nil && *s.VideoStartSec < 0 {
			return fmt.Sprintf("Le début vidéo de l'étape %d est invalide", i+1)
		}
		if s.ID != nil {
			if seen[*s.ID] {
				return "Étape en double"
			}
			seen[*s.ID] = true
		}
	}
	for i := range b.Materials {
		b.Materials[i].Label = strings.TrimSpace(b.Materials[i].Label)
		if b.Materials[i].Label == "" {
			return fmt.Sprintf("Le libellé du matériel %d est obligatoire", i+1)
		}
	}
	return ""
}

type adminStepJSON struct {
	ID            int     `json:"id"`
	Position      int     `json:"position"`
	Title         string  `json:"title"`
	Description   *string `json:"description"`
	VideoStartSec *int    `json:"videoStartSec"`
}

type adminMaterialJSON struct {
	ID       int    `json:"id"`
	Position int    `json:"position"`
	Label    string `json:"label"`
}

type adminTutorialJSON struct {
	ID           int                 `json:"id"`
	BoxPlanID    int                 `json:"boxPlanId"`
	Position     int                 `json:"position"`
	Title        string              `json:"title"`
	Slug         string              `json:"slug"`
	Description  *string             `json:"description"`
	DurationSec  *int                `json:"durationSec"`
	XP           int                 `json:"xp"`
	VideoAssetID *int                `json:"videoAssetId"`
	VideoStatus  *string             `json:"videoStatus"`
	Status       string              `json:"status"`
	PublishedAt  *string             `json:"publishedAt"`
	Steps        []adminStepJSON     `json:"steps"`
	Materials    []adminMaterialJSON `json:"materials"`
}

func Tutorials() chi.Router {
	r := chi.NewRouter()
	r.Post("/", createTutorial)
	r.Put("/{id}", updateTutorial)
	r.Delete("/{id}", deleteTutorial)
	r.Post("/{id}/publish", publishTutorial)
	r.Post("/{id}/unpublish", unpublishTutorial)
	return r
}

func tutorialIDParam(w http.ResponseWriter, req *http.Request, name string) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(req, name))
	if err != nil || id <= 0 || id > 2147483647 {
		httpjson.Error(w, http.StatusBadRequest, "Identifiant invalide")
		return 0, false
	}
	return id, true
}

func tutorialFailure(w http.ResponseWriter, action string, err error) {
	log.Printf("tutorials: %s: %v", action, err)
	httpjson.Error(w, http.StatusBadGateway, "Opération sur le tuto impossible")
}

var slugReplacer = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "œ", "oe", "æ", "ae", "ÿ", "y", "ñ", "n",
)

func slugifyTitle(title string) string {
	var sb strings.Builder
	dash := false
	for _, r := range slugReplacer.Replace(strings.ToLower(title)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			sb.WriteRune(r)
			dash = false
		default:
			if !dash && sb.Len() > 0 {
				sb.WriteByte('-')
				dash = true
			}
		}
	}
	slug := strings.TrimRight(sb.String(), "-")
	if len(slug) > 80 {
		slug = strings.TrimRight(slug[:80], "-")
	}
	if slug == "" {
		slug = "tuto"
	}
	return slug
}

func uniqueTutorialSlug(ctx context.Context, q querier, title string) (string, error) {
	base := slugifyTitle(title)
	for n := 1; ; n++ {
		candidate := base
		if n > 1 {
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		var exists bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tutorials WHERE slug = $1)`, candidate).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
}

const adminTutorialSelect = `
	SELECT t.id, t.box_plan_id, t.position, t.title, t.slug, t.description, t.duration_sec, t.xp,
	       t.video_asset_id, va.status, t.status, t.published_at
	FROM tutorials t
	LEFT JOIN video_assets va ON va.id = t.video_asset_id`

func loadAdminTutorials(ctx context.Context, q querier, where string, args ...any) ([]adminTutorialJSON, error) {
	rows, err := q.Query(ctx, adminTutorialSelect+` WHERE `+where+` ORDER BY t.position, t.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []adminTutorialJSON{}
	index := map[int]int{}
	for rows.Next() {
		var t adminTutorialJSON
		var publishedAt *time.Time
		if err := rows.Scan(&t.ID, &t.BoxPlanID, &t.Position, &t.Title, &t.Slug, &t.Description, &t.DurationSec, &t.XP,
			&t.VideoAssetID, &t.VideoStatus, &t.Status, &publishedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if publishedAt != nil {
			s := publishedAt.UTC().Format(time.RFC3339)
			t.PublishedAt = &s
		}
		t.Steps = []adminStepJSON{}
		t.Materials = []adminMaterialJSON{}
		index[t.ID] = len(out)
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]int, 0, len(out))
	for _, t := range out {
		ids = append(ids, t.ID)
	}

	stepRows, err := q.Query(ctx, `
		SELECT tutorial_id, id, position, title, description, video_start_sec
		FROM tutorial_steps WHERE tutorial_id = ANY($1) ORDER BY tutorial_id, position`, ids)
	if err != nil {
		return nil, err
	}
	for stepRows.Next() {
		var tid int
		var s adminStepJSON
		if err := stepRows.Scan(&tid, &s.ID, &s.Position, &s.Title, &s.Description, &s.VideoStartSec); err != nil {
			stepRows.Close()
			return nil, err
		}
		out[index[tid]].Steps = append(out[index[tid]].Steps, s)
	}
	stepRows.Close()
	if err := stepRows.Err(); err != nil {
		return nil, err
	}

	matRows, err := q.Query(ctx, `
		SELECT tutorial_id, id, position, label
		FROM tutorial_materials WHERE tutorial_id = ANY($1) ORDER BY tutorial_id, position`, ids)
	if err != nil {
		return nil, err
	}
	for matRows.Next() {
		var tid int
		var m adminMaterialJSON
		if err := matRows.Scan(&tid, &m.ID, &m.Position, &m.Label); err != nil {
			matRows.Close()
			return nil, err
		}
		out[index[tid]].Materials = append(out[index[tid]].Materials, m)
	}
	matRows.Close()
	return out, matRows.Err()
}

func loadAdminTutorial(ctx context.Context, q querier, id int) (adminTutorialJSON, error) {
	list, err := loadAdminTutorials(ctx, q, `t.id = $1`, id)
	if err != nil {
		return adminTutorialJSON{}, err
	}
	if len(list) == 0 {
		return adminTutorialJSON{}, pgx.ErrNoRows
	}
	return list[0], nil
}

func ListBoxPlanTutorials(w http.ResponseWriter, req *http.Request) {
	boxID, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	var exists bool
	if err := pool.QueryRow(req.Context(), `SELECT EXISTS (SELECT 1 FROM box_plans WHERE id = $1)`, boxID).Scan(&exists); err != nil {
		tutorialFailure(w, "box exists", err)
		return
	}
	if !exists {
		httpjson.Error(w, http.StatusNotFound, "Box introuvable")
		return
	}
	list, err := loadAdminTutorials(req.Context(), pool, `t.box_plan_id = $1`, boxID)
	if err != nil {
		tutorialFailure(w, "list", err)
		return
	}
	httpjson.OK(w, http.StatusOK, list)
}

func ReorderBoxPlanTutorials(w http.ResponseWriter, req *http.Request) {
	boxID, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	var body struct {
		IDs []int `json:"ids"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		tutorialFailure(w, "begin", err)
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	if _, err := tx.Exec(req.Context(), `SELECT pg_advisory_xact_lock($1, $2)`, tutorialLockNamespace, int32(boxID)); err != nil {
		tutorialFailure(w, "lock", err)
		return
	}
	rows, err := tx.Query(req.Context(), `SELECT id FROM tutorials WHERE box_plan_id = $1 ORDER BY id FOR UPDATE`, boxID)
	if err != nil {
		tutorialFailure(w, "lock", err)
		return
	}
	current := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			tutorialFailure(w, "scan", err)
			return
		}
		current[id] = true
	}
	rows.Close()
	if len(body.IDs) != len(current) {
		httpjson.Error(w, http.StatusBadRequest, "La liste doit contenir exactement les tutos de la box")
		return
	}
	seen := map[int]bool{}
	for _, id := range body.IDs {
		if !current[id] || seen[id] {
			httpjson.Error(w, http.StatusBadRequest, "La liste doit contenir exactement les tutos de la box")
			return
		}
		seen[id] = true
	}

	if _, err := tx.Exec(req.Context(), `UPDATE tutorials SET position = position + $2 WHERE box_plan_id = $1`, boxID, positionShift); err != nil {
		tutorialFailure(w, "shift", err)
		return
	}
	for i, id := range body.IDs {
		if _, err := tx.Exec(req.Context(), `UPDATE tutorials SET position = $2, updated_at = NOW() WHERE id = $1`, id, i+1); err != nil {
			tutorialFailure(w, "reorder", err)
			return
		}
	}
	if err := tx.Commit(req.Context()); err != nil {
		tutorialFailure(w, "commit", err)
		return
	}
	list, err := loadAdminTutorials(req.Context(), pool, `t.box_plan_id = $1`, boxID)
	if err != nil {
		tutorialFailure(w, "reload", err)
		return
	}
	httpjson.OK(w, http.StatusOK, list)
}

func checkReadyVideo(ctx context.Context, q querier, assetID *int) (string, error) {
	if assetID == nil {
		return "", nil
	}
	var status string
	err := q.QueryRow(ctx, `SELECT status FROM video_assets WHERE id = $1`, *assetID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "Vidéo introuvable", nil
	}
	if err != nil {
		return "", err
	}
	if status != "ready" {
		return "La vidéo n'est pas prête", nil
	}
	return "", nil
}

func publishBlocker(videoAssetID *int, videoStatus *string, steps int) string {
	if videoAssetID == nil || videoStatus == nil || *videoStatus != "ready" {
		return "Impossible de publier : une vidéo prête est requise"
	}
	if steps < 1 {
		return "Impossible de publier : au moins une étape est requise"
	}
	return ""
}

func writeTutorialChildren(ctx context.Context, tx pgx.Tx, tutorialID int, body tutorialBody) (string, error) {
	existing := map[int]bool{}
	rows, err := tx.Query(ctx, `SELECT id FROM tutorial_steps WHERE tutorial_id = $1`, tutorialID)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		existing[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	kept := map[int]bool{}
	for _, s := range body.Steps {
		if s.ID != nil {
			if !existing[*s.ID] {
				return "Étape inconnue pour ce tuto", nil
			}
			kept[*s.ID] = true
		}
	}
	for id := range existing {
		if !kept[id] {
			if _, err := tx.Exec(ctx, `DELETE FROM tutorial_steps WHERE id = $1`, id); err != nil {
				return "", err
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE tutorial_steps SET position = position + $2 WHERE tutorial_id = $1`, tutorialID, positionShift); err != nil {
		return "", err
	}
	for i, s := range body.Steps {
		if s.ID != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE tutorial_steps SET position = $2, title = $3, description = $4, video_start_sec = $5
				WHERE id = $1`, *s.ID, i+1, s.Title, s.Description, s.VideoStartSec); err != nil {
				return "", err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tutorial_steps (tutorial_id, position, title, description, video_start_sec)
			VALUES ($1, $2, $3, $4, $5)`, tutorialID, i+1, s.Title, s.Description, s.VideoStartSec); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tutorial_materials WHERE tutorial_id = $1`, tutorialID); err != nil {
		return "", err
	}
	for i, m := range body.Materials {
		if _, err := tx.Exec(ctx, `
			INSERT INTO tutorial_materials (tutorial_id, position, label) VALUES ($1, $2, $3)`,
			tutorialID, i+1, m.Label); err != nil {
			return "", err
		}
	}
	return "", nil
}

func createTutorial(w http.ResponseWriter, req *http.Request) {
	var body tutorialBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if body.BoxPlanID <= 0 {
		httpjson.Error(w, http.StatusBadRequest, "La box est obligatoire")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	for _, s := range body.Steps {
		if s.ID != nil {
			httpjson.Error(w, http.StatusBadRequest, "Étape inconnue pour ce tuto")
			return
		}
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		tutorialFailure(w, "begin", err)
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	var boxExists bool
	if err := tx.QueryRow(req.Context(), `SELECT EXISTS (SELECT 1 FROM box_plans WHERE id = $1)`, body.BoxPlanID).Scan(&boxExists); err != nil {
		tutorialFailure(w, "box exists", err)
		return
	}
	if !boxExists {
		httpjson.Error(w, http.StatusNotFound, "Box introuvable")
		return
	}
	if msg, err := checkReadyVideo(req.Context(), tx, body.VideoAssetID); err != nil {
		tutorialFailure(w, "video", err)
		return
	} else if msg != "" {
		httpjson.Error(w, http.StatusUnprocessableEntity, msg)
		return
	}
	slug, err := uniqueTutorialSlug(req.Context(), tx, body.Title)
	if err != nil {
		tutorialFailure(w, "slug", err)
		return
	}
	if _, err := tx.Exec(req.Context(), `SELECT pg_advisory_xact_lock($1, $2)`, tutorialLockNamespace, int32(body.BoxPlanID)); err != nil {
		tutorialFailure(w, "lock", err)
		return
	}
	var id int
	err = tx.QueryRow(req.Context(), `
		INSERT INTO tutorials (box_plan_id, position, title, slug, description, duration_sec, xp, video_asset_id)
		VALUES ($1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tutorials WHERE box_plan_id = $1), $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		body.BoxPlanID, body.Title, slug, body.Description, body.DurationSec, body.XP, body.VideoAssetID).Scan(&id)
	if isUniqueViolation(err) {
		httpjson.Error(w, http.StatusConflict, "Un tuto avec ce titre existe déjà, réessayez")
		return
	}
	if err != nil {
		tutorialFailure(w, "insert", err)
		return
	}
	if msg, err := writeTutorialChildren(req.Context(), tx, id, body); err != nil {
		tutorialFailure(w, "children", err)
		return
	} else if msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		tutorialFailure(w, "commit", err)
		return
	}
	created, err := loadAdminTutorial(req.Context(), pool, id)
	if err != nil {
		tutorialFailure(w, "reload", err)
		return
	}
	httpjson.OK(w, http.StatusCreated, created)
}

func updateTutorial(w http.ResponseWriter, req *http.Request) {
	id, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	var body tutorialBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		tutorialFailure(w, "begin", err)
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	var status string
	err = tx.QueryRow(req.Context(), `SELECT status FROM tutorials WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Tuto introuvable")
		return
	}
	if err != nil {
		tutorialFailure(w, "lock", err)
		return
	}
	if msg, err := checkReadyVideo(req.Context(), tx, body.VideoAssetID); err != nil {
		tutorialFailure(w, "video", err)
		return
	} else if msg != "" {
		httpjson.Error(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if status == "published" && (body.VideoAssetID == nil || len(body.Steps) == 0) {
		httpjson.Error(w, http.StatusUnprocessableEntity, "Tuto publié : dépubliez-le avant de retirer la vidéo ou toutes les étapes")
		return
	}
	if _, err := tx.Exec(req.Context(), `
		UPDATE tutorials SET title = $2, description = $3, duration_sec = $4, xp = $5, video_asset_id = $6, updated_at = NOW()
		WHERE id = $1`, id, body.Title, body.Description, body.DurationSec, body.XP, body.VideoAssetID); err != nil {
		tutorialFailure(w, "update", err)
		return
	}
	if msg, err := writeTutorialChildren(req.Context(), tx, id, body); err != nil {
		tutorialFailure(w, "children", err)
		return
	} else if msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		tutorialFailure(w, "commit", err)
		return
	}
	updated, err := loadAdminTutorial(req.Context(), pool, id)
	if err != nil {
		tutorialFailure(w, "reload", err)
		return
	}
	httpjson.OK(w, http.StatusOK, updated)
}

func deleteTutorial(w http.ResponseWriter, req *http.Request) {
	id, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tag, err := pool.Exec(req.Context(), `DELETE FROM tutorials WHERE id = $1 AND status = 'draft' AND published_at IS NULL`, id)
	if err != nil {
		tutorialFailure(w, "delete", err)
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := pool.QueryRow(req.Context(), `SELECT EXISTS (SELECT 1 FROM tutorials WHERE id = $1)`, id).Scan(&exists); err != nil {
			tutorialFailure(w, "exists", err)
			return
		}
		if exists {
			httpjson.Error(w, http.StatusConflict, "Un tuto déjà publié ne peut pas être supprimé, dépubliez-le pour le retirer de l'app")
			return
		}
		httpjson.Error(w, http.StatusNotFound, "Tuto introuvable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func publishTutorial(w http.ResponseWriter, req *http.Request) {
	id, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tx, err := pool.Begin(req.Context())
	if err != nil {
		tutorialFailure(w, "begin", err)
		return
	}
	defer func() { _ = tx.Rollback(req.Context()) }()

	var assetID *int
	var videoStatus *string
	err = tx.QueryRow(req.Context(), `
		SELECT t.video_asset_id, va.status
		FROM tutorials t LEFT JOIN video_assets va ON va.id = t.video_asset_id
		WHERE t.id = $1 FOR UPDATE OF t`, id).Scan(&assetID, &videoStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "Tuto introuvable")
		return
	}
	if err != nil {
		tutorialFailure(w, "load", err)
		return
	}
	var steps int
	if err := tx.QueryRow(req.Context(), `SELECT COUNT(*) FROM tutorial_steps WHERE tutorial_id = $1`, id).Scan(&steps); err != nil {
		tutorialFailure(w, "steps", err)
		return
	}
	if msg := publishBlocker(assetID, videoStatus, steps); msg != "" {
		httpjson.Error(w, http.StatusUnprocessableEntity, msg)
		return
	}
	if _, err := tx.Exec(req.Context(), `
		UPDATE tutorials SET status = 'published', published_at = COALESCE(published_at, NOW()), updated_at = NOW()
		WHERE id = $1`, id); err != nil {
		tutorialFailure(w, "publish", err)
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		tutorialFailure(w, "commit", err)
		return
	}
	published, err := loadAdminTutorial(req.Context(), pool, id)
	if err != nil {
		tutorialFailure(w, "reload", err)
		return
	}
	httpjson.OK(w, http.StatusOK, published)
}

func unpublishTutorial(w http.ResponseWriter, req *http.Request) {
	id, ok := tutorialIDParam(w, req, "id")
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		tutorialFailure(w, "db pool", err)
		return
	}
	tag, err := pool.Exec(req.Context(), `UPDATE tutorials SET status = 'draft', updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		tutorialFailure(w, "unpublish", err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusNotFound, "Tuto introuvable")
		return
	}
	unpublished, err := loadAdminTutorial(req.Context(), pool, id)
	if err != nil {
		tutorialFailure(w, "reload", err)
		return
	}
	httpjson.OK(w, http.StatusOK, unpublished)
}
