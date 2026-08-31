package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type RouteReferenceDetails struct {
	Name       string
	ImportPath string
	RelPath    string
}

func GenerateMutatedRouteFile(root string, rel_path string) ([]RouteReferenceDetails, error) {
	filePath := root + "/" + rel_path
	cacheFilePath := root + "/.sonor/" + rel_path

	dir := filepath.Dir(cacheFilePath)

	err := os.MkdirAll(dir, 0755)

	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()

	node, err := parser.ParseFile(fset, filePath, nil, 0)

	if err != nil {
		return nil, err
	}

	new_route_functions := []RouteReferenceDetails{}

	type Function_Parsed_Data struct {
		funcDecl           *ast.FuncDecl
		arguments          map[string]string
		argument_positions map[int]string
	}

	fn := Function_Parsed_Data{}
	other_function_name := ""

	ast.Inspect(node, func(n ast.Node) bool {
		f, ok := n.(*ast.FuncDecl)

		if !ok {
			return true
		}

		if !strings.Contains(strings.ToLower(f.Name.Name), "_route") {
			return true // skip if _route is not in function name
		}

		arguments := map[string]string{}
		argument_positions := map[int]string{}

		if f.Type.Params != nil {
			i := -1
			for _, field := range f.Type.Params.List {
				var typeBuf strings.Builder
				printer.Fprint(&typeBuf, fset, field.Type)
				typeStr := typeBuf.String()

				if len(field.Names) > 0 {
					for _, name := range field.Names {
						i += 1
						arguments[name.Name] = typeStr
						argument_positions[i] = name.Name
					}
				} else {
					// _ variable is unhandled
					i += 1
				}
			}
		}

		if fn.funcDecl != nil {
			other_function_name = f.Name.Name
			return true
		}

		fn = Function_Parsed_Data{
			funcDecl:           f,
			arguments:          arguments,
			argument_positions: argument_positions,
		}

		return true
	})

	if other_function_name != "" {
		return nil, errors.New("function `" + other_function_name + "` " + filePath + " cannot be declared as another route is already declared in that file.")
	}

	data, err := os.ReadFile(filePath)

	if err != nil {
		return nil, err
	}

	src := strings.Trim(string(data), "\n\r\t ")
	splitIdx := strings.Index(src, "\n") + 1
	finalSrc := src[:splitIdx] + `
		import (
			json_v2_sonor_internal "encoding/json/v2"
			io_sonor_internal "io"
		)
	` + src[splitIdx:] + "\n\n"

	data = []byte(finalSrc)

	if fn.funcDecl == nil {
		return []RouteReferenceDetails{}, nil
	}

	function_name := fn.funcDecl.Name.Name

	if fn.funcDecl.Type.Results == nil || len(fn.funcDecl.Type.Results.List) != 1 || len(fn.funcDecl.Type.Results.List[0].Names) > 1 {
		return nil, errors.New("function `" + function_name + "` " + filePath + " must have 1 output type matching `any`.")
	}

	out := strings.Builder{}

	out.WriteString("func ")
	out.WriteString("Sonor_internal__")
	out.WriteString(function_name)
	out.WriteString("(body_reader io_sonor_internal.ReadCloser) any {\n")

	base_struct := CreateBaseStruct(fn.arguments)

	out.WriteString("    arguments := ")
	out.WriteString(base_struct)
	out.WriteString("{}\n")

	out.WriteString("\n    err := json_v2_sonor_internal.UnmarshalRead(body_reader, &arguments)")
	out.WriteString(`
		if err != nil {
			return map[string]string{"error": "Unable to parse JSON payload -> " + err.Error()}
		}
	`)

	out.WriteString("    out := ")
	out.WriteString(function_name)
	out.WriteString("(")

	highest := -1

	for key := range fn.argument_positions {
		if key > highest {
			highest = key
		}
	}

	arguments_array := make([]string, highest+1)

	for key, val := range fn.argument_positions {
		arguments_array[key] = val
	}

	for _, val := range arguments_array {
		out.WriteString("arguments.Arg_")
		out.WriteString(val)
		out.WriteString(", ")
	}

	out.WriteString(")")

	out.WriteString("\n\n    return out\n}")

	data = append(data, []byte("\n\n"+out.String())...)

	relDir, err := filepath.Rel(root, filepath.Dir(filePath))

	if err != nil {
		return nil, err
	}

	moduleName := GetModuleName(root)

	new_route_functions = append(new_route_functions, RouteReferenceDetails{Name: "Sonor_internal__" + function_name, ImportPath: moduleName + "/" + relDir, RelPath: rel_path})

	os.WriteFile(cacheFilePath, []byte(data), 0644)

	return new_route_functions, nil
}
