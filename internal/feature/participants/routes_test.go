package participants_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

const usersPath = "/v1/admin/users"

type listBody struct {
	Total int64     `json:"total"`
	Users []userRow `json:"users"`
}

type userRow struct {
	ID        uuid.UUID `json:"id"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	Nickname  *string   `json:"nickname"`
	Year      *int      `json:"year"`
	Faculty   *string   `json:"faculty"`
	StudentID *string   `json:"studentId"`
	UserType  string    `json:"userType"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type person struct {
	Email     string
	StudentID *string
	Year      *int
	Faculty   *string
	UserType  string
	FirstName string
	LastName  string
	Nickname  *string
	Round     string
	Role      string
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestParticipants_AccessDenied(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		role       string
		wantStatus int
		wantCode   string
	}{
		{name: "signed out", wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "user", role: "user", wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "staff", role: "staff", wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			target := s.SeedUser(t, "target@example.com")
			if c.role != "" {
				signIn(t, s, c.role+"@example.com", c.role)
			}

			wantProblem(t, s.Do(t, http.MethodGet, usersPath, nil), c.wantStatus, c.wantCode)
			wantProblem(t, changeRole(t, s, target.String(), "admin"), c.wantStatus, c.wantCode)
			wantRole(t, s, target, "user")
		})
	}
}

func TestListUsers_BadQuery(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin@example.com", "admin")

	for _, query := range []string{
		"role=owner", "userType=alien", "round=vip", "faculty=2", "faculty=ab", "year=0", "year=abc",
		"limit=0", "limit=1001", "offset=-1", "q=" + strings.Repeat("a", 101),
	} {
		t.Run(query[:min(len(query), 20)], func(t *testing.T) {
			wantProblem(t, s.Do(t, http.MethodGet, usersPath+"?"+query, nil), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
		})
	}
}

func TestListUsers_FiltersAndSearch(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	seedPeople(t, s)

	everyone := []string{"Dana", "Chai", "Beam", "Anan", "Test"}
	cases := []struct {
		name  string
		query url.Values
		want  []string
	}{
		{name: "no filter, newest first", want: everyone},
		{name: "role", query: url.Values{"role": {"staff"}}, want: []string{"Beam"}},
		{name: "user type", query: url.Values{"userType": {"chula_staff"}}, want: []string{"Chai"}},
		{name: "round", query: url.Values{"round": {"chula"}}, want: []string{"Chai", "Beam"}},
		{name: "faculty", query: url.Values{"faculty": {"21"}}, want: []string{"Anan"}},
		{name: "year", query: url.Values{"year": {"3"}}, want: []string{"Beam"}},
		{name: "filters combine with and", query: url.Values{"round": {"chula"}, "role": {"user"}}, want: []string{"Chai"}},
		{name: "filter and search", query: url.Values{"round": {"chula"}, "q": {"anan"}}, want: []string{}},
		{name: "first name, any case", query: url.Values{"q": {"aNa"}}, want: []string{"Dana", "Anan"}},
		{name: "full name with extra spaces", query: url.Values{"q": {"  anan   jaidee "}}, want: []string{"Anan"}},
		{name: "last name", query: url.Values{"q": {"suksan"}}, want: []string{"Beam"}},
		{name: "thai nickname", query: url.Values{"q": {"หมู"}}, want: []string{"Beam"}},
		{name: "email", query: url.Values{"q": {"DANA.X@"}}, want: []string{"Dana"}},
		{name: "start of student id", query: url.Values{"q": {"6830"}}, want: []string{"Anan"}},
		{name: "middle of student id", query: url.Values{"q": {"3000"}}, want: []string{}},
		{name: "percent is a plain character", query: url.Values{"q": {"%"}}, want: []string{}},
		{name: "underscore is a plain character", query: url.Values{"q": {"_"}}, want: []string{"Dana"}},
		{name: "blank search is no filter", query: url.Values{"q": {"   "}}, want: everyone},
		{name: "nul and broken utf-8 are dropped", query: url.Values{"q": {"\x00anan\xff"}}, want: []string{"Anan"}},
		{name: "empty filters are no filter", query: url.Values{"role": {""}, "userType": {""}, "round": {""}, "faculty": {""}, "year": {""}, "q": {""}}, want: everyone},
		{name: "nothing matches", query: url.Values{"q": {"nobody"}}, want: []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := list(t, s, c.query)

			if names := firstNames(got.Users); !slices.Equal(names, c.want) {
				t.Errorf("users %v, want %v", names, c.want)
			}
			if got.Total != int64(len(c.want)) {
				t.Errorf("total %d, want %d", got.Total, len(c.want))
			}
			if got.Users == nil {
				t.Error("users is null, want an array")
			}
		})
	}
}

func TestListUsers_SearchNameSavedWithExtraSpaces(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin@example.com", "admin")
	id := s.SeedUser(t, "spaces@example.com")
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET first_name = 'Mary  Ann', last_name = 'Le   Roy', nickname = $2 WHERE id = $1", id, "Big\u00a0M"); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{"Mary  Ann", "mary ann", "ann le roy", "Le   Roy", "le\u00a0roy", "Big\u00a0M", "big m"} {
		got := list(t, s, url.Values{"q": {q}})
		if got.Total != 1 || len(got.Users) != 1 || got.Users[0].ID != id {
			t.Errorf("q=%q: total %d users %v, want only the user with extra spaces", q, got.Total, firstNames(got.Users))
			continue
		}
		if name := got.Users[0].FirstName; name != "Mary  Ann" {
			t.Errorf("q=%q: first name %q, want it as saved", q, name)
		}
	}
}

func TestListUsers_Row(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	ids := seedPeople(t, s)

	var raw struct {
		Users []map[string]any `json:"users"`
	}
	decode(t, s.Do(t, http.MethodGet, usersPath+"?q=anan", nil), &raw)
	if len(raw.Users) != 1 {
		t.Fatalf("got %d users, want 1", len(raw.Users))
	}
	got := raw.Users[0]
	created, err := time.Parse(time.RFC3339, got["createdAt"].(string))
	if err != nil {
		t.Fatalf("createdAt: %v", err)
	}
	got["createdAt"] = created.UTC().Format(time.RFC3339)
	want := map[string]any{
		"id": ids["Anan"].String(), "firstName": "Anan", "lastName": "Jaidee", "nickname": "Non", "year": 2.0,
		"faculty": "21", "studentId": "6830000021", "userType": "eng_student", "role": "user", "createdAt": "2026-12-01T00:00:00Z",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("row %v has %d fields, want only %d", got, len(got), len(want))
	}

	outsiders := list(t, s, url.Values{"q": {"dana"}}).Users
	if len(outsiders) != 1 {
		t.Fatalf("got %d outside users, want 1", len(outsiders))
	}
	if o := outsiders[0]; o.Nickname != nil || o.Year != nil || o.Faculty != nil || o.StudentID != nil {
		t.Errorf("outside user has student fields or a nickname: %+v", o)
	}
}

func TestListUsers_LimitsAndSameSignUpTime(t *testing.T) {
	t.Parallel()
	const users = 56
	s := apptest.NewServer(t)
	signIn(t, s, "admin@example.com", "admin")
	if _, err := s.Pool.Exec(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, phone, gender, invite_code, round)
SELECT 'bulk' || n || '@example.com', 'other', 'Test', 'Bulk', 'User', '0812345678', 'unspecified', lpad(n::text, 6, '0'), 'external'
FROM generate_series(1, $1::int) n`, users-1); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET created_at = '2026-12-01T00:00:00Z'"); err != nil {
		t.Fatalf("set created_at: %v", err)
	}

	for _, c := range []struct {
		query url.Values
		want  int
	}{
		{query: nil, want: 50},
		{query: url.Values{"limit": {"1"}}, want: 1},
		{query: url.Values{"limit": {"1000"}}, want: users},
		{query: url.Values{"offset": {"99"}}, want: 0},
	} {
		if got := list(t, s, c.query); got.Users == nil || len(got.Users) != c.want || got.Total != users {
			t.Errorf("%v: %d users, total %d, want %d and %d", c.query, len(got.Users), got.Total, c.want, users)
		}
	}

	seen := map[uuid.UUID]bool{}
	for offset := 0; offset < users; offset += 7 {
		for _, u := range list(t, s, url.Values{"limit": {"7"}, "offset": {strconv.Itoa(offset)}}).Users {
			if seen[u.ID] {
				t.Errorf("user %s is on two pages", u.ID)
			}
			seen[u.ID] = true
		}
	}
	if len(seen) != users {
		t.Errorf("all pages together have %d users, want %d", len(seen), users)
	}
}

func TestChangeRole_AppliesWithoutNewSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin@example.com", "admin")
	other := newClient(t, s)
	target := signIn(t, other, "target@example.com", "user")

	for _, step := range []struct {
		role       string
		wantStatus int
	}{
		{role: "staff", wantStatus: http.StatusForbidden},
		{role: "admin", wantStatus: http.StatusOK},
		{role: "admin", wantStatus: http.StatusOK},
		{role: "user", wantStatus: http.StatusForbidden},
	} {
		var got userRow
		decode(t, changeRole(t, s, target.String(), step.role), &got)

		if got.ID != target || got.Role != step.role {
			t.Errorf("response id %s role %q, want %s %q", got.ID, got.Role, target, step.role)
		}
		wantRole(t, s, target, step.role)
		if resp := other.Do(t, http.MethodGet, usersPath, nil); resp.StatusCode != step.wantStatus {
			t.Errorf("as %s: list status %d, want %d", step.role, resp.StatusCode, step.wantStatus)
		}
	}
}

func TestChangeRole_KeepsOtherColumns(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	target := seedPeople(t, s)["Anan"]
	before := otherColumns(t, s)

	var got userRow
	decode(t, changeRole(t, s, target.String(), "staff"), &got)

	if want := list(t, s, url.Values{"q": {"anan"}}).Users; len(want) != 1 || !reflect.DeepEqual(got, want[0]) {
		t.Errorf("response %+v, want the same row as the list %+v", got, want)
	}
	if after := otherColumns(t, s); after != before {
		t.Errorf("columns other than role and updated_at changed:\nbefore %s\nafter  %s", before, after)
	}
	var staff int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE role = 'staff'").Scan(&staff); err != nil {
		t.Fatal(err)
	}
	if staff != 2 {
		t.Errorf("%d staff, want 2: only the target changes", staff)
	}
}

func TestChangeRole_SameRoleWritesNothing(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin@example.com", "admin")
	target := s.SeedUser(t, "target@example.com")
	before := updatedAt(t, s, target)

	var got userRow
	decode(t, changeRole(t, s, target.String(), "user"), &got)

	if got.ID != target || got.Role != "user" || got.FirstName != "Test" {
		t.Errorf("response %+v, want the unchanged user %s", got, target)
	}
	if after := updatedAt(t, s, target); !after.Equal(before) {
		t.Errorf("updated_at moved from %s to %s, want no write", before, after)
	}

	decode(t, changeRole(t, s, target.String(), "staff"), &got)
	if after := updatedAt(t, s, target); !after.After(before) {
		t.Errorf("updated_at %s did not move after a real change", after)
	}
}

func TestChangeRole_Errors(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	admin := signIn(t, s, "admin@example.com", "admin")
	target := s.SeedUser(t, "target@example.com")

	cases := []struct {
		name       string
		id         string
		body       any
		wantStatus int
		wantCode   string
	}{
		{name: "own role", id: admin.String(), body: map[string]any{"role": "user"}, wantStatus: http.StatusBadRequest, wantCode: "SELF_ROLE_CHANGE"},
		{name: "unknown user", id: uuid.NewString(), body: map[string]any{"role": "staff"}, wantStatus: http.StatusNotFound, wantCode: "USER_NOT_FOUND"},
		{name: "id is not a uuid", id: "abc", body: map[string]any{"role": "staff"}, wantStatus: http.StatusUnprocessableEntity, wantCode: "VALIDATION_FAILED"},
		{name: "unknown role", id: target.String(), body: map[string]any{"role": "owner"}, wantStatus: http.StatusUnprocessableEntity, wantCode: "VALIDATION_FAILED"},
		{name: "empty role", id: target.String(), body: map[string]any{"role": ""}, wantStatus: http.StatusUnprocessableEntity, wantCode: "VALIDATION_FAILED"},
		{name: "missing role", id: target.String(), body: map[string]any{}, wantStatus: http.StatusUnprocessableEntity, wantCode: "VALIDATION_FAILED"},
		{name: "unknown field", id: target.String(), body: map[string]any{"role": "staff", "email": "x"}, wantStatus: http.StatusUnprocessableEntity, wantCode: "VALIDATION_FAILED"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantProblem(t, s.Do(t, http.MethodPatch, usersPath+"/"+c.id+"/role", c.body), c.wantStatus, c.wantCode)
			wantRole(t, s, admin, "admin")
			wantRole(t, s, target, "user")
		})
	}
}

func TestChangeRole_AdminsDemoteEachOther(t *testing.T) {
	t.Parallel()
	first := apptest.NewServer(t)
	second := newClient(t, first)
	firstID := signIn(t, first, "first@example.com", "admin")
	secondID := signIn(t, second, "second@example.com", "admin")

	var statuses [2]int
	var wg sync.WaitGroup
	wg.Go(func() { statuses[0] = changeRole(t, first, secondID.String(), "user").StatusCode })
	wg.Go(func() { statuses[1] = changeRole(t, second, firstID.String(), "user").StatusCode })
	wg.Wait()

	slices.Sort(statuses[:])
	if statuses != [2]int{http.StatusOK, http.StatusForbidden} {
		t.Errorf("statuses %v, want one 200 and one 403", statuses)
	}
	var admins int
	if err := first.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE role = 'admin'").Scan(&admins); err != nil {
		t.Fatal(err)
	}
	if admins != 1 {
		t.Errorf("%d admins left, want 1", admins)
	}
}

func TestChangeRole_UsersChangeWhileWaiting(t *testing.T) {
	t.Parallel()
	const adminEmail, targetEmail = "admin@example.com", "target@example.com"
	cases := []struct {
		name       string
		sql        string
		email      string
		wantStatus int
		wantCode   string
	}{
		{name: "admin demoted", sql: "UPDATE users SET role = 'user' WHERE email = $1", email: adminEmail, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "admin deleted", sql: "DELETE FROM users WHERE email = $1", email: adminEmail, wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHORIZED"},
		{name: "target deleted", sql: "DELETE FROM users WHERE email = $1", email: targetEmail, wantStatus: http.StatusNotFound, wantCode: "USER_NOT_FOUND"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, adminEmail, "admin")
			target := s.SeedUser(t, targetEmail)

			tx, wait := blockedRoleChange(t, s, target, c.sql, c.email)
			if err := tx.Commit(context.Background()); err != nil {
				t.Fatal(err)
			}

			wantProblem(t, wait(), c.wantStatus, c.wantCode)
			if c.email != targetEmail {
				wantRole(t, s, target, "user")
			}
		})
	}
}

func TestChangeRole_LocksLowerIDFirst(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	target := s.SeedUser(t, "target@example.com")
	admin := signIn(t, s, "admin@example.com", "admin")
	if bytes.Compare(target[:], admin[:]) >= 0 {
		t.Fatalf("target id %s is not lower than admin id %s", target, admin)
	}

	tx, wait := blockedRoleChange(t, s, target, "SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE", admin)
	_, err := s.Pool.Exec(context.Background(), "SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE NOWAIT", target)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Errorf("lock the lower id: error %v, want 55P03 because the role change already holds it", err)
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}

	if resp := wait(); resp.StatusCode != http.StatusOK {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	wantRole(t, s, target, "staff")
}

func TestParticipants_Logs(t *testing.T) {
	logs := captureLogs(t)
	s := apptest.NewServer(t)
	admin := signIn(t, s, "admin@example.com", "admin")
	target := seedPerson(t, s, person{Email: "secret.mail@student.chula.ac.th", StudentID: new("6830000021"), Year: new(2), Faculty: new("21"), UserType: "eng_student", FirstName: "Secretfirst", LastName: "Secretlast", Nickname: new("Secretnick"), Round: "eng", Role: "user"})

	list(t, s, url.Values{"q": {"Secretfirst"}})
	for _, role := range []string{"staff", "staff", "user"} {
		var got userRow
		decode(t, changeRole(t, s, target.String(), role), &got)
	}
	wantProblem(t, changeRole(t, s, admin.String(), "user"), http.StatusBadRequest, "SELF_ROLE_CHANGE")

	entries := logEntries(t, logs, "role_changed")
	want := [][2]string{{"user", "staff"}, {"staff", "user"}}
	if len(entries) != len(want) {
		t.Fatalf("%d role_changed logs, want %d: %s", len(entries), len(want), logs)
	}
	for i, e := range entries {
		if e["admin_id"] != admin.String() || e["user_id"] != target.String() || e["old"] != want[i][0] || e["new"] != want[i][1] {
			t.Errorf("log %d is %v, want admin %s, user %s, %s to %s", i, e, admin, target, want[i][0], want[i][1])
		}
	}
	for _, private := range []string{"secret", "6830000021", "0812345678", "admin@example.com"} {
		if strings.Contains(strings.ToLower(logs.String()), private) {
			t.Errorf("logs contain personal data %q: %s", private, logs)
		}
	}
}

func signIn(t *testing.T, s *apptest.Server, email, role string) uuid.UUID {
	t.Helper()
	id := s.SeedUser(t, email)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET role = $1::role WHERE id = $2", role, id); err != nil {
		t.Fatalf("set role %s: %v", role, err)
	}
	s.LoginAs(t, email)
	return id
}

func wantProblem(t *testing.T, resp *apptest.Response, status int, code string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("status %d, want %d, body %s", resp.StatusCode, status, resp.Body)
	}
	if got := resp.Code(t); got != code {
		t.Errorf("code %q, want %q", got, code)
	}
}

func changeRole(t *testing.T, s *apptest.Server, id, role string) *apptest.Response {
	t.Helper()
	return s.Do(t, http.MethodPatch, usersPath+"/"+id+"/role", map[string]string{"role": role})
}

func wantRole(t *testing.T, s *apptest.Server, id uuid.UUID, want string) {
	t.Helper()
	var got string
	if err := s.Pool.QueryRow(context.Background(), "SELECT role::text FROM users WHERE id = $1", id).Scan(&got); err != nil {
		t.Fatalf("read role: %v", err)
	}
	if got != want {
		t.Errorf("role %q, want %q", got, want)
	}
}

func seedPeople(t *testing.T, s *apptest.Server) map[string]uuid.UUID {
	t.Helper()
	setCreatedAt(t, s, signIn(t, s, "root@example.com", "admin"), 0)
	people := []person{
		{Email: "anan@student.chula.ac.th", StudentID: new("6830000021"), Year: new(2), Faculty: new("21"), UserType: "eng_student", FirstName: "Anan", LastName: "Jaidee", Nickname: new("Non"), Round: "eng", Role: "user"},
		{Email: "beam@student.chula.ac.th", StudentID: new("6730000022"), Year: new(3), Faculty: new("22"), UserType: "chula_student", FirstName: "Beam", LastName: "Suksan", Nickname: new("หมูแดง"), Round: "chula", Role: "staff"},
		{Email: "chai@chula.ac.th", UserType: "chula_staff", FirstName: "Chai", LastName: "Dee", Round: "chula", Role: "user"},
		{Email: "dana.x@example.com", UserType: "other", FirstName: "Dana", LastName: "O_Neil", Round: "external", Role: "user"},
	}
	ids := map[string]uuid.UUID{}
	for i, p := range people {
		id := seedPerson(t, s, p)
		setCreatedAt(t, s, id, i+1)
		ids[p.FirstName] = id
	}
	return ids
}

func seedPerson(t *testing.T, s *apptest.Server, p person) uuid.UUID {
	t.Helper()
	var other, group *string
	switch p.UserType {
	case "other":
		other = new("Guest")
	case "eng_student":
		group = new("A")
	}
	var id uuid.UUID
	err := s.Pool.QueryRow(context.Background(), `
INSERT INTO users (email, student_id, year, faculty, user_type, user_type_other, first_name, last_name, nickname, phone, gender, eng_group, invite_code, round, role)
VALUES ($1, $2, $3, $4, $5::user_type, $6, $7, $8, $9, '0812345678', 'unspecified', $10, $11, $12::registration_round, $13::role)
RETURNING id`, p.Email, p.StudentID, p.Year, p.Faculty, p.UserType, other, p.FirstName, p.LastName, p.Nickname, group, rand.Text()[:6], p.Round, p.Role).Scan(&id)
	if err != nil {
		t.Fatalf("seed %s: %v", p.FirstName, err)
	}
	return id
}

func setCreatedAt(t *testing.T, s *apptest.Server, id uuid.UUID, day int) {
	t.Helper()
	at := time.Date(2026, time.November, 30+day, 0, 0, 0, 0, time.UTC)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET created_at = $1 WHERE id = $2", at, id); err != nil {
		t.Fatalf("set created_at: %v", err)
	}
}

func list(t *testing.T, s *apptest.Server, query url.Values) listBody {
	t.Helper()
	var out listBody
	decode(t, s.Do(t, http.MethodGet, usersPath+"?"+query.Encode(), nil), &out)
	return out
}

func decode(t *testing.T, resp *apptest.Response, out any) {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
}

func firstNames(users []userRow) []string {
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, u.FirstName)
	}
	return names
}

func newClient(t *testing.T, s *apptest.Server) *apptest.Server {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	other := *s
	other.Client = &http.Client{Jar: jar, CheckRedirect: s.Client.CheckRedirect}
	return &other
}

func otherColumns(t *testing.T, s *apptest.Server) string {
	t.Helper()
	var rows string
	err := s.Pool.QueryRow(context.Background(), "SELECT jsonb_agg(to_jsonb(u) - 'role' - 'updated_at' ORDER BY u.id)::text FROM users u").Scan(&rows)
	if err != nil {
		t.Fatalf("read users: %v", err)
	}
	return rows
}

func updatedAt(t *testing.T, s *apptest.Server, id uuid.UUID) time.Time {
	t.Helper()
	var at time.Time
	if err := s.Pool.QueryRow(context.Background(), "SELECT updated_at FROM users WHERE id = $1", id).Scan(&at); err != nil {
		t.Fatalf("read updated_at: %v", err)
	}
	return at
}

func blockedRoleChange(t *testing.T, s *apptest.Server, target uuid.UUID, lockSQL string, lockArg any) (pgx.Tx, func() *apptest.Response) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var resp *apptest.Response
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = tx.Rollback(ctx)
		wg.Wait()
	})
	if _, err := tx.Exec(ctx, lockSQL, lockArg); err != nil {
		t.Fatal(err)
	}
	wg.Go(func() { resp = changeRole(t, s, target.String(), "staff") })
	waitForLock(t, s)
	return tx, func() *apptest.Response {
		t.Helper()
		wg.Wait()
		if resp == nil {
			t.Fatal("no response")
		}
		return resp
	}
}

func waitForLock(t *testing.T, s *apptest.Server) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		err := s.Pool.QueryRow(context.Background(), `
SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting)
		if err != nil {
			t.Fatalf("read pg_stat_activity: %v", err)
		}
		if waiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the role change never waited for the row lock")
}

func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return logs
}

func logEntries(t *testing.T, logs *syncBuffer, msg string) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for line := range strings.Lines(logs.String()) {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if e["msg"] == msg {
			entries = append(entries, e)
		}
	}
	return entries
}
