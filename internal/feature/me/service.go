package me

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type ProfileUpdate struct {
	FirstName *string
	LastName  *string
	Nickname  *string
	Phone     *string
	Gender    *string
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID) (db.User, error) {
	u, err := db.New(s.pool).GetUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, errAccountGone()
	}
	if err != nil {
		return db.User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

func (s *Service) Update(ctx context.Context, userID uuid.UUID, p ProfileUpdate) (db.User, error) {
	u, err := db.New(s.pool).UpdateProfile(ctx, db.UpdateProfileParams{
		ID:        userID,
		FirstName: p.FirstName,
		LastName:  p.LastName,
		Nickname:  p.Nickname,
		Phone:     p.Phone,
		Gender:    p.Gender,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, errAccountGone()
	}
	if err != nil {
		return db.User{}, fmt.Errorf("update profile: %w", err)
	}
	return u, nil
}

func errAccountGone() error {
	return apierr.New(apierr.CodeUnauthorized, auth.AccountGoneDetail)
}
