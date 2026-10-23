package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

func WriteDBIndexes(root_cache string) {
	indexes_declarations := strings.Builder{}

	_ = filepath.WalkDir(root_cache, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)

		if err != nil {
			return nil
		}

		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)

			if !ok || genDecl.Tok != token.TYPE {
				continue
			}

			for _, spec := range genDecl.Specs {
				typeSpec := spec.(*ast.TypeSpec)

				structType, is_struct := typeSpec.Type.(*ast.StructType)

				if !is_struct {
					continue
				}

				structName := typeSpec.Name.Name

				for _, field := range structType.Fields.List {
					if len(field.Names) == 0 || len(field.Names) > 1 || field.Tag == nil {
						continue
					}

					tagValue, err := strconv.Unquote(field.Tag.Value)

					if err != nil {
						continue
					}

					db_tag_value := reflect.StructTag(tagValue).Get("db")
					json_key := strings.Split(reflect.StructTag(tagValue).Get("json"), ",omitempty")[0]

					is_index := db_tag_value == "index" || db_tag_value == "unique"

					if !is_index {
						continue
					}

					is_unique := db_tag_value == "unique"

					field_name := field.Names[0].Name

					out := "{ Struct_Name: \"" + structName + "\", Field_Name: \"" + field_name + "\", IsUnique: "

					if is_unique {
						out += "true, JsonKey: \"" + json_key
					} else {
						out += "false, JsonKey: \"" + json_key
					}

					out += "\", Tag: \"" + strings.ReplaceAll(tagValue, "\"", "\\\"") + "\" }, "

					indexes_declarations.WriteString(out)
				}
			}
		}

		return nil
	})

	out_file_data := strings.Builder{}
	out_file_data.WriteString(`
	package sonor_indexes

	type Sonor_Index struct {
		Struct_Name    string
		Field_Name     string
		IsUnique       bool
		JsonKey        string
		Tag            string
	}

	func GetIndexes() []Sonor_Index {
		return []Sonor_Index{`)

	out_file_data.WriteString(indexes_declarations.String())

	out_file_data.WriteString("}\n}")

	os.WriteFile(root_cache+"/sonor/sonor_indexes/indexes.go", []byte(out_file_data.String()), 0644)
}