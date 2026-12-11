package activities_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

const (
	previewPath = "/api/v1/staff/activity-scans/preview"
	awardPath   = "/api/v1/staff/activity-scans"
	listPath    = "/api/v1/activities"
	minePath    = "/api/v1/me/activities"
)

type scanResp struct {
	ScanID   uuid.UUID `json:"scanId"`
	Replayed bool      `json:"replayed"`
	User     struct {
		FirstName string  `json:"firstName"`
		StudentID *string `json:"studentId"`
	} `json:"user"`
	Activity struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	} `json:"activity"`
	PointsAwarded int32     `json:"pointsAwarded"`
	ScannedAt     time.Time `json:"scannedAt"`
}

func TestActivityRoutes_SignedOutIsUnauthorized(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	act := uuid.NewString()
	cases := []struct {
		method string
		path   string
		body   any
	}{
		{method: http.MethodPost, path: previewPath, body: raw(`{"activityId":"` + act + `","studentId":"6530000021"}`)},
		{method: http.MethodPost, path: awardPath, body: raw(`{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"` + uuid.NewString() + `"}`)},
		{method: http.MethodGet, path: listPath},
		{method: http.MethodGet, path: minePath},
	}
	for _, c := range cases {
		wantProblem(t, s.Do(t, c.method, c.path, c.body), http.StatusUnauthorized, "UNAUTHORIZED")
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
		{name: "preview blank qr", path: previewPath, body: `{"activityId":"` + act + `","qr":"   "}`},
		{name: "preview student id not 10 digits", path: previewPath, body: `{"activityId":"` + act + `","studentId":"12345"}`},
		{name: "preview activity id not a uuid", path: previewPath, body: `{"activityId":"nope","studentId":"6530000021"}`},
		{name: "preview unknown field", path: previewPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"` + key + `"}`},
		{name: "award both qr and student id", path: awardPath, body: `{"activityId":"` + act + `","qr":"IMF27:x","studentId":"6530000021","idempotencyKey":"` + key + `"}`},
		{name: "award neither", path: awardPath, body: `{"activityId":"` + act + `","idempotencyKey":"` + key + `"}`},
		{name: "award missing idempotency key", path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021"}`},
		{name: "award idempotency key not a uuid", path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"nope"}`},
		{name: "award nil idempotency key", path: awardPath, body: `{"activityId":"` + act + `","studentId":"6530000021","idempotencyKey":"` + uuid.Nil.String() + `"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openScans(t, s.Pool)
			signIn(t, s, 1, "staff")

			wantProblem(t, s.Do(t, http.MethodPost, c.path, raw(c.body)), http.StatusUnprocessableEntity, "VALIDATION_FAILED")
			wantNoWrites(t, s)
		})
	}
}

func TestScanRoutes_Errors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		role       string
		closed     bool
		active     bool
		noActivity bool
		studentID  string
		qr         string
		wantStatus int
		wantCode   string
	}{
		{name: "caller is not staff", role: "user", active: true, wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN"},
		{name: "scans closed", role: "staff", closed: true, active: true, wantStatus: http.StatusForbidden, wantCode: "FEATURE_CLOSED"},
		{name: "activity not found", role: "staff", noActivity: true, wantStatus: http.StatusNotFound, wantCode: "ACTIVITY_NOT_FOUND"},
		{name: "activity inactive", role: "staff", active: false, wantStatus: http.StatusConflict, wantCode: "ACTIVITY_INACTIVE"},
		{name: "unknown student id", role: "staff", active: true, studentID: "6599999921", wantStatus: http.StatusNotFound, wantCode: "USER_NOT_FOUND"},
		{name: "qr is rejected until the qr module exists", role: "staff", active: true, qr: "IMF27:any", wantStatus: http.StatusBadRequest, wantCode: "QR_INVALID"},
	}
	for _, c := range cases {
		for _, path := range []string{previewPath, awardPath} {
			t.Run(c.name+" "+path, func(t *testing.T) {
				t.Parallel()
				s := apptest.NewServer(t)
				if !c.closed {
					openScans(t, s.Pool)
				}
				signIn(t, s, 1, c.role)
				me := insertUser(t, s.Pool, 2, "user")
				act := insertActivity(t, s.Pool, "Quiz", 2, false, c.active, 0)
				if c.noActivity {
					act = uuid.New()
				}
				target := `"studentId":"` + me.StudentID + `"`
				switch {
				case c.studentID != "":
					target = `"studentId":"` + c.studentID + `"`
				case c.qr != "":
					target = `"qr":"` + c.qr + `"`
				}
				body := `{"activityId":"` + act.String() + `",` + target
				if path == awardPath {
					body += `,"idempotencyKey":"` + uuid.NewString() + `"`
				}

				wantProblem(t, s.Do(t, http.MethodPost, path, raw(body+`}`)), c.wantStatus, c.wantCode)
				wantNoWrites(t, s)
			})
		}
	}
}

func TestPreviewRoute_ShowsPersonAndWritesNothing(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 2, false, true, 0)
	want := func(scanned bool) string {
		return fmt.Sprintf(`{`+
			`"user":{"nickname":"nick2","firstName":"First2","lastName":"Last2","studentId":"%s"},`+
			`"activity":{"id":"%s","name":"Quiz","description":null,"points":2,"allowRepeat":false},`+
			`"alreadyScanned":%t}`, me.StudentID, act, scanned)
	}

	resp := s.Do(t, http.MethodPost, previewPath, scanBody(previewPath, act, me, uuid.Nil))
	wantStatus(t, resp, http.StatusOK)
	wantJSON(t, resp.Body, want(false))
	wantNoWrites(t, s)

	award(t, s, act, me, uuid.New())
	resp = s.Do(t, http.MethodPost, previewPath, scanBody(previewPath, act, me, uuid.Nil))
	wantStatus(t, resp, http.StatusOK)
	wantJSON(t, resp.Body, want(true))
}

func TestAwardRoute_GivesPoints(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"staff", "admin"} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openScans(t, s.Pool)
			staff := signIn(t, s, 1, role)
			me := insertUser(t, s.Pool, 2, "user")
			act := insertActivity(t, s.Pool, "Photo booth", 3, false, true, 0)

			got := award(t, s, act, me, uuid.New())
			if got.Replayed || got.PointsAwarded != 3 || got.Activity.ID != act || got.Activity.Name != "Photo booth" ||
				got.User.FirstName != "First2" || got.User.StudentID == nil || *got.User.StudentID != me.StudentID ||
				got.ScannedAt.IsZero() {
				t.Errorf("award = %+v, want a new 3 point scan of user 2 at Photo booth", got)
			}
			wantScans(t, s.Pool, []scanRow{{ID: got.ScanID, ActivityID: act, UserID: me.ID, CreatedBy: staff.ID}})
			wantPoints(t, s.Pool, []pointRow{{UserID: me.ID, Amount: 3, Source: "scan", RefID: got.ScanID, CreatedBy: staff.ID, Reason: "Photo booth"}})
		})
	}
}

func TestAwardRoute_SameKeyReplaysOriginal(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	key := uuid.New()

	first := award(t, s, act, me, key)
	second := award(t, s, act, me, key)
	if first.Replayed || !second.Replayed {
		t.Errorf("replayed = %t then %t, want false then true", first.Replayed, second.Replayed)
	}
	if !second.ScannedAt.Equal(first.ScannedAt) {
		t.Errorf("scannedAt = %v, want %v", second.ScannedAt, first.ScannedAt)
	}
	if second.ScanID != first.ScanID || second.PointsAwarded != first.PointsAwarded || second.Activity != first.Activity ||
		second.User.FirstName != first.User.FirstName || second.User.StudentID == nil || *second.User.StudentID != *first.User.StudentID {
		t.Errorf("replay = %+v, want the same scan as %+v", second, first)
	}
	wantCounts(t, s, 1)
}

func TestAwardRoute_ReplayWorksAfterScansClose(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	key := uuid.New()
	first := award(t, s, act, me, key)

	exec(t, s.Pool, `UPDATE site_settings SET scan_open = false WHERE id = 1`)
	if got := award(t, s, act, me, key); !got.Replayed || got.ScanID != first.ScanID {
		t.Errorf("retry = %+v, want a replay of scan %s", got, first.ScanID)
	}
	wantProblem(t, s.Do(t, http.MethodPost, awardPath, scanBody(awardPath, act, me, uuid.New())), http.StatusForbidden, "FEATURE_CLOSED")
	wantCounts(t, s, 1)
}

func TestAwardRoute_KeyReusedForDifferentScanConflicts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		otherActivity bool
		otherStudent  bool
	}{
		{name: "other activity", otherActivity: true},
		{name: "other student", otherStudent: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := apptest.NewServer(t)
			openScans(t, s.Pool)
			signIn(t, s, 1, "staff")
			me := insertUser(t, s.Pool, 2, "user")
			friend := insertUser(t, s.Pool, 3, "user")
			quiz := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
			dance := insertActivity(t, s.Pool, "Dance", 2, false, true, 1)
			key := uuid.New()
			award(t, s, quiz, me, key)

			act, who := quiz, me
			if c.otherActivity {
				act = dance
			}
			if c.otherStudent {
				who = friend
			}
			wantProblem(t, s.Do(t, http.MethodPost, awardPath, scanBody(awardPath, act, who, key)), http.StatusConflict, "CONFLICT")
			wantCounts(t, s, 1)
		})
	}
}

func TestAwardRoute_NoRepeatSecondScanIsAlreadyScanned(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	award(t, s, act, me, uuid.New())

	wantProblem(t, s.Do(t, http.MethodPost, awardPath, scanBody(awardPath, act, me, uuid.New())), http.StatusConflict, "ALREADY_SCANNED")
	wantCounts(t, s, 1)
}

func TestAwardRoute_AllowRepeatGivesPointsEachTime(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Dance", 2, true, true, 0)

	for range 3 {
		if got := award(t, s, act, me, uuid.New()); got.Replayed || got.PointsAwarded != 2 {
			t.Errorf("award = %+v, want a new 2 point scan", got)
		}
	}
	wantCounts(t, s, 3)
}

func TestAwardRoute_PointsAndNameFixedAtAwardTime(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	staff := signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Dance", 2, true, true, 0)
	oldKey := uuid.New()

	first := award(t, s, act, me, oldKey)
	exec(t, s.Pool, `UPDATE activities SET points = 7, name = 'Dance battle' WHERE id = $1`, act)
	second := award(t, s, act, me, uuid.New())
	if second.PointsAwarded != 7 {
		t.Errorf("new award = %d points, want 7", second.PointsAwarded)
	}
	if replay := award(t, s, act, me, oldKey); !replay.Replayed || replay.PointsAwarded != 2 {
		t.Errorf("replay = %+v, want the old 2 point scan", replay)
	}
	wantPoints(t, s.Pool, []pointRow{
		{UserID: me.ID, Amount: 2, Source: "scan", RefID: first.ScanID, CreatedBy: staff.ID, Reason: "Dance"},
		{UserID: me.ID, Amount: 7, Source: "scan", RefID: second.ScanID, CreatedBy: staff.ID, Reason: "Dance battle"},
	})

	s.LoginAs(t, email(2))
	resp := s.Do(t, http.MethodGet, minePath, nil)
	wantStatus(t, resp, http.StatusOK)
	var mine struct {
		Activities []struct {
			ScanID uuid.UUID `json:"scanId"`
			Points int32     `json:"points"`
		} `json:"activities"`
		Total int64 `json:"totalActivityPoints"`
	}
	if err := json.Unmarshal(resp.Body, &mine); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	if mine.Total != 9 || len(mine.Activities) != 2 ||
		mine.Activities[0].ScanID != second.ScanID || mine.Activities[0].Points != 7 ||
		mine.Activities[1].ScanID != first.ScanID || mine.Activities[1].Points != 2 {
		t.Errorf("my activities = %s, want newest 7 then 2, total 9", resp.Body)
	}
}

func TestAwardRoute_FailedPointInsertRollsBackScan(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	openScans(t, s.Pool)
	signIn(t, s, 1, "staff")
	me := insertUser(t, s.Pool, 2, "user")
	act := insertActivity(t, s.Pool, "Quiz", 3, false, true, 0)
	exec(t, s.Pool, `ALTER TABLE point_transactions ADD CONSTRAINT test_reject_scan_points CHECK (source <> 'scan')`)

	wantProblem(t, s.Do(t, http.MethodPost, awardPath, scanBody(awardPath, act, me, uuid.New())), http.StatusInternalServerError, "INTERNAL_ERROR")
	wantNoWrites(t, s)
}

func TestListActivitiesRoute(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, 1, "user")
	second := insertActivity(t, s.Pool, "Second", 1, false, true, 2)
	insertActivity(t, s.Pool, "Hidden", 1, false, false, 0)
	first := insertActivity(t, s.Pool, "First", 3, true, true, 1)
	exec(t, s.Pool, `UPDATE activities SET description = 'Take a photo' WHERE id = $1`, first)

	resp := s.Do(t, http.MethodGet, listPath, nil)
	wantStatus(t, resp, http.StatusOK)
	wantJSON(t, resp.Body, `[`+
		`{"id":"`+first.String()+`","name":"First","description":"Take a photo","points":3,"allowRepeat":true},`+
		`{"id":"`+second.String()+`","name":"Second","description":null,"points":1,"allowRepeat":false}]`)
}

func TestMyActivitiesRoute_Empty(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	signIn(t, s, 1, "user")

	resp := s.Do(t, http.MethodGet, minePath, nil)
	wantStatus(t, resp, http.StatusOK)
	wantJSON(t, resp.Body, `{"activities":[],"totalActivityPoints":0}`)
}

func signIn(t *testing.T, s *apptest.Server, seq int, role string) user {
	t.Helper()
	u := insertUser(t, s.Pool, seq, role)
	s.LoginAs(t, email(seq))
	return u
}

func email(seq int) string {
	return fmt.Sprintf("act%d@example.com", seq)
}

func raw(body string) json.RawMessage {
	return json.RawMessage(body)
}

func scanBody(path string, act uuid.UUID, u user, key uuid.UUID) json.RawMessage {
	body := `{"activityId":"` + act.String() + `","studentId":"` + u.StudentID + `"`
	if path == awardPath {
		body += `,"idempotencyKey":"` + key.String() + `"`
	}
	return raw(body + `}`)
}

func award(t *testing.T, s *apptest.Server, act uuid.UUID, u user, key uuid.UUID) scanResp {
	t.Helper()
	resp := s.Do(t, http.MethodPost, awardPath, scanBody(awardPath, act, u, key))
	wantStatus(t, resp, http.StatusOK)
	var out scanResp
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return out
}

func wantStatus(t *testing.T, resp *apptest.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("status = %d, want %d (body %s)", resp.StatusCode, want, resp.Body)
	}
}

func wantProblem(t *testing.T, resp *apptest.Response, wantStatus int, wantCode string) {
	t.Helper()
	if code := resp.Code(t); resp.StatusCode != wantStatus || code != wantCode {
		t.Errorf("got %d %s, want %d %s (body %s)", resp.StatusCode, code, wantStatus, wantCode, resp.Body)
	}
}

func wantCounts(t *testing.T, s *apptest.Server, n int) {
	t.Helper()
	if got := count(t, s.Pool, "scans"); got != n {
		t.Errorf("scans = %d, want %d", got, n)
	}
	if got := count(t, s.Pool, "point_transactions"); got != n {
		t.Errorf("point rows = %d, want %d", got, n)
	}
}

func wantNoWrites(t *testing.T, s *apptest.Server) {
	t.Helper()
	wantCounts(t, s, 0)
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
