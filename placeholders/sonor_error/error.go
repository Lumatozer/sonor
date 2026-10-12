package sonor_error

import "sonor/sonor_structs"

// Transpiled to check if not nil then qualifying function immediately returns with error
var SonorError error

// Called whenever sonor.Error is set to a non-nil value
//
// Use this for things like logging etc.
var OnError func(sonor_structs.ErrorContext) = debug_on_error