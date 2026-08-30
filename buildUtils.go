package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func GetRouteFiles(root string) []string {
	var files []string
	routesDir := filepath.Join(root, "routes")

	filepath.WalkDir(routesDir, func(path string, d fs.DirEntry, err error) error {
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