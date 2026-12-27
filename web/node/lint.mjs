// lint.mjs runs ESLint for codequality web. It reads a JSON spec on stdin
// ({project, cwd, files, rules, projectRules}), lints the files with an in-memory flat
// config built from the spec, and prints one JSON object on stdout: per file
// its findings (tool rule names, values from the rules' own data, the
// enclosing function), function spans, script-setup layout, exports and
// emitted events. Packages load from the project's node_modules, so nothing
// is installed or written into the project.
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { readFileSync } from 'node:fs'
import { collector, localRules } from './local.mjs'
import { engineRules } from './engine.mjs'

const spec = JSON.parse(readFileSync(0, 'utf8'))
const req = createRequire(join(spec.project, 'package.json'))

async function load(name, from = req) {
  const mod = await import(pathToFileURL(from.resolve(name)).href)
  return mod.default ?? mod
}

const { ESLint } = await import(pathToFileURL(req.resolve('eslint')).href)
const core = (await import(pathToFileURL(req.resolve('eslint/use-at-your-own-risk')).href)).builtinRules
const vue = await load('eslint-plugin-vue')
const vueParser = await load('vue-eslint-parser', createRequire(req.resolve('eslint-plugin-vue')))
const tseslint = await load('typescript-eslint')

const sources = { core: (n) => core.get(n), vue: (n) => vue.rules[n], ts: (n) => tseslint.plugin.rules[n] }
const plugin = { rules: { ...localRules } }
const ruleConfig = { 'q/spans': 'warn', 'q/layout': 'warn' }
const jsxRules = { 'q/spans': 'warn' }
for (const [tool, settings] of Object.entries(spec.rules)) {
  for (const e of engineRules(tool, settings)) {
    const id = `${tool}--${e.rule}`
    const found = e.local ? localRules[e.rule] : sources[e.from](e.rule)
    if (!found) throw new Error(`no rule ${e.from}/${e.rule}`)
    plugin.rules[id] = collector.wrap(tool, found, e.value)
    ruleConfig[`q/${id}`] = ['warn', ...e.options]
    if (e.jsx) jsxRules[`q/${id}`] = ruleConfig[`q/${id}`]
  }
}

// The project's own rules load under their namespace (acme/style-tokens is
// rule style-tokens of plugin acme); each module's default export is the rule.
// .tsx and .jsx files get the project rules, spans and built-in rules that support JSX.
const ALL = ['**/*.{ts,mts,js,mjs,vue,tsx,jsx}']
const projectPlugins = {}
const projectConfig = {}
for (const pr of spec.projectRules ?? []) {
  const [ns, name] = pr.name.split('/')
  const mod = await import(pathToFileURL(pr.module).href)
  const rule = mod.default ?? mod
  if (typeof rule?.create !== 'function') throw new Error(`project rule ${pr.name}: ${pr.module} does not export an ESLint rule (an object with create)`)
  projectPlugins[ns] ??= { rules: {} }
  projectPlugins[ns].rules[name] = collector.wrap(pr.name, rule, (d) => ({ value: Number(d.value ?? 1) || 1, limit: 0 }))
  projectConfig[pr.name] = { files: pr.files?.length ? pr.files : ALL, rules: { [pr.name]: ['warn', ...(pr.options ?? [])] } }
}

const eslint = new ESLint({
  cwd: spec.cwd,
  overrideConfigFile: true,
  errorOnUnmatchedPattern: false,
  overrideConfig: [
    { files: ['**/*.{ts,mts,js,mjs,vue}'], linterOptions: { reportUnusedDisableDirectives: 'off' } },
    // The TypeScript parser reads plain JavaScript too, and the typescript-eslint
    // rules (naming, no any) need its parser services on every file.
    { files: ['**/*.{ts,mts,js,mjs}'], languageOptions: { parser: tseslint.parser } },
    {
      files: ['**/*.vue'],
      plugins: { vue },
      processor: vue.processors['.vue'],
      languageOptions: { parser: vueParser, parserOptions: { parser: tseslint.parser, extraFileExtensions: ['.vue'] } },
    },
    { files: ['**/*.{tsx,jsx}'], linterOptions: { reportUnusedDisableDirectives: 'off' } },
    { files: ['**/*.{tsx,jsx}'], languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } } },
    { files: ['**/*.{ts,mts,js,mjs,vue}'], plugins: { q: plugin }, rules: ruleConfig },
    { files: ['**/*.{tsx,jsx}'], plugins: { q: plugin }, rules: jsxRules },
    { files: ALL, plugins: projectPlugins },
    ...Object.values(projectConfig),
  ],
})

const results = await eslint.lintFiles(spec.files)
const out = { files: [], errors: [] }
for (const r of results) {
  for (const m of r.messages) if (m.fatal) out.errors.push({ file: r.filePath, line: m.line, message: m.message })
  out.files.push(collector.fileResult(r.filePath, r.source ?? readFileSync(r.filePath, 'utf8')))
}
process.stdout.write(JSON.stringify(out))
