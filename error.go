package main

import (
	"errors"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

var current_file_set *token.FileSet

func ErrorWrap(root string, rel_path string) (out_err error) {
	original_path := root + "/" + rel_path
	build_path := root + "/.sonor/" + rel_path

	cfg := &packages.Config{
		Mode: packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:  filepath.Dir(original_path), 
	}

	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		return err
	}

	var file_ast *ast.File
	var info *types.Info
	var pkg_fset *token.FileSet

	for _, pkg := range pkgs {
		pkg_fset = pkg.Fset
		for _, syntax := range pkg.Syntax {
			filename := pkg.Fset.Position(syntax.Pos()).Filename
			if filepath.Clean(filename) == filepath.Clean(original_path) {
				file_ast = syntax
				info = pkg.TypesInfo
				break
			}
		}
		if file_ast != nil {
			break
		}
	}

	if file_ast == nil {
		return errors.New("file not found in parsed package")
	}

	current_file_set = pkg_fset

	patches := []Patch{}

	ast.Inspect(file_ast, func(node ast.Node) bool {
		switch n := node.(type) {
			case *ast.FuncLit:
				out, err := EW_Patch_FN_Naked_Returns(n.Type.Results, info)

				if err != nil {
					out_err = err
					return false
				}

				patches = append(patches, out...)
			case *ast.FuncDecl:
				out, err := EW_Patch_FN_Naked_Returns(n.Type.Results, info)

				if err != nil {
					out_err = err
					return false
				}

				patches = append(patches, out...)
		}

		return true
	})

	ast.Inspect(file_ast, func(node ast.Node) bool {
		switch n := node.(type) {
			case *ast.BlockStmt:
				patches = append(patches, EW_Statements(n.List, info)...)
			case *ast.CaseClause:
				patches = append(patches, EW_Statements(n.Body, info)...)
			case *ast.CommClause:
				patches = append(patches, EW_Statements(n.Body, info)...)
		}

		return true
	})

	databytes, _ := os.ReadFile(original_path)

	os.WriteFile(build_path, []byte(ApplyPatches(string(databytes), patches)), 0644)

	return nil
}

func EW_Statements(statements []ast.Stmt, info *types.Info) []Patch {
	out := []Patch{}

	for _, s := range statements {
		statement, is_assign := s.(*ast.AssignStmt)

		if !is_assign {
			continue
		}

		error_names := []string{}

		intermediate_patches := []Patch{}

		for i, lh_item := range statement.Lhs {
			ident, ok := lh_item.(*ast.Ident)

			if !ok {
				continue
			}

			if ident.String() == "_" && EW_RHS_Is_Error(info, statement, i) {
				var_name := "sonerr_" + RandomHex(16)

				error_names = append(error_names, var_name)

				intermediate_patches = append(intermediate_patches, Patch{
					Insert_Index: EW_Offset(ident.Pos()),
					Overwrite: 1,
					Data: var_name,
				})
			}
		}

		if len(error_names) == 0 {
			continue
		}

		out = append(out, Patch{
			Insert_Index: EW_Offset(statement.Pos()),
			Data: ";var " + strings.Join(error_names, ",") + " error;",
		})

		out = append(out, intermediate_patches...)

		for _, name := range error_names {
				out = append(out, Patch{
				Insert_Index: EW_Offset(statement.End()),
				Data: ";if " + name + " != nil {sonerr_out_return = " + name + ";return};",
			})
		}
	}

	return out
}

func EW_Patch_FN_Naked_Returns(field_list *ast.FieldList, info *types.Info) (out []Patch, err error) {
	if field_list == nil || (len(field_list.List) != 0 && len(field_list.List[0].Names) != 0) {
		return
	}

	found_error := false
	needs_parens := field_list.Opening == token.NoPos

	for i, field := range field_list.List {
		is_error := EW_Field_Is_Error(info, field) || (EW_Field_Is_Any(info, field) && i == len(field_list.List) - 1)

		if is_error {
			if found_error {
				return nil, errors.New("function cannot have 2 error returns")
			}

			found_error = true
		}

		name := "_ "

		if is_error {
			name = "sonerr_out_return "
		}

		if needs_parens {
			out = append(out,
				Patch{ Insert_Index: EW_Offset(field.Pos()), Data: "(" + name,},
				Patch{ Insert_Index: EW_Offset(field.End()), Data: ")" },
			)
		} else {
			out = append(out, Patch{ Insert_Index: EW_Offset(field.Pos()), Data: name })
		}
	}

	return
}

var ew_error_type = types.Universe.Lookup("error").Type()

func EW_RHS_Is_Error(info *types.Info, stmt *ast.AssignStmt, i int) bool {
    if len(stmt.Rhs) != 1 {
        return i < len(stmt.Rhs) && types.Identical(info.Types[stmt.Rhs[i]].Type, ew_error_type)
    }

    t := info.Types[stmt.Rhs[0]].Type

    if tup, ok := t.(*types.Tuple); ok {
        return i < tup.Len() && types.Identical(tup.At(i).Type(), ew_error_type)
    }

    return i == 0 && types.Identical(t, ew_error_type)
}

func EW_Field_Is_Error(info *types.Info, field *ast.Field) bool {
    if field.Type == nil {
        return false
    }

    t := info.Types[field.Type].Type

    return t != nil && types.Identical(t, ew_error_type)
}

func EW_Field_Is_Any(info *types.Info, field *ast.Field) bool {
	if field.Type == nil {
		return false
	}

	t := info.TypeOf(field.Type)

	if t == nil {
		return false
	}

	iface, ok := t.Underlying().(*types.Interface)

	return ok && iface.NumMethods() == 0
}

func EW_Offset(pos token.Pos) int {
	return current_file_set.Position(pos).Offset
}