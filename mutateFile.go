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

func IsFirstByteUpper(s string) bool {
    if len(s) == 0 {
        return false
    }

    return s[0] >= 'A' && s[0] <= 'Z'
}

type RouteReferenceDetails struct {
    Name       string
    ImportPath string
    RelPath    string
}

func GenerateMutatedRouteFile(root string, rel_path string) (*RouteReferenceDetails, error) {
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

    new_route_function := RouteReferenceDetails{}

    type Function_Parsed_Data struct {
        funcDecl           *ast.FuncDecl
        arguments          map[string]string
        argument_positions map[int]string
    }

    fn := Function_Parsed_Data{}
    other_function_name := ""
    any_errors := ""

    ast.Inspect(node, func(n ast.Node) bool {
        f, ok := n.(*ast.FuncDecl)

        if !ok {
            return true
        }

        if !strings.Contains(strings.ToLower(f.Name.Name), "_route") {
            return true // skip if _route is not in function name
        }

        if !IsFirstByteUpper(f.Name.Name) {
            any_errors += "Potential route `" + f.Name.Name + "` " + filePath + " is not public.\n"
            return true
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

    if any_errors != "" {
        return nil, errors.New(strings.Trim(any_errors, "\n"))
    }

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
        return nil, nil
    }

    function_name := fn.funcDecl.Name.Name

    if fn.funcDecl.Type.Results == nil || len(fn.funcDecl.Type.Results.List) != 1 || len(fn.funcDecl.Type.Results.List[0].Names) > 1 {
        return nil, errors.New("function `" + function_name + "` " + filePath + " must have 1 output type matching `any`.")
    }

    out := strings.Builder{}

    base_struct := CreateBaseStruct(fn.arguments)

    base_struct_name := "Sonor_internal_" + function_name + "_struct"

    out.WriteString(string("type " + base_struct_name + " " + base_struct + "\n\n"))

    out.WriteString(string("func " + "Sonor_internal__" + function_name + "_body_parser(body_reader io_sonor_internal.ReadCloser) (any, error) {\n"))

    out.WriteString("    arguments := ")
    out.WriteString(base_struct_name)
    out.WriteString("{}\n")

    out.WriteString(`
        err := json_v2_sonor_internal.UnmarshalRead(body_reader, &arguments)

        if err != nil {
            return nil, err
        }
    `)

    out.WriteString("\n\n    return arguments, nil\n}\n\n")

    // Writing actual route function

    out.WriteString(string("func " + "Sonor_internal__" + function_name + "(payload any) any {\n"))

    if len(fn.argument_positions) > 0 {
        out.WriteString(string("arguments := payload.(" + base_struct_name + ")\n\n"))
    }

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

    new_route_function = RouteReferenceDetails{Name: "Sonor_internal__" + function_name, ImportPath: moduleName + "/" + relDir, RelPath: rel_path}

    os.WriteFile(cacheFilePath, data, 0644)

    return &new_route_function, nil
}
