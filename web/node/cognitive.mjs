// cognitive.mjs measures cognitive complexity, the measure gocognit uses for
// Go, from its published definition (G. Ann Campbell, "Cognitive Complexity",
// SonarSource): an if, ?:, switch, loop and catch add 1 plus the depth they
// are nested at; else and else if add 1; break and continue to a label add 1;
// each run of like && or || adds 1. ?? and ?. add nothing. As gocognit does
// for function literals, a function inside another counts into it, its body
// one level deeper, and is not reported itself. A Pinia setup store's body is
// the store, as <script setup> is a component, so the functions in it are
// each measured and the body is not.

import { calleeName } from './names.mjs'

const functions = new Set(['FunctionDeclaration', 'FunctionExpression', 'ArrowFunctionExpression'])
const joins = new Set(['&&', '||'])

const isJoin = (node) => node.type === 'LogicalExpression' && joins.has(node.operator)

// run lists a chain of && and || in reading order: its operators and the
// expressions between them. Parentheses do not show in the tree, so they do
// not break a chain; any other expression (!, a call, ??) does.
function run(node, operators = [], operands = []) {
  if (!isJoin(node)) {
    operands.push(node)
    return { operators, operands }
  }
  run(node.left, operators, operands)
  operators.push(node.operator)
  return run(node.right, operators, operands)
}

// structures score a node and say how deep each of its parts is. Each takes
// the walk ({add, visit, children}), the node and its depth.
const structures = {
  IfStatement(walk, node, depth) {
    walk.add(1 + depth)
    branches(walk, node, depth)
  },
  ConditionalExpression(walk, node, depth) {
    walk.add(1 + depth)
    walk.visit(node.test, depth)
    walk.visit(node.consequent, depth + 1)
    walk.visit(node.alternate, depth + 1)
  },
  SwitchStatement(walk, node, depth) {
    walk.add(1 + depth)
    walk.visit(node.discriminant, depth)
    for (const c of node.cases) walk.visit(c, depth + 1)
  },
  ForStatement: loop,
  ForInStatement: loop,
  ForOfStatement: loop,
  WhileStatement: loop,
  DoWhileStatement: loop,
  CatchClause: loop,
  BreakStatement: jump,
  ContinueStatement: jump,
  LogicalExpression(walk, node, depth) {
    if (!isJoin(node)) {
      walk.children(node, depth)
      return
    }
    const { operators, operands } = run(node)
    walk.add(operators.filter((op, i) => op !== operators[i - 1]).length)
    for (const operand of operands) walk.visit(operand, depth)
  },
}

// branches walks an if: its else and else if add 1 each and no depth of
// their own, and what they hold is as deep as the if branch.
function branches(walk, node, depth) {
  walk.visit(node.test, depth)
  walk.visit(node.consequent, depth + 1)
  if (!node.alternate) return
  walk.add(1)
  if (node.alternate.type === 'IfStatement') branches(walk, node.alternate, depth)
  else walk.visit(node.alternate, depth + 1)
}

// loop also scores a catch clause: the body is one deeper, the head is not.
function loop(walk, node, depth) {
  walk.add(1 + depth)
  deeperBody(walk, node, depth)
}

function deeperBody(walk, node, depth) {
  walk.children(node, depth, (child) => (child === node.body ? depth + 1 : depth))
}

function jump(walk, node) {
  if (node.label) walk.add(1)
}

// Walk adds up the score of the nodes it visits; keys are the parser's child
// keys by node type.
class Walk {
  total = 0

  constructor(keys) {
    this.keys = keys
  }

  add(n) {
    this.total += n
  }

  visit(node, depth) {
    if (!node || isStore(node)) return
    const structure = functions.has(node.type) ? deeperBody : structures[node.type]
    if (structure) structure(this, node, depth)
    else this.children(node, depth)
  }

  children(node, depth, depthOf = () => depth) {
    for (const key of this.keys[node.type] ?? []) {
      for (const child of [node[key]].flat()) if (child) this.visit(child, depthOf(child))
    }
  }
}

function score(fn, keys) {
  const walk = new Walk(keys)
  walk.children(fn, 0)
  return walk.total
}

function isStore(node) {
  return functions.has(node.type) && node.parent?.type === 'CallExpression' && calleeName(node.parent) === 'defineStore'
}

// scoredAlone reports whether fn has a score of its own: no function is
// around it, or only a setup store's.
function scoredAlone(fn) {
  if (isStore(fn)) return false
  let outer = fn.parent
  while (outer && !functions.has(outer.type)) outer = outer.parent
  return !outer || isStore(outer)
}

// mainToken is where a function's finding points: an arrow, the key of a
// method or object member, a declaration's name, else the function keyword.
function mainToken(fn, sourceCode) {
  if (fn.type === 'ArrowFunctionExpression') return sourceCode.getTokenBefore(fn.body, (t) => t.value === '=>')
  const p = fn.parent
  if ((p.type === 'Property' && p.value === fn) || p.type === 'MethodDefinition') return p.key
  if (fn.type === 'FunctionDeclaration' && fn.id) return fn.id
  return sourceCode.getFirstToken(fn, (t) => t.value === 'function')
}

export const cognitive = {
  meta: { type: 'suggestion', schema: [{ type: 'object' }] },
  create(context) {
    const { limit } = context.options[0]
    const sc = context.sourceCode
    return {
      ':function'(fn) {
        if (!scoredAlone(fn)) return
        const value = score(fn, sc.visitorKeys)
        if (value <= limit) return
        context.report({ node: fn, loc: mainToken(fn, sc).loc, message: 'cognitive complexity', data: { value } })
      },
    }
  },
}
