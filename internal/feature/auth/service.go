package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	sessionTTL = 7 * 24 * time.Hour
	pendingTTL = 30 * time.Minute
	oauthTTL   = 10 * time.Minute
)

type Config struct {
	SessionSecret string
	SameSite      http.SameSite
	Secure        bool
}

type Service struct {
	pool     *pgxpool.Pool
	oidc     OIDC
	settings *settings.Service
	signer   signer
	sameSite http.SameSite
	secure   bool
}

func NewService(pool *pgxpool.Pool, oidc OIDC, settingsSvc *settings.Service, cfg Config) *Service {
	return &Service{pool: pool, oidc: oidc, settings: settingsSvc, signer: signer{key: []byte(cfg.SessionSecret)}, sameSite: cfg.SameSite, secure: cfg.Secure}
}

func (s *Service) StartLogin(studentAccount bool) (authURL string, oauth http.Cookie) {
	a := AuthRequest{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier()}
	if studentAccount {
		a.HostedDomain = studentDomain
	}
	payload := strings.Join([]string{a.State, a.Nonce, a.Verifier}, ".")
	token := s.signer.sign(purposeOAuth, payload, time.Now().Add(oauthTTL))
	return s.oidc.AuthCodeURL(a), s.cookie(oauthCookie, oauthPath, token, oauthTTL)
}

func (s *Service) FinishLogin(ctx context.Context, oauthToken, state, code string) (cookie http.Cookie, newUser bool, err error) {
	now := time.Now()
	payload, ok := s.signer.verify(purposeOAuth, oauthToken, now)
	if !ok {
		return http.Cookie{}, false, loginFailed(ctx, "oauth_cookie_invalid")
	}
	parts := strings.Split(payload, ".")
	if len(parts) != 3 || subtle.ConstantTimeCompare([]byte(state), []byte(parts[0])) != 1 {
		return http.Cookie{}, false, loginFailed(ctx, "state_mismatch")
	}
	if code == "" {
		return http.Cookie{}, false, loginFailed(ctx, "google_denied")
	}
	claims, err := s.oidc.Exchange(ctx, code, AuthRequest{State: parts[0], Nonce: parts[1], Verifier: parts[2]})
	if err != nil {
		return http.Cookie{}, false, loginFailed(ctx, "google_exchange_failed", "error", err)
	}
	if claims.Email == "" || !claims.EmailVerified {
		return http.Cookie{}, false, loginFailed(ctx, "email_not_verified")
	}
	id, err := Classify(claims.Email, now)
	if err != nil {
		return http.Cookie{}, false, err
	}
	if !HostedDomainMatches(id, claims.HostedDomain) {
		return http.Cookie{}, false, loginFailed(ctx, "hosted_domain_mismatch")
	}

	userID, err := db.New(s.pool).GetUserIDByEmail(ctx, id.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		site, err := s.settings.Get(ctx)
		if err != nil {
			return http.Cookie{}, false, err
		}
		if _, ok := SignUpRound(id, OpenRounds{Eng: site.RoundEngOpen, Chula: site.RoundChulaOpen, External: site.RoundExternalOpen}); !ok {
			RecordSignupEvent(ctx, db.New(s.pool), id, db.SignupOutcomeClosed)
			return http.Cookie{}, false, apierr.New(apierr.CodeRegistrationClosed, RegistrationClosedDetail)
		}
		RecordSignupEvent(ctx, db.New(s.pool), id, db.SignupOutcomeToForm)
		token := s.signer.sign(purposePending, id.Email, now.Add(pendingTTL))
		return s.cookie(pendingCookie, "/", token, pendingTTL), true, nil
	}
	if err != nil {
		return http.Cookie{}, false, fmt.Errorf("get user by email: %w", err)
	}
	slog.InfoContext(ctx, "login", "user_id", userID)
	return s.SessionCookie(userID), false, nil
}

func RecordSignupEvent(ctx context.Context, q *db.Queries, id Identity, outcome db.SignupOutcome) {
	err := q.InsertSignupEvent(ctx, db.InsertSignupEventParams{AccountKind: db.AccountKind(id.Kind), Outcome: outcome})
	if err != nil {
		apierr.LogUnhandled(ctx, fmt.Errorf("record signup event: %w", err))
	}
}

func (s *Service) RequireAdmin(ctx context.Context) error {
	userID, err := UserID(ctx)
	if err != nil {
		return err
	}
	role, err := db.New(s.pool).GetUserRole(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apierr.New(apierr.CodeUnauthorized, AccountGoneDetail)
	}
	if err != nil {
		return fmt.Errorf("get user role: %w", err)
	}
	if role != db.RoleAdmin {
		return apierr.New(apierr.CodeForbidden, AdminOnlyDetail)
	}
	return nil
}

func (s *Service) sessionUserID(token string) (uuid.UUID, bool) {
	payload, ok := s.signer.verify(purposeSession, token, time.Now())
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(payload)
	return id, err == nil
}

func (s *Service) pendingEmail(token string) (string, bool) {
	return s.signer.verify(purposePending, token, time.Now())
}

func loginFailed(ctx context.Context, reason string, attrs ...any) error {
	slog.WarnContext(ctx, "login_failed", append([]any{"reason", reason}, attrs...)...)
	return apierr.New(apierr.CodeLoginFailed, "Google sign-in failed. Please try again.")
}
