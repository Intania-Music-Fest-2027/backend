package invite

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/points"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const newCodeAttempts = 5

type Service struct {
	pool        *pgxpool.Pool
	frontendURL string
}

func NewService(pool *pgxpool.Pool, frontendURL string) *Service {
	return &Service{pool: pool, frontendURL: frontendURL}
}

type Result struct {
	InviterID       uuid.UUID
	InviterNickname *string
	InviterPoints   int32
	InviteePoints   int32
}

type Preview struct {
	Valid           bool
	InviterNickname *string
}

type Summary struct {
	InviteCode      string
	InviteLink      string
	InvitedCount    int64
	Invited         bool
	InviterNickname *string
}

func (s *Service) Apply(ctx context.Context, q *db.Queries, inviteeID uuid.UUID, rawCode string) (Result, error) {
	code, ok := NormalizeCode(rawCode)
	if !ok {
		return Result{}, apierr.New(apierr.CodeValidationFailed, "The invite code must be 6 letters or digits.")
	}

	invitedBy, err := q.LockUserForInvite(ctx, inviteeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, apierr.New(apierr.CodeNotRegistered, "The user has not signed up.")
	}
	if err != nil {
		return Result{}, fmt.Errorf("lock user for invite: %w", err)
	}
	if invitedBy != nil {
		return Result{}, errAlreadyInvited()
	}

	inviter, err := q.GetInviterByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, apierr.New(apierr.CodeInviteNotFound, "The invite code does not exist.")
	}
	if err != nil {
		return Result{}, fmt.Errorf("get inviter by code: %w", err)
	}
	if inviter.ID == inviteeID {
		return Result{}, apierr.New(apierr.CodeSelfInvite, "You cannot use your own invite code.")
	}

	site, err := q.GetSiteSettings(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("get site settings: %w", err)
	}
	inviterPts, inviteePts := InvitePoints(inviter.UserType == db.UserTypeEngStudent, Rates{
		EngInviter:   site.EngInviterPoints,
		EngInvitee:   site.EngInviteePoints,
		OtherInviter: site.OtherInviterPoints,
		OtherInvitee: site.OtherInviteePoints,
	})

	n, err := q.SetInvitedBy(ctx, db.SetInvitedByParams{InviterID: &inviter.ID, InviteeID: inviteeID})
	if err != nil {
		return Result{}, fmt.Errorf("set invited by: %w", err)
	}
	if n == 0 {
		return Result{}, errAlreadyInvited()
	}

	if err := award(ctx, q, inviter.ID, inviterPts, db.PointSourceInviter, inviteeID); err != nil {
		return Result{}, err
	}
	if err := award(ctx, q, inviteeID, inviteePts, db.PointSourceInvitee, inviter.ID); err != nil {
		return Result{}, err
	}

	return Result{
		InviterID:       inviter.ID,
		InviterNickname: inviter.Nickname,
		InviterPoints:   inviterPts,
		InviteePoints:   inviteePts,
	}, nil
}

func (s *Service) Redeem(ctx context.Context, userID uuid.UUID, rawCode string) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	res, err := s.Apply(ctx, db.New(tx), userID, rawCode)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}
	return res, nil
}

func (s *Service) NewInviteCode(ctx context.Context, q *db.Queries) (string, error) {
	for range newCodeAttempts {
		code, err := newCode()
		if err != nil {
			return "", err
		}
		taken, err := q.InviteCodeExists(ctx, code)
		if err != nil {
			return "", fmt.Errorf("check invite code: %w", err)
		}
		if !taken {
			return code, nil
		}
	}
	return "", fmt.Errorf("no free invite code after %d attempts", newCodeAttempts)
}

func (s *Service) Preview(ctx context.Context, rawCode string) (Preview, error) {
	code, ok := NormalizeCode(rawCode)
	if !ok {
		return Preview{}, nil
	}
	inviter, err := db.New(s.pool).GetInviterByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preview{}, nil
	}
	if err != nil {
		return Preview{}, fmt.Errorf("get inviter by code: %w", err)
	}
	return Preview{Valid: true, InviterNickname: inviter.Nickname}, nil
}

func (s *Service) Summary(ctx context.Context, userID uuid.UUID) (Summary, error) {
	row, err := db.New(s.pool).GetInviteSummary(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Summary{}, apierr.New(apierr.CodeNotRegistered, "The user has not signed up.")
	}
	if err != nil {
		return Summary{}, fmt.Errorf("get invite summary: %w", err)
	}
	return Summary{
		InviteCode:      row.InviteCode,
		InviteLink:      s.frontendURL + "/register?ref=" + row.InviteCode,
		InvitedCount:    row.InvitedCount,
		Invited:         row.InviterID != nil,
		InviterNickname: row.InviterNickname,
	}, nil
}

func award(ctx context.Context, q *db.Queries, userID uuid.UUID, amount int32, source db.PointSource, refID uuid.UUID) error {
	if amount == 0 {
		return nil
	}
	_, err := points.Add(ctx, q, points.Entry{UserID: userID, Amount: amount, Source: source, RefID: &refID})
	return err
}

func errAlreadyInvited() error {
	return apierr.New(apierr.CodeAlreadyInvited, "This account already used an invite code.")
}

func newCode() (string, error) {
	buf := make([]byte, 32)
	for {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("read random bytes: %w", err)
		}
		if code, ok := codeFromBytes(buf); ok {
			return code, nil
		}
	}
}
