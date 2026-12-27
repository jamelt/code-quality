// Package measured holds what the languages measured by a helper share: the
// facts a helper reports about each file, the rules that turn them into
// findings, the ratchet's base tree and the model's candidates.
package measured

import "codequality/base"

// Facts are what a helper reports about one file.
type Facts struct {
	File      string      `json:"file"`
	Lines     int         `json:"lines"`
	Error     *ParseError `json:"error"`
	Imports   []Import    `json:"imports"`
	Functions []Function  `json:"functions"`
	Classes   []Class     `json:"classes"`
	Docs      []Doc       `json:"docs"`
	// Scopes are the module's and each class's functions for the stepdown
	// rule.
	Scopes     [][]base.Unit          `json:"scopes"`
	CodeLines  int                    `json:"code_lines"` // lines holding code
	Comments   []Comment              `json:"comments"`
	Conditions []Condition            `json:"conditions"`
	Negations  []Negation             `json:"negations"`
	Strings    []base.StringLiteral   `json:"strings"`
	Choices    [][]base.StringLiteral `json:"choices"`
}

// Comment is one comment line.
type Comment struct {
	Line int    `json:"line"`
	Text string `json:"text"` // without its marker
	Code string `json:"code"` // before it on its line
}

// Condition is an if, loop, conditional expression or comprehension test
// with its and and or operators.
type Condition struct {
	Line int `json:"line"`
	Ops  int `json:"ops"`
}

// Negation is a negated condition with an else (kind "else") or a negated
// name (kind "name").
type Negation struct {
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// ParseError is why the helper could not read a file.
type ParseError struct {
	Line int    `json:"line"`
	Msg  string `json:"msg"`
}

// Import is one imported module or class.
type Import struct {
	Module string `json:"module"`
	Line   int    `json:"line"`
}

// Function is one function's or method's measures.
type Function struct {
	Qualname   string    `json:"qualname"`
	Line       int       `json:"line"`
	Start      int       `json:"start"` // first decorator or annotation line
	End        int       `json:"end"`
	Exempt     bool      `json:"exempt"` // its signature is imposed: @overload, @override
	Statements int       `json:"statements"`
	Lines      int       `json:"lines"`
	Comments   int       `json:"comments"`
	Cyclo      int       `json:"cyclo"`
	Nestif     []IfChain `json:"nestif"`
	Params     int       `json:"params"`
	Results    int       `json:"results"`
	Flags      []string  `json:"flags"`
	// Column is the name's column, Exported whether other code can call it,
	// Signature its name and parameter types and Doc its first doc sentence:
	// reported by helpers whose language needs them.
	Column    int    `json:"column,omitempty"`
	Exported  bool   `json:"exported,omitempty"`
	Signature string `json:"signature,omitempty"`
	Doc       string `json:"doc,omitempty"`
}

// IfChain is an outermost if and its nested-if score.
type IfChain struct {
	Line  int `json:"line"`
	End   int `json:"end"`
	Value int `json:"value"`
}

// Class is one class's measures.
type Class struct {
	Name     string            `json:"name"`
	Line     int               `json:"line"`
	End      int               `json:"end"`
	Methods  int               `json:"methods"`
	Stateful int               `json:"stateful"`
	Groups   [][]string        `json:"groups"`
	Forwards map[string]string `json:"forwards"`
	Setters  []Setter          `json:"setters"`
}

// Setter is a setter method that stores its parameter.
type Setter struct {
	Method string `json:"method"`
	Line   int    `json:"line"`
	End    int    `json:"end"`
	Param  string `json:"param"`
	Type   string `json:"type"`
}

// Doc is a docstring or doc comment.
type Doc struct {
	Name string `json:"name"`
	Line int    `json:"line"`
	Doc  string `json:"doc"`
}

// FuncAt is the function whose span (decorators included) holds line, or nil.
func (f *Facts) FuncAt(line int) *Function {
	var best *Function
	for i := range f.Functions {
		fn := &f.Functions[i]
		if line >= fn.Start && line <= fn.End && (best == nil || fn.Start >= best.Start) {
			best = fn
		}
	}
	return best
}
