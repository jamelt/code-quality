// checks.mjs holds the rules no published plugin covers the Go way: else
// after a branch that leaves, flag parameters, doc comments that restate a
// name, comment-heavy function bodies, event names that are not past tense,
// and, from stepdown.mjs and readability.mjs, functions above their first
// caller, swallowed errors, long and negated conditions and class size.

import { stepdown } from './stepdown.mjs'
import { swallowed, condition, negation, typesize } from './readability.mjs'

const schema = [{ type: 'object', additionalProperties: true }]

const leavers = { ReturnStatement: 'return', ThrowStatement: 'throw', ContinueStatement: 'continue', BreakStatement: 'break' }

// leaves names how a branch leaves the surrounding flow, or '' when it falls
// through.
function leaves(st) {
  const last = st?.type === 'BlockStatement' ? st.body[st.body.length - 1] : st
  return leavers[last?.type] ?? ''
}

// earlyreturn is Go's rule: an else (or else if) after a branch that already
// left (drop the else and outdent), and an else that leaves while the if
// branch carries on (invert the condition and leave early).
const earlyreturn = {
  meta: { type: 'suggestion', schema },
  create(context) {
    return {
      IfStatement(node) {
        if (!node.alternate) return
        const how = leaves(node.consequent)
        if (how) {
          context.report({ node, message: `the if branch ends in ${how}; drop the else and outdent its block` })
          return
        }
        const els = node.alternate.type === 'IfStatement' ? '' : leaves(node.alternate)
        if (els) context.report({ node, message: `the else branch ends in ${els}; invert the condition and ${els} early` })
      },
    }
  },
}

function isBooleanParam(p, documented) {
  if (p.type === 'Identifier') return p.typeAnnotation?.typeAnnotation?.type === 'TSBooleanKeyword' || documented.has(p.name)
  return p.type === 'AssignmentPattern' && p.left.type === 'Identifier' && typeof p.right.value === 'boolean'
}

function paramName(p) {
  return p.type === 'Identifier' ? p.name : p.left.name
}

// documentedBooleans are the parameters a JSDoc comment types as boolean,
// which is all plain JavaScript says about them.
function documentedBooleans(fn, sourceCode) {
  let owner = fn
  while (['VariableDeclarator', 'VariableDeclaration', 'Property', 'MethodDefinition', 'ExportNamedDeclaration', 'ExportDefaultDeclaration'].includes(owner.parent?.type)) owner = owner.parent
  const doc = sourceCode.getCommentsBefore(owner).filter((c) => c.type === 'Block' && c.value.startsWith('*')).pop()
  return new Set([...(doc?.value ?? '').matchAll(/@param\s+\{\s*boolean\s*\}\s+\[?(\w+)/g)].map((m) => m[1]))
}

// tests are the node types whose test (or discriminant) decides a branch.
const tests = new Set(['IfStatement', 'ConditionalExpression', 'WhileStatement', 'DoWhileStatement', 'ForStatement', 'SwitchCase'])

// branchesOn reports whether a use of the parameter decides a branch: it is
// (through !, && and ||) the test of an if, ?:, loop or case, or the value
// a switch dispatches on.
function branchesOn(id) {
  let n = id
  while ((n.parent.type === 'UnaryExpression' && n.parent.operator === '!') || n.parent.type === 'LogicalExpression') n = n.parent
  const p = n.parent
  return (tests.has(p.type) && p.test === n) || (p.type === 'SwitchStatement' && p.discriminant === n)
}

const flagparam = {
  meta: { type: 'suggestion', schema },
  create(context) {
    return {
      ':function'(fn) {
        const documented = documentedBooleans(fn, context.sourceCode)
        for (const v of context.sourceCode.getDeclaredVariables(fn)) {
          const def = v.defs[0]
          const p = fn.params.find((x) => x === def?.name || x.left === def?.name)
          if (!p || !isBooleanParam(p, documented) || !v.references.some((r) => branchesOn(r.identifier))) continue
          context.report({ node: p, message: `"${paramName(p)}" is a flag the function branches on: split the function or let the caller decide` })
        }
      },
    }
  },
}

const stop = new Set('a an the this that of for to and or in on is are be it its by with from returns return value given new get gets set sets'.split(' '))

function words(text) {
  return text
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter((w) => w && !stop.has(w))
    .map((w) => w.replace(/(ies|es|s)$/, ''))
}

function declName(node) {
  const d = node.type === 'ExportNamedDeclaration' ? node.declaration : node
  if (d?.id?.name) return d.id.name
  return d?.declarations?.[0]?.id?.name ?? null
}

const restatedoc = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const check = (node) => {
      const name = declName(node)
      const doc = context.sourceCode.getCommentsBefore(node).filter((c) => c.type === 'Block' && c.value.startsWith('*')).pop()
      if (!name || !doc) return
      const text = doc.value.split('\n').filter((l) => !/^\s*\*?\s*@/.test(l)).join(' ')
      const said = words(text)
      const known = new Set(words(name))
      if (said.length > 0 && said.every((w) => known.has(w))) {
        context.report({ loc: doc.loc, message: `the doc comment only restates "${name}": say why, or delete it` })
      }
    }
    return { 'Program > FunctionDeclaration': check, 'Program > VariableDeclaration': check, 'Program > ExportNamedDeclaration': check }
  },
}

const commentdensity = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const max = context.options[0]?.limit ?? 6
    return {
      ':function:exit'(fn) {
        if (fn.body.type !== 'BlockStatement') return
        const [from, to] = fn.body.range
        let lines = 0
        for (const c of context.sourceCode.getAllComments()) {
          if (c.range[0] > from && c.range[1] < to) lines += c.loc.end.line - c.loc.start.line + 1
        }
        if (lines > max) {
          context.report({ node: fn, message: `${lines} comment lines in one function body (limit ${max})`, data: { value: lines, limit: max } })
        }
      },
    }
  },
}

function eventNames(call) {
  const arg = call.arguments[0]
  if (arg?.type === 'ArrayExpression') return arg.elements.filter((e) => typeof e?.value === 'string').map((e) => ({ name: e.value, node: e }))
  const lit = (call.typeArguments ?? call.typeParameters)?.params?.[0]
  const out = []
  for (const m of lit?.type === 'TSTypeLiteral' ? lit.members : []) {
    if (m.type === 'TSPropertySignature') out.push({ name: m.key.name ?? m.key.value, node: m })
    const t = m.type === 'TSCallSignatureDeclaration' ? m.params[0]?.typeAnnotation?.typeAnnotation : null
    if (t?.type === 'TSLiteralType' && typeof t.literal.value === 'string') out.push({ name: t.literal.value, node: m })
  }
  return out
}

function pastTense(name, allow) {
  if (name.startsWith('update:') || allow.includes(name)) return true
  const last = name.split(/[-:]|(?=[A-Z])/).pop().toLowerCase()
  return last.endsWith('ed') || allow.includes(last)
}

const emits = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const allow = context.options[0]?.allow ?? []
    return {
      'CallExpression[callee.name="defineEmits"]'(call) {
        for (const ev of eventNames(call)) {
          if (!pastTense(ev.name, allow)) context.report({ node: ev.node, message: `event "${ev.name}" is not past tense (e.g. "saved", "closed")` })
        }
      },
    }
  },
}

export const checks = { earlyreturn, flagparam, restatedoc, commentdensity, emits, stepdown, swallowed, condition, negation, typesize }
