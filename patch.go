package main

import (
	"slices"
	"strings"
)

type Patch struct {
	Data string

	Insert_Index int
	Overwrite int
}

func ApplyPatches(input string, patches []Patch) string {
	out := strings.Builder{}

	slices.SortStableFunc(patches, func(a Patch, b Patch) int {
		if a.Insert_Index > b.Insert_Index {
			return 1
		} else if a.Insert_Index < b.Insert_Index {
			return -1
		} else {
			if a.Overwrite > b.Overwrite {
				return 1
			}

			if a.Overwrite < b.Overwrite {
				return -1
			}

			return 0
		}
	})

	raw_copy_end := 0
	next_offset := 0

	for _, p := range patches {
		out.WriteString(input[raw_copy_end + next_offset:p.Insert_Index])
		out.WriteString(p.Data)

		raw_copy_end = p.Insert_Index
		next_offset = p.Overwrite
	}

	out.WriteString(input[raw_copy_end:])

	return out.String()
}