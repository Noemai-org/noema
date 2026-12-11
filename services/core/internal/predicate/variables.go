package predicate

import (
	"slices"
	"strings"
)

// Variables names, sorted and each once, every variable the program can read from Env.Variables. A path on the row an `exists` or `count` binds is a field of that row, not a variable.
// A caller that must not decide over a variable nobody gave checks these keys before it evaluates, because Eval reads a missing one as null.
func (p *Program) Variables() []string {
	seen := map[string]bool{}
	var walk func(n *node, bound string)
	walk = func(n *node, bound string) {
		if n == nil {
			return
		}
		if n.op == opPath {
			if bound == "" || n.parts[0] != bound {
				seen[strings.Join(n.parts, ".")] = true
			}
			return
		}
		if n.op == opExists || n.op == opCount {
			bound = n.text
		}
		for _, k := range n.kids {
			walk(k, bound)
		}
		for _, k := range n.list {
			walk(k, bound)
		}
	}
	walk(p.root, "")
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}
