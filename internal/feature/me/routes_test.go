package me_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

type profile struct {
	Email     string  `json:"email"`
	UserType  string  `json:"userType"`
	FirstName string  `json:"firstName"`
	LastName  string  `json:"lastName"`
	Nickname  *string `json:"nickname"`
	Phone     string  `json:"phone"`
	Gender    string  `json:"gender"`
}

const email = "someone@gmail.com"

func TestMe_NotSignedIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		resp := s.Do(t, method, "/api/v1/me", map[string]string{})
		if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
			t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
		}
	}
}

func TestMe_SignedOutInvalidBodyIsUnauthorized(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodPatch, "/api/v1/me", map[string]string{"phone": "12345"})
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestMe_DeletedUser(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	id := s.SeedUser(t, email)
	s.LoginAs(t, email)
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", id); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		resp := s.Do(t, method, "/api/v1/me", map[string]string{})
		if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
			t.Errorf("%s: status %d, body %s", method, resp.StatusCode, resp.Body)
		}
	}
}

func TestMe_Get(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, email)
	s.LoginAs(t, email)
	got := decode(t, s.Do(t, http.MethodGet, "/api/v1/me", nil))
	if got.Email != email || got.UserType != "other" || got.FirstName != "Test" {
		t.Errorf("profile %+v", got)
	}
}

func TestMe_UpdateInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body map[string]string
	}{
		{"phone too short", map[string]string{"phone": "081234567"}},
		{"phone not starting with 0", map[string]string{"phone": "8123456789"}},
		{"phone with dashes", map[string]string{"phone": "081-234-56"}},
		{"unknown gender", map[string]string{"gender": "robot"}},
		{"blank first name", map[string]string{"firstName": "  "}},
		{"empty last name", map[string]string{"lastName": ""}},
		{"name with trailing space", map[string]string{"firstName": "Somchai "}},
		{"read-only field", map[string]string{"email": "other@gmail.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			s.SeedUser(t, email)
			s.LoginAs(t, email)
			resp := s.Do(t, http.MethodPatch, "/api/v1/me", tt.body)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
			}
		})
	}
}

func TestMe_UpdateChangesOnlySentFields(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	s.SeedUser(t, email)
	s.LoginAs(t, email)

	got := decode(t, s.Do(t, http.MethodPatch, "/api/v1/me", map[string]string{
		"firstName": "สมชาย",
		"nickname":  "Chai",
		"phone":     "0998887777",
		"gender":    "male",
	}))
	if got.FirstName != "สมชาย" || got.LastName != "User" || got.Nickname == nil || *got.Nickname != "Chai" ||
		got.Phone != "0998887777" || got.Gender != "male" {
		t.Errorf("after update %+v", got)
	}

	got = decode(t, s.Do(t, http.MethodPatch, "/api/v1/me", map[string]string{"nickname": ""}))
	if got.Nickname != nil || got.FirstName != "สมชาย" {
		t.Errorf("after clearing nickname %+v", got)
	}

	if stored := decode(t, s.Do(t, http.MethodGet, "/api/v1/me", nil)); stored != got {
		t.Errorf("GET /me %+v, want %+v", stored, got)
	}
}

func decode(t *testing.T, resp *apptest.Response) profile {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var p profile
	if err := json.Unmarshal(resp.Body, &p); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return p
}
