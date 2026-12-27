// magicstrings.mjs finds strings that want a name. repeatedStrings reports
// prose and punctuated strings repeated in a file; magicStrings reports the
// short tokens (draft, in-progress) that are too common as words for that,
// where they are used as values, and the branch values of a switch.

const comparison = new Set(['==', '===', '!=', '!=='])
const valueContexts = new Set(['ArrayExpression', 'AssignmentExpression', 'CallExpression',
  'ConditionalExpression', 'ReturnStatement', 'SwitchCase', 'VariableDeclarator'])
const token = /^[\p{L}\p{N}_][\p{L}\p{N}_.:/-]*$/u

function declaredLiteral(node) {
  const p = node.parent
  return p.type === 'TSEnumMember' ||
    (p.type === 'VariableDeclarator' && p.id.type === 'Identifier' && /^[A-Z][A-Z0-9_]*$/.test(p.id.name))
}

function shortValue(node) {
  const p = node.parent
  return valueContexts.has(p.type)
    || (p.type === 'Property' && node === p.value)
    || (p.type === 'BinaryExpression' && comparison.has(p.operator))
}

// incidental is a string that names something rather than being a value of
// the program: a module path, a property name, a JSX attribute, a type or a
// directive.
function incidental(node) {
  const p = node.parent
  switch (p.type) {
    case 'ImportDeclaration':
    case 'ExportNamedDeclaration':
    case 'ExportAllDeclaration':
    case 'ImportExpression':
    case 'TSExternalModuleReference':
    case 'TSLiteralType':
    case 'JSXAttribute':
    case 'ExpressionStatement':
      return true
    case 'CallExpression':
      return p.callee.name === 'require'
    case 'Property':
      return p.key === node
    case 'MemberExpression':
      return p.property === node
  }
  return false
}

// shortest is the length, spaces around it aside, from which a repeated
// string is reported wherever it stands; a single word (a name, an id) and
// the usual media type are left to the check of short tokens.
const shortest = 10
const word = /^\w*$/
const usual = new Set(['application/json'])

export const repeatedStrings = {
  meta: { type: 'suggestion', schema: [{ type: 'object' }] },
  create(context) {
    const { minimum, allow = [] } = context.options[0]
    const allowed = new Set(allow)
    const groups = new Map()
    return {
      Literal(node) {
        if (typeof node.value !== 'string' || allowed.has(node.value) || declaredLiteral(node) || incidental(node)) return
        const text = node.value.trim()
        if (text.length >= shortest && !word.test(text) && !usual.has(text)) add(groups, text, node)
      },
      'Program:exit': () => reportGroups(context, groups, minimum),
    }
  },
}

export const magicStrings = {
  meta: { type: 'suggestion', schema: [{ type: 'object' }] },
  create(context) {
    const { minimum, allow = [] } = context.options[0]
    const allowed = new Set(allow)
    const groups = new Map()
    const candidate = (node) => typeof node?.value === 'string' && [...node.value.trim()].length >= 2
      && !allowed.has(node.value) && !declaredLiteral(node)
    function collect(node, inTemplate = false) {
      if (!candidate(node) || !shortValue(node)) return
      const text = node.value
      if (!inTemplate && !(token.test(text) && (text.length < 10 || /^\w+$/.test(text)))) return
      add(groups, text, node)
    }
    const script = {
      Literal: (node) => collect(node),
      SwitchStatement(node) {
        const literals = node.cases.map((c) => c.test).filter(candidate)
        const names = [...new Set(literals.map((n) => JSON.stringify(n.value)))].sort()
        if (names.length < 2) return
        const text = names.join(', ')
        context.report({
          node: literals[0],
          loc: { start: literals[0].loc.start, end: literals.at(-1).loc.end },
          message: `literal branch values ${text}; consider a string literal union or enum with named values`,
          data: { value: names.length, limit: 1, keyDetail: `choices:${text}` },
        })
      },
    }
    const parser = context.sourceCode.parserServices
    const template = context.sourceCode.ast.templateBody
    if (template && parser.defineTemplateBodyVisitor) {
      return parser.defineTemplateBodyVisitor({
        Literal: (node) => collect(node, true),
        'VElement:exit'(node) {
          if (node === template) reportGroups(context, groups, minimum)
        },
      }, script)
    }
    return { ...script, 'Program:exit': () => reportGroups(context, groups, minimum) }
  },
}

function add(groups, text, node) {
  const group = groups.get(text) ?? []
  group.push(node)
  groups.set(text, group)
}

// reportGroups reports each string seen often enough, once, over the lines
// from its first use to its last.
function reportGroups(context, groups, minimum) {
  for (const [text, nodes] of groups) {
    if (nodes.length < minimum) continue
    nodes.sort((a, b) => a.range[0] - b.range[0])
    reportRepeat(context, text, nodes[0], nodes.at(-1).loc.end.line, nodes.length, minimum)
  }
}

function reportRepeat(context, text, first, endLine, count, minimum) {
  const display = JSON.stringify(text)
  const end = endLine === first.loc.end.line ? first.loc.end : { line: endLine, column: 0 }
  context.report({
    node: first,
    loc: { start: first.loc.start, end },
    message: `string ${display} occurs ${count} times; use a named constant or enum member`,
    data: { value: count, limit: minimum - 1, keyDetail: `repeated:${display}`, fileLevel: true },
  })
}
