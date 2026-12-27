// engine.mjs maps each codequality rule to the ESLint rules that implement
// it: where the rule comes from, its options, and how to read the value and
// limit from the data the rule reports with. A local rule is one of this
// runner's own.

const one = () => ({ value: 1, limit: 0 })

// namingOptions follow the usual convention: camelCase values, PascalCase types.
// Object and type properties are left alone: API payloads keep their casing.
const namingOptions = [
  { selector: 'default', format: ['camelCase'], leadingUnderscore: 'allow', trailingUnderscore: 'allow' },
  { selector: 'variable', format: ['camelCase', 'PascalCase', 'UPPER_CASE'], leadingUnderscore: 'allow' },
  { selector: 'function', format: ['camelCase', 'PascalCase'] },
  { selector: 'typeLike', format: ['PascalCase'] },
  { selector: 'enumMember', format: ['camelCase', 'PascalCase', 'UPPER_CASE'] },
  { selector: 'import', format: null },
  {
    selector: ['objectLiteralProperty', 'objectLiteralMethod', 'typeProperty', 'typeMethod', 'classProperty'],
    format: null,
  },
  { selector: 'default', modifiers: ['requiresQuotes'], format: null },
]

// mndOptions follow go-mnd: 0 and 1 (and -1) are fine, and so are numbers
// that a declaration, default, enum, type or array index already names.
const mndOptions = {
  ignore: [0, 1, -1], ignoreArrayIndexes: true, ignoreDefaultValues: true, ignoreClassFieldInitialValues: true,
  ignoreEnums: true, ignoreNumericLiteralTypes: true, ignoreReadonlyClassProperties: true, ignoreTypeIndexes: true,
}

// engineRules lists the engine rules behind the tool rule named tool.
export function engineRules(tool, s) {
  switch (tool) {
    case 'gocognit':
      return [{ local: true, rule: tool, options: [s], value: (d) => ({ value: d.value, limit: s.limit }) }]
    case 'gocyclo':
      return [{ from: 'core', rule: 'complexity', options: [s.limit], value: (d) => ({ value: d.complexity, limit: s.limit }) }]
    case 'funlen':
      return [
        {
          from: 'core', rule: 'max-lines-per-function',
          options: [{ max: s.lines, skipComments: true, skipBlankLines: true, IIFEs: true }],
          value: (d) => ({ value: d.lineCount, limit: s.lines }),
        },
        { from: 'core', rule: 'max-statements', options: [s.statements], value: (d) => ({ value: d.count, limit: s.statements }) },
      ]
    case 'nestif':
      return [{ from: 'core', rule: 'max-depth', options: [s.limit - 1], value: (d) => ({ value: d.depth, limit: s.limit }) }]
    case 'signature':
      return [{ from: 'core', rule: 'max-params', options: [s.limit], value: (d) => ({ value: d.count, limit: s.limit }) }]
    case 'commentedcode':
      return [{ local: true, rule: tool, options: [], value: (_d, loc) => ({ value: loc.end.line - loc.start.line + 1, limit: 0 }) }]
    case 'noany':
      return [{ from: 'ts', rule: 'no-explicit-any', options: [], value: one }]
    case 'naming':
      return [{ from: 'ts', rule: 'naming-convention', options: namingOptions, value: one }]
    case 'apistyle':
      return [{ from: 'vue', rule: 'component-api-style', options: [['script-setup']], value: one }]
    case 'blocklang':
      return [{ from: 'vue', rule: 'block-lang', options: [blockLang(s)], value: one }]
    case 'scopedstyle':
      return [{ from: 'vue', rule: 'enforce-style-attribute', options: [{ allow: ['scoped'] }], value: one }]
    case 'props':
      return [{ from: 'vue', rule: 'max-props', options: [{ maxProps: s.limit }], value: (d) => ({ value: Number(d.propCount ?? d.count ?? 0), limit: s.limit }) }]
    case 'magicstrings':
      return [
        { local: true, rule: 'repeatedstrings', options: [s], value: stringMetric, jsx: true },
        { local: true, rule: tool, options: [s], value: stringMetric, jsx: true },
      ]
    case 'mnd':
      return [{ from: 'ts', rule: 'no-magic-numbers', options: [mndOptions], value: one }]
    case 'filesize':
      return [
        {
          from: 'core', rule: 'max-lines', options: [{ max: s.lines, skipBlankLines: true, skipComments: true }],
          value: (d) => ({ value: Number(d.actual), limit: s.lines }),
        },
      ]
    case 'earlyreturn':
    case 'flagparam':
    case 'restatedoc':
    case 'commentdensity':
    case 'emits':
    case 'stepdown':
    case 'swallowed':
    case 'condition':
    case 'negation':
    case 'typesize':
      return [{ local: true, rule: tool, options: [s], value: (d) => ({ value: d.value ?? 1, limit: d.limit ?? 0 }) }]
  }
  return []
}

function stringMetric({ value, limit, keyDetail, fileLevel }) {
  return { value, limit, keyDetail, fileLevel }
}

function blockLang(s) {
  const out = {}
  for (const block of ['script', 'template', 'style']) if (s[block]) out[block] = { lang: s[block] }
  return out
}
