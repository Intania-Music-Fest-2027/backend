package signup

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/invite"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

const inviteCodeAttempts = 3

const alreadySignedUpDetail = "This account has already signed up."

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Service
	invite   *invite.Service
}

func NewService(pool *pgxpool.Pool, settingsSvc *settings.Service, inviteSvc *invite.Service) *Service {
	return &Service{pool: pool, settings: settingsSvc, invite: inviteSvc}
}

type Input struct {
	Form
	FirstName   string
	LastName    string
	Nickname    *string
	Phone       string
	Gender      string
	InviterCode string
}

type Prefill struct {
	Email           string
	UserType        string
	CanPickUserType bool
	StudentID       string
	Year            int
	Faculty         string
}

func (s *Service) Prefill(email string) (Prefill, error) {
	id, err := auth.Classify(email, time.Now())
	if err != nil {
		return Prefill{}, err
	}
	userType, canPick := SuggestedUserType(id)
	return Prefill{
		Email:           id.Email,
		UserType:        userType,
		CanPickUserType: canPick,
		StudentID:       id.StudentID,
		Year:            id.Year,
		Faculty:         id.Faculty,
	}, nil
}

func (s *Service) SignUp(ctx context.Context, email string, in Input) (db.User, error) {
	var inviterCode string
	if strings.TrimSpace(in.InviterCode) != "" {
		code, err := invite.ParseCode(in.InviterCode)
		if err != nil {
			return db.User{}, err
		}
		inviterCode = code
	}
	id, err := auth.Classify(email, time.Now())
	if err != nil {
		return db.User{}, err
	}
	site, err := s.settings.Get(ctx)
	if err != nil {
		return db.User{}, err
	}
	dec, err := Decide(id, auth.OpenRounds{Eng: site.RoundEngOpen, Chula: site.RoundChulaOpen, External: site.RoundExternalOpen}, in.Form)
	if err != nil {
		return db.User{}, err
	}
	params := db.CreateUserParams{
		Email:         id.Email,
		UserType:      db.UserType(dec.UserType),
		UserTypeOther: in.UserTypeOther,
		FirstName:     in.FirstName,
		LastName:      in.LastName,
		Nickname:      in.Nickname,
		Phone:         in.Phone,
		Gender:        in.Gender,
		EngGroup:      in.EngGroup,
		Round:         db.RegistrationRound(dec.Round),
	}
	if id.Kind == auth.KindStudent {
		year := int16(id.Year)
		params.StudentID, params.Year, params.Faculty = &id.StudentID, &year, &id.Faculty
	}
	if params.Nickname != nil && *params.Nickname == "" {
		params.Nickname = nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.User{}, fmt.Errorf("begin sign-up: %w", err)
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)

	var u db.User
	for attempt := 1; ; attempt++ {
		params.InviteCode, err = s.invite.NewInviteCode(ctx, q)
		if err != nil {
			return db.User{}, err
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return db.User{}, fmt.Errorf("begin create user: %w", err)
		}
		u, err = db.New(sp).CreateUser(ctx, params)
		c, unique := pgx.UniqueViolation(err)
		if unique && c == "users_invite_code_key" && attempt < inviteCodeAttempts {
			if err := sp.Rollback(ctx); err != nil {
				return db.User{}, fmt.Errorf("roll back create user: %w", err)
			}
			continue
		}
		if unique && (c == "users_email_key" || c == "users_student_id_key") {
			return db.User{}, apierr.New(apierr.CodeAlreadySignedUp, alreadySignedUpDetail)
		}
		if err != nil {
			return db.User{}, fmt.Errorf("create user: %w", err)
		}
		if err := sp.Commit(ctx); err != nil {
			return db.User{}, fmt.Errorf("release create user: %w", err)
		}
		break
	}

	attrs := []any{"user_id", u.ID, "user_type", u.UserType, "round", u.Round}
	if inviterCode != "" {
		res, err := s.invite.Apply(ctx, q, u.ID, inviterCode)
		if err != nil {
			return db.User{}, err
		}
		u.InvitedBy = &res.InviterID
		attrs = append(attrs, "inviter_id", res.InviterID)
	}

	if err := tx.Commit(ctx); err != nil {
		return db.User{}, fmt.Errorf("commit sign-up: %w", err)
	}
	slog.InfoContext(ctx, "signup", attrs...)
	auth.RecordSignupEvent(ctx, db.New(s.pool), id, db.SignupOutcomeSignedUp)
	return u, nil
}
