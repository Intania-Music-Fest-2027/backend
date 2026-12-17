package dashboard_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

const dashboardPath = "/v1/admin/dashboard"

type bucket struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type dayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type dashboardBody struct {
	Total     int        `json:"total"`
	Invited   int        `json:"invited"`
	Target    int        `json:"target"`
	ByGender  []bucket   `json:"by_gender"`
	ByYear    []bucket   `json:"by_year"`
	ByFaculty []bucket   `json:"by_faculty"`
	Daily     []dayCount `json:"daily"`
}

type userSpec struct {
	Role      string
	Gender    string
	Year      *int
	Faculty   *string
	InvitedBy *string
	CreatedAt time.Time
}

type seeder struct {
	t    *testing.T
	pool *pgxpool.Pool
	n    int
}

func TestDashboard_Empty(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")

	got := getDashboard(t, s)

	if got.Total != 1 || got.Invited != 0 {
		t.Errorf("total %d invited %d, want 1 and 0", got.Total, got.Invited)
	}
	if got.Target != 12000 {
		t.Errorf("target %d, want the default 12000", got.Target)
	}
	wantGender := []bucket{{"male", 0}, {"female", 0}, {"lgbtq", 0}, {"unspecified", 1}}
	if !slices.Equal(got.ByGender, wantGender) {
		t.Errorf("by_gender %v, want %v", got.ByGender, wantGender)
	}
	if want := []bucket{{"none", 1}}; !slices.Equal(got.ByYear, want) {
		t.Errorf("by_year %v, want %v", got.ByYear, want)
	}
	if want := []bucket{{"none", 1}}; !slices.Equal(got.ByFaculty, want) {
		t.Errorf("by_faculty %v, want %v", got.ByFaculty, want)
	}
	if want := []dayCount{{"2026-12-01", 1}}; !slices.Equal(got.Daily, want) {
		t.Errorf("daily %v, want %v", got.Daily, want)
	}
}

func TestDashboard_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	resp, err := s.Client.Post(s.URL+dashboardPath, "application/json", nil)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, body %s", resp.StatusCode, body)
	}
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}
	if p.Code != "METHOD_NOT_ALLOWED" {
		t.Errorf("code %q, want METHOD_NOT_ALLOWED", p.Code)
	}
}

func TestDashboard_SignedOut(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	resp := s.Do(t, http.MethodGet, dashboardPath, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func TestDashboard_NotAdmin(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"user", "staff"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			signIn(t, s, role)

			resp := s.Do(t, http.MethodGet, dashboardPath, nil)

			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if code := resp.Code(t); code != "FORBIDDEN" {
				t.Errorf("code %q, want FORBIDDEN", code)
			}
		})
	}
}

func TestDashboard_AccountDeleted(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", "admin@example.com"); err != nil {
		t.Fatalf("delete admin: %v", err)
	}

	resp := s.Do(t, http.MethodGet, dashboardPath, nil)

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if code := resp.Code(t); code != "UNAUTHORIZED" {
		t.Errorf("code %q, want UNAUTHORIZED", code)
	}
}

func TestDashboard_CountsEveryRole(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	staff := sd.add(userSpec{Role: "staff", Gender: "male", Year: ptr(3), Faculty: ptr("21"), CreatedAt: utc(2027, 1, 1, 5, 0)})
	admin := sd.add(userSpec{Role: "admin", Gender: "female", Year: ptr(2), Faculty: ptr("20"), CreatedAt: utc(2027, 1, 1, 6, 0)})
	sd.add(userSpec{Role: "staff", Gender: "lgbtq", InvitedBy: &admin, CreatedAt: utc(2027, 1, 1, 7, 0)})
	sd.add(userSpec{Role: "admin", Gender: "male", InvitedBy: &staff, CreatedAt: utc(2027, 1, 2, 7, 0)})
	sd.add(userSpec{Gender: "male", Year: ptr(1), Faculty: ptr("21"), CreatedAt: utc(2027, 1, 2, 5, 0)})

	got := getDashboard(t, s)

	if got.Total != 6 || got.Invited != 2 {
		t.Errorf("total %d invited %d, want 6 and 2", got.Total, got.Invited)
	}
	if want := []bucket{{"male", 3}, {"female", 1}, {"lgbtq", 1}, {"unspecified", 1}}; !slices.Equal(got.ByGender, want) {
		t.Errorf("by_gender %v, want %v", got.ByGender, want)
	}
	if want := []bucket{{"1", 1}, {"2", 1}, {"3", 1}, {"none", 3}}; !slices.Equal(got.ByYear, want) {
		t.Errorf("by_year %v, want %v", got.ByYear, want)
	}
	if want := []bucket{{"20", 1}, {"21", 2}, {"none", 3}}; !slices.Equal(got.ByFaculty, want) {
		t.Errorf("by_faculty %v, want %v", got.ByFaculty, want)
	}
	want := []dayCount{{"2026-12-01", 1}, {"2027-01-01", 3}, {"2027-01-02", 2}}
	if !slices.Equal(got.Daily, want) {
		t.Errorf("daily %v, want %v", got.Daily, want)
	}
}

func TestDashboard_InvitedCount(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	staff := sd.add(userSpec{Role: "staff"})
	admin := sd.add(userSpec{Role: "admin"})
	inviter := sd.add(userSpec{})
	sd.add(userSpec{})
	sd.add(userSpec{InvitedBy: &inviter})
	sd.add(userSpec{InvitedBy: &staff})
	sd.add(userSpec{InvitedBy: &admin})
	sd.add(userSpec{Role: "staff", InvitedBy: &inviter})

	got := getDashboard(t, s)

	if got.Total != 9 {
		t.Errorf("total %d, want 9", got.Total)
	}
	if got.Invited != 4 {
		t.Errorf("invited %d, want 4", got.Invited)
	}
}

func TestDashboard_Genders(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	for _, g := range []string{"unspecified", "male", "female", "female", "unspecified", "unspecified"} {
		sd.add(userSpec{Gender: g})
	}

	got := getDashboard(t, s)

	want := []bucket{{"male", 1}, {"female", 2}, {"lgbtq", 0}, {"unspecified", 4}}
	if !slices.Equal(got.ByGender, want) {
		t.Errorf("by_gender %v, want %v", got.ByGender, want)
	}
	if got.Total != 7 {
		t.Errorf("total %d, want 7", got.Total)
	}
}

func TestDashboard_YearAndFacultyBuckets(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	sd.add(userSpec{Year: ptr(10), Faculty: ptr("21")})
	sd.add(userSpec{Year: ptr(2), Faculty: ptr("21")})
	sd.add(userSpec{Year: ptr(2), Faculty: ptr("21")})
	sd.add(userSpec{Year: ptr(1), Faculty: ptr("20")})
	sd.add(userSpec{Year: ptr(2), Faculty: ptr("02")})
	sd.add(userSpec{Faculty: ptr("20")})
	sd.add(userSpec{})
	sd.add(userSpec{})

	got := getDashboard(t, s)

	wantYear := []bucket{{"1", 1}, {"2", 3}, {"10", 1}, {"none", 4}}
	if !slices.Equal(got.ByYear, wantYear) {
		t.Errorf("by_year %v, want %v", got.ByYear, wantYear)
	}
	wantFaculty := []bucket{{"02", 1}, {"20", 2}, {"21", 3}, {"none", 3}}
	if !slices.Equal(got.ByFaculty, wantFaculty) {
		t.Errorf("by_faculty %v, want %v", got.ByFaculty, wantFaculty)
	}
	if got.Total != 9 {
		t.Fatalf("total %d, want 9", got.Total)
	}
	if sum(got.ByYear) != got.Total || sum(got.ByFaculty) != got.Total || sum(got.ByGender) != got.Total {
		t.Errorf("breakdowns do not sum to total %d: year %d, faculty %d, gender %d",
			got.Total, sum(got.ByYear), sum(got.ByFaculty), sum(got.ByGender))
	}
}

func TestDashboard_DailyUsesBangkokDays(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	sd.add(userSpec{CreatedAt: utc(2027, 1, 5, 16, 59)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 5, 17, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 5, 23, 30)})

	got := getDashboard(t, s)

	want := []dayCount{{"2026-12-01", 1}, {"2027-01-05", 1}, {"2027-01-06", 2}}
	if !slices.Equal(got.Daily, want) {
		t.Errorf("daily %v, want %v", got.Daily, want)
	}
}

func TestDashboard_DailyLeavesOutDaysWithoutSignups(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	sd.add(userSpec{CreatedAt: utc(2027, 1, 1, 5, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 1, 8, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 4, 5, 0)})

	got := getDashboard(t, s)

	want := []dayCount{{"2026-12-01", 1}, {"2027-01-01", 2}, {"2027-01-04", 1}}
	if !slices.Equal(got.Daily, want) {
		t.Errorf("daily %v, want %v", got.Daily, want)
	}
	if got.Total != 4 || sumDays(got.Daily) != got.Total {
		t.Errorf("total %d, daily sums to %d, want both 4", got.Total, sumDays(got.Daily))
	}
}

func TestDashboard_DailyIsAscending(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	sd := &seeder{t: t, pool: s.Pool}
	sd.add(userSpec{CreatedAt: utc(2027, 1, 9, 5, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 2, 5, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 5, 5, 0)})
	sd.add(userSpec{CreatedAt: utc(2027, 1, 2, 9, 0)})

	got := getDashboard(t, s)

	want := []dayCount{{"2026-12-01", 1}, {"2027-01-02", 2}, {"2027-01-05", 1}, {"2027-01-09", 1}}
	if !slices.Equal(got.Daily, want) {
		t.Errorf("daily %v, want %v", got.Daily, want)
	}
}

func TestDashboard_TargetFollowsSiteSettings(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, "admin")
	if _, err := s.Pool.Exec(context.Background(), "UPDATE site_settings SET registration_target = 5000 WHERE id = 1"); err != nil {
		t.Fatalf("set target: %v", err)
	}

	got := getDashboard(t, s)

	if got.Target != 5000 {
		t.Errorf("target %d, want 5000", got.Target)
	}
}

func signIn(t *testing.T, s *apptest.Server, role string) {
	t.Helper()
	email := role + "@example.com"
	s.SeedUser(t, email)
	if _, err := s.Pool.Exec(context.Background(), "UPDATE users SET role = $1::role, created_at = $2 WHERE email = $3", role, utc(2026, 12, 1, 5, 0), email); err != nil {
		t.Fatalf("set role %s: %v", role, err)
	}
	s.LoginAs(t, email)
}

func getDashboard(t *testing.T, s *apptest.Server) dashboardBody {
	t.Helper()
	resp, err := s.Client.Get(s.URL + dashboardPath)
	if err != nil {
		t.Fatalf("GET %s: %v", dashboardPath, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, body %s", resp.StatusCode, body)
	}
	var out dashboardBody
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode body %s: %v", body, err)
	}
	return out
}

func (sd *seeder) add(spec userSpec) string {
	sd.t.Helper()
	sd.n++
	role := spec.Role
	if role == "" {
		role = "user"
	}
	gender := spec.Gender
	if gender == "" {
		gender = "unspecified"
	}
	createdAt := spec.CreatedAt
	if createdAt.IsZero() {
		createdAt = utc(2027, 1, 1, 5, 0)
	}
	userType, round := "chula_staff", "chula"
	var studentID, engGroup *string
	if spec.Faculty != nil {
		id := fmt.Sprintf("65%06d%s", sd.n, *spec.Faculty)
		studentID = &id
		userType = "chula_student"
		if *spec.Faculty == "21" {
			userType, round = "eng_student", "eng"
			engGroup = ptr("A")
		}
	}
	var id string
	err := sd.pool.QueryRow(context.Background(), `
INSERT INTO users (email, student_id, year, faculty, user_type, first_name, last_name, phone, gender, eng_group, invite_code, invited_by, round, role, created_at)
VALUES ($1, $2, $3, $4, $5::user_type, 'Test', 'User', $6, $7, $8, $9, $10::uuid, $11::registration_round, $12::role, $13)
RETURNING id::text`,
		fmt.Sprintf("dash%d@example.com", sd.n),
		studentID,
		spec.Year,
		spec.Faculty,
		userType,
		fmt.Sprintf("08%08d", sd.n),
		gender,
		engGroup,
		fmt.Sprintf("%06X", sd.n),
		spec.InvitedBy,
		round,
		role,
		createdAt,
	).Scan(&id)
	if err != nil {
		sd.t.Fatalf("insert user %d (%s): %v", sd.n, role, err)
	}
	return id
}

func ptr[T any](v T) *T {
	return &v
}

func utc(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
}

func sum(buckets []bucket) int {
	total := 0
	for _, b := range buckets {
		total += b.Count
	}
	return total
}

func sumDays(days []dayCount) int {
	total := 0
	for _, d := range days {
		total += d.Count
	}
	return total
}
