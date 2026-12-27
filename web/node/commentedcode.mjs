// commentedcode.mjs finds code left commented out. A block is one /* */
// comment, or the // comments on adjacent lines; it is code when it parses,
// as written or with its braces closed, a line of it ends like code and it
// does something.
// Doc comments are not read.

// continuation ends a line that goes on: a semicolon would break it.
const continuation = /[;{}(,[&|+\-*/=.?:<>!]$/

// actions are the expressions that do something as a statement of their
// own; a line that is only arithmetic or a name (read-only, user.name,
// stores/cart-store.ts) is prose until it does.
const actions = new Set(['AssignmentExpression', 'CallExpression', 'NewExpression', 'AwaitExpression', 'UpdateExpression', 'YieldExpression', 'ChainExpression'])

// punctuated text shows code punctuation of its own. An expression or a
// declaration without it can be two words of prose that happen to parse
// (await approval, new tab, let go), so those need it. Other statements
// are code as they are: an import, an export, a return or a throw.
const punctuated = /[()=[\]]|\+\+|--/

const needsPunctuation = new Set(['ExpressionStatement', 'VariableDeclaration'])

// parse gives the statements of text, or null when it is not a program.
function parse(text, parser) {
  const options = { ecmaVersion: 'latest', sourceType: 'module', range: true, loc: true }
  try {
    return ('parse' in parser ? parser.parse(text, options) : parser.parseForESLint(text, options).ast).body
  } catch {
    return null
  }
}

// statementLike reports whether text with a ; added parses as one statement
// that acts: an import, export, return or throw, or a punctuated
// assignment, call or declaration.
function statementLike(text, parser) {
  const body = parse(text + ';', parser)
  const st = body?.length === 1 ? body[0] : null
  if (!st || st.type === 'LabeledStatement') return false
  if (!needsPunctuation.has(st.type)) return true
  if (!punctuated.test(text)) return false
  return st.type === 'VariableDeclaration' || actions.has(st.expression.type)
}

// written is a comment's text, with the ; that code written without
// semicolons leaves off a line that is a statement on its own.
function written(comment, parser) {
  const text = comment.value.trim()
  const add = comment.type === 'Line' && text && !continuation.test(text) && statementLike(text, parser)
  return add ? comment.value.trimEnd() + ';' : comment.value
}

// balanced closes the braces a commented-out piece of a block leaves open,
// and opens those it only closes.
function balanced(text) {
  let open = 0
  let missing = 0
  for (const ch of text) {
    if (ch === '{') open++
    else if (ch === '}' && open) open--
    else if (ch === '}') missing++
  }
  return '{'.repeat(missing) + text + '\n' + '}'.repeat(open)
}

const names = new Set(['string', 'number'])

// idle are the statements that read the same in prose as in code: a label
// (note: ...), a bare jump, return or throw of at most a name, and a lone
// name, string, number, signed word (a list item) or comma list.
function idle(st) {
  switch (st.type) {
    case 'EmptyStatement':
    case 'LabeledStatement':
    case 'BreakStatement':
    case 'ContinueStatement':
      return true
    case 'ReturnStatement':
    case 'ThrowStatement':
      return !st.argument || st.argument.type === 'Identifier'
    case 'ExpressionStatement':
      return idleExpression(st.expression)
  }
  return false
}

function idleExpression(e) {
  if (e.type === 'Literal') return names.has(typeof e.value)
  if (e.type === 'UnaryExpression') return e.operator === '-' || e.operator === '+'
  return e.type === 'Identifier' || e.type === 'SequenceExpression'
}

// example opens prose that goes on to quote code, and would itself parse:
// e.g. foo(bar); reads as e.g.foo(bar).
const example = /^\s*(e\.g|i\.e)\./i

// program is the statements of a block's text and the source they are in,
// with braces closed when it does not parse as written.
function program(text, parser) {
  for (const source of [text, balanced(text)]) {
    const body = parse(source, parser)
    if (body) return { source, body }
  }
  return null
}

// lineEnd is a line that ends as code does: on a ; or a brace, with or
// without a note after it. A sentence with code in it does not.
const lineEnd = /[;{}][ \t]*(\/\/.*)?$/m

// members is a list of name: type; lines, the body of a type left commented
// out; one such line alone reads as a note.
const members = (body) => body.length > 1 && body.every((st) => st.type === 'LabeledStatement')

// isCode reports whether a block's text is code. Braces and semicolons
// alone are no code.
function isCode(text, parser) {
  if (!lineEnd.test(text) || /^[\s{};]*$/.test(text) || example.test(text)) return false
  const body = parse(text, parser) ?? parse(balanced(text), parser)
  return Boolean(body) && (members(body) || body.some((st) => !idle(st)))
}

// blocks groups the comments: a // comment joins the block above it when it
// is alone on the next line.
function blocks(sourceCode) {
  const out = []
  for (const c of sourceCode.getAllComments()) {
    const last = out.at(-1)?.at(-1)
    const joins = c.type === 'Line' && last?.type === 'Line' && c.loc.start.line === last.loc.end.line + 1
      && !sourceCode.lines[c.loc.start.line - 1].slice(0, c.loc.start.column).trim()
    if (joins) out.at(-1).push(c)
    else if (c.type === 'Line' || (c.type === 'Block' && !c.value.startsWith('*'))) out.push([c])
  }
  return out
}

export const commentedcode = {
  meta: { type: 'suggestion', schema: [] },
  create(context) {
    const parser = context.languageOptions.parserOptions?.parser ?? context.languageOptions.parser
    return {
      'Program:exit'() {
        for (const block of blocks(context.sourceCode)) {
          if (!isCode(block.map((c) => written(c, parser)).join('\n'), parser)) continue
          context.report({ loc: { start: block[0].loc.start, end: block.at(-1).loc.end }, message: 'commented-out code; delete it' })
        }
      },
    }
  },
}
