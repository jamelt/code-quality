"""Measure Python files for code-quality.

Run by the project's own interpreter with -I. Reads {"files": [{"rel", "abs",
"mod"}]} as JSON on stdin and prints one JSON document with raw measures per
file, function and class. It only measures; the Go side applies limits,
report-only flags and prices. Standard library only.
"""

import ast
import io
import json
import sys
import tokenize

BOOL_NAMES = {"bool"}
EXEMPT_DECORATORS = {"overload", "override"}
STATIC_DECORATORS = {"staticmethod"}
MATCH = getattr(ast, "Match", ())


def main():
    req = json.load(sys.stdin)
    out = [measure_file(f["rel"], f["abs"], f.get("mod", f["rel"])) for f in req["files"]]
    json.dump({"python": sys.version.split()[0], "files": out}, sys.stdout)


def measure_file(rel, path, mod):
    with open(path, "rb") as fh:
        data = fh.read()
    text = data.decode("utf-8", errors="replace")
    res = {"file": rel, "lines": text.count("\n") + (0 if text.endswith("\n") or not text else 1)}
    try:
        tree = ast.parse(data, filename=rel)
    except SyntaxError as e:
        res["error"] = {"line": e.lineno or 1, "msg": e.msg}
        return res
    except ValueError as e:  # null bytes
        res["error"] = {"line": 1, "msg": str(e)}
        return res
    res["imports"] = imports(tree, mod)
    res["functions"] = []
    res["classes"] = []
    res["docs"] = []
    lines = Lines(text)
    Scope(res, lines.comment_only(), text.splitlines()).walk(tree.body, "", None)
    res["scopes"] = stepdown_scopes(tree.body, "")
    res["code_lines"] = len(lines.code)
    res["comments"] = lines.comments
    res["conditions"] = conditions(tree)
    res["negations"] = negations(tree)
    res["strings"], res["choices"] = string_literals(tree)
    return res


def string_literals(tree):
    literals, choices = [], []
    todo = [tree]
    while todo:
        node = todo.pop()
        if isinstance(node, (ast.JoinedStr, ast.arg)):
            continue
        if isinstance(node, ast.Expr) and literal_string(node.value):
            continue
        if isinstance(node, (ast.Assign, ast.AnnAssign)) and named_constant(node):
            continue
        if literal := literal_string(node):
            literals.append(literal)
        if isinstance(node, MATCH):
            choices.append([literal for case in node.cases for literal in match_strings(case.pattern)])
        todo.extend(child for child in ast.iter_child_nodes(node)
                    if child is not getattr(node, "annotation", None)
                    and child is not getattr(node, "returns", None))
    return literals, choices


def literal_string(node):
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        # JSON decoders replace lone surrogates, which are legal in Python
        # strings but do not round-trip through a Go string.
        if node.value == node.value.encode("utf-8", errors="ignore").decode("utf-8"):
            return {"text": node.value, "line": node.lineno}
    return None


def named_constant(node):
    targets = node.targets if isinstance(node, ast.Assign) else [node.target]
    return literal_string(node.value) and all(isinstance(t, ast.Name) and t.id.isupper() for t in targets)


def match_strings(pattern):
    if isinstance(pattern, ast.MatchOr):
        for item in pattern.patterns:
            yield from match_strings(item)
    if isinstance(pattern, ast.MatchValue) and (literal := literal_string(pattern.value)):
        yield literal


class Lines:
    """A file's code lines and comments, from its tokens."""

    SKIP = {tokenize.COMMENT, tokenize.NL, tokenize.NEWLINE, tokenize.INDENT, tokenize.DEDENT,
            tokenize.ENCODING, tokenize.ENDMARKER}

    def __init__(self, text):
        self.code = set()
        self.comments = []
        try:
            for tok in tokenize.generate_tokens(io.StringIO(text).readline):
                self.add(tok)
        except (tokenize.TokenError, SyntaxError):
            pass

    def add(self, tok):
        if tok.type == tokenize.COMMENT:
            self.comments.append({"line": tok.start[0], "text": tok.string[1:], "code": tok.line[:tok.start[1]]})
        elif tok.type not in self.SKIP:
            self.code.update(range(tok.start[0], tok.end[0] + 1))

    def comment_only(self):
        """Line numbers that hold only a comment."""
        return {c["line"] for c in self.comments} - self.code


class Scope:
    """Walks a file's functions and classes into res, given its comment-only
    line numbers and source lines."""

    def __init__(self, res, comments, lines):
        self.res = res
        self.comments = comments
        self.lines = lines

    def walk(self, body, prefix, cls):
        for node in body:
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
                self.res["functions"].append(self.measure_function(node, prefix, cls is not None))
                add_doc(self.res, prefix + node.name, node)
            elif isinstance(node, ast.ClassDef):
                name = prefix + node.name
                add_doc(self.res, name, node)
                self.res["classes"].append(measure_class(node, name))
                self.walk(node.body, name + ".", node)

    def measure_function(self, fn, prefix, is_method):
        decos = decorator_names(fn)
        comments, lines = self.comments, self.lines
        params = all_params(fn.args)
        if is_method and params and not STATIC_DECORATORS & set(decos):
            params = params[1:]
        body = fn.body
        doc = docstring(fn)
        doc_lines = set(range(doc.lineno, doc.end_lineno + 1)) if doc else set()
        inner = set(range(fn.lineno + 1, fn.end_lineno + 1))
        body_comments = len(comments & inner)
        return {
            "qualname": prefix + fn.name,
            "name": fn.name,
            "line": fn.lineno,
            "start": min([d.lineno for d in fn.decorator_list] + [fn.lineno]),
            "end": fn.end_lineno,
            "method": is_method,
            "exempt": bool(EXEMPT_DECORATORS & set(decos)),
            "statements": count_stmts(body[1:] if doc else body),
            "lines": (fn.end_lineno - fn.lineno) - body_comments - len(doc_lines - comments),
            "comments": body_comments,
            "cyclo": 1 + cyclomatic(fn),
            "nestif": nestif(body, lines),
            "params": len(params),
            "results": result_arity(fn),
            "flags": branched_bools(fn, params),
        }


def add_doc(res, name, node):
    doc = docstring(node)
    if doc is not None:
        res["docs"].append({"name": name, "line": doc.lineno, "doc": doc.value})


def docstring(node):
    if node.body and isinstance(node.body[0], ast.Expr):
        v = node.body[0].value
        if isinstance(v, ast.Constant) and isinstance(v.value, str):
            return v
    return None


def decorator_names(node):
    out = []
    for d in node.decorator_list:
        while isinstance(d, ast.Call):
            d = d.func
        if isinstance(d, ast.Attribute):
            out.append(d.attr)
        elif isinstance(d, ast.Name):
            out.append(d.id)
    return out


def all_params(a):
    out = [p for p in a.posonlyargs + a.args]
    if a.vararg:
        out.append(a.vararg)
    out += a.kwonlyargs
    if a.kwarg:
        out.append(a.kwarg)
    return out


# Statements, counted like golangci-lint's funlen: each statement is 1 plus
# the statements nested in it; closures count inside the enclosing function.
# elif and else bodies count, as Go's switch cases do.

def count_stmts(stmts):
    return sum(1 + nested_stmts(s) for s in stmts)


def nested_stmts(s):
    if isinstance(s, ast.If):
        return count_stmts(s.body) + count_stmts(s.orelse)
    if isinstance(s, (ast.For, ast.AsyncFor, ast.While)):
        return count_stmts(s.body) + count_stmts(s.orelse)
    if isinstance(s, (ast.With, ast.AsyncWith)):
        return count_stmts(s.body)
    if isinstance(s, ast.Try) or type(s).__name__ == "TryStar":
        n = count_stmts(s.body) + count_stmts(s.orelse) + count_stmts(s.finalbody)
        return n + sum(1 + count_stmts(h.body) for h in s.handlers)
    if type(s).__name__ == "Match":
        return sum(1 + count_stmts(c.body) for c in s.cases)
    if isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef)):
        return count_stmts(s.body)
    return 0


def cyclomatic(fn):
    """Decision points, as gocyclo counts them: branches, loops, cases,
    handlers and each extra operand of and/or."""
    n = 0
    for node in ast.walk(fn):
        if isinstance(node, (ast.If, ast.IfExp, ast.For, ast.AsyncFor, ast.While, ast.ExceptHandler)):
            n += 1
        elif isinstance(node, ast.comprehension):
            n += 1 + len(node.ifs)
        elif isinstance(node, ast.BoolOp):
            n += len(node.values) - 1
        elif type(node).__name__ == "match_case" and not is_wildcard(node.pattern):
            n += 1
    return n


def is_wildcard(p):
    return type(p).__name__ == "MatchAs" and p.pattern is None and p.name is None


# Nested ifs, scored like nakabonne/nestif: per outermost if, a nested if
# adds its if-depth, elif and else add 1, and else bodies nest. Loops, with
# and try do not nest.

def nestif(body, lines):
    out = []

    def outer(stmts):
        for s in stmts:
            if isinstance(s, ast.If):
                score = Nest(lines)
                score.visit_if(s, False)
                out.append({"line": s.lineno, "end": s.end_lineno, "value": score.value})
            elif isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                outer(s.body)
            else:
                for child in child_bodies(s):
                    outer(child)

    outer(body)
    return out


def child_bodies(s):
    for name in ("body", "orelse", "finalbody"):
        v = getattr(s, name, None)
        if isinstance(v, list):
            yield v
    for h in getattr(s, "handlers", []) or []:
        yield h.body
    for c in getattr(s, "cases", []) or []:
        yield c.body


class Nest:
    def __init__(self, lines):
        self.lines = lines
        self.value = 0
        self.depth = 0

    def visit_if(self, node, is_elif):
        self.value += 1 if is_elif else self.depth
        self.depth += 1
        self.visit_stmts(node.body)
        self.depth -= 1
        if not node.orelse:
            return
        if len(node.orelse) == 1 and isinstance(node.orelse[0], ast.If) and self.is_elif(node.orelse[0]):
            self.visit_if(node.orelse[0], True)
            return
        self.value += 1
        self.depth += 1
        self.visit_stmts(node.orelse)
        self.depth -= 1

    def is_elif(self, node):
        line = self.lines[node.lineno - 1] if node.lineno - 1 < len(self.lines) else ""
        return line[node.col_offset:node.col_offset + 4] == "elif"

    def visit_stmts(self, stmts):
        for s in stmts:
            if isinstance(s, ast.If):
                self.visit_if(s, False)
            elif isinstance(s, ast.ClassDef):
                continue
            else:
                for child in child_bodies(s):
                    self.visit_stmts(child)


def result_arity(fn):
    """Values a function returns: a fixed tuple[...] annotation's arity, else
    the widest `return a, b, ...` in its own body."""
    ann = fn.returns
    if isinstance(ann, ast.Subscript) and annotation_name(ann.value) in ("tuple", "Tuple"):
        elts = ann.slice.elts if isinstance(ann.slice, ast.Tuple) else [ann.slice]
        if not any(isinstance(e, ast.Constant) and e.value is Ellipsis for e in elts):
            return len(elts)
        return 1
    widest = 0
    for node in own_nodes(fn):
        if isinstance(node, ast.Return) and node.value is not None:
            widest = max(widest, len(node.value.elts) if isinstance(node.value, ast.Tuple) else 1)
    return widest


def own_nodes(fn):
    """Nodes of a function's body, not of the functions and classes nested in it."""
    stack = list(fn.body)
    while stack:
        node = stack.pop()
        yield node
        for child in ast.iter_child_nodes(node):
            if not isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
                stack.append(child)


def annotation_name(a):
    """The type a parameter annotation names: X for X, mod.X, Optional[X],
    X | None and "X"."""
    a = unquoted(a)
    if isinstance(a, ast.Name):
        return a.id
    if isinstance(a, ast.Attribute):
        return a.attr
    if isinstance(a, ast.Subscript):
        outer = annotation_name(a.value)
        return annotation_name(a.slice) if outer == "Optional" else outer
    if isinstance(a, ast.BinOp) and isinstance(a.op, ast.BitOr):
        sides = [s for s in (a.left, a.right) if not (isinstance(s, ast.Constant) and s.value is None)]
        return annotation_name(sides[0]) if sides else ""
    return ""


def unquoted(a):
    """A string annotation parsed into its expression; None if it does not parse."""
    if not (isinstance(a, ast.Constant) and isinstance(a.value, str)):
        return a
    try:
        return ast.parse(a.value, mode="eval").body
    except SyntaxError:
        return None


def branched_bools(fn, params):
    """Bool parameters used in an if, while or conditional-expression test,
    alone or under not/and/or."""
    if fn.name.startswith("__") and fn.name.endswith("__"):
        return []
    if "override" in decorator_names(fn):
        return []
    candidates = bool_params(fn, params)
    if not candidates:
        return []
    used = set()
    for node in own_nodes(fn):
        if isinstance(node, (ast.If, ast.While, ast.IfExp)):
            used |= test_names(node.test) & candidates
    return sorted(used)


def bool_params(fn, params):
    names = {p.arg for p in params if annotation_name(p.annotation) in BOOL_NAMES}
    a = fn.args
    positional = a.posonlyargs + a.args
    for p, d in zip(positional[len(positional) - len(a.defaults):], a.defaults):
        if isinstance(d, ast.Constant) and isinstance(d.value, bool):
            names.add(p.arg)
    for p, d in zip(a.kwonlyargs, a.kw_defaults):
        if isinstance(d, ast.Constant) and isinstance(d.value, bool):
            names.add(p.arg)
    return names & {p.arg for p in params}


def test_names(e):
    if isinstance(e, ast.Name):
        return {e.id}
    if isinstance(e, ast.UnaryOp) and isinstance(e.op, ast.Not):
        return test_names(e.operand)
    if isinstance(e, ast.BoolOp):
        out = set()
        for v in e.values:
            out |= test_names(v)
        return out
    return set()


def imports(tree, mod):
    """Absolute module of every import; relative imports resolved against the
    file's package (a leading src/ directory is not part of the package)."""
    parts = mod[:-3].split("/") if mod.endswith(".py") else mod.split("/")
    if parts and parts[0] == "src":
        parts = parts[1:]
    package = parts[:-1]
    out = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            out += [{"module": alias.name, "line": node.lineno} for alias in node.names]
        elif isinstance(node, ast.ImportFrom) and from_module(node, package):
            out.append({"module": from_module(node, package), "line": node.lineno})
    return out


def from_module(node, package):
    """The absolute module of a from-import; "" for a bare relative one that
    cannot be resolved."""
    if not node.level:
        return node.module or ""
    base = package[:len(package) - (node.level - 1)] if node.level > 1 else package
    return ".".join(base + ([node.module] if node.module else []))


# Classes: what each method touches on self (for LCOM4), which methods only
# forward to one attribute, and set_x methods storing a dependency.

def measure_class(cls, name):
    methods = [n for n in cls.body if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef))]
    plain = [m for m in methods if not is_dunder(m.name)]
    uses = {}
    for m in plain:
        decos = set(decorator_names(m))
        if decos & {"staticmethod", "classmethod"}:
            continue
        body = m.body[1:] if docstring(m) else m.body
        if len(body) < 2:
            continue  # accessors and one-line wrappers would split any class
        uses[m.name] = sorted(self_selections(m))
    forwards = {}
    for m in plain:
        field = forwarded_field(m)
        if field:
            forwards[m.name] = field
    return {
        "name": name,
        "line": cls.lineno,
        "end": cls.end_lineno,
        "methods": len(plain),
        "stateful": sum(1 for v in uses.values() if v),
        "groups": method_groups(uses),
        "forwards": forwards,
        "setters": setters(plain),
    }


def is_dunder(name):
    return name.startswith("__") and name.endswith("__")


def self_selections(m):
    me = self_name(m)
    out = set()
    for node in ast.walk(m):
        if isinstance(node, ast.Attribute) and isinstance(node.value, ast.Name) and node.value.id == me:
            out.add(node.attr)
    return out


def self_name(m):
    a = m.args.posonlyargs + m.args.args
    return a[0].arg if a else None


def method_groups(uses):
    """Connected components of methods linked by a shared attribute or a call
    of one by the other; methods that touch nothing on self are left out."""
    parent = {name: name for name, sel in uses.items() if sel}

    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x

    owner = {}
    for name in sorted(parent):
        for sel in uses[name]:
            if sel in parent:
                parent[find(name)] = find(sel)
            elif sel in owner:
                parent[find(name)] = find(owner[sel])
            elif sel not in uses:
                owner[sel] = name
    groups = {}
    for name in parent:
        groups.setdefault(find(name), []).append(name)
    return sorted(sorted(g) for g in groups.values())


def forwarded_field(m):
    """The attribute a method only forwards to: its body (after a docstring)
    is `return self.<field>.<same name>(<its parameters, unchanged>)`."""
    call = only_call(m)
    if call is None or not isinstance(call.func, ast.Attribute) or call.func.attr != m.name:
        return ""
    target = call.func.value
    me = self_name(m)
    if not (isinstance(target, ast.Attribute) and isinstance(target.value, ast.Name) and target.value.id == me):
        return ""
    return target.attr if passes_params_unchanged(m, call) else ""


def only_call(m):
    """The call a method's single statement returns or makes, if that is all it does."""
    body = m.body[1:] if docstring(m) else m.body
    if len(body) != 1 or not isinstance(body[0], (ast.Return, ast.Expr)):
        return None
    call = body[0].value
    if isinstance(call, ast.Await):
        call = call.value
    return call if isinstance(call, ast.Call) else None


def passes_params_unchanged(m, call):
    """Whether the call passes the method's parameters, in order, as they came."""
    params = [p.arg for p in all_params(m.args)][1:]
    passed = [a.id for a in call.args if isinstance(a, ast.Name)]
    passed += [k.value.id for k in call.keywords if isinstance(k.value, ast.Name) and k.arg == k.value.id]
    return len(passed) == len(call.args) + len(call.keywords) and passed == params


def setters(methods):
    out = []
    for m in methods:
        if not m.name.startswith("set_"):
            continue
        for p in stored_params(m):
            out.append({"method": m.name, "line": m.lineno, "end": m.end_lineno, "param": p.arg,
                        "type": annotation_name(p.annotation)})
    return out


def stored_params(m):
    """Annotated parameters a method assigns to an attribute of self."""
    me = self_name(m)
    params = {p.arg: p for p in all_params(m.args)[1:] if p.annotation is not None}
    for node in own_nodes(m):
        if not isinstance(node, ast.Assign) or not isinstance(node.value, ast.Name) or node.value.id not in params:
            continue
        if any(isinstance(t, ast.Attribute) and isinstance(t.value, ast.Name) and t.value.id == me for t in node.targets):
            yield params[node.value.id]


# Stepdown: each scope's functions (the module's, each class's methods) with
# the scope's functions each one refers to, and the lines where the scope's
# own code uses one as it runs (decorators, defaults, module code), which the
# function must stay above.

FUNCS = (ast.FunctionDef, ast.AsyncFunctionDef)


def stepdown_scopes(body, prefix):
    names = {n.name for n in body if isinstance(n, FUNCS)}
    uses = {}
    for node in body:
        for name, line in run_now_refs(node, names):
            uses.setdefault(name, []).append(line)
    units = [u for u in (scope_unit(node, names, prefix) for node in body) if u]
    for u in units:
        u["uses"] = uses.get(u["name"][len(prefix):], [])
    out = [units] if units else []
    for node in body:
        if isinstance(node, ast.ClassDef):
            out += stepdown_scopes(node.body, prefix + node.name + ".")
    return out


def scope_unit(node, names, prefix):
    """A function of the scope (prefix names its class, if any), or a
    module-level class: a class calls the module functions its methods use,
    and is never a callee."""
    owner = prefix[:-1].rsplit(".", 1)[-1] if prefix else None
    if isinstance(node, FUNCS):
        calls = method_calls(node, names, owner) if owner else name_refs(node.body, names)
        return {"name": prefix + node.name, "line": node.lineno, "end": node.end_lineno,
                "calls": [prefix + c for c in calls]}
    if isinstance(node, ast.ClassDef) and not owner:
        return {"name": node.name, "line": node.lineno, "end": node.end_lineno, "calls": name_refs([node], names)}
    return None


def run_now_refs(node, names):
    """The names from names that node refers to as it runs, with their lines:
    function and lambda bodies run later, so only their decorators and
    defaults count."""
    stack = [node]
    while stack:
        n = stack.pop()
        if isinstance(n, FUNCS + (ast.Lambda,)):
            stack += getattr(n, "decorator_list", []) + n.args.defaults + [d for d in n.args.kw_defaults if d]
            continue
        if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id in names:
            yield n.id, n.lineno
        stack += ast.iter_child_nodes(n)


def name_refs(nodes, names):
    return [n.id for node in nodes for n in ast.walk(node)
            if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id in names]


def method_calls(m, names, owner):
    """The methods of its class a method reaches through self, cls or the
    class name."""
    me = {owner}
    if not STATIC_DECORATORS & set(decorator_names(m)):
        me.add(self_name(m))
    return [n.attr for stmt in m.body for n in ast.walk(stmt)
            if isinstance(n, ast.Attribute) and isinstance(n.value, ast.Name) and n.value.id in me and n.attr in names]



# Conditions: && and || (and, or) per condition, negated conditions with an
# else, and every negated name (the Go side picks the negative ones).

def conditions(tree):
    out = []
    for node in ast.walk(tree):
        for test in condition_tests(node):
            ops = bool_operators(test)
            if ops:
                out.append({"line": test.lineno, "ops": ops})
    return out


def condition_tests(node):
    if isinstance(node, (ast.If, ast.While, ast.IfExp)):
        return [node.test]
    if isinstance(node, ast.comprehension):
        return node.ifs
    return []


def bool_operators(expr):
    stack, n = [expr], 0
    while stack:
        e = stack.pop()
        if isinstance(e, ast.Lambda):
            continue
        if isinstance(e, ast.BoolOp):
            n += len(e.values) - 1
        stack += ast.iter_child_nodes(e)
    return n


def negations(tree):
    out = []
    for node in ast.walk(tree):
        if negated_else(node):
            out.append({"line": node.lineno, "kind": "else"})
        elif isinstance(node, ast.UnaryOp) and isinstance(node.op, ast.Not):
            name = simple_name(node.operand)
            if name:
                out.append({"line": node.lineno, "kind": "name", "name": name})
    return out


def negated_else(node):
    """An if not x with an else (not an elif), or a not x conditional."""
    if not isinstance(node, (ast.If, ast.IfExp)):
        return False
    test = node.test
    if not (isinstance(test, ast.UnaryOp) and isinstance(test.op, ast.Not)):
        return False
    if isinstance(node, ast.IfExp):
        return True
    elif_ = len(node.orelse) == 1 and isinstance(node.orelse[0], ast.If) and node.orelse[0].col_offset == node.col_offset
    return bool(node.orelse) and not elif_


def simple_name(e):
    if isinstance(e, ast.Call):
        e = e.func
    if isinstance(e, ast.Name):
        return e.id
    if isinstance(e, ast.Attribute):
        return e.attr
    return ""


if __name__ == "__main__":
    main()
