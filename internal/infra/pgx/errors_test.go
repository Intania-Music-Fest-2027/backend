package pgx_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

func TestUniqueViolation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		err        error
		constraint string
		ok         bool
	}{
		{"wrapped unique violation", fmt.Errorf("create user: %w", &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}), "users_email_key", true},
		{"other database error", &pgconn.PgError{Code: "23503", ConstraintName: "users_invited_by_fkey"}, "", false},
		{"not a database error", errors.New("boom"), "", false},
		{"nil", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			constraint, ok := pgx.UniqueViolation(tt.err)
			if constraint != tt.constraint || ok != tt.ok {
				t.Errorf("UniqueViolation = %q, %v, want %q, %v", constraint, ok, tt.constraint, tt.ok)
			}
		})
	}
}
