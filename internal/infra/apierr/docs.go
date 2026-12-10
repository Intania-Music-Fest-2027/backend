package apierr

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
)

const docsKey = "apierr.docs"

const (
	bodyRequiredDetail = "request body is required"
	bodyTooLargeDetail = "request body is too large limit=1048576 bytes"
	validationDetail   = "validation failed"
)

type Doc struct {
	Code   Code
	Detail string
	Errors []*huma.ErrorDetail
}

func NewDoc(code Code, detail string) Doc {
	return Doc{Code: code, Detail: detail}
}

func ValidationDoc(sample huma.ErrorDetail) Doc {
	return Doc{Code: CodeValidationFailed, Detail: validationDetail, Errors: []*huma.ErrorDetail{&sample}}
}

func BodyDocs(sample huma.ErrorDetail) []Doc {
	return []Doc{
		NewDoc(CodeBadRequest, bodyRequiredDetail),
		NewDoc(CodePayloadTooLarge, bodyTooLargeDetail),
		ValidationDoc(sample),
	}
}

func WithErrors(op huma.Operation, docs ...Doc) huma.Operation {
	if len(op.Errors) > 0 {
		panic(fmt.Sprintf("apierr: operation %q sets Errors, use apierr.WithErrors only", op.OperationID))
	}
	if kept, ok := op.Metadata[docsKey].([]Doc); ok {
		docs = slices.Concat(kept, docs)
	}
	if !slices.ContainsFunc(docs, func(d Doc) bool { return d.Code == CodeInternalError }) {
		docs = append(slices.Clone(docs), NewDoc(CodeInternalError, ""))
	}

	byStatus := map[int][]Doc{}
	seen := map[Code]bool{}
	for _, d := range docs {
		info, ok := registry[d.Code]
		if !ok {
			panic(fmt.Sprintf("apierr: operation %q uses unregistered code %q", op.OperationID, d.Code))
		}
		if seen[d.Code] {
			panic(fmt.Sprintf("apierr: operation %q declares %s twice", op.OperationID, d.Code))
		}
		seen[d.Code] = true
		if d.Detail == "" && info.Status < http.StatusInternalServerError {
			panic(fmt.Sprintf("apierr: operation %q declares %s without a detail", op.OperationID, d.Code))
		}
		byStatus[info.Status] = append(byStatus[info.Status], d)
	}

	responses := make(map[string]*huma.Response, len(op.Responses)+len(byStatus))
	for k, v := range op.Responses {
		responses[k] = v
	}
	for status, group := range byStatus {
		slices.SortFunc(group, func(a, b Doc) int { return strings.Compare(string(a.Code), string(b.Code)) })
		responses[strconv.Itoa(status)] = problemResponse(status, group)
	}
	op.Responses = responses
	op.Metadata = maps.Clone(op.Metadata)
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[docsKey] = slices.Clone(docs)
	return op
}

func problemResponse(status int, docs []Doc) *huma.Response {
	codes := make([]any, 0, len(docs))
	examples := make(map[string]*huma.Example, len(docs))
	var codeDoc strings.Builder
	codeDoc.WriteString("Stable error code for clients. The frontend switches on it.")
	hasErrors := status == http.StatusBadRequest || status == http.StatusUnprocessableEntity
	for _, d := range docs {
		p := New(d.Code, d.Detail)
		p.Errors = d.Errors
		hasErrors = hasErrors || len(d.Errors) > 0
		codes = append(codes, string(d.Code))
		fmt.Fprintf(&codeDoc, "\n- %s: %s", d.Code, registry[d.Code].Description)
		examples[string(d.Code)] = &huma.Example{Value: p}
	}

	props := map[string]*huma.Schema{
		"title":  {Type: huma.TypeString, Enum: []any{http.StatusText(status)}, Description: "Short summary of the problem"},
		"status": {Type: huma.TypeInteger, Enum: []any{status}, Description: "HTTP status code"},
		"detail": {Type: huma.TypeString, Description: "Explanation of this occurrence of the problem"},
		"code":   {Type: huma.TypeString, Enum: codes, Description: codeDoc.String()},
	}
	if hasErrors {
		props["errors"] = &huma.Schema{
			Type:        huma.TypeArray,
			Items:       errorDetailSchema(),
			Description: "Details, for example one entry per invalid field",
		}
	}
	schema := &huma.Schema{
		Type:                 huma.TypeObject,
		Required:             []string{"title", "status", "code"},
		Properties:           props,
		AdditionalProperties: false,
	}
	media := &huma.MediaType{Schema: schema}
	if len(docs) == 1 {
		media.Example = examples[string(docs[0].Code)].Value
	} else {
		media.Examples = examples
	}
	return &huma.Response{
		Description: http.StatusText(status),
		Content:     map[string]*huma.MediaType{ContentType: media},
	}
}

var errorDetailSchema = sync.OnceValue(func() *huma.Schema {
	reg := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	return reg.Schema(reflect.TypeFor[huma.ErrorDetail](), false, "")
})
