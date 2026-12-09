package apierr

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

type Code string

const (
	CodeAlreadySignedUp    Code = "ALREADY_SIGNED_UP"
	CodeBadRequest         Code = "BAD_REQUEST"
	CodeConflict           Code = "CONFLICT"
	CodeForbidden          Code = "FORBIDDEN"
	CodeInternalError      Code = "INTERNAL_ERROR"
	CodeLoginFailed        Code = "LOGIN_FAILED"
	CodeMethodNotAllowed   Code = "METHOD_NOT_ALLOWED"
	CodeNotFound           Code = "NOT_FOUND"
	CodeNotReady           Code = "NOT_READY"
	CodePayloadTooLarge    Code = "PAYLOAD_TOO_LARGE"
	CodeRankClosed         Code = "RANK_CLOSED"
	CodeRegistrationClosed Code = "REGISTRATION_CLOSED"
	CodeRateLimited        Code = "RATE_LIMITED"
	CodeStudentIDInvalid   Code = "STUDENT_ID_INVALID"
	CodeUnauthorized       Code = "UNAUTHORIZED"
	CodeUnavailable        Code = "UNAVAILABLE"
	CodeValidationFailed   Code = "VALIDATION_FAILED"
)

type codeInfo struct {
	Status      int
	Description string
}

var registry = map[Code]codeInfo{
	CodeAlreadySignedUp:    {Status: http.StatusConflict, Description: "This Google account or student id has already signed up."},
	CodeBadRequest:         {Status: http.StatusBadRequest, Description: "The request is malformed."},
	CodeConflict:           {Status: http.StatusConflict, Description: "The request conflicts with the current state of the resource."},
	CodeForbidden:          {Status: http.StatusForbidden, Description: "The caller is not allowed to do this."},
	CodeInternalError:      {Status: http.StatusInternalServerError, Description: "The server failed unexpectedly."},
	CodeLoginFailed:        {Status: http.StatusUnauthorized, Description: "Google sign-in did not complete or could not be verified."},
	CodeMethodNotAllowed:   {Status: http.StatusMethodNotAllowed, Description: "The HTTP method is not allowed for this resource."},
	CodeNotFound:           {Status: http.StatusNotFound, Description: "The resource does not exist."},
	CodeNotReady:           {Status: http.StatusServiceUnavailable, Description: "The server is running but a dependency, such as the database, is not reachable."},
	CodePayloadTooLarge:    {Status: http.StatusRequestEntityTooLarge, Description: "The request body is larger than the limit."},
	CodeRankClosed:         {Status: http.StatusForbidden, Description: "The group rank page is closed."},
	CodeRegistrationClosed: {Status: http.StatusForbidden, Description: "Registration is not open for this kind of account right now."},
	CodeRateLimited:        {Status: http.StatusTooManyRequests, Description: "Too many requests. Try again later."},
	CodeStudentIDInvalid:   {Status: http.StatusForbidden, Description: "The Chula student email does not hold a valid student ID."},
	CodeUnauthorized:       {Status: http.StatusUnauthorized, Description: "The caller is not signed in."},
	CodeUnavailable:        {Status: http.StatusServiceUnavailable, Description: "The service is temporarily unavailable."},
	CodeValidationFailed:   {Status: http.StatusUnprocessableEntity, Description: "The request failed validation. See errors for each field."},
}

var codeByStatus = map[int]Code{
	http.StatusBadRequest:            CodeBadRequest,
	http.StatusUnauthorized:          CodeUnauthorized,
	http.StatusForbidden:             CodeForbidden,
	http.StatusNotFound:              CodeNotFound,
	http.StatusMethodNotAllowed:      CodeMethodNotAllowed,
	http.StatusConflict:              CodeConflict,
	http.StatusRequestEntityTooLarge: CodePayloadTooLarge,
	http.StatusUnprocessableEntity:   CodeValidationFailed,
	http.StatusTooManyRequests:       CodeRateLimited,
	http.StatusInternalServerError:   CodeInternalError,
	http.StatusServiceUnavailable:    CodeUnavailable,
}

func (Code) Schema(huma.Registry) *huma.Schema {
	names := slices.Sorted(maps.Keys(registry))
	enum := make([]any, 0, len(names))
	var doc strings.Builder
	doc.WriteString("Stable error code for clients. The frontend switches on it.\n")
	for _, name := range names {
		info := registry[name]
		enum = append(enum, string(name))
		fmt.Fprintf(&doc, "- %s (%d): %s\n", name, info.Status, info.Description)
	}
	return &huma.Schema{Type: huma.TypeString, Enum: enum, Description: strings.TrimSpace(doc.String())}
}
