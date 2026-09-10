package main

import (
    "bufio"
    "go/ast"
    "go/parser"
    "go/token"
    "os"
    "path/filepath"
    "strings"
)

// AI Written

func FindMiddlewares(root string) map[string]string {
    routesRoot := filepath.Join(root, "routes")
    module := readModule(filepath.Join(root, "go.mod"))
    matches := map[string]string{}

    _ = filepath.WalkDir(routesRoot, func(path string, entry os.DirEntry, err error) error {
        if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
            return nil
        }

        file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)

        if err != nil || !hasMiddleware(file, sonorImports(file, module)) {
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

    return matches
}

func readModule(goMod string) string {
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

func sonorImports(file *ast.File, module string) map[string]bool {
    names := map[string]bool{}

    for _, imp := range file.Imports {
        path := strings.Trim(imp.Path.Value, `"`)

        if path != "sonor" && (module == "" || path != module+"/sonor") {
            continue
        }

        switch {
        case imp.Name == nil:
            names["sonor"] = true
        case imp.Name.Name == ".":
            names["."] = true
        case imp.Name.Name != "_":
            names[imp.Name.Name] = true
        }
    }

    return names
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
