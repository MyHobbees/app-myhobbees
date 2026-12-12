package routes

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/httpjson"
)

// App is only ever mounted inside app.go's protected /v1/app group, which
// already applies auth.AppMiddleware; it must not re-apply it here (see
// routes.Example()'s own doc comment for the double-auth-check finding this
// mirrors).
func App() chi.Router {
	r := chi.NewRouter()

	r.Get("/me", func(w http.ResponseWriter, req *http.Request) {
		principal, ok := auth.AppPrincipalFrom(req.Context())
		if !ok {
			httpjson.Error(w, http.StatusUnauthorized, "No principal")
			return
		}
		appUserID, err := strconv.ParseInt(principal.UserID, 10, 64)
		if err != nil {
			httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
			return
		}
		pool, err := db.Pool(req.Context())
		if err != nil {
			httpjson.Error(w, http.StatusInternalServerError, "Database unavailable")
			return
		}
		access, err := entitlements.CatalogueAccess(req.Context(), pool, appUserID)
		if errors.Is(err, entitlements.ErrAppUserNotFound) {
			httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
			return
		}
		if err != nil {
			httpjson.Error(w, http.StatusInternalServerError, "Could not compute catalogue access")
			return
		}
		httpjson.OK(w, http.StatusOK, map[string]any{
			"userId":          principal.UserID,
			"email":           principal.Email,
			"catalogueAccess": access,
		})
	})

	r.Mount("/forum", Forum())
	r.Post("/tutorials/{id}/steps/{stepId}/complete", CompleteTutorialStep)
	r.Get("/me/progress", GetMyProgress)
	r.Post("/me/password", ChangeMyPassword)
	r.Get("/me/profile", GetMyProfile)
	r.Patch("/me", UpdateMyProfile)
	r.Post("/me/avatar", PresignMyAvatar)
	r.Put("/me/avatar/complete", CompleteMyAvatar)

	r.Post("/billing-portal", AppCustomerPortalSession)

	r.Get("/catalogue", GetCatalogue)
	r.Get("/tutorials/{id}", GetTutorial)
	r.Get("/tutorials/{id}/download", GetTutorialDownload)

	return r
}
