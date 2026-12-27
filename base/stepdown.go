// Package base holds what every language's checker shares and none owns:
// the rules that only need names, lines and text, their messages, and where
// code-quality keeps its tools.
package base

import (
	"fmt"
)

// Clean Code's stepdown rule: a file reads top-down when each function sits
// below the first function that calls it. The checkers of every language
// describe one scope (a file, a class) as units and share this core.

// Unit is one named function of a scope.
type Unit struct {
	Name string `json:"name"`
	Line int    `json:"line"`
	End  int    `json:"end"`
	// Calls names the scope's units the function's body refers to.
	Calls []string `json:"calls"`
	// Uses are the lines where the scope's own code, outside any of its
	// functions, refers to the function as it runs (Python's module code,
	// a script's top level). The function, and every unit it calls, must
	// stay above them.
	Uses []int `json:"uses"`
}

// Misplaced is a unit defined above the first unit that calls it.
type Misplaced struct {
	Callee, Caller *Unit
}

// Stepdown lists the units defined above their first caller, leaving out
// recursion and units the scope's own code needs earlier than that caller
// ends. A name defined twice is left out: which one runs depends on flow.
func Stepdown(units []Unit) []Misplaced {
	byName := map[string]*Unit{}
	twice := map[string]bool{}
	for i := range units {
		u := &units[i]
		twice[u.Name] = byName[u.Name] != nil
		byName[u.Name] = u
	}
	callers := map[string][]*Unit{}
	for i := range units {
		u := &units[i]
		for _, c := range unique(u.Calls) {
			if c != u.Name && byName[c] != nil && !twice[c] {
				callers[c] = append(callers[c], u)
			}
		}
	}
	reach := reachability(byName)
	needed := neededAt(units, byName)
	var out []Misplaced
	for i := range units {
		g := &units[i]
		first := firstCaller(g, callers[g.Name], reach)
		if first != nil && g.Line < first.Line && usedAfter(needed[g.Name], first) {
			out = append(out, Misplaced{Callee: g, Caller: first})
		}
	}
	return out
}

// neededAt maps each unit to the lines where the scope's own code runs it,
// directly or through the units that call it: it must be defined by then.
func neededAt(units []Unit, byName map[string]*Unit) map[string][]int {
	out := map[string][]int{}
	for i := range units {
		u := &units[i]
		if len(u.Uses) == 0 {
			continue
		}
		out[u.Name] = append(out[u.Name], u.Uses...)
		for name := range reached(byName, u.Name) {
			out[name] = append(out[name], u.Uses...)
		}
	}
	return out
}

func unique(names []string) []string {
	seen := map[string]bool{}
	out := names[:0:0]
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// reachability answers whether one unit calls another, directly or through
// other units.
func reachability(byName map[string]*Unit) func(from, to string) bool {
	memo := map[string]map[string]bool{}
	return func(from, to string) bool {
		if memo[from] == nil {
			memo[from] = reached(byName, from)
		}
		return memo[from][to]
	}
}

// reached is the set of units from calls, directly or through other units.
func reached(byName map[string]*Unit, from string) map[string]bool {
	seen := map[string]bool{}
	stack := []string{from}
	for len(stack) > 0 {
		u := byName[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if u == nil {
			continue
		}
		for _, c := range u.Calls {
			if !seen[c] {
				seen[c] = true
				stack = append(stack, c)
			}
		}
	}
	return seen
}

// usedAfter reports whether every line where the scope's own code needs a
// unit comes after caller ends, so the unit can move below caller.
func usedAfter(needed []int, caller *Unit) bool {
	for _, line := range needed {
		if line <= caller.End {
			return false
		}
	}
	return true
}

// firstCaller is the earliest caller of g that g does not itself reach.
func firstCaller(g *Unit, callers []*Unit, reach func(from, to string) bool) *Unit {
	var first *Unit
	for _, c := range callers {
		if !reach(g.Name, c.Name) && (first == nil || c.Line < first.Line) {
			first = c
		}
	}
	return first
}

// StepdownMessage is the finding message for m, the same in every language.
func StepdownMessage(m Misplaced) string {
	return fmt.Sprintf("%s is defined above its first caller %s (line %d); move it below, so the code reads top-down",
		m.Callee.Name, m.Caller.Name, m.Caller.Line)
}
