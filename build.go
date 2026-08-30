package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func BuildProject(root string) error {
	CopyProjectToCache(root)

	route_files := GetRouteFiles(root)

	all_routes := []RouteReferenceDetails{}
	all_imports := []string{}

	for _, file_path := range route_files {
		out_routes, err := GenerateMutatedRouteFile(root, file_path)

		if err != nil {
			return err
		}

		for _, route := range out_routes {
			if !slices.Contains(all_imports, route.ImportPath) {
				all_imports = append(all_imports, route.ImportPath)
			}
		}

		all_routes = append(all_routes, out_routes...)
	}

	sonor_completed_template := strings.Builder{}

	sonor_completed_template.WriteString(`
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"fmt"

`)

	for _, import_path := range all_imports {
		sonor_completed_template.WriteString("    " + strings.ReplaceAll(import_path, "/", "_") + " \"" + import_path + "\"\n")
	}

	sonor_completed_template.WriteString(")\n\n")

	sonor_completed_template.WriteString(`


func make_route_wrapper(route_function func(io.ReadCloser) any) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "request must be a post request",
			})
			return
		}

		bodyReader := r.Body
		defer bodyReader.Close()

		output := route_function(bodyReader)

		w.WriteHeader(http.StatusOK)

		err := json.NewEncoder(w).Encode(output)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)

			json.NewEncoder(w).Encode(map[string]string{
				"error": "failed to encode response data -> " + err.Error(),
			})

			return
		}
	}
}

`)
	sonor_completed_template.WriteString(`
func ServeSonorRoutes(host string, port int) error {
	mux := http.NewServeMux()

`)

	for _, route := range all_routes {
		sonor_completed_template.WriteString("    ")

		route_url := strings.TrimSuffix(strings.TrimPrefix(route.RelPath, "routes/"), ".go")

		sonor_completed_template.WriteString("mux.HandleFunc(\"/" + route_url + "\", make_route_wrapper(" + strings.ReplaceAll(route.ImportPath, "/", "_") + "." + route.Name + "))")
		sonor_completed_template.WriteString("\n")
	}

	sonor_completed_template.WriteString("\n	return http.ListenAndServe(fmt.Sprintf(\"%s:%d\", host, port), mux)\n}")

	os.WriteFile(root + "/.sonor/sonor.go", []byte(sonor_completed_template.String()), 0644)

	cmd := exec.Command("go", "fmt", "./...")
	cmd.Dir = root + "/.sonor"
	cmd.Run()

	return nil
}

func CopyProjectToCache(root string) {
	src := root
	dst := root + "/.sonor"

	filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && (d.Name() == ".git" || d.Name() == ".sonor") {
			return filepath.SkipDir
		}

		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)

		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		
		data, err := os.ReadFile(path)

		if err != nil {
			return err
		}

		return os.WriteFile(target, data, 0644)
	})
}

type RouteReferenceDetails struct {
	Name string
	ImportPath string
	RelPath string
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
		funcDecl *ast.FuncDecl
		arguments map[string]string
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
			funcDecl: f,
			arguments: arguments,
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

	highest := 0

	for key := range fn.argument_positions {
		if key > highest {
			highest = key
		}
	}

	if highest == 0 {
		highest = -1
	}

	arguments_array := make([]string, highest + 1)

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

	data = append(data, []byte("\n\n" + out.String())...)

	relDir, err := filepath.Rel(root, filepath.Dir(filePath))

	if err != nil {
		return nil, err
	}

	moduleName := GetModuleName(root)

	new_route_functions = append(new_route_functions, RouteReferenceDetails{Name: "Sonor_internal__" + function_name, ImportPath: moduleName + "/" + relDir, RelPath: rel_path})

	os.WriteFile(cacheFilePath, []byte(data), 0644)

	return new_route_functions, nil 
}

func CreateBaseStruct(argmap map[string]string) string {
	out := strings.Builder{}

	out.WriteString("struct{")

	for key, val := range argmap {
		out.WriteString("\n        Arg_")
		out.WriteString(key)
		out.WriteString(" ")
		out.WriteString(val)
		out.WriteString(" `json:\"")
		out.WriteString(key)
		out.WriteString("\"`")
	}

	if len(argmap) == 0 {
		out.WriteString("    }")
	} else {
		out.WriteString("\n    }")
	}

	return out.String()
}