package apierr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

const ContentType = "application/problem+json"

const genericServerDetail = "The server could not complete the request. Try again later."

type Problem struct {
	Type   string              `json:"type,omitempty" doc:"A URI that identifies the problem type" default:"about:blank"`
	Title  string              `json:"title,omitempty" doc:"Short summary of the problem"`
	Status int                 `json:"status,omitempty" doc:"HTTP status code"`
	Detail string              `json:"detail,omitempty" doc:"Explanation of this occurrence of the problem"`
	Code   Code                `json:"code"`
	Errors []*huma.ErrorDetail `json:"errors,omitempty" doc:"Details, for example one entry per invalid field"`
}

func (p *Problem) Error() string {
	if p.Detail != "" {
		return p.Detail
	}
	return p.Title
}

func (p *Problem) GetStatus() int { return p.Status }

func (p *Problem) ContentType(string) string { return ContentType }

func New(code Code, detail string) *Problem {
	info, ok := registry[code]
	if !ok {
		slog.Error("unknown_error_code", "code", string(code))
		code = CodeInternalError
		info = registry[CodeInternalError]
		detail = genericServerDetail
	}
	if info.Status >= http.StatusInternalServerError && detail == "" {
		detail = genericServerDetail
	}
	return &Problem{Title: http.StatusText(info.Status), Status: info.Status, Detail: detail, Code: code}
}

func CodeForStatus(status int) Code {
	if c, ok := codeByStatus[status]; ok {
		return c
	}
	if status >= 500 {
		return CodeInternalError
	}
	return CodeBadRequest
}

var once sync.Once

func Install() {
	once.Do(func() {
		huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
			return newProblem(context.Background(), status, msg, errs)
		}
		huma.NewErrorWithContext = func(hctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
			return newProblem(hctx.Context(), status, msg, errs)
		}
	})
}

func newProblem(ctx context.Context, status int, msg string, errs []error) *Problem {
	p := &Problem{Title: http.StatusText(status), Status: status, Detail: msg, Code: CodeForStatus(status)}
	if status >= http.StatusInternalServerError {
		p.Detail = genericServerDetail
		logUnhandled(ctx, status, errs)
		return p
	}
	for _, err := range errs {
		if d, ok := err.(huma.ErrorDetailer); ok {
			if detail := d.ErrorDetail(); detail != nil {
				p.Errors = append(p.Errors, detail)
			}
		}
	}
	return p
}

func LogUnhandled(ctx context.Context, err error) {
	logUnhandled(ctx, http.StatusInternalServerError, []error{err})
}

func logUnhandled(ctx context.Context, status int, errs []error) {
	if len(errs) == 0 {
		slog.ErrorContext(ctx, "unhandled_error", "status", status)
		return
	}
	for _, err := range errs {
		if err != nil {
			slog.ErrorContext(ctx, "unhandled_error", errLogAttrs(status, err)...)
		}
	}
}

func errLogAttrs(status int, err error) []any {
	inner := err
	for errors.Unwrap(inner) != nil {
		inner = errors.Unwrap(inner)
	}
	attrs := []any{"status", status, "error_type", fmt.Sprintf("%T", inner)}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		attrs = append(attrs,
			"sqlstate", pgErr.Code,
			"constraint", pgErr.ConstraintName,
			"table", pgErr.TableName,
			"column", pgErr.ColumnName,
		)
	}
	return attrs
}

func Write(w http.ResponseWriter, code Code, detail string) {
	p := New(code, detail)
	w.Header().Set("Content-Type", ContentType)
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
