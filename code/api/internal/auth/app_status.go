package auth

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/myhobbees/api/internal/httpjson"
)

const appStatusTTL = 60 * time.Second

const AppStatusDisabled = "disabled"

var ErrAppUserUnknown = errors.New("app user unknown")

type AppStatusLookup func(ctx context.Context, userID string) (string, error)

type appStatusEntry struct {
	status  string
	expires time.Time
}

var (
	appStatusMu    sync.Mutex
	appStatusFn    AppStatusLookup
	appStatusCache = map[string]appStatusEntry{}
	appStatusNow   = time.Now
)

func SetAppStatusLookup(fn AppStatusLookup) {
	appStatusMu.Lock()
	defer appStatusMu.Unlock()
	appStatusFn = fn
	appStatusCache = map[string]appStatusEntry{}
}

func InvalidateAppStatus(userID string) {
	appStatusMu.Lock()
	defer appStatusMu.Unlock()
	delete(appStatusCache, userID)
}

func appUserAllowed(w http.ResponseWriter, r *http.Request, userID string) bool {
	appStatusMu.Lock()
	fn := appStatusFn
	entry, cached := appStatusCache[userID]
	now := appStatusNow()
	appStatusMu.Unlock()
	if fn == nil {
		return true
	}

	status := entry.status
	if !cached || !now.Before(entry.expires) {
		var err error
		status, err = fn(r.Context(), userID)
		if errors.Is(err, ErrAppUserUnknown) {
			httpjson.Error(w, http.StatusUnauthorized, "Invalid token")
			return false
		}
		if err != nil {
			httpjson.Error(w, http.StatusServiceUnavailable, "Could not verify account")
			return false
		}
		appStatusMu.Lock()
		for k, e := range appStatusCache {
			if !now.Before(e.expires) {
				delete(appStatusCache, k)
			}
		}
		appStatusCache[userID] = appStatusEntry{status: status, expires: now.Add(appStatusTTL)}
		appStatusMu.Unlock()
	}

	if status == AppStatusDisabled {
		httpjson.Error(w, http.StatusUnauthorized, "Account disabled")
		return false
	}
	return true
}
