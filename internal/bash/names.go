package bash

import (
	"maps"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// namers are the builtins whose words are variables' names.
var namers = map[string]bool{"read": true, "unset": true, "mapfile": true, "readarray": true, "getopts": true, "let": true, "printf": true}

// splitNames keeps apart variables whose names differ in case alone (F and f, path and PATH): on
// Windows the interpreter takes them for one. Of such names all but one are renamed in the script,
// everywhere they stand. One that is given to a program (exported, or X=… cmd) keeps its name.
func splitNames(f *syntax.File, env []string) {
	uses := map[string][]*string{}
	kept := map[string]bool{}
	use := func(p *string) {
		if syntax.ValidName(*p) {
			uses[*p] = append(uses[*p], p)
		}
	}
	lit := func(w *syntax.Word) {
		if w != nil && len(w.Parts) == 1 {
			if l, ok := w.Parts[0].(*syntax.Lit); ok {
				use(&l.Value)
			}
		}
	}
	syntax.Walk(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Assign:
			if n.Name != nil {
				use(&n.Name.Value)
			}
		case *syntax.WordIter:
			if n.Name != nil {
				use(&n.Name.Value)
			}
		case *syntax.ParamExp:
			if n.Param != nil {
				use(&n.Param.Value)
			}
		case *syntax.DeclClause:
			if n.Variant.Value == "export" {
				for _, a := range n.Args {
					if a.Name != nil {
						kept[a.Name.Value] = true
					}
				}
			}
			for _, a := range n.Args {
				if a.Value != nil && a.Name == nil && strings.HasPrefix(a.Value.Lit(), "-") && strings.Contains(a.Value.Lit(), "x") {
					for _, a := range n.Args {
						if a.Name != nil {
							kept[a.Name.Value] = true
						}
					}
				}
			}
		case *syntax.CallExpr:
			if len(n.Args) == 0 {
				break
			}
			for _, a := range n.Assigns {
				if a.Name != nil {
					kept[a.Name.Value] = true
				}
			}
			if name := n.Args[0].Lit(); namers[name] {
				for i, w := range n.Args[1:] {
					if name != "printf" || n.Args[i].Lit() == "-v" {
						lit(w)
					}
				}
			}
		case *syntax.BinaryArithm:
			arithm(n.X, lit)
			arithm(n.Y, lit)
		case *syntax.UnaryArithm:
			arithm(n.X, lit)
		case *syntax.ParenArithm:
			arithm(n.X, lit)
		case *syntax.ArithmExp:
			arithm(n.X, lit)
		case *syntax.ArithmCmd:
			arithm(n.X, lit)
		}
		return true
	})
	// Upper-cased name → the one that keeps it.
	owner := map[string]string{}
	for _, kv := range env {
		if name, _, ok := strings.Cut(kv, "="); ok {
			owner[strings.ToUpper(name)] = strings.ToUpper(name)
		}
	}
	names := slices.Sorted(maps.Keys(uses))
	for _, name := range names {
		up := strings.ToUpper(name)
		if own, ok := owner[up]; ok && own == name || kept[name] || name == up {
			owner[up] = name
		}
	}
	for _, name := range names {
		up := strings.ToUpper(name)
		own, ok := owner[up]
		if !ok {
			owner[up] = name
			continue
		}
		if own == name || kept[name] {
			continue
		}
		if !assigned(f, name) {
			continue // read alone: Windows' own $Path, $windir
		}
		for _, p := range uses[name] {
			*p = name + "__" + caseOf(name)
		}
	}
}

func arithm(x syntax.ArithmExpr, lit func(*syntax.Word)) {
	if w, ok := x.(*syntax.Word); ok {
		lit(w)
	}
}

// assigned: the script gives name a value somewhere.
func assigned(f *syntax.File, name string) bool {
	found := false
	syntax.Walk(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Assign:
			found = found || n.Name != nil && n.Name.Value == name
		case *syntax.WordIter:
			found = found || n.Name != nil && n.Name.Value == name
		case *syntax.CallExpr:
			if len(n.Args) > 1 && namers[n.Args[0].Lit()] {
				for _, w := range n.Args[1:] {
					found = found || w.Lit() == name
				}
			}
		}
		return !found
	})
	return found
}

// caseOf writes which letters of name are small, as digits: a name of its own whatever its case.
func caseOf(name string) string {
	b := make([]byte, len(name))
	for i := range name {
		b[i] = '0'
		if name[i] >= 'a' && name[i] <= 'z' {
			b[i] = '1'
		}
	}
	return string(b)
}
