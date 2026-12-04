package columbo

import (
	"go/types"
	"slices"

	"github.com/bmatcuk/doublestar/v4"
	"golang.org/x/tools/go/packages"
)

type ioTypeFamily struct {
	packages string
	names    []string
}

var builtInIOTypes = []ioTypeFamily{
	{"database/sql", []string{"DB", "Conn", "Tx", "Stmt", "Rows", "Row"}},
	{"net/http", []string{"Client", "Server", "Transport"}},
	{"os", []string{"File"}},
	{"github.com/jackc/pgx/**", []string{"Conn", "Pool", "PgConn", "Tx", "Rows", "Row"}},
}

func builtInIOType(t types.Type) bool {
	named := namedTarget(t)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	path, name := named.Obj().Pkg().Path(), named.Obj().Name()
	return slices.ContainsFunc(builtInIOTypes, func(f ioTypeFamily) bool {
		matched, _ := doublestar.Match(f.packages, path)
		return matched && slices.Contains(f.names, name)
	})
}

func namedTarget(t types.Type) *types.Named {
	named, _ := types.Unalias(stripPointer(types.Unalias(t))).(*types.Named)
	return named
}

type adapterPackages struct {
	configured []string
	inferred   map[string]bool
}

func findAdapters(pkgs []*packages.Package, configured []string) adapterPackages {
	adapters := adapterPackages{configured: configured, inferred: map[string]bool{}}
	if configured != nil {
		return adapters
	}
	packages.Visit(pkgs, func(p *packages.Package) bool {
		if p.Module != nil && p.Module.Main && p.Types != nil && declaresIOHolder(p.Types) {
			adapters.inferred[p.PkgPath] = true
		}
		return true
	}, nil)
	return adapters
}

func declaresIOHolder(pkg *types.Package) bool {
	scope := pkg.Scope()
	return slices.ContainsFunc(scope.Names(), func(name string) bool {
		object, ok := scope.Lookup(name).(*types.TypeName)
		return ok && holdsBuiltInIO(object.Type())
	})
}

func holdsBuiltInIO(t types.Type) bool {
	structure, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for field := range structure.Fields() {
		if builtInIOType(field.Type()) {
			return true
		}
	}
	return false
}

func (a adapterPackages) contains(path string) bool {
	if a.configured == nil {
		return a.inferred[path]
	}
	return slices.ContainsFunc(a.configured, func(glob string) bool {
		matched, _ := doublestar.Match(glob, path)
		return matched
	})
}

func (a adapterPackages) ioType(t types.Type) bool {
	named := namedTarget(t)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	return builtInIOType(named) || a.contains(named.Obj().Pkg().Path()) && hasMethods(named)
}

func (a adapterPackages) concreteIOType(t types.Type) bool {
	named := namedTarget(t)
	return named != nil && !types.IsInterface(named) && a.ioType(named)
}

func hasMethods(named *types.Named) bool {
	return types.NewMethodSet(types.NewPointer(named)).Len() > 0
}
