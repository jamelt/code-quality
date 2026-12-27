// local.mjs collects what the wrapped rules report, file by file, lists this
// runner's own rules, and holds those that only record facts: function spans, comments, exports and the
// order of sections in <script setup>. Function names are resolved after linting,
// when every function of the file has been seen.
import { magicStrings, repeatedStrings } from './magicstrings.mjs'
import { cognitive } from './cognitive.mjs'
import { commentedcode } from './commentedcode.mjs'
import { checks } from './checks.mjs'
import { calleeName, classify, nameOf } from './names.mjs'

const files = new Map()

function state(filename) {
  let s = files.get(filename)
  if (!s) {
    s = { reports: [], funcs: [], setups: new Set(), exports: [], stores: false, layout: [], hasSetup: false, comments: [] }
    files.set(filename, s)
  }
  return s
}

function enclosingFunction(node) {
  for (let n = node; n; n = n.parent) if (/Function/.test(n.type)) return n
  return null
}

function format(rule, d) {
  const text = d.message ?? rule.meta?.messages?.[d.messageId] ?? d.messageId ?? ''
  return text.replace(/\{\{\s*([\w.]+)\s*\}\}/g, (_, k) => String(d.data?.[k] ?? ''))
}

// collector wraps engine rules so their reports are kept with structured
// values, and builds each file's result once linting is done.
export const collector = {
  wrap(tool, rule, value) {
    return {
      ...rule,
      create(context) {
        const s = state(context.filename)
        const ctx = Object.create(context, {
          report: {
            value(d) {
              const loc = d.loc?.start ? d.loc : d.node?.loc ?? { start: d.loc, end: d.loc }
              s.reports.push({ tool, loc, fn: d.node ? enclosingFunction(d.node) : null, node: d.node, ...value(d.data ?? {}, loc), message: format(rule, d) })
              context.report(d)
            },
          },
        })
        return rule.create(ctx)
      },
    }
  },

  fileResult(filename, source) {
    const s = state(filename)
    const names = funcNames(s.funcs)
    const spans = s.funcs.map((n) => ({ name: names.get(n), line: n.loc.start.line, endLine: n.loc.end.line }))
    const reports = keepDeepest(s.reports).filter((r) => !storeBody(r, s))
    const findings = reports.map((r) => ({
      rule: r.tool, line: r.loc.start.line, endLine: r.loc.end?.line ?? r.loc.start.line,
      func: r.fileLevel ? '' : functionAt(r, names, spans), value: r.value, limit: r.limit, message: r.message, keyDetail: r.keyDetail,
    }))
    return {
      file: filename, lines: source.split('\n').length, findings, funcs: spans,
      exports: s.exports, stores: s.stores, layout: s.hasSetup ? s.layout : null, comments: s.comments,
    }
  },
}

// bodyMetrics measure a function as a whole; a Pinia setup store's function
// is the store's body, as <script setup> is a component's, so they skip it
// (the functions inside it are still measured).
const bodyMetrics = new Set(['funlen', 'gocognit', 'gocyclo', 'commentdensity'])

function storeBody(r, s) {
  if (!bodyMetrics.has(r.tool)) return false
  const fn = r.fn ?? s.funcs.filter((f) => f.loc.start.line === r.loc.start.line).pop()
  return s.setups.has(fn) && (r.node === fn || !r.node)
}

// funcNames gives each function a stable name; repeats get #2, #3 in order.
function funcNames(nodes) {
  const out = new Map()
  const seen = new Map()
  for (const n of nodes) {
    const base = nameOf(n)
    const k = (seen.get(base) ?? 0) + 1
    seen.set(base, k)
    out.set(n, k === 1 ? base : `${base}#${k}`)
  }
  return out
}

function functionAt(report, names, spans) {
  return report.fn ? names.get(report.fn) ?? '' : innermost(spans, report.loc.start.line)
}

function innermost(spans, line) {
  let best = null
  for (const s of spans) {
    if (s.line <= line && line <= s.endLine && (!best || s.line >= best.line)) best = s
  }
  return best ? best.name : ''
}

// keepDeepest drops a nesting report when a deeper one sits inside it, so a
// nested chain is one finding at its deepest level.
function keepDeepest(reports) {
  const nest = reports.filter((r) => r.tool === 'nestif')
  return reports.filter((r) => r.tool !== 'nestif' || !nest.some((o) => o !== r && inside(o.node, r.node)))
}

function inside(inner, outer) {
  return inner && outer && inner.range[0] >= outer.range[0] && inner.range[1] <= outer.range[1] && inner !== outer
}

const spans = {
  meta: { type: 'suggestion', schema: [] },
  create(context) {
    const s = state(context.filename)
    return {
      Program() {
        const sc = context.sourceCode
        for (const c of sc.getAllComments()) {
          const { line, column } = c.loc.start
          s.comments.push({ line, text: c.value, code: sc.lines[line - 1].slice(0, column) })
        }
      },
      ':function'(node) {
        s.funcs.push(node)
        if (node.parent?.type === 'CallExpression' && calleeName(node.parent) === 'defineStore') s.setups.add(node)
      },
      ExportNamedDeclaration(node) {
        const d = node.declaration
        if (d?.id?.name) s.exports.push(d.id.name)
        for (const v of d?.declarations ?? []) if (v.id.name) s.exports.push(v.id.name)
        for (const sp of node.specifiers ?? []) s.exports.push(sp.exported.name ?? sp.exported.value)
      },
      'CallExpression[callee.name="defineStore"]'() {
        s.stores = true
      },
    }
  },
}

const layout = {
  meta: { type: 'suggestion', schema: [] },
  create(context) {
    const s = state(context.filename)
    return {
      Program(node) {
        if (!context.filename.endsWith('.vue') || !/<script[^>]*\bsetup\b/.test(context.sourceCode.text)) return
        s.hasSetup = true
        for (const st of node.body) {
          const section = classify(st)
          if (s.layout[s.layout.length - 1]?.section !== section) s.layout.push({ section, line: st.loc.start.line })
        }
      },
    }
  },
}

export const localRules = { spans, layout, gocognit: cognitive, commentedcode, magicstrings: magicStrings, repeatedstrings: repeatedStrings, ...checks }
