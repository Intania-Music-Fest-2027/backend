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
	CodeActivityInactive   Code = "ACTIVITY_INACTIVE"
	CodeActivityNotFound   Code = "ACTIVITY_NOT_FOUND"
	CodeAlreadyInvited     Code = "ALREADY_INVITED"
	CodeAlreadyScanned     Code = "ALREADY_SCANNED"
	CodeAlreadySignedUp    Code = "ALREADY_SIGNED_UP"
	CodeBadRequest         Code = "BAD_REQUEST"
	CodeConflict           Code = "CONFLICT"
	CodeFeatureClosed      Code = "FEATURE_CLOSED"
	CodeForbidden          Code = "FORBIDDEN"
	CodeInternalError      Code = "INTERNAL_ERROR"
	CodeInviteLimitReached Code = "INVITE_LIMIT_REACHED"
	CodeInviteNotFound     Code = "INVITE_NOT_FOUND"
	CodeLoginFailed        Code = "LOGIN_FAILED"
	CodeMethodNotAllowed   Code = "METHOD_NOT_ALLOWED"
	CodeNotFound           Code = "NOT_FOUND"
	CodeNotReady           Code = "NOT_READY"
	CodeNotRegistered      Code = "NOT_REGISTERED"
	CodePayloadTooLarge    Code = "PAYLOAD_TOO_LARGE"
	CodeQRExpired          Code = "QR_EXPIRED"
	CodeQRInvalid          Code = "QR_INVALID"
	CodeRankClosed         Code = "RANK_CLOSED"
	CodeRateLimited        Code = "RATE_LIMITED"
	CodeRegistrationClosed Code = "REGISTRATION_CLOSED"
	CodeSelfInvite         Code = "SELF_INVITE"
	CodeSelfRoleChange     Code = "SELF_ROLE_CHANGE"
	CodeStudentIDInvalid   Code = "STUDENT_ID_INVALID"
	CodeUnauthorized       Code = "UNAUTHORIZED"
	CodeUnavailable        Code = "UNAVAILABLE"
	CodeUserNotFound       Code = "USER_NOT_FOUND"
	CodeValidationFailed   Code = "VALIDATION_FAILED"
)

type codeInfo struct {
	Status      int
	Description string
}

var registry = map[Code]codeInfo{
	CodeActivityInactive:   {Status: http.StatusConflict, Description: "The activity is switched off."},
	CodeActivityNotFound:   {Status: http.StatusNotFound, Description: "The activity does not exist."},
	CodeAlreadyInvited:     {Status: http.StatusConflict, Description: "The user already used an invite code."},
	CodeAlreadyScanned:     {Status: http.StatusConflict, Description: "The user already got points for this activity."},
	CodeAlreadySignedUp:    {Status: http.StatusConflict, Description: "This Google account or student id has already signed up."},
	CodeBadRequest:         {Status: http.StatusBadRequest, Description: "The request is malformed."},
	CodeConflict:           {Status: http.StatusConflict, Description: "The request conflicts with the current state of the resource."},
	CodeFeatureClosed:      {Status: http.StatusForbidden, Description: "The feature is switched off in site settings."},
	CodeForbidden:          {Status: http.StatusForbidden, Description: "The caller is not allowed to do this."},
	CodeInternalError:      {Status: http.StatusInternalServerError, Description: "The server failed unexpectedly."},
	CodeInviteLimitReached: {Status: http.StatusConflict, Description: "The invite code has reached its use limit."},
	CodeInviteNotFound:     {Status: http.StatusNotFound, Description: "The invite code does not exist."},
	CodeLoginFailed:        {Status: http.StatusUnauthorized, Description: "Google sign-in did not complete or could not be verified."},
	CodeMethodNotAllowed:   {Status: http.StatusMethodNotAllowed, Description: "The HTTP method is not allowed for this resource."},
	CodeNotFound:           {Status: http.StatusNotFound, Description: "The resource does not exist."},
	CodeNotReady:           {Status: http.StatusServiceUnavailable, Description: "The server is running but a dependency, such as the database, is not reachable."},
	CodeNotRegistered:      {Status: http.StatusNotFound, Description: "The signed-in user has not signed up yet."},
	CodePayloadTooLarge:    {Status: http.StatusRequestEntityTooLarge, Description: "The request body is larger than the limit."},
	CodeQRExpired:          {Status: http.StatusBadRequest, Description: "The QR code has expired."},
	CodeQRInvalid:          {Status: http.StatusBadRequest, Description: "The QR code is not valid."},
	CodeRankClosed:         {Status: http.StatusForbidden, Description: "The group rank is closed."},
	CodeRateLimited:        {Status: http.StatusTooManyRequests, Description: "Too many requests. Try again later."},
	CodeRegistrationClosed: {Status: http.StatusForbidden, Description: "Registration is not open for this kind of account right now."},
	CodeSelfInvite:         {Status: http.StatusBadRequest, Description: "The user tried to use their own invite code."},
	CodeSelfRoleChange:     {Status: http.StatusBadRequest, Description: "The admin tried to change their own role."},
	CodeStudentIDInvalid:   {Status: http.StatusForbidden, Description: "The Chula student email does not hold a valid student ID."},
	CodeUnauthorized:       {Status: http.StatusUnauthorized, Description: "The caller is not signed in."},
	CodeUnavailable:        {Status: http.StatusServiceUnavailable, Description: "The service is temporarily unavailable."},
	CodeUserNotFound:       {Status: http.StatusNotFound, Description: "The user does not exist."},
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
