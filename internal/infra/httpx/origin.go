package httpx

import (
	"net/http"
	"regexp"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	prodFrontendOrigin  = "https://intaniamusicfest.intania.org"
	vercelStagingOrigin = "https://imf-frontend-opal.vercel.app"
)

var devOrigins = regexp.MustCompile(`^(http://localhost:\d+|https://([a-z0-9-]+\.)?intaniamusicfest\.intania\.org)$`)

const originDeniedDetail = "The request origin is not allowed."

func OriginAllowed(origin string, prod bool) bool {
	if origin == prodFrontendOrigin {
		return true
	}
	return !prod && (origin == vercelStagingOrigin || devOrigins.MatchString(origin))
}

func OriginCheck(prod bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
				if origins := r.Header.Values("Origin"); len(origins) > 0 && (len(origins) > 1 || !OriginAllowed(origins[0], prod)) {
					apierr.Write(w, apierr.CodeForbidden, originDeniedDetail)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
