package apierr_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Intania-Music-Fest-2027/backend/internal/infra/apierr"
)

const genericDetail = "The server could not complete the request. Try again later."

var allCodes = []apierr.Code{
	apierr.CodeActivityInactive,
	apierr.CodeActivityNotFound,
	apierr.CodeAlreadyInvited,
	apierr.CodeAlreadyScanned,
	apierr.CodeAlreadySignedUp,
	apierr.CodeBadRequest,
	apierr.CodeConflict,
	apierr.CodeFeatureClosed,
	apierr.CodeForbidden,
	apierr.CodeInternalError,
	apierr.CodeInviteLimitReached,
	apierr.CodeInviteNotFound,
	apierr.CodeLoginFailed,
	apierr.CodeMethodNotAllowed,
	apierr.CodeNotFound,
	apierr.CodeNotReady,
	apierr.CodeNotRegistered,
	apierr.CodePayloadTooLarge,
	apierr.CodeQRExpired,
	apierr.CodeQRInvalid,
	apierr.CodeRankClosed,
	apierr.CodeRateLimited,
	apierr.CodeRegistrationClosed,
	apierr.CodeSelfInvite,
	apierr.CodeSelfRoleChange,
	apierr.CodeStudentIDInvalid,
	apierr.CodeUnauthorized,
	apierr.CodeUnavailable,
	apierr.CodeUserNotFound,
	apierr.CodeValidationFailed,
}

var upperSnake = regexp.MustCompile(`^[A-Z][A-Z_]*$`)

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

type emptyIn struct{}

type emptyOut struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

type logEntry struct {
	Msg        string  `json:"msg"`
	Status     float64 `json:"status"`
	ErrorType  string  `json:"error_type"`
	SQLState   string  `json:"sqlstate"`
	Constraint string  `json:"constraint"`
	TableName  string  `json:"table"`
}

func TestCodes_EveryConstantIsRegistered(t *testing.T) {
	t.Parallel()
	enum := enumOf(t)
	if len(enum) != len(allCodes) {
		t.Fatalf("enum has %d codes, constants list has %d: %v", len(enum), len(allCodes), enum)
	}
	for _, c := range allCodes {
		if !slices.Contains(enum, string(c)) {
			t.Errorf("code %s is not in the registry", c)
		}
		if !upperSnake.MatchString(string(c)) {
			t.Errorf("code %q is not UPPER_SNAKE", c)
		}
	}
}

func TestCodes_HaveErrorStatus(t *testing.T) {
	t.Parallel()
	for _, c := range allCodes {
		p := apierr.New(c, "")
		if p.Status < 400 || p.Status > 599 {
			t.Errorf("code %s has status %d, want 4xx or 5xx", c, p.Status)
		}
	}
}

func TestNew_SetsStatusTitleAndCode(t *testing.T) {
	t.Parallel()
	for _, c := range allCodes {
		p := apierr.New(c, "detail text")
		if p.Code != c {
			t.Errorf("code %s: got Code %s", c, p.Code)
		}
		if p.Title != http.StatusText(p.Status) {
			t.Errorf("code %s: title %q, want %q", c, p.Title, http.StatusText(p.Status))
		}
		if p.Detail != "detail text" {
			t.Errorf("code %s: detail %q", c, p.Detail)
		}
	}
}

func TestNew_NotFoundExample(t *testing.T) {
	t.Parallel()
	p := apierr.New(apierr.CodeNotFound, "The code does not exist.")
	if p.Status != http.StatusNotFound || p.Title != "Not Found" || p.Code != "NOT_FOUND" {
		t.Errorf("got status %d, title %q, code %q", p.Status, p.Title, p.Code)
	}
}

func TestNew_UnregisteredCodeFallsBackToInternalError(t *testing.T) {
	t.Parallel()
	p := apierr.New(apierr.Code("NO_SUCH_CODE"), "boom")
	if p.Code != apierr.CodeInternalError {
		t.Errorf("code %s, want INTERNAL_ERROR", p.Code)
	}
	if p.Status != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", p.Status)
	}
	if p.Title != "Internal Server Error" {
		t.Errorf("title %q", p.Title)
	}
	if p.Detail != genericDetail {
		t.Errorf("detail %q, want the generic server detail, not the caller text", p.Detail)
	}
}

func TestNew_ServerErrorWithEmptyDetailGetsGenericDetail(t *testing.T) {
	t.Parallel()
	for _, c := range []apierr.Code{apierr.CodeInternalError, apierr.CodeNotReady, apierr.CodeUnavailable} {
		if p := apierr.New(c, ""); p.Detail != genericDetail {
			t.Errorf("code %s: detail %q, want generic", c, p.Detail)
		}
	}
}

func TestNew_RegisteredServerErrorKeepsDesignedDetail(t *testing.T) {
	t.Parallel()
	const want = "The database is not reachable."
	if p := apierr.New(apierr.CodeNotReady, want); p.Detail != want {
		t.Errorf("detail %q, want %q", p.Detail, want)
	}
}

func TestNew_ClientErrorWithEmptyDetailStaysEmpty(t *testing.T) {
	t.Parallel()
	if p := apierr.New(apierr.CodeBadRequest, ""); p.Detail != "" {
		t.Errorf("detail %q, want empty for a 4xx", p.Detail)
	}
}

func TestNew_UnknownCodeLogsErrorWithCodeName(t *testing.T) {
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	p := apierr.New(apierr.Code("NO_SUCH_CODE"), "boom")
	if p.Code != apierr.CodeInternalError || p.Status != http.StatusInternalServerError {
		t.Fatalf("got code %s status %d, want INTERNAL_ERROR 500", p.Code, p.Status)
	}
	found := false
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var e map[string]any
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e["msg"] == "unknown_error_code" && e["level"] == "ERROR" && e["code"] == "NO_SUCH_CODE" {
			found = true
		}
	}
	if !found {
		t.Errorf("no unknown_error_code ERROR log with the code name, log: %s", logs.String())
	}
}

func TestCodeForStatus_MapsEachStatus(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]apierr.Code{
		http.StatusBadRequest:            apierr.CodeBadRequest,
		http.StatusUnauthorized:          apierr.CodeUnauthorized,
		http.StatusForbidden:             apierr.CodeForbidden,
		http.StatusNotFound:              apierr.CodeNotFound,
		http.StatusMethodNotAllowed:      apierr.CodeMethodNotAllowed,
		http.StatusConflict:              apierr.CodeConflict,
		http.StatusRequestEntityTooLarge: apierr.CodePayloadTooLarge,
		http.StatusUnprocessableEntity:   apierr.CodeValidationFailed,
		http.StatusTooManyRequests:       apierr.CodeRateLimited,
		http.StatusInternalServerError:   apierr.CodeInternalError,
		http.StatusServiceUnavailable:    apierr.CodeUnavailable,
	} {
		if got := apierr.CodeForStatus(status); got != want {
			t.Errorf("status %d: got %s, want %s", status, got, want)
		}
	}
}

func TestCodeForStatus_Fallback(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		status int
		want   apierr.Code
	}{
		{http.StatusBadGateway, apierr.CodeInternalError},
		{http.StatusGatewayTimeout, apierr.CodeInternalError},
		{http.StatusPaymentRequired, apierr.CodeBadRequest},
		{http.StatusTeapot, apierr.CodeBadRequest},
	} {
		if got := apierr.CodeForStatus(tt.status); got != tt.want {
			t.Errorf("status %d: got %s, want %s", tt.status, got, tt.want)
		}
	}
}

func TestWrite_UsesRegistryStatus(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	apierr.Write(rec, apierr.CodeMethodNotAllowed, "nope")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != apierr.ContentType {
		t.Errorf("content type %q", ct)
	}
	var p struct {
		Status int
		Code   string
		Detail string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != 405 || p.Code != "METHOD_NOT_ALLOWED" || p.Detail != "nope" {
		t.Errorf("body %+v", p)
	}
}

func TestWrite_EmptyDetailOn500IsGeneric(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	apierr.Write(rec, apierr.CodeInternalError, "")
	var p struct {
		Code   string
		Detail string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Code != "INTERNAL_ERROR" || p.Detail != genericDetail {
		t.Errorf("body %+v", p)
	}
}

func TestInstall_HumaErrorsGetCode(t *testing.T) {
	apierr.Install()
	err := huma.NewError(http.StatusNotFound, "missing")
	p, ok := err.(*apierr.Problem)
	if !ok {
		t.Fatalf("huma.NewError returned %T", err)
	}
	if p.Status != http.StatusNotFound || p.Code != apierr.CodeNotFound || p.Detail != "missing" {
		t.Errorf("got %+v", p)
	}
}

func TestSchema_EnumIsSortedAndDocumented(t *testing.T) {
	t.Parallel()
	enum := enumOf(t)
	if !slices.IsSorted(enum) {
		t.Errorf("enum not sorted: %v", enum)
	}
	desc := apierr.Code("").Schema(nil).Description
	if !regexp.MustCompile(`(?m)^- NOT_FOUND \(404\): `).MatchString(desc) {
		t.Errorf("description lacks NOT_FOUND line: %q", desc)
	}
}

func TestLeak_500HidesErrorTextAndLogsType(t *testing.T) {
	srv, logs := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/boom")
	if status != http.StatusInternalServerError {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if strings.Contains(string(raw), "secret") {
		t.Errorf("500 body leaks error text: %s", raw)
	}
	if body["code"] != "INTERNAL_ERROR" {
		t.Errorf("code %v, want INTERNAL_ERROR", body["code"])
	}
	if _, ok := body["errors"]; ok {
		t.Errorf("500 body has errors: %s", raw)
	}
	if body["detail"] != genericDetail {
		t.Errorf("detail %v, want generic", body["detail"])
	}

	found := false
	for _, e := range logEntries(t, logs.String()) {
		if e.Msg == "unhandled_error" && e.Status == 500 && e.ErrorType == "*errors.errorString" {
			found = true
		}
	}
	if !found {
		t.Errorf("no unhandled_error log with the error type, log: %s", logs.String())
	}
	if strings.Contains(logs.String(), "secret") {
		t.Errorf("log contains error text: %s", logs.String())
	}
}

func TestLeak_PgErrorLogsSQLStateNotMessage(t *testing.T) {
	srv, logs := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/pg")
	if status != http.StatusInternalServerError {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if strings.Contains(string(raw), "secret") || body["detail"] != genericDetail {
		t.Errorf("body leaks or is not generic: %s", raw)
	}
	found := false
	for _, e := range logEntries(t, logs.String()) {
		if e.Msg == "unhandled_error" && e.ErrorType == "*pgconn.PgError" &&
			e.SQLState == "23505" && e.Constraint == "users_email_key" && e.TableName == "users" {
			found = true
		}
	}
	if !found {
		t.Errorf("no pg log with SQLSTATE and constraint, log: %s", logs.String())
	}
	if strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "already exists") {
		t.Errorf("log contains pg message: %s", logs.String())
	}
}

func TestWrappedProblem_KeepsStatusAndCode(t *testing.T) {
	srv, _ := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/wrapped404")
	if status != http.StatusNotFound {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if body["code"] != "NOT_FOUND" || body["detail"] != "The code does not exist." {
		t.Errorf("body %s", raw)
	}
}

func TestLeak_422KeepsErrorDetail(t *testing.T) {
	srv, _ := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/invalid")
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if body["detail"] != "bad input" {
		t.Errorf("detail %v, want bad input", body["detail"])
	}
	errs, _ := body["errors"].([]any)
	if len(errs) != 1 {
		t.Fatalf("errors %v, want one entry: %s", body["errors"], raw)
	}
	if msg, _ := errs[0].(map[string]any)["message"].(string); msg != "name is required" {
		t.Errorf("error message %q, want name is required", msg)
	}
}

func TestLeak_4xxDropsPlainError(t *testing.T) {
	srv, _ := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/plain4xx")
	if status != http.StatusBadRequest {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if strings.Contains(string(raw), "plain internal text") {
		t.Errorf("4xx body leaks plain error text: %s", raw)
	}
	if _, ok := body["errors"]; ok {
		t.Errorf("4xx body has errors for a plain error: %s", raw)
	}
	if body["detail"] != "bad request" {
		t.Errorf("detail %v, want bad request", body["detail"])
	}
}

func TestHumaServerErrorMessageIsReplaced(t *testing.T) {
	srv, logs := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/huma503")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if body["detail"] != genericDetail {
		t.Errorf("detail %v, want generic: %s", body["detail"], raw)
	}
	if strings.Contains(string(raw), "try later") {
		t.Errorf("Huma 5xx message reached the client: %s", raw)
	}
	found := false
	for _, e := range logEntries(t, logs.String()) {
		if e.Msg == "unhandled_error" && e.Status == 503 {
			found = true
		}
	}
	if !found {
		t.Errorf("no unhandled_error log for the 503, log: %s", logs.String())
	}
}

func TestDesignedServerErrorKeepsDetail(t *testing.T) {
	srv, _ := problemServer(t)
	status, raw, body := getProblem(t, srv.URL+"/designed503")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, body %s", status, raw)
	}
	if body["code"] != "UNAVAILABLE" || body["detail"] != "try later" {
		t.Errorf("body %s, want UNAVAILABLE with try later", raw)
	}
}

func enumOf(t *testing.T) []string {
	t.Helper()
	s := apierr.Code("").Schema(nil)
	if s.Type != huma.TypeString {
		t.Fatalf("schema type %q, want string", s.Type)
	}
	out := make([]string, 0, len(s.Enum))
	for _, v := range s.Enum {
		out = append(out, v.(string))
	}
	return out
}

func problemServer(t *testing.T) (*httptest.Server, *syncBuffer) {
	t.Helper()
	apierr.Install()
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("probe", "1"))
	huma.Register(api, huma.Operation{OperationID: "boom", Method: http.MethodGet, Path: "/boom"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, errors.New("secret db detail")
		})
	huma.Register(api, huma.Operation{OperationID: "pg", Method: http.MethodGet, Path: "/pg"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, fmt.Errorf("insert user: %w", &pgconn.PgError{
				Code:           "23505",
				Message:        "Key (email)=(secret@example.com) already exists",
				ConstraintName: "users_email_key",
				TableName:      "users",
			})
		})
	huma.Register(api, huma.Operation{OperationID: "wrapped404", Method: http.MethodGet, Path: "/wrapped404"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, fmt.Errorf("find code: %w", apierr.New(apierr.CodeNotFound, "The code does not exist."))
		})
	huma.Register(api, huma.Operation{OperationID: "invalid", Method: http.MethodGet, Path: "/invalid"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, huma.Error422UnprocessableEntity("bad input",
				&huma.ErrorDetail{Message: "name is required", Location: "body.name"})
		})
	huma.Register(api, huma.Operation{OperationID: "plain4xx", Method: http.MethodGet, Path: "/plain4xx"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, huma.Error400BadRequest("bad request", errors.New("plain internal text"))
		})
	huma.Register(api, huma.Operation{OperationID: "huma503", Method: http.MethodGet, Path: "/huma503"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, huma.Error503ServiceUnavailable("try later")
		})
	huma.Register(api, huma.Operation{OperationID: "designed503", Method: http.MethodGet, Path: "/designed503"},
		func(context.Context, *emptyIn) (*emptyOut, error) {
			return nil, apierr.New(apierr.CodeUnavailable, "try later")
		})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv, logs
}

func getProblem(t *testing.T, url string) (int, []byte, map[string]any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return resp.StatusCode, raw, body
}

func logEntries(t *testing.T, logs string) []logEntry {
	t.Helper()
	var out []logEntry
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var e logEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}
