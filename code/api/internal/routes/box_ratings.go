package routes

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/httpjson"
)

const maxRatingCommentChars = 2000

type boxRatingBody struct {
	Stars   int     `json:"stars"`
	Comment *string `json:"comment"`
}

func (b *boxRatingBody) validate() string {
	if b.Stars < 1 || b.Stars > 5 {
		return "Stars must be between 1 and 5"
	}
	if b.Comment != nil {
		trimmed := strings.TrimSpace(*b.Comment)
		if utf8.RuneCountInString(trimmed) > maxRatingCommentChars {
			return "Comment must be at most 2000 characters"
		}
		if trimmed == "" {
			b.Comment = nil
		} else {
			b.Comment = &trimmed
		}
	}
	return ""
}

type boxRatingResponse struct {
	Stars     int                  `json:"stars"`
	Comment   *string              `json:"comment"`
	NewBadges []gamification.Badge `json:"newBadges"`
}

func PutMyBoxRating(w http.ResponseWriter, req *http.Request) {
	userID, ok := appUserID(w, req)
	if !ok {
		return
	}
	boxID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}
	var body boxRatingBody
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<16)).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if msg := body.validate(); msg != "" {
		httpjson.Error(w, http.StatusBadRequest, msg)
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("box rating: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}

	tx, err := pool.Begin(req.Context())
	if err != nil {
		log.Printf("box rating: begin: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not save rating")
		return
	}
	defer tx.Rollback(req.Context())

	var exists, completed bool
	err = tx.QueryRow(req.Context(), `
		SELECT EXISTS (SELECT 1 FROM box_plans WHERE id = $2),
		       EXISTS (
		         SELECT 1 FROM tutorial_progress p
		         JOIN tutorials t ON t.id = p.tutorial_id
		         WHERE p.app_user_id = $1 AND t.box_plan_id = $2 AND t.status = 'published' AND p.completed_at IS NOT NULL)`,
		userID, boxID).Scan(&exists, &completed)
	if err != nil {
		log.Printf("box rating: eligibility: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not save rating")
		return
	}
	if !exists {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}
	if !completed {
		httpjson.Error(w, http.StatusForbidden, "Complete a tutorial of this box before rating it")
		return
	}

	if _, err := tx.Exec(req.Context(), `
		INSERT INTO box_ratings (app_user_id, box_plan_id, stars, comment)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (app_user_id, box_plan_id)
		DO UPDATE SET stars = EXCLUDED.stars, comment = EXCLUDED.comment, updated_at = NOW()`,
		userID, boxID, body.Stars, body.Comment); err != nil {
		log.Printf("box rating: upsert: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not save rating")
		return
	}

	awarded := completeStepResponse{NewBadges: []gamification.Badge{}}
	if err := awardBadges(req.Context(), tx, userID, gamification.DayOf(time.Now()), &awarded); err != nil {
		log.Printf("box rating: badges: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not save rating")
		return
	}
	if err := tx.Commit(req.Context()); err != nil {
		log.Printf("box rating: commit: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not save rating")
		return
	}
	notifyNewBadges(req.Context(), pool, userID, awarded.NewBadges)
	httpjson.OK(w, http.StatusOK, boxRatingResponse{Stars: body.Stars, Comment: body.Comment, NewBadges: awarded.NewBadges})
}

type boxRatingComment struct {
	Stars     int       `json:"stars"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type boxRatingsSummary struct {
	Count        int                `json:"count"`
	Average      *float64           `json:"average"`
	Distribution map[string]int     `json:"distribution"`
	Comments     []boxRatingComment `json:"comments"`
}

func listBoxRatings(w http.ResponseWriter, req *http.Request) {
	boxID, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("box ratings: pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Database unavailable")
		return
	}
	var exists bool
	if err := pool.QueryRow(req.Context(), `SELECT EXISTS (SELECT 1 FROM box_plans WHERE id = $1)`, boxID).Scan(&exists); err != nil {
		log.Printf("box ratings: exists: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load ratings")
		return
	}
	if !exists {
		httpjson.Error(w, http.StatusNotFound, "Box plan not found")
		return
	}

	resp := boxRatingsSummary{
		Distribution: map[string]int{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0},
		Comments:     []boxRatingComment{},
	}
	rows, err := pool.Query(req.Context(), `
		SELECT stars, comment, created_at, updated_at
		FROM box_ratings WHERE box_plan_id = $1
		ORDER BY updated_at DESC`, boxID)
	if err != nil {
		log.Printf("box ratings: query: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load ratings")
		return
	}
	defer rows.Close()
	sum := 0
	for rows.Next() {
		var (
			c       boxRatingComment
			comment *string
		)
		if err := rows.Scan(&c.Stars, &comment, &c.CreatedAt, &c.UpdatedAt); err != nil {
			log.Printf("box ratings: scan: %v", err)
			httpjson.Error(w, http.StatusInternalServerError, "Could not load ratings")
			return
		}
		resp.Count++
		sum += c.Stars
		resp.Distribution[strconv.Itoa(c.Stars)]++
		if comment != nil {
			c.Comment = *comment
			resp.Comments = append(resp.Comments, c)
		}
	}
	if err := rows.Err(); err != nil {
		log.Printf("box ratings: rows: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not load ratings")
		return
	}
	if resp.Count > 0 {
		avg := float64(sum) / float64(resp.Count)
		resp.Average = &avg
	}
	httpjson.OK(w, http.StatusOK, resp)
}
