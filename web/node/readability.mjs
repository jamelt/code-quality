// readability.mjs holds the Clean Code readability rules the Go checker
// defines (rules/swallowed.go, condition.go, size.go): swallowed errors,
// long and negated conditions, and class size. Messages match the Go ones;
// noise comments and file size are judged on the Go side.

const schema = [{ type: 'object', additionalProperties: true }]

const conditionTests = new Set(['IfStatement', 'WhileStatement', 'DoWhileStatement', 'ForStatement', 'ConditionalExpression'])

// swallowed reports a catch block that is empty or only continues, and a
// promise .catch() whose handler does nothing.
export const swallowed = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const advice = '; rethrow it, handle it, or log why it does not matter'
    return {
      CatchClause(node) {
        const how = droppedBy(node.body)
        if (how) context.report({ node, message: `the error is dropped by ${how}${advice}` })
      },
      'CallExpression[callee.property.name="catch"]'(node) {
        const fn = node.arguments[0]
        if (/Function/.test(fn?.type ?? '') && fn.body.type === 'BlockStatement' && !fn.body.body.length) {
          context.report({ node, message: `the error is dropped by an empty .catch() handler${advice}` })
        }
      },
    }
  },
}

function droppedBy(block) {
  if (!block.body.length) return 'an empty catch block'
  if (block.body.length === 1 && block.body[0].type === 'ContinueStatement') return 'a catch block that only continues'
  return ''
}

// condition reports conditions with more && and || than the limit.
export const condition = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const limit = context.options[0]?.limit ?? 3
    return {
      [[...conditionTests].join(',')](node) {
        const ops = node.test ? boolOperators(node.test) : 0
        if (ops > limit) {
          context.report({ node: node.test, message: `${ops} boolean operators`, data: { value: ops, limit } })
        }
      },
    }
  },
}

function boolOperators(node) {
  if (!node || typeof node.type !== 'string' || /Function/.test(node.type)) return 0
  let n = node.type === 'LogicalExpression' && node.operator !== '??' ? 1 : 0
  for (const [k, v] of Object.entries(node)) {
    if (k === 'parent') continue
    for (const c of Array.isArray(v) ? v : [v]) if (c && typeof c === 'object') n += boolOperators(c)
  }
  return n
}

const negativeWords = new Set(['not', 'no', 'non', 'never', 'disabled', 'without'])

function negativeName(name) {
  return name
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .some((w) => negativeWords.has(w))
}

// negation reports a negated condition with an else, and the negation of a
// negative name (a double negative).
export const negation = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const report = (node, message) => context.report({ node, message })
    return {
      IfStatement(node) {
        if (node.alternate && node.alternate.type !== 'IfStatement' && isNot(node.test)) {
          report(node, 'a negated condition with an else; swap the branches and drop the negation')
        }
      },
      ConditionalExpression(node) {
        if (isNot(node.test)) report(node, 'a negated condition with an else; swap the branches and drop the negation')
      },
      'UnaryExpression[operator="!"]'(node) {
        const name = nameOf(node.argument)
        if (name && negativeName(name)) report(node, `negating ${name} is a double negative; give it a positive name`)
      },
    }
  },
}

function isNot(node) {
  return node?.type === 'UnaryExpression' && node.operator === '!'
}

function nameOf(node) {
  const n = node?.type === 'CallExpression' ? node.callee : node
  if (n?.type === 'Identifier') return n.name
  if (n?.type === 'MemberExpression' && !n.computed) return n.property.name
  return ''
}

// typesize reports classes with more methods than the limit.
export const typesize = {
  meta: { type: 'suggestion', schema },
  create(context) {
    const limit = context.options[0]?.limit ?? 20
    return {
      ClassBody(node) {
        const n = node.body.filter((m) => m.type === 'MethodDefinition' && m.kind !== 'constructor').length
        if (n > limit) context.report({ node: node.parent, message: `${n} methods`, data: { value: n, limit } })
      },
    }
  },
}
