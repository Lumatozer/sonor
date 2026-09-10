package sonor

import (
    "net/http"
)

type Request struct {
    URL          string
    Payload      any
    HTTP_Writer  http.ResponseWriter
    HTTP_Request *http.Request
    Forward      bool
}

// Its executed whenever any `serr` defined variable in the parent function is not nil.
//
// It gets transpiled to a early return and acts like a assignable, replaceable defer statement.
var Deferr func(error)