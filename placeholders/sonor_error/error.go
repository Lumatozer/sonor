package sonor_error

// Not overwritten

import (
	"fmt"
	"sonor/sonor_structs"
)

// Called whenever sonor.Error is set to a non-nil value
//
// Use this for things like logging etc.
var OnError func(sonor_structs.ErrorContext) = debug_on_error

func debug_on_error(ctx sonor_structs.ErrorContext) {
	fmt.Println(ctx.RawError.Error())
}