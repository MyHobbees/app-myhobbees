package reminders

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/notifications"
)

const (
	StreakMinDays     = 3
	StaleTutorialDays = 5
	WeeklyCap         = 3
	WeekDays          = 7
	BatchSize         = 200
	TimeBudget        = 20 * time.Second
)

var batchLimit = BatchSize

type Kind string

const (
	KindStreak   Kind = "streak"
	KindTutorial Kind = "tutorial"
)

type Summary struct {
	Streak   int  `json:"streak"`
	Tutorial int  `json:"tutorial"`
	Failed   int  `json:"failed"`
	More     bool `json:"more"`
}

type candidate struct {
	userID     int
	tutorialID int
	title      string
	remaining  int
}

const eligibleUser = `
	u.status = 'active'
	AND COALESCE(np.reminders, TRUE)
	AND NOT EXISTS (SELECT 1 FROM reminder_log l WHERE l.app_user_id = u.id AND l.sent_on = $1::date)
	AND (SELECT COUNT(*) FROM reminder_log l WHERE l.app_user_id = u.id AND l.sent_on > $1::date - $2::int) < $3::int`

func Run(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Summary, error) {
	var sum Summary
	deadline := time.Now().Add(TimeBudget)
	today := gamification.DayOf(now)
	budget := batchLimit

	streaks, err := streakCandidates(ctx, pool, today, budget+1)
	if err != nil {
		return sum, err
	}
	if len(streaks) > budget {
		streaks, sum.More = streaks[:budget], true
	}
	for _, c := range streaks {
		if time.Now().After(deadline) {
			sum.More = true
			return sum, nil
		}
		days, err := activityDays(ctx, pool, c.userID)
		if err != nil {
			return sum, err
		}
		n := gamification.Streak(days, today)
		if n < StreakMinDays {
			continue
		}
		sent, err := send(ctx, pool, c.userID, today, KindStreak, notifications.StreakAtRisk(n))
		sum.tally(KindStreak, sent, err)
	}
	budget -= len(streaks)
	if budget <= 0 {
		sum.More = true
		return sum, nil
	}

	tutorials, err := tutorialCandidates(ctx, pool, today, budget+1)
	if err != nil {
		return sum, err
	}
	if len(tutorials) > budget {
		tutorials, sum.More = tutorials[:budget], true
	}
	for _, c := range tutorials {
		if time.Now().After(deadline) {
			sum.More = true
			return sum, nil
		}
		sent, err := send(ctx, pool, c.userID, today, KindTutorial, notifications.TutorialAlmostDone(c.tutorialID, c.title, c.remaining))
		sum.tally(KindTutorial, sent, err)
	}
	return sum, nil
}

func (s *Summary) tally(k Kind, sent bool, err error) {
	if err != nil {
		s.Failed++
		return
	}
	if !sent {
		return
	}
	if k == KindStreak {
		s.Streak++
	} else {
		s.Tutorial++
	}
}

func send(ctx context.Context, pool *pgxpool.Pool, userID int, today time.Time, kind Kind, p notifications.Payload) (bool, error) {
	claimed, err := claim(ctx, pool, userID, today, kind)
	if err != nil || !claimed {
		return false, err
	}
	res, err := notifications.Notify(ctx, pool, userID, notifications.TypeReminder, p)
	if err != nil || !res.Stored {
		release(ctx, pool, userID, today)
		if err != nil {
			log.Printf("reminders: notify user %d: %v", userID, err)
		}
		return false, err
	}
	return true, nil
}

func claim(ctx context.Context, pool *pgxpool.Pool, userID int, today time.Time, kind Kind) (bool, error) {
	tag, err := pool.Exec(ctx, `
		INSERT INTO reminder_log (app_user_id, sent_on, kind)
		SELECT $1, $2::date, $3
		WHERE (SELECT COUNT(*) FROM reminder_log WHERE app_user_id = $1 AND sent_on > $2::date - $4::int) < $5::int
		ON CONFLICT (app_user_id, sent_on) DO NOTHING`,
		userID, today, string(kind), WeekDays, WeeklyCap)
	if err != nil {
		return false, fmt.Errorf("reminders: claim: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func release(ctx context.Context, pool *pgxpool.Pool, userID int, today time.Time) {
	if _, err := pool.Exec(ctx, `DELETE FROM reminder_log WHERE app_user_id = $1 AND sent_on = $2::date`, userID, today); err != nil {
		log.Printf("reminders: release user %d: %v", userID, err)
	}
}

func streakCandidates(ctx context.Context, pool *pgxpool.Pool, today time.Time, limit int) ([]candidate, error) {
	rows, err := pool.Query(ctx, `
		SELECT u.id
		FROM app_users u
		LEFT JOIN notification_preferences np ON np.app_user_id = u.id
		WHERE `+eligibleUser+`
		  AND NOT EXISTS (SELECT 1 FROM activity_days a WHERE a.app_user_id = u.id AND a.day = $1::date)
		  AND (SELECT COUNT(*) FROM activity_days a
		       WHERE a.app_user_id = u.id AND a.day BETWEEN $1::date - $4::int AND $1::date - 1) = $4::int
		ORDER BY u.id
		LIMIT $5`, today, WeekDays, WeeklyCap, StreakMinDays, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.userID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func tutorialCandidates(ctx context.Context, pool *pgxpool.Pool, today time.Time, limit int) ([]candidate, error) {
	rows, err := pool.Query(ctx, `
		SELECT user_id, tutorial_id, title, remaining FROM (
			SELECT DISTINCT ON (u.id) u.id AS user_id, t.id AS tutorial_id, t.title, r.remaining
			FROM tutorial_progress p
			JOIN app_users u ON u.id = p.app_user_id
			JOIN tutorials t ON t.id = p.tutorial_id AND t.status = 'published'
			LEFT JOIN notification_preferences np ON np.app_user_id = u.id
			CROSS JOIN LATERAL (
				SELECT COUNT(*) AS remaining FROM tutorial_steps s
				WHERE s.tutorial_id = t.id AND s.id <> ALL (p.completed_step_ids)
			) r
			WHERE `+eligibleUser+`
			  AND p.completed_at IS NULL
			  AND cardinality(p.completed_step_ids) > 0
			  AND r.remaining > 0
			  AND (p.updated_at AT TIME ZONE 'Europe/Paris')::date <= $1::date - $4::int
			ORDER BY u.id, p.updated_at DESC, p.tutorial_id DESC
		) c
		ORDER BY user_id
		LIMIT $5`, today, WeekDays, WeeklyCap, StaleTutorialDays, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.userID, &c.tutorialID, &c.title, &c.remaining); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func activityDays(ctx context.Context, pool *pgxpool.Pool, userID int) ([]time.Time, error) {
	rows, err := pool.Query(ctx, `SELECT day FROM activity_days WHERE app_user_id = $1`, userID)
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
