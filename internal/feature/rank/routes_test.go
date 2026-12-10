package rank_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

type rankedGroup struct {
	Rank    int    `json:"rank"`
	Group   string `json:"group"`
	Members int    `json:"members"`
}

func TestGroups_SignedOutIsUnauthorizedWhenOpen(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	setSettings(t, s.Pool, true, true)
	assertUnauthorized(t, s)
}

func TestGroups_SignedOutIsUnauthorizedWhenClosed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	assertUnauthorized(t, s)
}

func TestGroups_ClosedByDefault(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	assertRankClosed(t, s)
}

func TestGroups_ClosedWhenEngRoundClosed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	setSettings(t, s.Pool, false, true)
	assertRankClosed(t, s)
}

func TestGroups_ClosedWhenPageClosed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	setSettings(t, s.Pool, true, false)
	assertRankClosed(t, s)
}

func TestGroups_OpenRanksAllGroupsWithTies(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	setSettings(t, s.Pool, true, true)
	counts := map[string]int{"A": 5, "C": 5, "F": 3, "H": 3, "M": 1}
	seq := 0
	for _, group := range []string{"A", "C", "F", "H", "M"} {
		for range counts[group] {
			seq++
			insertEngUser(t, s.Pool, seq, group)
		}
	}
	for _, group := range []string{"Z", "a"} {
		seq++
		insertUser(t, s.Pool, seq, "eng_student", "eng", "21", &group)
	}
	seq++
	insertUser(t, s.Pool, seq, "chula_student", "chula", "20", nil)

	status, _, body := get(t, s, "/api/v1/rank/groups")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var out struct {
		Groups []rankedGroup `json:"groups"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}

	want := []rankedGroup{
		{1, "A", 5}, {1, "C", 5}, {3, "F", 3}, {3, "H", 3}, {5, "M", 1},
		{6, "B", 0}, {6, "Dog", 0}, {6, "E", 0}, {6, "G", 0}, {6, "J", 0}, {6, "K", 0},
		{6, "L", 0}, {6, "N", 0}, {6, "P", 0}, {6, "Q", 0}, {6, "R", 0}, {6, "S", 0},
		{6, "T", 0},
	}
	if len(out.Groups) != 18 {
		t.Fatalf("got %d groups, want 18: %s", len(out.Groups), body)
	}
	if !slices.Equal(out.Groups, want) {
		t.Errorf("groups %v\nwant %v", out.Groups, want)
	}
}

func TestGroups_OpenNoSignUpsAllRankOne(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	setSettings(t, s.Pool, true, true)

	got := getOpenRanking(t, s)

	want := []rankedGroup{
		{1, "A", 0}, {1, "B", 0}, {1, "C", 0}, {1, "Dog", 0}, {1, "E", 0}, {1, "F", 0},
		{1, "G", 0}, {1, "H", 0}, {1, "J", 0}, {1, "K", 0}, {1, "L", 0}, {1, "M", 0},
		{1, "N", 0}, {1, "P", 0}, {1, "Q", 0}, {1, "R", 0}, {1, "S", 0}, {1, "T", 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("groups %v\nwant %v", got, want)
	}
}

func TestGroups_OpenThreeWayTieLeavesGap(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s)
	setSettings(t, s.Pool, true, true)
	counts := map[string]int{"A": 4, "B": 4, "C": 4, "Dog": 2, "E": 1}
	seq := 100
	for _, group := range []string{"A", "B", "C", "Dog", "E"} {
		for range counts[group] {
			seq++
			insertEngUser(t, s.Pool, seq, group)
		}
	}

	got := getOpenRanking(t, s)

	want := []rankedGroup{
		{1, "A", 4}, {1, "B", 4}, {1, "C", 4}, {4, "Dog", 2}, {5, "E", 1},
		{6, "F", 0}, {6, "G", 0}, {6, "H", 0}, {6, "J", 0}, {6, "K", 0}, {6, "L", 0}, {6, "M", 0},
		{6, "N", 0}, {6, "P", 0}, {6, "Q", 0}, {6, "R", 0}, {6, "S", 0}, {6, "T", 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("groups %v\nwant %v", got, want)
	}
}

func TestOpenAPI_ListsRankGroups(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, _, body := get(t, s, "/openapi.json")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var doc struct {
		Paths map[string]struct {
			Get struct {
				OperationID string                     `json:"operationId"`
				Tags        []string                   `json:"tags"`
				Responses   map[string]json.RawMessage `json:"responses"`
			} `json:"get"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode openapi.json: %v", err)
	}
	op, ok := doc.Paths["/api/v1/rank/groups"]
	if !ok {
		t.Fatalf("openapi.json has no path /api/v1/rank/groups")
	}
	if op.Get.OperationID != "rank-groups" || !slices.Contains(op.Get.Tags, "rank") {
		t.Errorf("operation %q tags %v, want rank-groups and tag rank", op.Get.OperationID, op.Get.Tags)
	}
	if _, ok := op.Get.Responses["401"]; !ok {
		t.Errorf("/api/v1/rank/groups has no 401 response in openapi.json")
	}
	if _, ok := op.Get.Responses["403"]; !ok {
		t.Errorf("/api/v1/rank/groups has no 403 response in openapi.json")
	}
}

func setSettings(t *testing.T, pool *pgxpool.Pool, roundEngOpen, pageOpen bool) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"UPDATE site_settings SET round_eng_open = $1, group_rank_page_open = $2 WHERE id = 1",
		roundEngOpen, pageOpen)
	if err != nil {
		t.Fatalf("update site_settings: %v", err)
	}
}

func assertUnauthorized(t *testing.T, s *apptest.Server) {
	t.Helper()
	resp := s.Do(t, http.MethodGet, "/api/v1/rank/groups", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func signIn(t *testing.T, s *apptest.Server) {
	t.Helper()
	s.SeedUser(t, "viewer@example.com")
	s.LoginAs(t, "viewer@example.com")
}

func assertRankClosed(t *testing.T, s *apptest.Server) {
	t.Helper()
	status, header, body := get(t, s, "/api/v1/rank/groups")
	if status != http.StatusForbidden {
		t.Fatalf("status %d, body %s", status, body)
	}
	if ct := header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type %q", ct)
	}
	var p struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}
	if p.Code != "RANK_CLOSED" || p.Status != http.StatusForbidden {
		t.Errorf("got code %q status %d, want RANK_CLOSED 403", p.Code, p.Status)
	}
	if p.Detail != "Group rank isn't open right now." {
		t.Errorf("detail %q", p.Detail)
	}
}

func insertEngUser(t *testing.T, pool *pgxpool.Pool, seq int, group string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
INSERT INTO users (email, student_id, faculty, user_type, first_name, last_name, phone, gender, eng_group, invite_code, round)
VALUES ($1, $2, '21', 'eng_student', 'Test', 'User', $3, 'unspecified', $4, $5, 'eng')`,
		fmt.Sprintf("rank%d@example.com", seq),
		fmt.Sprintf("65%06d21", seq),
		fmt.Sprintf("08%08d", seq),
		group,
		fmt.Sprintf("%06X", seq),
	)
	if err != nil {
		t.Fatalf("insert user %d in group %s: %v", seq, group, err)
	}
}

func insertUser(t *testing.T, pool *pgxpool.Pool, seq int, userType, round, faculty string, engGroup *string) {
	t.Helper()
	var studentID *string
	if userType == "eng_student" || userType == "chula_student" {
		s := fmt.Sprintf("65%06d%s", seq, faculty)
		studentID = &s
	}
	_, err := pool.Exec(context.Background(), `
INSERT INTO users (email, student_id, faculty, user_type, first_name, last_name, phone, gender, eng_group, invite_code, round)
VALUES ($1, $2, $3, $4::user_type, 'Test', 'User', $5, 'unspecified', $6, $7, $8::registration_round)`,
		fmt.Sprintf("rank%d@example.com", seq),
		studentID,
		nullIfEmpty(faculty),
		userType,
		fmt.Sprintf("08%08d", seq),
		engGroup,
		fmt.Sprintf("%06X", seq),
		round,
	)
	if err != nil {
		t.Fatalf("insert user %d (%s): %v", seq, userType, err)
	}
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func get(t *testing.T, s *apptest.Server, path string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := s.Client.Get(s.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header, body
}

func getOpenRanking(t *testing.T, s *apptest.Server) []rankedGroup {
	t.Helper()
	status, _, body := get(t, s, "/api/v1/rank/groups")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var out struct {
		Groups []rankedGroup `json:"groups"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}
	if len(out.Groups) != 18 {
		t.Fatalf("got %d groups, want 18: %s", len(out.Groups), body)
	}
	return out.Groups
}
