package columbo

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

type nonFunctionDeclaration struct {
	file    *file
	spec    ast.Spec
	doc     *ast.CommentGroup
	kind    token.Token
	ordinal int
}

func (f *file) nonFunctionDeclarations() []nonFunctionDeclaration {
	out := []nonFunctionDeclaration{}
	ordinals := map[token.Token]int{}
	for _, node := range f.ast.Decls {
		decl, ok := node.(*ast.GenDecl)
		if !ok || decl.Tok == token.IMPORT {
			continue
		}
		for _, spec := range decl.Specs {
			ordinals[decl.Tok]++
			d := nonFunctionDeclaration{file: f, spec: spec, kind: decl.Tok, ordinal: ordinals[decl.Tok]}
			d.doc = d.declarationDoc(decl)
			if len(d.literalNodes()) > 0 {
				out = append(out, d)
			}
		}
	}
	return out
}

func (d nonFunctionDeclaration) declarationDoc(decl *ast.GenDecl) *ast.CommentGroup {
	if !decl.Lparen.IsValid() {
		return decl.Doc
	}
	switch spec := d.spec.(type) {
	case *ast.ValueSpec:
		return spec.Doc
	case *ast.TypeSpec:
		return spec.Doc
	}
	return nil
}

func (d nonFunctionDeclaration) names() []*ast.Ident {
	switch spec := d.spec.(type) {
	case *ast.ValueSpec:
		return spec.Names
	case *ast.TypeSpec:
		return []*ast.Ident{spec.Name}
	}
	return nil
}

func (d nonFunctionDeclaration) ref() DeclarationRef {
	names := []string{}
	for _, name := range d.names() {
		symbol := name.Name
		if symbol == "_" {
			symbol += "#" + d.kind.String() + strconv.Itoa(d.ordinal)
		}
		names = append(names, symbol)
	}
	return DeclarationRef{File: d.file.rel, Symbol: d.file.packagePath() + "." + strings.Join(names, ",")}
}

func (d nonFunctionDeclaration) declReceipt() Source {
	ref := d.ref()
	return d.file.receipt("declaration", d.spec.Pos(), d.spec.End(), Detail{Subject: ref.Symbol}).forDeclaration(ref)
}

func (selection evidenceSelection) nonFunctionDeclarations(files []*file, existing []DeclarationEvidence) []DeclarationEvidence {
	seen := map[DeclarationRef]bool{}
	for _, evidence := range existing {
		seen[evidence.Ref] = true
	}
	out := []DeclarationEvidence{}
	for _, f := range files {
		for _, d := range f.nonFunctionDeclarations() {
			if selection[d.ref()] && !seen[d.ref()] {
				out = append(out, DeclarationEvidence{Ref: d.ref(), Source: d.declReceipt(), Dependencies: []DependencyEvidence{}})
				seen[d.ref()] = true
			}
		}
	}
	return out
}

func (d nonFunctionDeclaration) literalNodes() []ast.Node {
	spec, value := d.spec.(*ast.ValueSpec)
	if !value {
		return []ast.Node{d.spec}
	}
	nodes := []ast.Node{}
	if spec.Type != nil {
		nodes = append(nodes, spec.Type)
	}
	for _, value := range spec.Values {
		if _, directFunction := ast.Unparen(value).(*ast.FuncLit); !directFunction {
			nodes = append(nodes, value)
		}
	}
	return nodes
}

func (d nonFunctionDeclaration) singleFunctionLiteral() *ast.FuncLit {
	spec, value := d.spec.(*ast.ValueSpec)
	if !value || len(spec.Names) != 1 || len(spec.Values) != 1 {
		return nil
	}
	literal, _ := ast.Unparen(spec.Values[0]).(*ast.FuncLit)
	return literal
}
