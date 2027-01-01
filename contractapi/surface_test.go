package contractapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

func TestSDKExportsOnlyBusinessAPI(t *testing.T) {
	allowed := map[string]bool{"BalanceOf": true, "Collect": true, "Transfer": true, "BlockHeight": true, "BlockTime": true, "Sender": true, "ContractAddress": true, "Log": true, "OpenObject": true, "CreateObject": true, "Call": true, "Object": true, "Encode": true, "Decode": true, "GetAs": true, "SetAs": true, "CallAs": true}
	methods := map[string]bool{"Balance": true, "Deposit": true, "Withdraw": true, "ExpireHeight": true, "Renew": true, "Get": true, "Set": true, "Delete": true, "ID": true, "Exists": true, "Owner": true, "Transfer": true, "Destroy": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() && !allowed[d.Name.Name] {
					t.Errorf("runtime function exposed to contracts: %s", d.Name.Name)
				}
				if d.Recv != nil && d.Name.IsExported() && !methods[d.Name.Name] {
					t.Errorf("runtime method exposed: %s", d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Name.IsExported() && !allowed[spec.Name.Name] {
							t.Errorf("runtime type exposed: %s", spec.Name.Name)
						}
						if object, ok := spec.Type.(*ast.StructType); ok {
							for _, field := range object.Fields.List {
								for _, name := range field.Names {
									if name.IsExported() {
										t.Errorf("runtime field exposed: %s", name.Name)
									}
								}
							}
						}
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							if name.IsExported() {
								t.Errorf("runtime state/constant exposed: %s", name.Name)
							}
						}
					}
				}
			}
		}
	}
}
