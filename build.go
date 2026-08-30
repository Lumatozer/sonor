package main

import (
	"os"
	"os/exec"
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