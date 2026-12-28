package participants

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/db"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const (
	selfRoleChangeDetail = "You cannot change your own role."
	userNotFoundDetail   = "The user does not exist."
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type Filter struct {
	Role     string
	UserType string
	Round    string
	Faculty  string
	Year     int32
	Search   string
	Limit    int32
	Offset   int32
}

type Page struct {
	Total int64
	Users []User
}

type User struct {
	ID        uuid.UUID
	FirstName string
	LastName  string
	Nickname  *string
	Year      *int
	Faculty   *string
	StudentID *string
	UserType  string
	Role      string
	CreatedAt time.Time
}

func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	filter := db.CountParticipantsParams{
		Role:     optional(db.Role(f.Role)),
		UserType: optional(db.UserType(f.UserType)),
		Round:    optional(db.RegistrationRound(f.Round)),
		Faculty:  optional(f.Faculty),
		Year:     optional(f.Year),
		Search:   optional(cleanSearch(f.Search)),
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Page{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)

	total, err := q.CountParticipants(ctx, filter)
	if err != nil {
		return Page{}, fmt.Errorf("count participants: %w", err)
	}
	rows, err := q.ListParticipants(ctx, db.ListParticipantsParams{
		Role:      filter.Role,
		UserType:  filter.UserType,
		Round:     filter.Round,
		Faculty:   filter.Faculty,
		Year:      filter.Year,
		Search:    filter.Search,
		RowLimit:  f.Limit,
		RowOffset: f.Offset,
	})
	if err != nil {
		return Page{}, fmt.Errorf("list participants: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Page{}, fmt.Errorf("commit: %w", err)
	}

	page := Page{Total: total, Users: make([]User, 0, len(rows))}
	for _, r := range rows {
		page.Users = append(page.Users, toUser(r))
	}
	return page, nil
}

func (s *Service) ChangeRole(ctx context.Context, adminID, userID uuid.UUID, role string) (User, error) {
	if adminID == userID {
		return User{}, apierr.New(apierr.CodeSelfRoleChange, selfRoleChangeDetail)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)

	rows, err := q.LockParticipants(ctx, db.LockParticipantsParams{AdminID: adminID, UserID: userID})
	if err != nil {
		return User{}, fmt.Errorf("lock participants: %w", err)
	}
	locked := make(map[uuid.UUID]User, len(rows))
	for _, r := range rows {
		locked[r.ID] = toUser(db.ListParticipantsRow(r))
	}
	admin, ok := locked[adminID]
	if !ok {
		return User{}, apierr.New(apierr.CodeUnauthorized, auth.AccountGoneDetail)
	}
	if admin.Role != string(db.RoleAdmin) {
		return User{}, apierr.New(apierr.CodeForbidden, auth.AdminOnlyDetail)
	}
	user, ok := locked[userID]
	if !ok {
		return User{}, apierr.New(apierr.CodeUserNotFound, userNotFoundDetail)
	}

	if user.Role == role {
		return user, nil
	}

	if err := q.SetUserRole(ctx, db.SetUserRoleParams{ID: userID, Role: db.Role(role)}); err != nil {
		return User{}, fmt.Errorf("set user role: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, fmt.Errorf("commit: %w", err)
	}

	slog.InfoContext(ctx, "role_changed", "admin_id", adminID, "user_id", userID, "old", user.Role, "new", role)
	user.Role = role
	return user, nil
}

func toUser(r db.ListParticipantsRow) User {
	u := User{
		ID:        r.ID,
		FirstName: r.FirstName,
		LastName:  r.LastName,
		Nickname:  r.Nickname,
		Faculty:   r.Faculty,
		StudentID: r.StudentID,
		UserType:  string(r.UserType),
		Role:      string(r.Role),
		CreatedAt: r.CreatedAt.Time,
	}
	if r.Year != nil {
		y := int(*r.Year)
		u.Year = &y
	}
	return u
}

func cleanSearch(raw string) string {
	valid := strings.ToValidUTF8(strings.ReplaceAll(raw, "\x00", ""), "")
	return strings.Join(strings.Fields(valid), " ")
}

func optional[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
