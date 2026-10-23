package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
)

func BuildProject(root string) error {
	CopyProjectToCache(root)

	code_files := GetAllGolangFiles(root)

	middlewares, err := FindMiddlewares(root)

	if err != nil {
		return err
	}

	all_mutex := sync.Mutex{}
	all_routes := []RouteReferenceDetails{}
	all_imports := []string{}
	done_count := 0

	cfg := &packages.Config{
		Mode: packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:  root, 
	}

	pkgs, err := packages.Load(cfg, "./...")

	if err != nil {
		return err
	}

	for _, fp := range code_files {
		go func(file_path string) {
			err := ErrorWrap(root, file_path, pkgs)

			if err != nil {
				panic(err)
			}

			locked := false

			if strings.HasPrefix(file_path, "routes/") {
				route, err := GenerateMutatedRouteFile(root, file_path)

				if err != nil {
					panic(err)
				}

				all_mutex.Lock()
				locked = true
		
				if route == nil {
					done_count+=1
					all_mutex.Unlock()
					return 
				}
		
				if !slices.Contains(all_imports, route.ImportPath) {
					all_imports = append(all_imports, route.ImportPath)
				}
		
				all_routes = append(all_routes, *route)
			}

			if !locked {
				all_mutex.Lock()
			}

			done_count+=1
			all_mutex.Unlock()
		}(fp)
	}

	for {
		if done_count == len(code_files) {
			break
		}
	}

	sonor_header := strings.Builder{}

	sonor_header.WriteString(`
		package sonor

		import (
			"encoding/json"
			"io"
			"net/http"
			"fmt"

	`)

	sonor_header.WriteString(string("    \"sonor/sonor_structs\"\n"))

	for _, import_path := range all_imports {
		sonor_header.WriteString(string("    " + strings.ReplaceAll(strings.ReplaceAll(import_path, "_", "__"), "/", "_") + " \"" + import_path + "\"\n"))
	}

	sonor_body := strings.Builder{}
	
	sonor_body.WriteString(`
		func make_route_wrapper(route_function func(any) any, route_parser_function func(io.ReadCloser)(any, error), middlewares []func(*sonor_structs.Request)) func(http.ResponseWriter, *http.Request) {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "*")
				w.Header().Set("Access-Control-Max-Age", "86400")
				w.Header().Set("Content-Type", "application/json")

				if r.Method != http.MethodPost && r.Method != http.MethodOptions {
					w.WriteHeader(http.StatusMethodNotAllowed)
					json.NewEncoder(w).Encode(map[string]string{
						"error": "request must be a post request",
					})
					return
				}

				bodyReader := r.Body
				defer bodyReader.Close()

				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusOK)
					json.NewEncoder(w).Encode(true)
					return 
				}

				payload, err := route_parser_function(bodyReader)

				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)

					json.NewEncoder(w).Encode(map[string]string{
						"error": "failed to encode response data -> " + err.Error(),
					})

					return
				}

				mw_request := sonor_structs.Request{
					URL: r.URL.Path,
					Payload: payload,
					HTTP_Writer: w,
					HTTP_Request: r,
					Forward: true,
				}

				for _, mw_func := range middlewares {
					mw_func(&mw_request)

					if mw_request.Forward == false {
						return
					}
				}

				output := route_function(payload)

				w.WriteHeader(http.StatusOK)

				err = json.NewEncoder(w).Encode(output)

				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)

					json.NewEncoder(w).Encode(map[string]string{
						"error": "failed to encode response data -> " + err.Error(),
					})

					return
				}
			}
		}

		func ServeSonorRoutes(host string, port int) error {
			mux := http.NewServeMux()

	`)

	mw_imports_done := []string{}

	for _, route := range all_routes {

		route_url := strings.TrimSuffix(strings.TrimPrefix(route.RelPath, "routes/"), ".go")

		new_imports, middlewares_array_code := ComputeRouteMiddlewaresString(route_url, middlewares, &mw_imports_done)

		sonor_header.WriteString(new_imports)

		route_function := strings.ReplaceAll(strings.ReplaceAll(route.ImportPath, "_", "__"), "/", "_")+ "." + route.Name

		sonor_body.WriteString(string("mux.HandleFunc(\"/" + route_url + "\", make_route_wrapper(" + route_function + ", " + route_function + "_body_parser" + ", []func(*sonor_structs.Request){" + middlewares_array_code + "}))\n"))
	}

	sonor_header.WriteString(")\n\n")
	sonor_body.WriteString("\nreturn http.ListenAndServe(fmt.Sprintf(\"%s:%d\", host, port), mux)\n}")

	os.WriteFile(root+"/.sonor/sonor/sonor.go", []byte(sonor_header.String() + sonor_body.String()), 0644)

	WriteDBIndexes(root + "/.sonor")

	cmd := exec.Command("gofmt", "-w", "-s", ".")
	cmd.Dir = root + "/.sonor"
	cmd.Run()

	return nil
}

func ComputeRouteMiddlewaresString(url string, middlewares map[string]string, mw_imports_done *[]string) (imports string, middlewares_array string) {
	out_imports := strings.Builder{}
	out_middlewares_array := strings.Builder{}

	out_imports.WriteString("\n\n")

	all_parts := strings.Split(url, "/")

	parts := append([]string{""}, all_parts[:len(all_parts)-1]...)

	route := ""

	for i, part := range parts {
		if i == 0 {
			route = "/"
		} else if i == 1 {
			route = "/" + part
		} else {
			route += "/" + part
		}

		import_path, ok := middlewares[route]

		if ok {
			imported_package_name := "mw_import_" + strings.ReplaceAll(route, "/", "_") + strings.ReplaceAll(import_path, "/", "_")

			if !slices.Contains(*mw_imports_done, imported_package_name) {
				*mw_imports_done = append(*mw_imports_done, imported_package_name)
				out_imports.WriteString(string(imported_package_name + " \"" + import_path + "\"\n"))
			}

			out_middlewares_array.WriteString(string(imported_package_name + ".Middleware, "))
		}
	}

	return out_imports.String(), out_middlewares_array.String()
}