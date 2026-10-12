package sonor_error

import (
	"fmt"
	"sonor/sonor_structs"
)

func debug_on_error(ctx sonor_structs.ErrorContext) {
	fmt.Println(ctx.RawError.Error())
}