// names.mjs names functions for findings and sorts <script setup>
// statements into the sections the view-layout rule orders.

const lifecycle = /^on(Before)?(Mount|Mounted|Update|Updated|Unmount|Unmounted|Activated|Deactivated|ErrorCaptured|ServerPrefetch|RenderTracked|RenderTriggered)$/
const macros = /^(defineProps|defineEmits|defineModel|defineSlots|defineOptions|withDefaults)$/
const state = /^(ref|reactive|shallowRef|shallowReactive|toRef|toRefs|readonly|customRef|useTemplateRef|inject)$/

export function calleeName(call) {
  const c = call.callee
  if (c?.type === 'Identifier') return c.name
  if (c?.type === 'MemberExpression') return c.property.name ?? ''
  return ''
}

function keyName(key) {
  return String(key?.name ?? key?.value ?? '?')
}

// localName is the function's own name, or how it is used when it has none:
// "watch()" for a callback passed to watch.
function localName(fn) {
  if (fn.id?.name) return fn.id.name
  const p = fn.parent
  switch (p?.type) {
    case 'VariableDeclarator':
      return p.id.name ?? '(anonymous)'
    case 'MethodDefinition':
    case 'PropertyDefinition':
      return className(p) + keyName(p.key)
    case 'Property':
      return keyName(p.key)
    case 'AssignmentExpression':
      return p.left.type === 'MemberExpression' ? keyName(p.left.property) : p.left.name ?? '(anonymous)'
    case 'CallExpression':
    case 'NewExpression':
      return callbackName(fn, p)
  }
  return '(anonymous)'
}

// callbackName names a function passed to a call by what it belongs to: the
// variable the call initialises (const total = computed(() => ...) is
// "total"), or what a watcher watches ("watch(props.id)"). Positions are
// avoided so names survive edits elsewhere in the file.
function callbackName(fn, call) {
  const callee = calleeName(call) || 'call'
  const owner = call.parent
  if (owner?.type === 'VariableDeclarator' && owner.id.name) return owner.id.name
  const source = call.arguments[0]
  if (/^watch/.test(callee) && source && source !== fn) return `${callee}(${describe(source)})`
  return `${callee}()`
}

function describe(node, depth = 0) {
  if (!node || depth > 4) return '…'
  switch (node.type) {
    case 'Identifier':
      return node.name
    case 'MemberExpression':
      return `${describe(node.object, depth + 1)}.${node.property.name ?? '…'}`
    case 'ArrowFunctionExpression':
      return node.body.type === 'BlockStatement' ? '…' : describe(node.body, depth + 1)
    case 'ArrayExpression':
      return `[${node.elements.map((e) => describe(e, depth + 1)).join(', ')}]`
    case 'CallExpression':
      return `${describe(node.callee, depth + 1)}()`
  }
  return '…'
}

function className(member) {
  const cls = member.parent?.parent
  return cls?.id?.name ? `${cls.id.name}.` : ''
}

// nameOf qualifies an unnamed callback with the named function around it.
export function nameOf(fn) {
  const own = localName(fn)
  if (!own.endsWith('()') && own !== '(anonymous)') return own
  for (let n = fn.parent; n; n = n.parent) {
    if (/Function/.test(n.type)) return `${nameOf(n)}/${own}`
  }
  return own
}

function initCall(st) {
  const d = st.type === 'VariableDeclaration' ? st.declarations[0]?.init : st.type === 'ExpressionStatement' ? st.expression : null
  let e = d
  while (e && (e.type === 'AwaitExpression' || e.type === 'TSAsExpression')) e = e.argument ?? e.expression
  return e
}

// classify sorts one top-level statement of <script setup> into a section.
export function classify(st) {
  if (st.type === 'ImportDeclaration') return 'imports'
  if (/^TS(TypeAlias|Interface|Enum)Declaration$/.test(st.type) || st.type === 'ExportNamedDeclaration') return 'types'
  if (st.type === 'FunctionDeclaration') return 'functions'
  const e = initCall(st)
  if (e && /(Arrow)?Function(Expression)?$/.test(e.type)) return 'functions'
  if (e?.type !== 'CallExpression') return 'state'
  const name = calleeName(e)
  if (macros.test(name)) return 'props'
  if (name === 'defineExpose') return 'expose'
  if (lifecycle.test(name)) return 'lifecycle'
  if (name === 'computed') return 'computed'
  if (/^watch(Effect|PostEffect|SyncEffect)?$/.test(name)) return 'watchers'
  if (state.test(name)) return 'state'
  if (/^use[A-Z]/.test(name) || name === 'storeToRefs') return 'composables'
  return 'state'
}
