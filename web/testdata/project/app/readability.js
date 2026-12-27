// ==== readability fixture ====

export function load(read) {
  try {
    return read()
  } catch (e) {}
  return null
}

export function each(items, use) {
  for (const it of items) {
    try {
      use(it)
    } catch {
      continue
    }
  }
}

export function quiet(p) {
  return p.catch(() => {})
}

export function ready(a, b, c, d, e) {
  if ((a && b) || (c && d) || e) {
    return 1
  } // end if
  return 0
}

export function pick(notReady) {
  if (!notReady) {
    return 'go'
  } else {
    return 'wait'
  }
}

// Author: someone
export class Big {
  one() {
    return 1
  }

  two() {
    return 2
  }

  three() {
    return 3
  }
}
