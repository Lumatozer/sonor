package error

import (
	"fmt"
	"sonor/static_structs"
)

func debug_on_error(ctx static_structs.ErrorContext) {
	fmt.Println(ctx.RawError.Error())
}