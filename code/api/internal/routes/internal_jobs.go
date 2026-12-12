package routes

import (
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/reminders"
)

const jobsSecretHeader = "X-Jobs-Secret"

func validJobsSecret(provided, expected string) bool {
	a := sha256.Sum256([]byte(provided))
	b := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func ProgressRemindersJob(w http.ResponseWriter, req *http.Request) {
	secret := os.Getenv("JOBS_SECRET")
	if secret == "" {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}
	if !validJobsSecret(req.Header.Get(jobsSecretHeader), secret) {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid job secret")
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("progress reminders: db pool: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Database unavailable")
		return
	}
	summary, err := reminders.Run(req.Context(), pool, time.Now())
	if err != nil {
		log.Printf("progress reminders: %v", err)
		httpjson.Error(w, http.StatusInternalServerError, "Could not run reminders")
		return
	}
	log.Printf("progress reminders: %+v", summary)
	httpjson.OK(w, http.StatusOK, summary)
}
