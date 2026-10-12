package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"bufio"
	"go/ast"
	"go/parser"
	"go/token"

	"archive/zip"
	"bytes"
	"io"

	"golang.org/x/mod/modfile"
)

func GetAllGolangFiles(root string) []string {
	var files []string

	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
			if rel, err := filepath.Rel(root, path); err == nil {
				files = append(files, rel)
			}
		}

		return nil
	})

	return files
}

func GetModuleName(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))

	if err != nil {
		return ""
	}

	lines := strings.SplitSeq(string(data), "\n")

	for line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}

	return ""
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

		if d.Name() == "go.mod" {
			data, err = adjustReplacePaths(data, path)

			if err != nil {
				return err
			}
		}

		return os.WriteFile(target, data, 0644)
	})
}

func adjustReplacePaths(modBytes []byte, modPath string) ([]byte, error) {
	f, err := modfile.Parse(modPath, modBytes, nil)

	if err != nil {
		return nil, err
	}

	for _, r := range f.Replace {
		if r.New.Path != "./sonor" && strings.HasPrefix(r.New.Path, ".") {
			adjusted := filepath.Join("..", r.New.Path)

			if err := f.AddReplace(r.Old.Path, r.Old.Version, adjusted, r.New.Version); err != nil {
				return nil, err
			}
		}
	}

	f.Cleanup()
	return f.Format()
}

func FindMiddlewares(root string) (matches map[string]string, err_out error) {
	routesRoot := filepath.Join(root, "routes")
	module := GetProjectPackageName(filepath.Join(root, "go.mod"))
	matches = map[string]string{}

	_ = filepath.WalkDir(routesRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || err_out != nil {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)

		import_aliases, err := sonorImports(file, module)

		err_out = err

		if err != nil || !hasMiddleware(file, import_aliases) {
			return nil
		}

		dir, err := filepath.Rel(routesRoot, filepath.Dir(path))

		if err != nil {
			return nil
		}

		route := "/"
		importPath := module + "/routes"

		if dir != "." {
			route = "/" + filepath.ToSlash(dir)
			importPath += "/" + filepath.ToSlash(dir)
		}

		matches[route] = importPath
		return nil
	})

	return matches, err_out
}

func GetProjectPackageName(goMod string) string {
	file, err := os.Open(goMod)

	if err != nil {
		return ""
	}

	defer file.Close()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		if module, ok := strings.CutPrefix(scanner.Text(), "module "); ok {
			return strings.TrimSpace(module)
		}
	}

	return ""
}

func sonorImports(file *ast.File, module string) (map[string]bool, error) {
	names := map[string]bool{}

	for _, imp := range file.Imports {
		path := strings.Trim(imp.Path.Value, `"`)

		if path != "sonor" {
			continue
		}

		if imp.Name == nil {
			names["sonor"] = true
		} else if imp.Name.Name == "." {
			return nil, errors.New("dot import for sonor is not allowed")
		} else if imp.Name.Name != "_" {
			names[imp.Name.Name] = true
		}
	}

	return names, nil
}

func hasMiddleware(file *ast.File, sonorNames map[string]bool) bool {
	found := false

	ast.Inspect(file, func(node ast.Node) bool {
		fn, ok := node.(*ast.FuncDecl)

		if !ok || !isMiddleware(fn) {
			return true
		}

		found = isSonorRequest(fn.Type.Params.List[0].Type, sonorNames)

		return !found
	})

	return found
}

func isMiddleware(fn *ast.FuncDecl) bool {
	return fn.Name.Name == "Middleware" && fn.Type.Results == nil && fn.Type.Params.NumFields() == 1
}

func isSonorRequest(expr ast.Expr, sonorNames map[string]bool) bool {
	star, ok := expr.(*ast.StarExpr)

	if !ok {
		return false
	}

	switch typeExpr := star.X.(type) {
		case *ast.SelectorExpr:
			pkg, ok := typeExpr.X.(*ast.Ident)

			return ok && typeExpr.Sel.Name == "Request" && sonorNames[pkg.Name]

		case *ast.Ident:
			return typeExpr.Name == "Request" && sonorNames["."]
	}

	return false
}

func UnzipBytes(zipData []byte, destDir string) error {
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return err
	}

	for _, f := range zr.File {
		path := filepath.Join(destDir, f.Name)

		if f.FileInfo().IsDir() {
			os.MkdirAll(path, os.ModePerm)
			continue
		}

		os.MkdirAll(filepath.Dir(path), os.ModePerm)

		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()

		if err := os.WriteFile(path, data, f.Mode()); err != nil {
			return err
		}
	}
	return nil
}

type Patch struct {
	Insert_Index int
	Data string
	OverWrite int
	OverWriteIndex int // overwrite till index N
}

func ApplyPatches(input string, patches []Patch) string {
	out := strings.Builder{}

	slices.SortFunc(patches, func(a Patch, b Patch) int {
		if a.Insert_Index > b.Insert_Index {
			return 1
		} else if a.Insert_Index < b.Insert_Index {
			return -1
		} else {
			return 0
		}
	})

	processed_all_before := 0

	for _, p := range patches {
		out.WriteString(input[processed_all_before:p.Insert_Index])
	}

	return out.String()
}