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

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/httpjson"
)

var errProgressNotFound = errors.New("tutorial or step not found")

type completeStepResponse struct {
	JustCompleted     bool                 `json:"justCompleted"`
	TutorialCompleted bool                 `json:"tutorialCompleted"`
	BoxCompleted      bool                 `json:"boxCompleted"`
	XPGained          int                  `json:"xpGained"`
	NewBadges         []gamification.Badge `json:"newBadges"`
}

type badgeStatus struct {
	gamification.Badge
	Unlocked   bool       `json:"unlocked"`
	UnlockedAt *time.Time `json:"unlockedAt"`
}

type progressResponse struct {
	Points int `json:"points"`
	gamification.LevelInfo
	Streak         int                    `json:"streak"`
	WeeklyActivity []gamification.WeekDay `json:"weeklyActivity"`
	Badges         []badgeStatus          `json:"badges"`
}

func appUserID(w http.ResponseWriter, req *http.Request) (int, bool) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return 0, false
	}
	id, err := strconv.Atoi(principal.UserID)
	if err != nil {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
		return 0, false
	}
	return id, true
}

func CompleteTutorialStep(w http.ResponseWriter, req *http.Request) {
	userID, ok := appUserID(w, req)
	if !ok {
		return
	}
	tutorialID, err1 := strconv.Atoi(chi.URLParam(req, "id"))
	stepID, err2 := strconv.Atoi(chi.URLParam(req, "stepId"))
	if err1 != nil || err2 != nil {
		httpjson.Error(w, http.StatusNotFound, "Tutorial or step not found")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("complete step: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}

	resp, err := completeStep(req.Context(), pool, userID, tutorialID, stepID, time.Now())
	if errors.Is(err, errProgressNotFound) {
		httpjson.Error(w, http.StatusNotFound, "Tutorial or step not found")
		return
	}
	if err != nil {
		log.Printf("complete step: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not record progress")
		return
	}
	notifyNewBadges(req.Context(), pool, userID, resp.NewBadges)
	httpjson.OK(w, http.StatusOK, resp)
}

func GetMyProgress(w http.ResponseWriter, req *http.Request) {
	userID, ok := appUserID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("progress: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	resp, err := loadProgress(req.Context(), pool, userID, time.Now())
	if err != nil {
		log.Printf("progress: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load progress")
		return
	}
	httpjson.OK(w, http.StatusOK, resp)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// --- Step completion ---

func completeStep(ctx context.Context, pool txBeginner, userID, tutorialID, stepID int, now time.Time) (completeStepResponse, error) {
	resp := completeStepResponse{NewBadges: []gamification.Badge{}}
	today := gamification.DayOf(now)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return resp, err
	}
	defer tx.Rollback(ctx)

	var xp, boxPlanID int
	err = tx.QueryRow(ctx, `
		SELECT t.xp, t.box_plan_id
		FROM tutorials t
		JOIN tutorial_steps s ON s.tutorial_id = t.id
		WHERE t.id = $1 AND s.id = $2 AND t.status = 'published'`,
		tutorialID, stepID).Scan(&xp, &boxPlanID)
	if errors.Is(err, pgx.ErrNoRows) {
		return resp, errProgressNotFound
	}
	if err != nil {
		return resp, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO tutorial_progress (app_user_id, tutorial_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, userID, tutorialID); err != nil {
		return resp, err
	}

	var completedAt *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT completed_at FROM tutorial_progress
		WHERE app_user_id = $1 AND tutorial_id = $2
		FOR UPDATE`, userID, tutorialID).Scan(&completedAt); err != nil {
		return resp, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tutorial_progress
		SET completed_step_ids = array_append(completed_step_ids, $3::bigint),
		    updated_at = NOW()
		WHERE app_user_id = $1 AND tutorial_id = $2
		  AND NOT ($3::bigint = ANY (completed_step_ids))`,
		userID, tutorialID, stepID); err != nil {
		return resp, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO activity_days (app_user_id, day)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, userID, today); err != nil {
		return resp, err
	}

	if completedAt == nil {
		var done bool
		if err := tx.QueryRow(ctx, `
			SELECT NOT EXISTS (
				SELECT 1 FROM tutorial_steps s
				WHERE s.tutorial_id = $2
				  AND s.id <> ALL (
					SELECT unnest(completed_step_ids) FROM tutorial_progress
					WHERE app_user_id = $1 AND tutorial_id = $2))`,
			userID, tutorialID).Scan(&done); err != nil {
			return resp, err
		}
		if done {
			if _, err := tx.Exec(ctx, `
				UPDATE tutorial_progress SET completed_at = NOW()
				WHERE app_user_id = $1 AND tutorial_id = $2`, userID, tutorialID); err != nil {
				return resp, err
			}
			completedAt = &now
			resp.JustCompleted = true
			tag, err := tx.Exec(ctx, `
				INSERT INTO xp_events (app_user_id, source, source_id, amount)
				VALUES ($1, 'tutorial_completed', $2, $3)
				ON CONFLICT (app_user_id, source, source_id) DO NOTHING`,
				userID, strconv.Itoa(tutorialID), xp)
			if err != nil {
				return resp, err
			}
			if tag.RowsAffected() == 1 {
				resp.XPGained = xp
			}
		}
	}
	resp.TutorialCompleted = completedAt != nil

	if resp.TutorialCompleted {
		if err := tx.QueryRow(ctx, `
			SELECT NOT EXISTS (
				SELECT 1 FROM tutorials t
				WHERE t.box_plan_id = $2 AND t.status = 'published'
				  AND NOT EXISTS (
					SELECT 1 FROM tutorial_progress p
					WHERE p.app_user_id = $1 AND p.tutorial_id = t.id AND p.completed_at IS NOT NULL))`,
			userID, boxPlanID).Scan(&resp.BoxCompleted); err != nil {
			return resp, err
		}
	}

	if err := awardBadges(ctx, tx, userID, today, &resp); err != nil {
		return resp, err
	}

	return resp, tx.Commit(ctx)
}

func awardBadges(ctx context.Context, tx pgx.Tx, userID int, today time.Time, resp *completeStepResponse) error {
	stats, err := loadStats(ctx, tx, userID, today)
	if err != nil {
		return err
	}
	unlocked, _, err := loadUnlocked(ctx, tx, userID)
	if err != nil {
		return err
	}
	for _, badge := range gamification.Earned(stats, unlocked) {
		tag, err := tx.Exec(ctx, `
			INSERT INTO user_badges (app_user_id, badge_code)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, userID, badge.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			resp.NewBadges = append(resp.NewBadges, badge)
		}
	}
	return nil
}

// --- Reads ---

func loadActivityDays(ctx context.Context, q querier, userID int) ([]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT day FROM activity_days WHERE app_user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var days []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		days = append(days, d)
	}
	return days, rows.Err()
}

func loadStats(ctx context.Context, q querier, userID int, today time.Time) (gamification.Stats, error) {
	var s gamification.Stats
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(DISTINCT bp.theme)
		FROM tutorial_progress p
		JOIN tutorials t ON t.id = p.tutorial_id
		JOIN box_plans bp ON bp.id = t.box_plan_id
		WHERE p.app_user_id = $1 AND p.completed_at IS NOT NULL`,
		userID).Scan(&s.CompletedTutorials, &s.DistinctThemes); err != nil {
		return s, err
	}
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*) FROM box_ratings WHERE app_user_id = $1 AND stars = 5`,
		userID).Scan(&s.FiveStarRatings); err != nil {
		return s, err
	}
	if err := q.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM forum_topics WHERE author_id = $1 AND status = 'visible') +
			(SELECT COUNT(*) FROM forum_comments WHERE author_id = $1 AND status = 'visible')`,
		userID).Scan(&s.ForumPosts); err != nil {
		return s, err
	}
	days, err := loadActivityDays(ctx, q, userID)
	if err != nil {
		return s, err
	}
	s.Streak = gamification.Streak(days, today)
	return s, nil
}

func loadUnlocked(ctx context.Context, q querier, userID int) (map[string]bool, map[string]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT badge_code, unlocked_at FROM user_badges WHERE app_user_id = $1`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	unlocked := map[string]bool{}
	at := map[string]time.Time{}
	for rows.Next() {
		var code string
		var when time.Time
		if err := rows.Scan(&code, &when); err != nil {
			return nil, nil, err
		}
		unlocked[code] = true
		at[code] = when
	}
	return unlocked, at, rows.Err()
}

func loadProgress(ctx context.Context, q querier, userID int, now time.Time) (progressResponse, error) {
	var resp progressResponse
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM xp_events WHERE app_user_id = $1`,
		userID).Scan(&resp.Points); err != nil {
		return resp, err
	}
	resp.LevelInfo = gamification.LevelFor(resp.Points)

	days, err := loadActivityDays(ctx, q, userID)
	if err != nil {
		return resp, err
	}
	resp.Streak = gamification.Streak(days, now)
	resp.WeeklyActivity = gamification.Week(days, now)

	unlocked, at, err := loadUnlocked(ctx, q, userID)
	if err != nil {
		return resp, err
	}
	resp.Badges = []badgeStatus{}
	for _, b := range gamification.Catalog() {
		status := badgeStatus{Badge: b, Unlocked: unlocked[b.ID]}
		if when, ok := at[b.ID]; ok {
			status.UnlockedAt = &when
		}
		resp.Badges = append(resp.Badges, status)
	}
	return resp, nil
}
