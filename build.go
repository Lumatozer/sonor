package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
)

func BuildProject(root string) error {
    CopyProjectToCache(root)

    module_name := GetModuleName(root)

    code_files := GetAllGolangFiles(root)

    middlewares := FindMiddlewares(root)

    all_routes := []RouteReferenceDetails{}
    all_imports := []string{}

    for _, file_path := range code_files {
        // err := DeferrModify(root + "/.sonor/" + file_path)

        // if err != nil {
        //     return err
        // }
        
        if strings.HasPrefix(root, "/routes/") {
            route, err := GenerateMutatedRouteFile(root, file_path)

            if err != nil {
                return err
            }
    
            if route == nil {
                continue
            }
    
            if !slices.Contains(all_imports, route.ImportPath) {
                all_imports = append(all_imports, route.ImportPath)
            }
    
            all_routes = append(all_routes, *route)
        }
    }

    sonor_header := strings.Builder{}

    sonor_header.WriteString(`
        package main

        import (
            "encoding/json"
            "io"
            "net/http"
            "fmt"

    `)

    sonor_header.WriteString(string("    \"" + module_name + "/sonor\"\n"))

    for _, import_path := range all_imports {
        sonor_header.WriteString(string("    " + strings.ReplaceAll(import_path, "/", "_") + " \"" + import_path + "\"\n"))
    }

    sonor_body := strings.Builder{}

    sonor_body.WriteString("\n\n")

    sonor_body.WriteString(`
        func make_route_wrapper(route_function func(any) any, route_parser_function func(io.ReadCloser)(any, error), middlewares []func(*sonor.Request)) func(http.ResponseWriter, *http.Request) {
            return func(w http.ResponseWriter, r *http.Request) {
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

                var payload any
                var err error

                if r.Method != http.MethodOptions {
                    payload, err = route_parser_function(bodyReader)
                }

                if err != nil {
                    w.WriteHeader(http.StatusInternalServerError)

                    json.NewEncoder(w).Encode(map[string]string{
                        "error": "failed to encode response data -> " + err.Error(),
                    })

                    return
                }

                mw_request := sonor.Request{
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
    `)

    sonor_body.WriteString(`
        func ServeSonorRoutes(host string, port int) error {
            mux := http.NewServeMux()

    `)

    mw_imports_done := []string{}

    for _, route := range all_routes {
        sonor_body.WriteString("    ")

        route_url := strings.TrimSuffix(strings.TrimPrefix(route.RelPath, "routes/"), ".go")

        new_imports, middlewares_array_code := ComputeRouteMiddlewaresString(route_url, middlewares, &mw_imports_done)

        sonor_header.WriteString(new_imports)

        route_function := strings.ReplaceAll(route.ImportPath, "/", "_") + "." + route.Name

        sonor_body.WriteString(string("mux.HandleFunc(\"/" + route_url + "\", make_route_wrapper(" + route_function + ", " + route_function + "_body_parser" + ", []func(*sonor.Request){" + middlewares_array_code + "}))"))
        sonor_body.WriteString("\n")
    }

    sonor_body.WriteString("\n    return http.ListenAndServe(fmt.Sprintf(\"%s:%d\", host, port), mux)\n}")

    sonor_header.WriteString(")\n\n")

    os.WriteFile(root+"/.sonor/sonor.go", []byte(sonor_header.String()+sonor_body.String()), 0644)

    WriteDBIndexes(root + "/.sonor")

    cmd := exec.Command("go", "fmt", "./...")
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
