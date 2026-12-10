package signup

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/settings"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

const alreadySignedUpDetail = "This account has already signed up."

type Service struct {
	pool     *pgxpool.Pool
	settings *settings.Service
}

func NewService(pool *pgxpool.Pool, settingsSvc *settings.Service) *Service {
	return &Service{pool: pool, settings: settingsSvc}
}

type Input struct {
	Form
	FirstName string
	LastName  string
	Nickname  *string
	Phone     string
	Gender    string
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
	id, err := auth.Classify(email, time.Now())
	if err != nil {
		return db.User{}, err
	}
	site, err := s.settings.Get(ctx)
	if err != nil {
		return db.User{}, err
	}
	dec, err := Decide(id, OpenRounds{Eng: site.RoundEngOpen, Chula: site.RoundChulaOpen, External: site.RoundExternalOpen}, in.Form)
	if err != nil {
		return db.User{}, err
	}
	code, err := placeholderInviteCode()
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
		InviteCode:    code,
		Round:         db.RegistrationRound(dec.Round),
	}
	if id.Kind == auth.KindStudent {
		year := int16(id.Year)
		params.StudentID, params.Year, params.Faculty = &id.StudentID, &year, &id.Faculty
	}
	if params.Nickname != nil && *params.Nickname == "" {
		params.Nickname = nil
	}

	u, err := db.New(s.pool).CreateUser(ctx, params)
	if c, ok := pgx.UniqueViolation(err); ok && (c == "users_email_key" || c == "users_student_id_key") {
		return db.User{}, apierr.New(apierr.CodeAlreadySignedUp, alreadySignedUpDetail)
	}
	if err != nil {
		return db.User{}, fmt.Errorf("create user: %w", err)
	}
	slog.InfoContext(ctx, "signup", "user_id", u.ID, "user_type", u.UserType, "round", u.Round)
	return u, nil
}

// TODO: replace with invite.NewInviteCode, and apply the invite code from the form in the same transaction, once feature/invite-code is merged.
func placeholderInviteCode() (string, error) {
	const alphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	code := make([]byte, 6)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", fmt.Errorf("read random number: %w", err)
		}
		code[i] = alphabet[n.Int64()]
	}
	return string(code), nil
}
