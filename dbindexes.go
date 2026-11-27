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

type dbtable struct {
	Struct_Name    string
	Indexes        []dbindex
}

type dbindex struct {
	Struct_Name    string
	Field_Name     string
	IsUnique       bool
	JsonKey        string
	Tag            string
}

func WriteDBIndexes(root_cache string) {
	tables := []dbtable{}

	_ = filepath.WalkDir(root_cache, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.Contains(path, "/sonor") {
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

				if !strings.Contains(structName, "DB_") {
					continue
				}

				this_table := dbtable{Struct_Name: structName}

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

					this_table.Indexes = append(this_table.Indexes, dbindex{
						Struct_Name: structName,
						Field_Name: field_name,
						IsUnique: is_unique,
						JsonKey: json_key,
						Tag: tagValue,
					})
				}

				tables = append(tables, this_table)
			}
		}

		return nil
	})

	out_file_data := strings.Builder{}
	out_file_data.WriteString(`
	package sonor_db_tables

	type Sonor_DB_Table struct {
		Struct_Name    string
		Indexes        []Sonor_DB_Index
	}

	type Sonor_DB_Index struct {
		Struct_Name    string
		Field_Name     string
		IsUnique       bool
		JsonKey        string
		Tag            string
	}

	func GetTables() []Sonor_DB_Table {
		return []Sonor_DB_Table{`)

	for _, table := range tables {
		out_file_data.WriteString(string("{ Struct_Name: \"" + table.Struct_Name + "\", Indexes: []Sonor_DB_Index{"))
		for _, index := range table.Indexes {
			out_file_data.WriteString(string("{ Field_Name: \"" + index.Field_Name + "\", Struct_Name: \"" + table.Struct_Name  + "\", JsonKey: \"" + index.JsonKey + "\", Tag: \"" + strings.ReplaceAll(index.Tag, "\"", "\\\"") + "\", IsUnique: " + strconv.FormatBool(index.IsUnique) + "}, "))
		}
		out_file_data.WriteString("}},")
	}

	out_file_data.WriteString("}\n}")

	out_file_data.WriteString(`
	func GetIndexes() []Sonor_DB_Index {
		all_indexes := []Sonor_DB_Index{}

		for _, table := range GetTables() {
			all_indexes = append(all_indexes, table.Indexes...)
		}

		return all_indexes
	}
	`)

	os.WriteFile(root_cache+"/sonor/sonor_tables/tables.go", []byte(out_file_data.String()), 0644)
}