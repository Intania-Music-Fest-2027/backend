package invite_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Intania-Music-Fest-2027/backend/internal/apptest"
)

func TestPreview_KnownCode(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)
	inviter := insertUser(t, s.Pool, 1, true)

	for _, code := range []string{inviter.Code, strings.ToLower(inviter.Code)} {
		status, body := get(t, s, "/api/v1/invite/"+code)
		if status != http.StatusOK {
			t.Fatalf("%s: status %d, body %s", code, status, body)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["valid"] != true || got["inviterNickname"] != "nick1" {
			t.Errorf("%s: body = %s, want valid with nick1", code, body)
		}
	}
}

func TestPreview_UnknownCodeIsStillOK(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	status, body := get(t, s, "/api/v1/invite/ZZZZZZ")
	if status != http.StatusOK {
		t.Fatalf("status %d, body %s", status, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got["inviterNickname"]; has || got["valid"] != false {
		t.Errorf("body = %s, want valid=false and no inviterNickname", body)
	}
}

func TestPreview_BadFormat(t *testing.T) {
	t.Parallel()
	s := apptest.NewServer(t)

	for _, code := range []string{"ABCDE", "ABCDEFG", "AB-12C"} {
		status, body := get(t, s, "/api/v1/invite/"+code)
		if status != http.StatusUnprocessableEntity || !strings.Contains(string(body), `"VALIDATION_FAILED"`) {
			t.Errorf("%s: status %d, body %s; want 422 VALIDATION_FAILED", code, status, body)
		}
	}
}

func get(t *testing.T, s *apptest.Server, path string) (int, []byte) {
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
	return resp.StatusCode, body
}
