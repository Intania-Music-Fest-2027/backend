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
	CodeAlreadyInvited   Code = "ALREADY_INVITED"
	CodeBadRequest       Code = "BAD_REQUEST"
	CodeConflict         Code = "CONFLICT"
	CodeForbidden        Code = "FORBIDDEN"
	CodeInternalError    Code = "INTERNAL_ERROR"
	CodeInviteNotFound   Code = "INVITE_NOT_FOUND"
	CodeMethodNotAllowed Code = "METHOD_NOT_ALLOWED"
	CodeNotFound         Code = "NOT_FOUND"
	CodeNotReady         Code = "NOT_READY"
	CodeNotRegistered    Code = "NOT_REGISTERED"
	CodePayloadTooLarge  Code = "PAYLOAD_TOO_LARGE"
	CodeRankClosed       Code = "RANK_CLOSED"
	CodeRateLimited      Code = "RATE_LIMITED"
	CodeSelfInvite       Code = "SELF_INVITE"
	CodeUnauthorized     Code = "UNAUTHORIZED"
	CodeUnavailable      Code = "UNAVAILABLE"
	CodeValidationFailed Code = "VALIDATION_FAILED"
)

type codeInfo struct {
	Status      int
	Description string
}

var registry = map[Code]codeInfo{
	CodeAlreadyInvited:   {Status: http.StatusConflict, Description: "The user already has an inviter."},
	CodeBadRequest:       {Status: http.StatusBadRequest, Description: "The request is malformed."},
	CodeConflict:         {Status: http.StatusConflict, Description: "The request conflicts with the current state of the resource."},
	CodeForbidden:        {Status: http.StatusForbidden, Description: "The caller is not allowed to do this."},
	CodeInternalError:    {Status: http.StatusInternalServerError, Description: "The server failed unexpectedly."},
	CodeInviteNotFound:   {Status: http.StatusNotFound, Description: "The invite code does not exist."},
	CodeMethodNotAllowed: {Status: http.StatusMethodNotAllowed, Description: "The HTTP method is not allowed for this resource."},
	CodeNotFound:         {Status: http.StatusNotFound, Description: "The resource does not exist."},
	CodeNotReady:         {Status: http.StatusServiceUnavailable, Description: "The server is running but a dependency, such as the database, is not reachable."},
	CodeNotRegistered:    {Status: http.StatusNotFound, Description: "The signed-in user has not signed up yet."},
	CodePayloadTooLarge:  {Status: http.StatusRequestEntityTooLarge, Description: "The request body is larger than the limit."},
	CodeRankClosed:       {Status: http.StatusForbidden, Description: "The group rank page is closed."},
	CodeRateLimited:      {Status: http.StatusTooManyRequests, Description: "Too many requests. Try again later."},
	CodeSelfInvite:       {Status: http.StatusBadRequest, Description: "The user tried to use their own invite code."},
	CodeUnauthorized:     {Status: http.StatusUnauthorized, Description: "The caller is not signed in."},
	CodeUnavailable:      {Status: http.StatusServiceUnavailable, Description: "The service is temporarily unavailable."},
	CodeValidationFailed: {Status: http.StatusUnprocessableEntity, Description: "The request failed validation. See errors for each field."},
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
