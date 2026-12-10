package activities_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

const (
	previewPath = "/api/v1/staff/activity-scans/preview"
	awardPath   = "/api/v1/staff/activity-scans"
)

type problem struct {
	Code string `json:"code"`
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

			status, body := post(t, s, c.path, c.body)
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
			me := insertUser(t, s.Pool, 1, "user")
			act := insertActivity(t, s.Pool, "Quiz", 2, false, true, 0)
			body := `{"activityId":"` + act.String() + `","studentId":"` + me.StudentID + `"}`
			if path == awardPath {
				body = `{"activityId":"` + act.String() + `","studentId":"` + me.StudentID + `","idempotencyKey":"` + uuid.NewString() + `"}`
			}

			status, resp := post(t, s, path, body)
			wantProblem(t, status, resp, http.StatusForbidden, "FORBIDDEN")
			if n := count(t, s.Pool, "scans"); n != 0 {
				t.Errorf("scans = %d, want 0", n)
			}
		})
	}
}

func TestScanRoutes_UnknownFieldIsRejected(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	status, body := post(t, s, previewPath, `{"activityId":"`+uuid.NewString()+`","studentId":"6530000021","idempotencyKey":"`+uuid.NewString()+`"}`)
	wantProblem(t, status, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED")
}

func TestListActivitiesRoute(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	second := insertActivity(t, s.Pool, "Second", 1, false, true, 2)
	insertActivity(t, s.Pool, "Hidden", 1, false, false, 0)
	first := insertActivity(t, s.Pool, "First", 3, true, true, 1)
	exec(t, s.Pool, `UPDATE activities SET description = 'Take a photo' WHERE id = $1`, first)

	status, body := get(t, s, "/api/v1/activities")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	want := `[` +
		`{"id":"` + first.String() + `","name":"First","description":"Take a photo","points":3,"allowRepeat":true},` +
		`{"id":"` + second.String() + `","name":"Second","description":null,"points":1,"allowRepeat":false}]`
	wantJSON(t, body, want)
}

func TestMyActivitiesRoute_Empty(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	status, body := get(t, s, "/api/v1/me/activities")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body %s", status, body)
	}
	wantJSON(t, body, `{"activities":[],"totalActivityPoints":0}`)
}

func post(t *testing.T, s *apptest.Server, path, body string) (int, []byte) {
	t.Helper()
	resp, err := s.Client.Post(s.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return readResponse(t, resp)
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

func get(t *testing.T, s *apptest.Server, path string) (int, []byte) {
	t.Helper()
	resp, err := s.Client.Get(s.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return readResponse(t, resp)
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

func readResponse(t *testing.T, resp *http.Response) (int, []byte) {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, body
}
