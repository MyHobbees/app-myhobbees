package routes

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/httpjson"
)

const (
	seedTutorialSlugPrefix = "seed-demo--"
	seedVideoKeyPrefix     = "seed/"
	seedStaffEmail         = "seed-staff@example.test"
	seedMemberEmail        = "seed-membre@example.test"
	seedNotificationGroup  = "seed:demo|"
	seedRatingPrefix       = "[seed] "
)

var seedVideoKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

type seedBox struct {
	id    int
	theme string
	level int
	name  string
	slug  string
}

type seedUserSummary struct {
	Email     string `json:"email"`
	Box       string `json:"box"`
	HasAccess bool   `json:"hasAccess"`
	Reason    string `json:"accessReason"`
}

type seedContentResult struct {
	Tutorials    int              `json:"tutorials"`
	Steps        int              `json:"steps"`
	Materials    int              `json:"materials"`
	VideoAssets  int              `json:"videoAssets"`
	Topics       int              `json:"topics"`
	Comments     int              `json:"comments"`
	VideoKey     string           `json:"videoKey"`
	User         *seedUserSummary `json:"user,omitempty"`
	Progress     int              `json:"progressTutorials"`
	Notification int              `json:"notifications"`
	Rating       int              `json:"ratings"`
}

func SeedAppContent(w http.ResponseWriter, req *http.Request) {
	if !requireStg(w) {
		return
	}

	videoKey := ""
	if raw := req.URL.Query().Get("videoKey"); raw != "" {
		if !seedVideoKeyPattern.MatchString(raw) || strings.Contains(raw, "..") {
			httpjson.Error(w, http.StatusBadRequest, "videoKey invalide")
			return
		}
		videoKey = raw
	}
	email := strings.TrimSpace(req.URL.Query().Get("email"))

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app content seed: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
		return
	}

	var targetUserID int
	if email != "" {
		err := pool.QueryRow(ctx, `SELECT id FROM app_users WHERE LOWER(email) = LOWER($1)`, email).Scan(&targetUserID)
		if errors.Is(err, pgx.ErrNoRows) {
			httpjson.Error(w, http.StatusNotFound, "App user not found")
			return
		}
		if err != nil {
			log.Printf("app content seed: lookup user: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
			return
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("app content seed: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
		return
	}
	defer tx.Rollback(ctx)

	result := seedContentResult{}
	if err := seedTutorialsContent(ctx, tx, videoKey, &result); err != nil {
		log.Printf("app content seed: tutorials: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
		return
	}
	if err := seedCommunityContent(ctx, tx, &result); err != nil {
		log.Printf("app content seed: community: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
		return
	}
	if targetUserID != 0 {
		if err := seedUserContent(ctx, tx, targetUserID, email, &result); err != nil {
			log.Printf("app content seed: user: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("app content seed: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not seed app content")
		return
	}

	if targetUserID != 0 {
		access, err := entitlements.CatalogueAccess(ctx, pool, int64(targetUserID))
		if err == nil {
			result.User.HasAccess = access.HasAccess
			result.User.Reason = access.Reason
		}
	}

	httpjson.OK(w, http.StatusOK, result)
}

func seedTutorialsContent(ctx context.Context, tx pgx.Tx, videoKey string, result *seedContentResult) error {
	var assetID int
	err := tx.QueryRow(ctx, `SELECT id FROM video_assets WHERE s3_key_source = $1`, seedVideoKeyPrefix+"demo-source.mp4").Scan(&assetID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `
			INSERT INTO video_assets (s3_key_source, s3_key_mp4, size_bytes, duration_sec, status)
			VALUES ($1, COALESCE(NULLIF($2, ''), $3), 1048576, 90, 'ready') RETURNING id`,
			seedVideoKeyPrefix+"demo-source.mp4", videoKey, seedDefaultVideoKey).Scan(&assetID)
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(ctx, `UPDATE video_assets SET s3_key_mp4 = COALESCE(NULLIF($2, ''), s3_key_mp4), status = 'ready' WHERE id = $1`, assetID, videoKey); err != nil {
			return err
		}
	}
	if err := tx.QueryRow(ctx, `SELECT s3_key_mp4 FROM video_assets WHERE id = $1`, assetID).Scan(&result.VideoKey); err != nil {
		return err
	}
	result.VideoAssets = 1

	boxes, err := loadSeedBoxes(ctx, tx)
	if err != nil {
		return err
	}
	for _, box := range boxes {
		tutorials := genericSeedTutorials(box.theme, box.level, box.name)
		if box.theme == "couture" && box.level == 1 {
			tutorials = seedCoutureLevel1Tutorials
		}
		for i, t := range tutorials {
			if err := upsertSeedTutorial(ctx, tx, box, i+1, t, assetID, result); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadSeedBoxes(ctx context.Context, q pgx.Tx) ([]seedBox, error) {
	rows, err := q.Query(ctx, `SELECT id, theme, level, name, slug FROM box_plans WHERE active ORDER BY theme, level`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []seedBox
	for rows.Next() {
		var b seedBox
		if err := rows.Scan(&b.id, &b.theme, &b.level, &b.name, &b.slug); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func upsertSeedTutorial(ctx context.Context, tx pgx.Tx, box seedBox, n int, t seedTutorial, assetID int, result *seedContentResult) error {
	slug := fmt.Sprintf("%s%s-%d", seedTutorialSlugPrefix, box.slug, n)
	var id int
	err := tx.QueryRow(ctx, `SELECT id FROM tutorials WHERE slug = $1`, slug).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = tx.QueryRow(ctx, `
			INSERT INTO tutorials (box_plan_id, position, title, slug, description, duration_sec, xp, video_asset_id, status, published_at)
			VALUES ($1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tutorials WHERE box_plan_id = $1), $2, $3, $4, $5, $6, $7, 'published', NOW())
			RETURNING id`,
			box.id, t.title, slug, t.desc, t.durationSec, t.xp, assetID).Scan(&id)
		if err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(ctx, `
			UPDATE tutorials SET title = $2, description = $3, duration_sec = $4, xp = $5, video_asset_id = $6,
				status = 'published', published_at = COALESCE(published_at, NOW()), updated_at = NOW()
			WHERE id = $1`,
			id, t.title, t.desc, t.durationSec, t.xp, assetID); err != nil {
			return err
		}
	}
	result.Tutorials++

	for i, s := range t.steps {
		if _, err := tx.Exec(ctx, `
			INSERT INTO tutorial_steps (tutorial_id, position, title, description, video_start_sec)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tutorial_id, position) DO UPDATE
			SET title = EXCLUDED.title, description = EXCLUDED.description, video_start_sec = EXCLUDED.video_start_sec`,
			id, i+1, s.title, s.desc, s.startSec); err != nil {
			return err
		}
		result.Steps++
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tutorial_steps WHERE tutorial_id = $1 AND position > $2`, id, len(t.steps)); err != nil {
		return err
	}

	for i, label := range t.materials {
		if _, err := tx.Exec(ctx, `
			INSERT INTO tutorial_materials (tutorial_id, position, label) VALUES ($1, $2, $3)
			ON CONFLICT (tutorial_id, position) DO UPDATE SET label = EXCLUDED.label`,
			id, i+1, label); err != nil {
			return err
		}
		result.Materials++
	}
	_, err = tx.Exec(ctx, `DELETE FROM tutorial_materials WHERE tutorial_id = $1 AND position > $2`, id, len(t.materials))
	return err
}

func ensureSeedAppUser(ctx context.Context, tx pgx.Tx, email, username, displayName string) (int, error) {
	var customerID int
	if err := tx.QueryRow(ctx, `
		INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2)
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING id`, email, "seed_cus_"+username).Scan(&customerID); err != nil {
		return 0, err
	}
	var id int
	err := tx.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, $3, $4, 'active', NOW())
		ON CONFLICT (customer_id) DO UPDATE SET display_name = EXCLUDED.display_name
		RETURNING id`, customerID, email, displayName, username).Scan(&id)
	return id, err
}

func seedCommunityContent(ctx context.Context, tx pgx.Tx, result *seedContentResult) error {
	staffID, err := ensureSeedAppUser(ctx, tx, seedStaffEmail, "seed-equipe", "Équipe MyHobbees")
	if err != nil {
		return err
	}
	memberID, err := ensureSeedAppUser(ctx, tx, seedMemberEmail, "seed-camille", "Camille")
	if err != nil {
		return err
	}

	var boxID *int
	var id int
	err = tx.QueryRow(ctx, `SELECT id FROM box_plans WHERE theme = 'couture' AND level = 1`).Scan(&id)
	switch {
	case err == nil:
		boxID = &id
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}

	author := func(staff bool) int {
		if staff {
			return staffID
		}
		return memberID
	}

	for _, topic := range seedTopics {
		var existing int
		err := tx.QueryRow(ctx, `SELECT id FROM forum_topics WHERE author_id = $1 AND title = $2`, author(topic.staff), topic.title).Scan(&existing)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var tag *int
		if topic.boxTagged {
			tag = boxID
		}
		var topicID int
		if err := tx.QueryRow(ctx, `
			INSERT INTO forum_topics (author_id, title, body, box_plan_id, is_pinned, is_staff, likes_count, comments_count)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			author(topic.staff), topic.title, topic.body, tag, topic.pinned, topic.staff, topic.likes, len(topic.comments)).Scan(&topicID); err != nil {
			return err
		}
		result.Topics++
		for _, c := range topic.comments {
			if _, err := tx.Exec(ctx, `
				INSERT INTO forum_comments (topic_id, author_id, body, likes_count) VALUES ($1, $2, $3, $4)`,
				topicID, author(c.staff), c.body, c.likes); err != nil {
				return err
			}
			result.Comments++
		}
	}
	return nil
}

func resolveSeedUserBox(ctx context.Context, tx pgx.Tx, userID int) (seedBox, bool, error) {
	var b seedBox
	const cols = `bp.id, bp.theme, bp.level, bp.name, bp.slug`
	buyer := `
		SELECT c.id FROM customers c JOIN app_users u ON u.id = $1
		WHERE c.id = u.customer_id OR LOWER(c.email) = LOWER(u.email)`

	err := tx.QueryRow(ctx, `
		SELECT `+cols+` FROM orders o
		JOIN box_plans bp ON bp.id = COALESCE((SELECT oi.box_plan_id FROM order_items oi WHERE oi.order_id = o.id ORDER BY oi.id LIMIT 1), o.box_plan_id)
		WHERE o.customer_id IN (`+buyer+`)
		ORDER BY o.created_at, o.id LIMIT 1`, userID).Scan(&b.id, &b.theme, &b.level, &b.name, &b.slug)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return b, err == nil, err
	}

	err = tx.QueryRow(ctx, `
		SELECT `+cols+` FROM subscriptions s
		JOIN box_plans bp ON bp.theme = s.theme AND bp.level = s.current_level
		WHERE s.customer_id IN (`+buyer+`) AND s.theme IS NOT NULL
		ORDER BY s.created_at, s.id LIMIT 1`, userID).Scan(&b.id, &b.theme, &b.level, &b.name, &b.slug)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return b, err == nil, err
	}

	err = tx.QueryRow(ctx, `
		SELECT `+cols+` FROM box_plans bp WHERE bp.active
		ORDER BY (bp.theme = 'couture' AND bp.level = 1) DESC, bp.id LIMIT 1`).Scan(&b.id, &b.theme, &b.level, &b.name, &b.slug)
	return b, false, err
}

func seedUserContent(ctx context.Context, tx pgx.Tx, userID int, email string, result *seedContentResult) error {
	box, purchased, err := resolveSeedUserBox(ctx, tx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("no box plan available to seed progress")
	}
	if err != nil {
		return err
	}
	result.User = &seedUserSummary{Email: email, Box: box.name}

	type tut struct {
		id    int
		xp    int
		steps []int
	}
	rows, err := tx.Query(ctx, `
		SELECT id, xp FROM tutorials
		WHERE box_plan_id = $1 AND slug LIKE $2 ORDER BY position LIMIT 2`,
		box.id, seedTutorialSlugPrefix+"%")
	if err != nil {
		return err
	}
	var tuts []tut
	for rows.Next() {
		var t tut
		if err := rows.Scan(&t.id, &t.xp); err != nil {
			rows.Close()
			return err
		}
		tuts = append(tuts, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range tuts {
		stepRows, err := tx.Query(ctx, `SELECT id FROM tutorial_steps WHERE tutorial_id = $1 ORDER BY position`, tuts[i].id)
		if err != nil {
			return err
		}
		for stepRows.Next() {
			var sid int
			if err := stepRows.Scan(&sid); err != nil {
				stepRows.Close()
				return err
			}
			tuts[i].steps = append(tuts[i].steps, sid)
		}
		stepRows.Close()
		if err := stepRows.Err(); err != nil {
			return err
		}
	}

	for i, t := range tuts {
		if i == 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_step_ids, started_at, completed_at)
				VALUES ($1, $2, $3, NOW() - INTERVAL '3 days', NOW() - INTERVAL '2 days')
				ON CONFLICT DO NOTHING`, userID, t.id, int64s(t.steps)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO xp_events (app_user_id, source, source_id, amount)
				VALUES ($1, 'tutorial_completed', $2, $3) ON CONFLICT DO NOTHING`,
				userID, fmt.Sprint(t.id), t.xp); err != nil {
				return err
			}
		} else {
			half := t.steps[:len(t.steps)/2]
			if _, err := tx.Exec(ctx, `
				INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_step_ids, started_at)
				VALUES ($1, $2, $3, NOW() - INTERVAL '1 day') ON CONFLICT DO NOTHING`,
				userID, t.id, int64s(half)); err != nil {
				return err
			}
		}
		result.Progress++
	}

	dayRows, err := tx.Query(ctx, `
		INSERT INTO activity_days (app_user_id, day)
		SELECT $1, ((NOW() AT TIME ZONE 'Europe/Paris')::date - g) FROM generate_series(0, 4) g
		ON CONFLICT DO NOTHING
		RETURNING day::text`, userID)
	if err != nil {
		return err
	}
	var newDays []string
	for dayRows.Next() {
		var d string
		if err := dayRows.Scan(&d); err != nil {
			dayRows.Close()
			return err
		}
		newDays = append(newDays, d)
	}
	dayRows.Close()
	if err := dayRows.Err(); err != nil {
		return err
	}

	var topicID int
	link := "/"
	if err := tx.QueryRow(ctx, `
		SELECT t.id FROM forum_topics t JOIN app_users u ON u.id = t.author_id
		WHERE u.email = $1 ORDER BY t.is_pinned DESC, t.id LIMIT 1`, seedStaffEmail).Scan(&topicID); err == nil {
		link = fmt.Sprintf("/community/topic/%d", topicID)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var notifID int
	var groupKey string
	err = tx.QueryRow(ctx, `SELECT id, group_key FROM notifications WHERE app_user_id = $1 AND group_key LIKE $2 LIMIT 1`,
		userID, seedNotificationGroup+"%").Scan(&notifID, &groupKey)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := tx.Exec(ctx, `
			INSERT INTO notifications (app_user_id, type, title, body, link, group_key)
			VALUES ($1, 'reminder', $2, $3, $4, $5)`,
			userID, "Bienvenue dans la ruche !", fmt.Sprintf("Ta box %s t'attend : lance ton premier tutoriel.", box.name), link,
			seedNotificationGroup+strings.Join(newDays, ",")); err != nil {
			return err
		}
		result.Notification = 1
	case err != nil:
		return err
	case len(newDays) > 0:
		if _, err := tx.Exec(ctx, `UPDATE notifications SET group_key = $2 WHERE id = $1`,
			notifID, strings.TrimRight(groupKey, ",")+","+strings.Join(newDays, ",")); err != nil {
			return err
		}
	}

	if !purchased {
		return nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO box_ratings (app_user_id, box_plan_id, stars, comment) VALUES ($1, $2, 5, $3)
		ON CONFLICT DO NOTHING`, userID, box.id, seedRatingPrefix+"Super box, les explications sont très claires !")
	if err != nil {
		return err
	}
	result.Rating = int(tag.RowsAffected())
	return nil
}

func int64s(ids []int) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

const (
	seedUserIDs    = `(SELECT id FROM app_users WHERE email IN ('` + seedStaffEmail + `', '` + seedMemberEmail + `'))`
	seedTopicIDs   = `(SELECT id FROM forum_topics WHERE author_id IN ` + seedUserIDs + `)`
	seedCommentIDs = `(SELECT id FROM forum_comments WHERE topic_id IN ` + seedTopicIDs + ` OR author_id IN ` + seedUserIDs + `)`
)

func deleteSeedActivityDays(ctx context.Context, tx pgx.Tx) (int64, error) {
	rows, err := tx.Query(ctx, `SELECT app_user_id, group_key FROM notifications WHERE group_key LIKE $1`, seedNotificationGroup+"%")
	if err != nil {
		return 0, err
	}
	type entry struct {
		userID int
		days   []string
	}
	var entries []entry
	for rows.Next() {
		var e entry
		var key string
		if err := rows.Scan(&e.userID, &key); err != nil {
			rows.Close()
			return 0, err
		}
		for _, d := range strings.Split(strings.TrimPrefix(key, seedNotificationGroup), ",") {
			if d != "" {
				e.days = append(e.days, d)
			}
		}
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var total int64
	for _, e := range entries {
		if len(e.days) == 0 {
			continue
		}
		tag, err := tx.Exec(ctx, `DELETE FROM activity_days WHERE app_user_id = $1 AND day = ANY($2::date[])`, e.userID, e.days)
		if err != nil {
			return 0, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}

func CleanupSeedAppContent(w http.ResponseWriter, req *http.Request) {
	if !requireStg(w) {
		return
	}
	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app content cleanup: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not cleanup seeded app content")
		return
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("app content cleanup: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not cleanup seeded app content")
		return
	}
	defer tx.Rollback(ctx)

	deleted := map[string]int64{}
	days, err := deleteSeedActivityDays(ctx, tx)
	if err != nil {
		log.Printf("app content cleanup: activity days: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not cleanup seeded app content")
		return
	}
	deleted["activityDays"] = days
	steps := []struct {
		name string
		sql  string
	}{
		{"notifications", `DELETE FROM notifications WHERE group_key LIKE '` + seedNotificationGroup + `%'`},
		{"ratings", `DELETE FROM box_ratings WHERE comment LIKE '` + seedRatingPrefix + `%'`},
		{"xpEvents", `
			DELETE FROM xp_events WHERE source = 'tutorial_completed'
			AND source_id IN (SELECT id::text FROM tutorials WHERE slug LIKE '` + seedTutorialSlugPrefix + `%')`},
		{"likes", `
			DELETE FROM forum_likes WHERE (target_type = 'topic' AND target_id IN ` + seedTopicIDs + `)
			OR (target_type = 'comment' AND target_id IN ` + seedCommentIDs + `)`},
		{"reports", `
			DELETE FROM forum_reports WHERE (target_type = 'topic' AND target_id IN ` + seedTopicIDs + `)
			OR (target_type = 'comment' AND target_id IN ` + seedCommentIDs + `)`},
		{"topics", `
			DELETE FROM forum_topics WHERE author_id IN (SELECT id FROM app_users WHERE email IN ('` + seedStaffEmail + `', '` + seedMemberEmail + `'))`},
		{"comments", `
			DELETE FROM forum_comments WHERE author_id IN (SELECT id FROM app_users WHERE email IN ('` + seedStaffEmail + `', '` + seedMemberEmail + `'))`},
		{"tutorials", `DELETE FROM tutorials WHERE slug LIKE '` + seedTutorialSlugPrefix + `%'`},
		{"videoUnlink", `UPDATE tutorials SET video_asset_id = NULL WHERE video_asset_id IN (SELECT id FROM video_assets WHERE s3_key_source LIKE '` + seedVideoKeyPrefix + `%')`},
		{"videoAssets", `DELETE FROM video_assets WHERE s3_key_source LIKE '` + seedVideoKeyPrefix + `%'`},
		{"appUsers", `DELETE FROM app_users WHERE email IN ('` + seedStaffEmail + `', '` + seedMemberEmail + `')`},
		{"customers", `DELETE FROM customers WHERE email IN ('` + seedStaffEmail + `', '` + seedMemberEmail + `')`},
	}
	for _, s := range steps {
		tag, err := tx.Exec(ctx, s.sql)
		if err != nil {
			log.Printf("app content cleanup: %s: %v", s.name, err)
			httpjson.Error(w, http.StatusBadGateway, "Could not cleanup seeded app content")
			return
		}
		deleted[s.name] = tag.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("app content cleanup: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not cleanup seeded app content")
		return
	}
	httpjson.OK(w, http.StatusOK, deleted)
}
