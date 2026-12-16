package invite_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

const (
	rankPath    = "/api/v1/admin/invite/rank"
	seededUsers = 27
)

type rankBody struct {
	Total    int64        `json:"total"`
	Inviters []rankedUser `json:"inviters"`
}

type rankedUser struct {
	Rank         int64   `json:"rank"`
	UserID       string  `json:"userId"`
	FirstName    string  `json:"firstName"`
	LastName     string  `json:"lastName"`
	Nickname     *string `json:"nickname"`
	StudentID    *string `json:"studentId"`
	Year         *int    `json:"year"`
	Faculty      *string `json:"faculty"`
	EngGroup     *string `json:"engGroup"`
	UserType     string  `json:"userType"`
	InvitedCount int64   `json:"invitedCount"`
	InvitePoints int64   `json:"invitePoints"`
}

type rankSeed struct {
	t *testing.T
	s *apptest.Server
	n int
}

type placing struct {
	Name   string
	Rank   int64
	Count  int64
	Points int64
}

func TestInviterRank_SignedOut(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	resp := s.Do(t, http.MethodGet, rankPath, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func TestInviterRank_NotAdmin(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"user", "staff"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, role)

			resp := s.Do(t, http.MethodGet, rankPath, nil)

			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if code := resp.Code(t); code != "FORBIDDEN" {
				t.Errorf("code %q, want FORBIDDEN", code)
			}
		})
	}
}

func TestInviterRank_BadQuery(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")

	for _, query := range []string{"limit=0", "limit=1001", "offset=-1", "limit=abc"} {
		resp := s.Do(t, http.MethodGet, rankPath+"?"+query, nil)

		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, body %s", query, resp.StatusCode, resp.Body)
			continue
		}
		if code := resp.Code(t); code != "VALIDATION_FAILED" {
			t.Errorf("%s: code %q, want VALIDATION_FAILED", query, code)
		}
	}
}

func TestInviterRank_NobodyInvited(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &rankSeed{t: t, s: s}
	sd.user("Lonely", false, "user")
	gone := sd.user("InviteeGone", false, "user")
	sd.points(gone, 1, uuid.New())

	got := getRank(t, s, "")

	if got.Total != 3 || len(got.Inviters) != 3 {
		t.Fatalf("total %d, %d rows, want 3 and 3 (2 users and the admin)", got.Total, len(got.Inviters))
	}
	if got.Inviters[0].UserID != gone.String() {
		t.Errorf("first row %+v, want InviteeGone (most invite points)", got.Inviters[0])
	}
	for _, u := range got.Inviters {
		if u.Rank != 1 || u.InvitedCount != 0 {
			t.Errorf("row %+v, want rank 1 and 0 invited", u)
		}
	}
}

func TestInviterRank_OrderAndTies(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	names := seedRanking(&rankSeed{t: t, s: s})

	got := getRank(t, s, "")

	want := []placing{
		{"Staff", 1, 5, 10},
		{"Admin", 2, 4, 4},
		{"OtherMany", 3, 3, 3},
		{"EngTop", 4, 2, 4},
		{"OtherTwo", 4, 2, 2},
		{"EngOne", 6, 1, 2},
		{"ZeroRate", 6, 1, 0},
		{"InviteeGone", 8, 0, 1},
	}
	if got.Total != seededUsers {
		t.Errorf("total %d, want %d", got.Total, seededUsers)
	}
	placings := placingsOf(got, names)
	if len(placings) != seededUsers || !slices.Equal(placings[:len(want)], want) {
		t.Fatalf("ranking\n got %v\nwant %v, then users with rank 8 and 0 invited", placings, want)
	}
	for _, p := range placings[len(want):] {
		if p.Rank != 8 || p.Count != 0 || p.Points != 0 {
			t.Errorf("user who invited nobody: %v, want rank 8, 0 invited, 0 points", p)
		}
	}

	top := got.Inviters[0]
	if top.LastName != "User" || deref(top.Nickname) != "StaffNick" || top.UserType != "eng_student" ||
		deref(top.Faculty) != "21" || deref(top.EngGroup) != "A" || top.StudentID == nil || top.Year == nil || *top.Year != 2 {
		t.Errorf("eng inviter fields %+v", top)
	}
	other := got.Inviters[1]
	if other.UserType != "other" || other.StudentID != nil || other.Year != nil || other.Faculty != nil || other.EngGroup != nil {
		t.Errorf("non-student inviter fields %+v", other)
	}
}

func TestInviterRank_Pages(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	names := seedRanking(&rankSeed{t: t, s: s})

	page := getRank(t, s, "?limit=2&offset=3")

	if page.Total != seededUsers {
		t.Errorf("total %d, want %d", page.Total, seededUsers)
	}
	want := []placing{{"EngTop", 4, 2, 4}, {"OtherTwo", 4, 2, 2}}
	if placings := placingsOf(page, names); !slices.Equal(placings, want) {
		t.Errorf("page\n got %v\nwant %v", placings, want)
	}

	past := getRank(t, s, fmt.Sprintf("?offset=%d", seededUsers))

	if past.Total != seededUsers || past.Inviters == nil || len(past.Inviters) != 0 {
		t.Errorf("past the end: total %d inviters %v, want %d and an empty array", past.Total, past.Inviters, seededUsers)
	}
}

func signIn(t *testing.T, s *apptest.Server, role string) {
	t.Helper()
	email := role + "@example.com"
	s.SeedUser(t, email)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET role = $1::role WHERE email = $2", role, email); err != nil {
		t.Fatalf("set role %s: %v", role, err)
	}
	s.LoginAs(t, email)
}

func (sd *rankSeed) user(name string, eng bool, role string) uuid.UUID {
	sd.t.Helper()
	sd.n++
	var id uuid.UUID
	var err error
	if eng {
		err = sd.s.Pool.QueryRow(context.Background(), `
INSERT INTO users (email, student_id, year, faculty, user_type, first_name, last_name, nickname, phone, gender, eng_group, invite_code, round, role)
VALUES ($1, $2, 2, '21', 'eng_student', $3, 'User', $4, '0812345678', 'unspecified', 'A', $5, 'eng', $6::role)
RETURNING id`, fmt.Sprintf("rank%d@student.chula.ac.th", sd.n), fmt.Sprintf("68%06d21", sd.n), name, name+"Nick", rand.Text()[:6], role).Scan(&id)
	} else {
		err = sd.s.Pool.QueryRow(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, phone, gender, invite_code, round, role)
VALUES ($1, 'other', 'Test', $2, 'User', '0812345678', 'unspecified', $3, 'external', $4::role)
RETURNING id`, fmt.Sprintf("rank%d@example.com", sd.n), name, rand.Text()[:6], role).Scan(&id)
	}
	if err != nil {
		sd.t.Fatalf("seed user %s: %v", name, err)
	}
	return id
}

func (sd *rankSeed) points(userID uuid.UUID, amount int, ref uuid.UUID) {
	sd.t.Helper()
	if _, err := sd.s.Pool.Exec(context.Background(), `
INSERT INTO point_transactions (user_id, amount, source, ref_id) VALUES ($1, $2, 'inviter', $3)`, userID, amount, ref); err != nil {
		sd.t.Fatalf("insert inviter points: %v", err)
	}
}

func getRank(t *testing.T, s *apptest.Server, query string) rankBody {
	t.Helper()
	status, body := get(t, s, rankPath+query)
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var out rankBody
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return out
}

func seedRanking(sd *rankSeed) map[string]string {
	names := map[string]string{}
	add := func(name string, eng bool, role string) uuid.UUID {
		id := sd.user(name, eng, role)
		names[id.String()] = name
		return id
	}
	sd.invites(add("OtherTwo", false, "user"), 2, 1)
	sd.invites(add("EngOne", true, "user"), 1, 2)
	sd.invites(add("EngTop", true, "user"), 2, 2)
	sd.invites(add("OtherMany", false, "user"), 3, 1)
	sd.points(add("InviteeGone", false, "user"), 1, uuid.New())
	sd.invites(add("ZeroRate", false, "user"), 1, 0)
	sd.invites(add("Staff", true, "staff"), 5, 2)
	sd.invites(add("Admin", false, "admin"), 4, 1)
	return names
}

func (sd *rankSeed) invites(inviter uuid.UUID, friends, pointsEach int) {
	sd.t.Helper()
	for range friends {
		friend := sd.user("Friend", false, "user")
		if _, err := sd.s.Pool.Exec(context.Background(), `UPDATE users SET invited_by = $1 WHERE id = $2`, inviter, friend); err != nil {
			sd.t.Fatalf("set invited_by: %v", err)
		}
		if pointsEach > 0 {
			sd.points(inviter, pointsEach, friend)
		}
	}
}

func placingsOf(b rankBody, names map[string]string) []placing {
	out := make([]placing, 0, len(b.Inviters))
	for _, u := range b.Inviters {
		name, ok := names[u.UserID]
		if !ok {
			name = "unknown:" + u.FirstName
		}
		out = append(out, placing{Name: name, Rank: u.Rank, Count: u.InvitedCount, Points: u.InvitePoints})
	}
	return out
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
