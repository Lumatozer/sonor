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

                    indexes_declarations.WriteString("{ Struct_Name: \"")
                    indexes_declarations.WriteString(structName)
                    indexes_declarations.WriteString("\", Field_Name: \"")
                    indexes_declarations.WriteString(field_name)
                    indexes_declarations.WriteString("\", IsUnique: ")

                    if is_unique {
                        indexes_declarations.WriteString("true, JsonKey: \"")
                    } else {
                        indexes_declarations.WriteString("false, JsonKey: \"")
                    }

                    indexes_declarations.WriteString(json_key)
                    indexes_declarations.WriteString("\", Tag: \"")
                    indexes_declarations.WriteString(strings.ReplaceAll(tagValue, "\"", "\\\""))
                    indexes_declarations.WriteString("\" }, ")
                }
            }
        }

        return nil
    })

    out_file_data := strings.Builder{}
    out_file_data.WriteString(`
    package sonor

    type Index struct {
        Struct_Name    string
        Field_Name     string
        IsUnique       bool
        JsonKey        string
        Tag            string
    }

    func GetIndexes() []Index {
        return []Index{`)

    out_file_data.WriteString(indexes_declarations.String())

    out_file_data.WriteString("}\n}")

    os.WriteFile(root_cache+"/sonor/indexes.go", []byte(out_file_data.String()), 0644)
}
