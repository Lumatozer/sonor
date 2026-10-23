package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"uuid"
)

func ErrorWrap(root string, rel_path string) error {
	return nil
	original_path := root + "/" + rel_path
	build_path := root + "/.sonor/" + rel_path

	fset := token.NewFileSet()

	file_ast, err := parser.ParseFile(fset, original_path, nil, 0)

	if err != nil {
		return err
	}

	import_aliases, err := sonorImports(file_ast, GetProjectPackageName(root + "/go.mod"))

	if err != nil {
		return err
	}

	_, _ = build_path, import_aliases

	patches := []Patch{}

	ast.Inspect(file_ast, func(node ast.Node) bool {
		switch n := node.(type) {
			case *ast.FuncLit:
				patches = append(patches, EW_Patch_FN_Naked_Returns(n.Type.Results)...)
			case *ast.FuncDecl:
				patches = append(patches, EW_Patch_FN_Naked_Returns(n.Type.Results)...)
		}

		return true
	})

	ast.Inspect(file_ast, func(node ast.Node) bool {
		switch n := node.(type) {
			case *ast.BlockStmt:
				patches = append(patches, EW_Statements(n.List, import_aliases)...)
			case *ast.CaseClause:
				patches = append(patches, EW_Statements(n.Body, import_aliases)...)
			case *ast.CommClause:
				patches = append(patches, EW_Statements(n.Body, import_aliases)...)
		}

		return true
	})

	panic("AHHH")

	return nil
}

func EW_Statements(statements []ast.Stmt, import_aliases map[string]bool) []Patch {
	out := []Patch{}
	

	for _, s := range statements {
		statement, is_assign := s.(*ast.AssignStmt)

		if !is_assign {
			continue
		}

		error_names := []string{}

		for _, lh_item := range statement.Lhs {
			expr, is_select_expr := lh_item.(*ast.SelectorExpr)

			if !is_select_expr {
				continue
			}

			ident_sonor, is_ident := expr.X.(*ast.Ident)

			if !is_ident && !import_aliases[ident_sonor.Name] {
				continue
			}

			if expr.Sel.Name == "Error" {
				random_name := "__serr_" + uuid.NewV4().String()[:8]

				error_names = append(error_names, random_name)

				out = append(out, Patch{
					Insert_Index: int(expr.Pos()),
					OverWriteIndex: int(expr.End()),
					Data: random_name,
				})
			}
		}


		out = append(out, Patch{
			Insert_Index: int(statement.Pos()),
			Data: ";var " + strings.Join(error_names, ",") + " error;",
		})
	}

	return out
}

func EW_Patch_FN_Naked_Returns(field_list *ast.FieldList) (out []Patch) {
	if len(field_list.List) != 0 && len(field_list.List[0].Names) != 0 {
		return
	}

	for _, field := range field_list.List {
		out = append(out, Patch{
			Insert_Index: int(field.Pos()),
			Data: "_ ",
		})
	}

	return
}