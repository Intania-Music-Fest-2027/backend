package apptest

import (
	"context"
	"crypto/rand"
	"testing"

	"github.com/google/uuid"
)

func (s *Server) SeedUser(t testing.TB, email string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := s.Pool.QueryRow(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, phone, gender, invite_code, round)
VALUES ($1, 'other', 'Test', 'Test', 'User', '0812345678', 'unspecified', $2, 'external')
RETURNING id`, email, rand.Text()[:6]).Scan(&id)
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}
