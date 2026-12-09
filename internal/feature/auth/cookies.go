package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	sessionCookie = "imf_session"
	pendingCookie = "imf_signup"
	oauthCookie   = "imf_oauth"
	oauthPath     = "/api/v1/auth/google"
)

type userIDKey struct{}

type pendingEmailKey struct{}

func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if c, err := r.Cookie(sessionCookie); err == nil {
			if id, ok := s.sessionUserID(c.Value); ok {
				ctx = context.WithValue(ctx, userIDKey{}, id)
			}
		}
		if c, err := r.Cookie(pendingCookie); err == nil {
			if email, ok := s.pendingEmail(c.Value); ok {
				ctx = context.WithValue(ctx, pendingEmailKey{}, email)
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func UserID(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	if !ok {
		return uuid.Nil, apierr.New(apierr.CodeUnauthorized, "You are not signed in.")
	}
	return id, nil
}

func PendingEmail(ctx context.Context) (string, error) {
	email, ok := ctx.Value(pendingEmailKey{}).(string)
	if !ok {
		return "", apierr.New(apierr.CodeUnauthorized, "Sign in with Google before signing up.")
	}
	return email, nil
}

func (s *Service) SessionCookie(userID uuid.UUID) http.Cookie {
	token := s.signer.sign(purposeSession, userID.String(), time.Now().Add(sessionTTL))
	return s.cookie(sessionCookie, "/", token, sessionTTL)
}

func (s *Service) ClearSessionCookie() http.Cookie {
	return s.cookie(sessionCookie, "/", "", -1)
}

func (s *Service) ClearPendingCookie() http.Cookie {
	return s.cookie(pendingCookie, "/", "", -1)
}

func (s *Service) clearOAuthCookie() http.Cookie {
	return s.cookie(oauthCookie, oauthPath, "", -1)
}

func (s *Service) cookie(name, path, value string, ttl time.Duration) http.Cookie {
	maxAge := int(ttl / time.Second)
	if ttl < 0 {
		maxAge = -1
	}
	return http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	}
}
