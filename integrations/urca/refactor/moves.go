package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
)

func declarations(path string) map[string]string {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, path, nil, 0)
	if err != nil {
		panic(err)
	}
	result := make(map[string]string)
	for _, decl := range file.Decls {
		name := ""
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name = d.Name.Name
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			if len(d.Specs) != 1 {
				panic("grouped declaration")
			}
			name = d.Specs[0].(*ast.TypeSpec).Name.Name
		}
		var printed bytes.Buffer
		if err := printer.Fprint(&printed, set, decl); err != nil {
			panic(err)
		}
		result[name] = printed.String()
	}
	return result
}

func main() {
	root := os.Args[1]
	dir := "urca/internal/fileanalysis"
	previous := declarations(filepath.Join(root, "integrations/urca/evidence/refactor/predecessor-sources", dir, "service.go"))
	current := make(map[string]string)
	for _, name := range []string{"service.go", "intent.go", "submission.go", "execution.go", "query.go"} {
		for key, value := range declarations(filepath.Join(root, dir, name)) {
			if _, exists := current[key]; exists {
				panic("duplicate declaration: " + key)
			}
			current[key] = value
		}
	}
	if len(previous) != len(current) {
		panic("declaration count changed")
	}
	for name, value := range previous {
		if current[name] != value {
			panic("changed moved declaration: " + name)
		}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"passed": true, "unchanged_production_declarations": len(previous), "scope": "AST declarations excluding imports and comments"})
	fmt.Fprintln(os.Stderr, "moved production declarations match the preserved source")
}
