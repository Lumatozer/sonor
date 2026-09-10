package main

import (
    "io/fs"
    "os"
    "path/filepath"
    "strings"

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
        if strings.HasPrefix(r.New.Path, ".") {
            adjusted := filepath.Join("..", r.New.Path)

            if err := f.AddReplace(r.Old.Path, r.Old.Version, adjusted, r.New.Version); err != nil {
                return nil, err
            }
        }
    }

    f.Cleanup()
    return f.Format()
}
