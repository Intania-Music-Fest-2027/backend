package apierr

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/danielgtaylor/huma/v2"
)

const ContentType = "application/problem+json"

type Problem struct {
	Type   string              `json:"type,omitempty" doc:"A URI that identifies the problem type" default:"about:blank"`
	Title  string              `json:"title,omitempty" doc:"Short summary of the problem"`
	Status int                 `json:"status,omitempty" doc:"HTTP status code"`
	Detail string              `json:"detail,omitempty" doc:"Explanation of this occurrence of the problem"`
	Code   string              `json:"code" doc:"Stable error code for clients, for example insufficient_points"`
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

var codes = map[int]string{
	http.StatusBadRequest:            "bad_request",
	http.StatusUnauthorized:          "unauthorized",
	http.StatusForbidden:             "forbidden",
	http.StatusNotFound:              "not_found",
	http.StatusMethodNotAllowed:      "method_not_allowed",
	http.StatusConflict:              "conflict",
	http.StatusRequestEntityTooLarge: "payload_too_large",
	http.StatusUnprocessableEntity:   "validation_failed",
	http.StatusTooManyRequests:       "rate_limited",
	http.StatusServiceUnavailable:    "unavailable",
}

func CodeForStatus(status int) string {
	if c, ok := codes[status]; ok {
		return c
	}
	if status >= 500 {
		return "internal_error"
	}
	return "error"
}

var once sync.Once

func Install() {
	once.Do(func() {
		huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
			p := &Problem{Title: http.StatusText(status), Status: status, Detail: msg, Code: CodeForStatus(status)}
			for _, err := range errs {
				if d, ok := err.(huma.ErrorDetailer); ok {
					p.Errors = append(p.Errors, d.ErrorDetail())
				} else if err != nil {
					p.Errors = append(p.Errors, &huma.ErrorDetail{Message: err.Error()})
				}
			}
			return p
		}
	})
}

func Write(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", ContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(&Problem{Title: http.StatusText(status), Status: status, Detail: detail, Code: code})
}
