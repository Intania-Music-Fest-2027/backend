package pgx_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/pgx"
)

func TestIsUniqueViolation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "matching constraint", err: &pgconn.PgError{Code: "23505", ConstraintName: "scans_idempotency_key_key"}, want: true},
		{name: "wrapped", err: fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "scans_idempotency_key_key"}), want: true},
		{name: "other constraint", err: &pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"}, want: false},
		{name: "other sqlstate", err: &pgconn.PgError{Code: "23503", ConstraintName: "scans_idempotency_key_key"}, want: false},
		{name: "plain error", err: errors.New("boom"), want: false},
		{name: "nil", err: nil, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := pgx.IsUniqueViolation(c.err, "scans_idempotency_key_key"); got != c.want {
				t.Errorf("IsUniqueViolation = %v, want %v", got, c.want)
			}
		})
	}
}
