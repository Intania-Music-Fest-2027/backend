package activities_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
	"github.com/Intania-Music-Fest-2027/backend/internal/feature/activities"
)

const (
	previewPath = "/api/v1/staff/activity-scans/preview"
	awardPath   = "/api/v1/staff/activity-scans"
	listPath    = "/api/v1/activities"
	minePath    = "/api/v1/me/activities"
)

type problem struct {
	Code string `json:"code"`
}

func TestActivityRoutes_SignedOutIsUnauthorized(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	act := uuid.NewString()
	cases := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: previewPath, body: `{"activityId":"` + act + `","studentId":"6530000021"}`},
		{method: http.MethodPost, path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"` + uuid.NewString() + `"}`},
		{method: http.MethodGet, path: listPath},
		{method: http.MethodGet, path: minePath},
	}
	for _, c := range cases {
		status, body := send(t, s, c.method, c.path, c.body)
		wantProblem(t, status, body, http.StatusUnauthorized, "UNAUTHORIZED")
	}
}

func TestScanRoutes_InvalidBody(t *testing.T) {
	t.Parallel()
	act := uuid.NewString()
	key := uuid.NewString()
	cases := []struct {
		name string
		path string
		body string
	}{
		{name: "preview both qr and student id", path: previewPath, body: `{"activityId":"` + act + `","qr":"IMF27:x","studentId":"6530000021"}`},
		{name: "preview neither", path: previewPath, body: `{"activityId":"` + act + `"}`},
		{name: "preview both null", path: previewPath, body: `{"activityId":"` + act + `","qr":null,"studentId":null}`},
		{name: "preview student id not 10 digits", path: previewPath, body: `{"activityId":"` + act + `","studentId":"12345"}`},
		{name: "preview activity id not a uuid", path: previewPath, body: `{"activityId":"nope","studentId":"6530000021"}`},
		{name: "preview unknown field", path: previewPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"` + key + `"}`},
		{name: "award both qr and student id", path: awardPath, body: `{"activityId":"` + act + `","qr":"IMF27:x","studentId":"6530000021","idempotencyKey":"` + key + `"}`},
		{name: "award neither", path: awardPath, body: `{"activityId":"` + act + `","idempotencyKey":"` + key + `"}`},
		{name: "award missing idempotency key", path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021"}`},
		{name: "award idempotency key not a uuid", path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"nope"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openScans(t, s.Pool)
			signIn(t, s, 1, "staff")

			status, body := send(t, s, http.MethodPost, c.path, c.body)
			wantProblem(t, status, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
			if n := count(t, s.Pool, "scans"); n != 0 {
				t.Errorf("scans = %d, want 0", n)
			}
		})
	}
}

func TestScanRoutes_CallerNotStaffIsForbidden(t *testing.T) {
	t.Parallel()
	for _, path := range []string{previewPath, awardPath} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openScans(t, s.Pool)
			me := signIn(t, s, 1, "user")
			act := insertActivity(t, s.Pool, "Quiz", 2, false, true, 0)

			status, resp := send(t, s, http.MethodPost, path, scanBody(path, act, me, uuid.New()))
			wantProblem(t, status, resp, http.StatusForbidden, "FORBIDDEN")
			if n := count(t, s.Pool, "scans"); n != 0 {
				t.Errorf("scans = %d, want 0", n)
			}
		})
	}
}

func TestPreviewRoute_ShowsPerson(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 2, false, true, 0)

	status, body := send(t, s, http.MethodPost, previewPath, scanBody(previewPath, act, me, uuid.Nil))
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	wantJSON(t, body, `{`+
		`"user":{"nickname":"nick2","firstName":"First2","lastName":"Last2","studentId":"`+me.StudentID+`"},`+
		`"activity":{"id":"`+act.String()+`","name":"Quiz","description":null,"points":2,"allowRepeat":false},`+
		`"alreadyScanned":false}`)
	if n := count(t, s.Pool, "scans"); n != 0 {
		t.Errorf("scans = %d, want 0", n)
	}
}

func TestAwardRoute_GivesPointsThenReplays(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	body := scanBody(awardPath, act, me, uuid.New())

	var first, second map[string]any
	for i, out := range []*map[string]any{&first, &second} {
		status, resp := send(t, s, http.MethodPost, awardPath, body)
		if status != http.StatusOK {
			t.Fatalf("call %d: status = %d, body %s", i+1, status, resp)
		}
		if err := json.Unmarshal(resp, out); err != nil {
			t.Fatalf("call %d: decode %s: %v", i+1, resp, err)
		}
	}
	if first["replayed"] != false || second["replayed"] != true {
		t.Errorf("replayed = %v then %v, want false then true", first["replayed"], second["replayed"])
	}
	if first["scanId"] != second["scanId"] || first["pointsAwarded"] != float64(3) {
		t.Errorf("first = %v, second = %v, want the same scan with 3 points", first, second)
	}
	person, _ := first["user"].(map[string]any)
	if person["studentId"] != me.StudentID || person["firstName"] != "First2" {
		t.Errorf("user = %v, want user 2", person)
	}
	if n := count(t, s.Pool, "scans"); n != 1 {
		t.Errorf("scans = %d, want 1", n)
	}
	if n := count(t, s.Pool, "point_transactions"); n != 1 {
		t.Errorf("point rows = %d, want 1", n)
	}
}

func TestAwardRoute_SecondScanIsAlreadyScanned(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)

	if status, body := send(t, s, http.MethodPost, awardPath, scanBody(awardPath, act, me, uuid.New())); status != http.StatusOK {
		t.Fatalf("first award: status = %d, body %s", status, body)
	}
	status, body := send(t, s, http.MethodPost, awardPath, scanBody(awardPath, act, me, uuid.New()))
	wantProblem(t, status, body, http.StatusConflict, "ALREADY_SCANNED")
}

func TestAwardRoute_KeyReusedForOtherActivityConflicts(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	quiz := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	dance := insertActivity(t, s.Pool, "Dance", 2, false, true, 1)
	key := uuid.New()

	if status, body := send(t, s, http.MethodPost, awardPath, scanBody(awardPath, quiz, me, key)); status != http.StatusOK {
		t.Fatalf("first award: status = %d, body %s", status, body)
	}
	status, body := send(t, s, http.MethodPost, awardPath, scanBody(awardPath, dance, me, key))
	wantProblem(t, status, body, http.StatusConflict, "CONFLICT")
}

func TestListActivitiesRoute(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, 1, "user")
	second := insertActivity(t, s.Pool, "Second", 1, false, true, 2)
	insertActivity(t, s.Pool, "Hidden", 1, false, false, 0)
	first := insertActivity(t, s.Pool, "First", 3, true, true, 1)
	exec(t, s.Pool, `UPDATE activities SET description = 'Take a photo' WHERE id = $1`, first)

	status, body := send(t, s, http.MethodGet, listPath, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	want := `[` +
		`{"id":"` + first.String() + `","name":"First","description":"Take a photo","points":3,"allowRepeat":true},` +
		`{"id":"` + second.String() + `","name":"Second","description":null,"points":1,"allowRepeat":false}]`
	wantJSON(t, body, want)
}

func TestMyActivitiesRoute(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	staff := insertUser(t, s.Pool, 1, "staff")
	me := signIn(t, s, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 4, true, true, 0)
	svc := activities.NewService(s.Pool, activities.RejectAllQR{})
	res, err := svc.Award(context.Background(), staff.ID, act, studentTarget(me), uuid.New())
	if err != nil {
		t.Fatalf("award: %v", err)
	}
	scannedAt, err := json.Marshal(res.ScannedAt)
	if err != nil {
		t.Fatal(err)
	}

	status, body := send(t, s, http.MethodGet, minePath, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	wantJSON(t, body, `{"activities":[{"scanId":"`+res.ScanID.String()+`","activityId":"`+act.String()+
		`","activityName":"Quiz","points":4,"scannedAt":`+string(scannedAt)+`}],"totalActivityPoints":4}`)
}

func TestMyActivitiesRoute_Empty(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, 1, "user")

	status, body := send(t, s, http.MethodGet, minePath, "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	wantJSON(t, body, `{"activities":[],"totalActivityPoints":0}`)
}

func signIn(t *testing.T, s *apptest.Server, seq int, role string) user {
	t.Helper()
	u := insertUser(t, s.Pool, seq, role)
	s.LoginAs(t, fmt.Sprintf("act%d@example.com", seq))
	return u
}

func scanBody(path string, act uuid.UUID, u user, key uuid.UUID) string {
	body := `{"activityId":"` + act.String() + `","studentId":"` + u.StudentID + `"`
	if path == awardPath {
		body += `,"idempotencyKey":"` + key.String() + `"`
	}
	return body + `}`
}

func send(t *testing.T, s *apptest.Server, method, path, body string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, s.URL+path, reader)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, b
}

func wantProblem(t *testing.T, status int, body []byte, wantStatus int, wantCode string) {
	t.Helper()
	var p problem
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode problem %s: %v", body, err)
	}
	if status != wantStatus || p.Code != wantCode {
		t.Errorf("got %d %s, want %d %s (body %s)", status, p.Code, wantStatus, wantCode, body)
	}
}

func wantJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("decode %s: %v", got, err)
	}
	if obj, ok := g.(map[string]any); ok {
		delete(obj, "$schema")
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("decode want: %v", err)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Errorf("body = %s\nwant   %s", gb, wb)
	}
}
