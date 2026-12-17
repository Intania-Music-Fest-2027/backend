package signup_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/auth"
)

type profile struct {
	Email         string  `json:"email"`
	UserType      string  `json:"userType"`
	UserTypeOther *string `json:"userTypeOther"`
	StudentID     *string `json:"studentId"`
	Year          *int    `json:"year"`
	Faculty       *string `json:"faculty"`
	EngGroup      *string `json:"engGroup"`
	FirstName     string  `json:"firstName"`
	Nickname      *string `json:"nickname"`
	InviteCode    string  `json:"inviteCode"`
	Role          string  `json:"role"`
}

const engEmail = "6930012321@student.chula.ac.th"

func TestSignup_WithoutGoogleSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodPost, "/v1/signup", engForm())
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_WithoutGoogleSignInInvalidBodyIsUnauthorized(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	form := engForm()
	form["phone"] = "12345"
	resp := s.Do(t, http.MethodPost, "/v1/signup", form)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_RoundClosedAfterGoogleSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	startSignup(t, s, engEmail)
	closeRounds(t, s, "round_eng_open")
	resp := s.Do(t, http.MethodPost, "/v1/signup", engForm())
	if resp.StatusCode != http.StatusForbidden || resp.Code(t) != "REGISTRATION_CLOSED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_InvalidBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(map[string]any)
	}{
		{"no pdpa consent", func(f map[string]any) { f["pdpaConsent"] = false }},
		{"bad phone", func(f map[string]any) { f["phone"] = "12345" }},
		{"missing first name", func(f map[string]any) { delete(f, "firstName") }},
		{"eng student without a group", func(f map[string]any) { delete(f, "engGroup") }},
		{"chula account picking a user type", func(f map[string]any) { f["userType"] = "other" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			startSignup(t, s, engEmail)
			form := engForm()
			tt.change(form)
			resp := s.Do(t, http.MethodPost, "/v1/signup", form)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
			}
		})
	}
}

func TestSignup_AlreadySignedUp(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	s.SeedUser(t, "someone@gmail.com")
	form := map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "chula_alumni", "pdpaConsent": true,
	}
	resp := s.Do(t, http.MethodPost, "/v1/signup", form)
	if resp.StatusCode != http.StatusConflict || resp.Code(t) != "ALREADY_SIGNED_UP" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_EngStudent(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	startSignup(t, s, engEmail)

	resp := s.Do(t, http.MethodPost, "/v1/signup", engForm())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if c := resp.Cookie("imf_session"); c == nil || c.Value == "" {
		t.Errorf("session cookie %+v, want it set", c)
	}
	if c := resp.Cookie("imf_signup"); c == nil || c.MaxAge >= 0 {
		t.Errorf("signup cookie %+v, want it cleared", c)
	}
	got := decode(t, resp)
	if got.Email != engEmail || got.UserType != "eng_student" || deref(got.StudentID) != "6930012321" ||
		deref(got.Faculty) != "21" || got.Year == nil || *got.Year != 1 || deref(got.EngGroup) != "Dog" ||
		got.Nickname != nil || got.Role != "user" || len(got.InviteCode) != 6 {
		t.Errorf("profile %+v", got)
	}

	var round string
	if err := s.Pool.QueryRow(context.Background(), "SELECT round FROM users WHERE email = $1", engEmail).Scan(&round); err != nil {
		t.Fatalf("read round: %v", err)
	}
	if round != "eng" {
		t.Errorf("round %q, want eng", round)
	}
	var outcomes []string
	rows, err := s.Pool.Query(context.Background(), "SELECT outcome::text FROM signup_events ORDER BY id")
	if err == nil {
		outcomes, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil {
		t.Fatalf("read signup events: %v", err)
	}
	if !slices.Equal(outcomes, []string{"to_form", "signed_up"}) {
		t.Errorf("signup events %q, want to_form then signed_up", outcomes)
	}

	me := s.Do(t, http.MethodGet, "/v1/me", nil)
	if me.StatusCode != http.StatusOK || decode(t, me).Email != engEmail {
		t.Errorf("GET /me status %d, body %s", me.StatusCode, me.Body)
	}
	if again := s.Do(t, http.MethodPost, "/v1/signup", engForm()); again.StatusCode != http.StatusUnauthorized {
		t.Errorf("second sign-up status %d, want 401 once the signup cookie is cleared", again.StatusCode)
	}
}

func TestSignup_Gmail(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/v1/signup", map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "nickname": "Chai", "phone": "0812345678", "gender": "male",
		"userType": "other", "userTypeOther": "Parent", "pdpaConsent": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	got := decode(t, resp)
	if got.UserType != "other" || deref(got.UserTypeOther) != "Parent" || got.StudentID != nil || got.Year != nil ||
		got.EngGroup != nil || deref(got.Nickname) != "Chai" {
		t.Errorf("profile %+v", got)
	}
}

func TestSignupPrefill_WithoutGoogleSignIn(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	resp := s.Do(t, http.MethodGet, "/v1/signup/prefill", nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Code(t) != "UNAUTHORIZED" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignupPrefill(t *testing.T) {
	t.Parallel()
	tests := []struct {
		email       string
		wantType    *string
		wantCanPick bool
		wantFaculty *string
	}{
		{engEmail, ptr("eng_student"), false, ptr("21")},
		{"6930012322@student.chula.ac.th", ptr("chula_student"), false, ptr("22")},
		{"someone@chula.ac.th", ptr("chula_staff"), true, nil},
		{"someone@gmail.com", nil, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open", "round_chula_open", "round_external_open")
			startSignup(t, s, tt.email)
			resp := s.Do(t, http.MethodGet, "/v1/signup/prefill", nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var got struct {
				Email           string  `json:"email"`
				UserType        *string `json:"userType"`
				CanPickUserType bool    `json:"canPickUserType"`
				StudentID       *string `json:"studentId"`
				Faculty         *string `json:"faculty"`
			}
			if err := json.Unmarshal(resp.Body, &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Email != tt.email || deref(got.UserType) != deref(tt.wantType) || got.CanPickUserType != tt.wantCanPick ||
				deref(got.Faculty) != deref(tt.wantFaculty) || (got.StudentID == nil) != (tt.wantFaculty == nil) {
				t.Errorf("prefill %+v", got)
			}
		})
	}
}

func TestSignup_GmailPickingChulaStaff(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_chula_open", "round_external_open")
	startSignup(t, s, "someone@gmail.com")
	resp := s.Do(t, http.MethodPost, "/v1/signup", map[string]any{
		"firstName": "Somchai", "lastName": "Jaidee", "phone": "0812345678", "gender": "male",
		"userType": "chula_staff", "pdpaConsent": true,
	})
	if resp.StatusCode != http.StatusCreated || decode(t, resp).UserType != "chula_staff" {
		t.Errorf("status %d, body %s", resp.StatusCode, resp.Body)
	}
}

func TestSignup_WithInviterCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		seed       func(*testing.T, *apptest.Server) (uuid.UUID, string)
		wantPoints int32
	}{
		{"other inviter", seedInviter, 1},
		{"eng student inviter", seedEngInviter, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			inviterID, inviterCode := tt.seed(t, s)
			startSignup(t, s, engEmail)

			form := engForm()
			form["inviterCode"] = "  " + strings.ToLower(inviterCode) + " "
			resp := s.Do(t, http.MethodPost, "/v1/signup", form)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}

			userID, invitedBy := readUser(t, s, engEmail)
			if invitedBy == nil || *invitedBy != inviterID {
				t.Errorf("invited_by %v, want %v", invitedBy, inviterID)
			}
			want := []point{
				{userID: userID, amount: tt.wantPoints, source: "invitee", refID: inviterID},
				{userID: inviterID, amount: tt.wantPoints, source: "inviter", refID: userID},
			}
			if got := readPoints(t, s); !slices.Equal(got, want) {
				t.Errorf("points %+v, want %+v", got, want)
			}
		})
	}
}

func TestSignup_WithoutInviterCode(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"", "   "} {
		t.Run(fmt.Sprintf("%q", code), func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			startSignup(t, s, engEmail)
			form := engForm()
			form["inviterCode"] = code
			resp := s.Do(t, http.MethodPost, "/v1/signup", form)
			if resp.StatusCode != http.StatusCreated {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			if _, invitedBy := readUser(t, s, engEmail); invitedBy != nil {
				t.Errorf("invited_by %v, want NULL", invitedBy)
			}
			if got := readPoints(t, s); len(got) != 0 {
				t.Errorf("points %+v, want none", got)
			}
		})
	}
}

func TestSignup_BadInviterCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		code       string
		roundOpen  bool
		wantStatus int
		wantCode   string
	}{
		{"unknown", "ZZZZZZ", true, http.StatusNotFound, "INVITE_NOT_FOUND"},
		{"malformed", "AB", true, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
		{"malformed while registration is closed", "AB", false, http.StatusUnprocessableEntity, "VALIDATION_FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			startSignup(t, s, engEmail)
			if !tt.roundOpen {
				closeRounds(t, s, "round_eng_open")
			}

			form := engForm()
			form["inviterCode"] = tt.code
			resp := s.Do(t, http.MethodPost, "/v1/signup", form)
			if resp.StatusCode != tt.wantStatus || resp.Code(t) != tt.wantCode {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var users int
			if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&users); err != nil {
				t.Fatalf("count users: %v", err)
			}
			if users != 0 {
				t.Errorf("%d users after a failed sign-up, want 0", users)
			}
			if c := resp.Cookie("imf_session"); c != nil {
				t.Errorf("session cookie %+v, want none", c)
			}

			if !tt.roundOpen {
				return
			}
			if retry := s.Do(t, http.MethodPost, "/v1/signup", engForm()); retry.StatusCode != http.StatusCreated {
				t.Errorf("retry without a code: status %d, body %s", retry.StatusCode, retry.Body)
			}
		})
	}
}

func TestSignup_InviterCodeLastUse(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	inviterID, inviterCode := seedInviter(t, s)
	seedInvitees(t, s, inviterID, 99)
	startSignup(t, s, engEmail)

	form := engForm()
	form["inviterCode"] = inviterCode
	resp := s.Do(t, http.MethodPost, "/v1/signup", form)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	if got := countInvitees(t, s, inviterID); got != 100 {
		t.Errorf("invitees %d, want 100", got)
	}
	userID, _ := readUser(t, s, engEmail)
	want := []point{
		{userID: userID, amount: 1, source: "invitee", refID: inviterID},
		{userID: inviterID, amount: 1, source: "inviter", refID: userID},
	}
	if got := readPoints(t, s); !slices.Equal(got, want) {
		t.Errorf("points %+v, want %+v", got, want)
	}
}

func TestSignup_InviterCodeLimitReached(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openRounds(t, s, "round_eng_open")
	inviterID, inviterCode := seedInviter(t, s)
	seedInvitees(t, s, inviterID, 100)
	startSignup(t, s, engEmail)

	form := engForm()
	form["inviterCode"] = inviterCode
	resp := s.Do(t, http.MethodPost, "/v1/signup", form)
	if resp.StatusCode != http.StatusConflict || resp.Code(t) != "INVITE_LIMIT_REACHED" {
		t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
	}
	var exists bool
	if err := s.Pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)", engEmail).Scan(&exists); err != nil {
		t.Fatalf("read user: %v", err)
	}
	if exists {
		t.Error("user created by a failed sign-up")
	}
	if c := resp.Cookie("imf_session"); c != nil {
		t.Errorf("session cookie %+v, want none", c)
	}
	if got := countInvitees(t, s, inviterID); got != 100 {
		t.Errorf("invitees %d, want 100", got)
	}
	if got := readPoints(t, s); len(got) != 0 {
		t.Errorf("points %+v, want none", got)
	}
	if retry := s.Do(t, http.MethodPost, "/v1/signup", engForm()); retry.StatusCode != http.StatusCreated {
		t.Errorf("retry without a code: status %d, body %s", retry.StatusCode, retry.Body)
	}
}

func TestSignup_InviteCodeClash(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		clashes    int
		wantStatus int
		wantUsers  int
	}{
		{"retried with a new code", 1, http.StatusCreated, 1},
		{"gives up after 3 tries", 3, http.StatusInternalServerError, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openRounds(t, s, "round_eng_open")
			forceInviteCodeClashes(t, s, tt.clashes)
			startSignup(t, s, engEmail)

			resp := s.Do(t, http.MethodPost, "/v1/signup", engForm())
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, body %s", resp.StatusCode, resp.Body)
			}
			var users int
			if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&users); err != nil {
				t.Fatalf("count users: %v", err)
			}
			if users != tt.wantUsers {
				t.Errorf("%d users, want %d", users, tt.wantUsers)
			}
		})
	}
}

func forceInviteCodeClashes(t *testing.T, s *apptest.Server, n int) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), fmt.Sprintf(`
CREATE SEQUENCE test_invite_code_clashes;
CREATE FUNCTION test_invite_code_clash() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF nextval('test_invite_code_clashes') <= %d THEN
		RAISE unique_violation USING CONSTRAINT = 'users_invite_code_key', MESSAGE = 'forced invite code clash';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER test_invite_code_clash BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION test_invite_code_clash();`, n))
	if err != nil {
		t.Fatalf("force invite code clashes: %v", err)
	}
}

type point struct {
	userID uuid.UUID
	amount int32
	source string
	refID  uuid.UUID
}

func readPoints(t *testing.T, s *apptest.Server) []point {
	t.Helper()
	rows, err := s.Pool.Query(context.Background(), "SELECT user_id, amount, source::text, ref_id FROM point_transactions ORDER BY source::text")
	if err != nil {
		t.Fatalf("read points: %v", err)
	}
	defer rows.Close()
	var got []point
	for rows.Next() {
		var p point
		if err := rows.Scan(&p.userID, &p.amount, &p.source, &p.refID); err != nil {
			t.Fatalf("scan point: %v", err)
		}
		got = append(got, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read points: %v", err)
	}
	return got
}

func readUser(t *testing.T, s *apptest.Server, email string) (uuid.UUID, *uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	var invitedBy *uuid.UUID
	if err := s.Pool.QueryRow(context.Background(), "SELECT id, invited_by FROM users WHERE email = $1", email).Scan(&id, &invitedBy); err != nil {
		t.Fatalf("read user: %v", err)
	}
	return id, invitedBy
}

func seedInvitees(t *testing.T, s *apptest.Server, inviterID uuid.UUID, n int) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), `
INSERT INTO users (email, user_type, user_type_other, first_name, last_name, phone, gender, invite_code, round, invited_by, role)
SELECT 'invitee' || i || '@gmail.com', 'other', 'Test', 'Test', 'User', '0812345678', 'unspecified',
       'Z' || lpad(i::text, 5, '0'), 'external', $1,
       (ARRAY['user', 'staff', 'admin'])[1 + i % 3]::role
FROM generate_series(1, $2::int) AS i`, inviterID, n)
	if err != nil {
		t.Fatalf("seed invitees: %v", err)
	}
}

func countInvitees(t *testing.T, s *apptest.Server, inviterID uuid.UUID) int {
	t.Helper()
	var n int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE invited_by = $1", inviterID).Scan(&n); err != nil {
		t.Fatalf("count invitees: %v", err)
	}
	return n
}

func seedInviter(t *testing.T, s *apptest.Server) (uuid.UUID, string) {
	t.Helper()
	id := s.SeedUser(t, "inviter@gmail.com")
	var code string
	if err := s.Pool.QueryRow(context.Background(), "SELECT invite_code FROM users WHERE id = $1", id).Scan(&code); err != nil {
		t.Fatalf("read inviter code: %v", err)
	}
	return id, code
}

func seedEngInviter(t *testing.T, s *apptest.Server) (uuid.UUID, string) {
	t.Helper()
	const code = "ENG234"
	var id uuid.UUID
	err := s.Pool.QueryRow(context.Background(), `
INSERT INTO users (email, user_type, student_id, year, faculty, eng_group, first_name, last_name, phone, gender, invite_code, round)
VALUES ('6930099921@student.chula.ac.th', 'eng_student', '6930099921', 1, '21', 'A', 'Test', 'User', '0812345678', 'unspecified', $1, 'eng')
RETURNING id`, code).Scan(&id)
	if err != nil {
		t.Fatalf("seed eng inviter: %v", err)
	}
	return id, code
}

func ptr(s string) *string { return &s }

func startSignup(t *testing.T, s *apptest.Server, email string) {
	t.Helper()
	claims := auth.Claims{Email: email, EmailVerified: true}
	_, claims.HostedDomain, _ = strings.Cut(email, "@")
	if claims.HostedDomain != "student.chula.ac.th" && claims.HostedDomain != "chula.ac.th" {
		claims.HostedDomain = ""
	}
	resp := s.GoogleLogin(t, claims)
	if resp.Header.Get("Location") != apptest.FrontendURL+"/register" {
		t.Fatalf("google login redirected to %q, want the sign-up page", resp.Header.Get("Location"))
	}
}

func engForm() map[string]any {
	return map[string]any{
		"firstName":   "สมชาย",
		"lastName":    "ใจดี",
		"nickname":    "",
		"phone":       "0812345678",
		"gender":      "male",
		"engGroup":    "Dog",
		"pdpaConsent": true,
	}
}

func openRounds(t *testing.T, s *apptest.Server, columns ...string) {
	t.Helper()
	for _, c := range columns {
		if _, err := s.Pool.Exec(context.Background(), "UPDATE site_settings SET "+c+" = true WHERE id = 1"); err != nil {
			t.Fatalf("open %s: %v", c, err)
		}
	}
}

func closeRounds(t *testing.T, s *apptest.Server, columns ...string) {
	t.Helper()
	for _, c := range columns {
		if _, err := s.Pool.Exec(context.Background(), "UPDATE site_settings SET "+c+" = false WHERE id = 1"); err != nil {
			t.Fatalf("close %s: %v", c, err)
		}
	}
}

func decode(t *testing.T, resp *apptest.Response) profile {
	t.Helper()
	var p profile
	if err := json.Unmarshal(resp.Body, &p); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return p
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
