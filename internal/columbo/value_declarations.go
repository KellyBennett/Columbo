package columbo

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

type valueDeclaration struct {
	file    *file
	spec    *ast.ValueSpec
	doc     *ast.CommentGroup
	ordinal int
}

func (f *file) valueDeclarations() []valueDeclaration {
	out := []valueDeclaration{}
	ordinal := 0
	for _, node := range f.ast.Decls {
		decl, ok := node.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR {
			continue
		}
		for _, spec := range decl.Specs {
			value := spec.(*ast.ValueSpec)
			ordinal++
			d := valueDeclaration{file: f, spec: value, doc: value.Doc, ordinal: ordinal}
			if !decl.Lparen.IsValid() {
				d.doc = decl.Doc
			}
			if len(d.literalNodes()) > 0 {
				out = append(out, d)
			}
		}
	}
	return out
}

func (d valueDeclaration) ref() DeclarationRef {
	names := []string{}
	for _, name := range d.spec.Names {
		symbol := name.Name
		if symbol == "_" {
			symbol += "#var" + strconv.Itoa(d.ordinal)
		}
		names = append(names, symbol)
	}
	symbol := strings.Join(names, ",")
	return DeclarationRef{File: d.file.rel, Symbol: d.file.packagePath() + "." + symbol}
}

func (d valueDeclaration) declReceipt() Source {
	ref := d.ref()
	return d.file.receipt("declaration", d.spec.Pos(), d.spec.End(), Detail{Subject: ref.Symbol}).forDeclaration(ref)
}

func (selection evidenceSelection) valueDeclarations(files []*file) []DeclarationEvidence {
	out := []DeclarationEvidence{}
	for _, f := range files {
		for _, d := range f.valueDeclarations() {
			if selection[d.ref()] {
				out = append(out, DeclarationEvidence{Ref: d.ref(), Source: d.declReceipt(), Dependencies: []DependencyEvidence{}})
			}
		}
	}
	return out
}

func (d valueDeclaration) literalNodes() []ast.Node {
	nodes := []ast.Node{}
	for _, value := range d.spec.Values {
		if _, directFunction := ast.Unparen(value).(*ast.FuncLit); !directFunction {
			nodes = append(nodes, value)
		}
	}
	return nodes
}
