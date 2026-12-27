// stepdown.mjs is Clean Code's stepdown rule, as the Go checker defines it
// (rules/stepdown.go): a function sits below the first function that calls
// it. A scope is a module, a function (a composable, a setup store) or a
// class; its units are the functions it declares, and the methods of a class.

const functionTypes = new Set(['FunctionExpression', 'ArrowFunctionExpression'])

export const stepdown = {
  meta: { type: 'suggestion', schema: [{ type: 'object', additionalProperties: true }] },
  create(context) {
    return {
      'Program:exit'() {
        for (const scope of context.sourceCode.scopeManager.scopes) {
          if (['module', 'global', 'function'].includes(scope.type)) report(context, scopeUnits(scope))
        }
      },
      ClassBody(node) {
        report(context, classUnits(node))
      },
    }
  },
}

function report(context, units) {
  for (const { callee, caller } of misplaced(units)) {
    context.report({
      node: callee.fn,
      message: `${callee.name} is defined above its first caller ${caller.name} (line ${caller.line}); move it below, so the code reads top-down`,
    })
  }
}

// scopeUnits are the functions a scope declares: function declarations and
// const bindings of a function or arrow. A reference inside another unit is
// a call; one in the scope's own code, outside any function, runs as the
// scope runs, so a const function must stay above it (declarations are
// hoisted); one inside an unnamed callback is neither.
function scopeUnits(scope) {
  const units = []
  for (const v of scope.variables) {
    const u = unitOf(v)
    if (u) units.push(u)
  }
  for (const u of units) {
    for (const r of u.variable.references) {
      if (!r.isRead()) continue
      const at = r.identifier.range[0]
      const caller = units.find((c) => c.fn.range[0] <= at && at < c.fn.range[1])
      if (caller) caller.calls.push(u.name)
      else if (r.from.variableScope === scope && !u.hoisted) u.uses.push(r.identifier.loc.start.line)
    }
  }
  return units
}

function unitOf(v) {
  if (v.defs.length !== 1) return null
  const def = v.defs[0]
  if (def.type === 'FunctionName' && def.node.type === 'FunctionDeclaration') {
    return unit(v.name, def.node, def.node, { variable: v, hoisted: true })
  }
  if (def.type === 'Variable' && def.parent?.kind === 'const' && functionTypes.has(def.node.init?.type)) {
    return unit(v.name, def.node.init, def.parent, { variable: v, hoisted: false })
  }
  return null
}

function unit(name, fn, decl, extra = {}) {
  return { name, fn, line: decl.loc.start.line, end: decl.loc.end.line, calls: [], uses: [], ...extra }
}

// classUnits are a class's methods; this.<method> inside one is a call.
function classUnits(body) {
  const cls = body.parent.id?.name ?? '(class)'
  const methods = body.body.filter((m) => m.type === 'MethodDefinition' && !m.computed && m.key.name)
  const units = methods.map((m) => unit(`${cls}.${m.key.name}`, m.value, m))
  const byKey = new Map(methods.map((m, i) => [m.key.name, units[i]]))
  for (const [i, m] of methods.entries()) {
    walk(m.value.body, (n) => {
      if (n.type === 'MemberExpression' && n.object.type === 'ThisExpression' && !n.computed && byKey.has(n.property.name)) {
        units[i].calls.push(byKey.get(n.property.name).name)
      }
    })
  }
  return units
}

function walk(node, visit) {
  if (!node || typeof node.type !== 'string') return
  visit(node)
  for (const [k, v] of Object.entries(node)) {
    if (k === 'parent') continue
    for (const c of Array.isArray(v) ? v : [v]) if (c && typeof c === 'object') walk(c, visit)
  }
}

// misplaced lists the units defined above their first caller, leaving out
// recursion and units the scope's own code needs, directly or through their
// callers, before that caller ends. A name declared twice is left out.
function misplaced(units) {
  const byName = new Map()
  const twice = new Set()
  for (const u of units) {
    if (byName.has(u.name)) twice.add(u.name)
    byName.set(u.name, u)
  }
  const callers = new Map()
  for (const u of units) {
    for (const c of new Set(u.calls)) {
      if (c === u.name || !byName.has(c) || twice.has(c)) continue
      if (!callers.has(c)) callers.set(c, [])
      callers.get(c).push(u)
    }
  }
  const needed = new Map(units.map((u) => [u.name, [...u.uses]]))
  for (const u of units) {
    if (!u.uses.length) continue
    for (const name of reached(byName, u.name)) needed.get(name)?.push(...u.uses)
  }
  const out = []
  for (const g of units) {
    const first = (callers.get(g.name) ?? [])
      .filter((c) => !reached(byName, g.name).has(c.name))
      .reduce((a, c) => (a && a.line <= c.line ? a : c), null)
    if (first && g.line < first.line && needed.get(g.name).every((line) => line > first.end)) out.push({ callee: g, caller: first })
  }
  return out
}

// reached is the set of units from calls, directly or through other units.
function reached(byName, from) {
  const seen = new Set()
  const stack = [from]
  while (stack.length) {
    for (const c of byName.get(stack.pop())?.calls ?? []) {
      if (!seen.has(c)) stack.push(c), seen.add(c)
    }
  }
  return seen
}
