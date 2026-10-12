package static_structs

// Not overwritten

import (
	"net/http"
	"strings"
)

type Request struct {
	URL              string
	Payload          any
	HTTP_Writer      http.ResponseWriter
	HTTP_Request     *http.Request
	Forward          bool
}

type ErrorContext struct {
	RawError         error // could also be ErrorContext

	ErrorID          string
	LineNumber       int

	ErrorLineIndex   int
	Lines            []string // usually +-2 lines = 5 lines total
}

func (a *ErrorContext)Error() string {
	builder := strings.Builder{}

	builder.WriteString("Error ID: ")
	builder.WriteString(a.ErrorID)
	builder.WriteRune('\n')

	return builder.String()
}

// Its executed whenever any `serr` defined variable in the parent function is not nil.
//
// It gets transpiled to a early return and acts like a assignable, replaceable defer statement.
var Deferr func(ErrorContext)