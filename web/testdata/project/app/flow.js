// Rules the Go way, in semicolon-free JavaScript.

export function total(xs) {
  let n = 0
  for (const x of xs) {
    if (x < 0) {
      continue
    } else {
      n += x
    }
  }
  return n
}

export function checked(s) {
  if (s !== '') {
    console.log(s)
    console.log(s.length)
  } else {
    throw new Error('empty')
  }
  return s
}

/**
 * Formats a label for the header.
 * @param {string} s
 * @param {boolean} loud
 */
export function label(s, loud) {
  switch (loud) {
    case true:
      return s.toUpperCase()
    default:
      return s
  }
}

export function sized(n) {
  // n = n * 2
  return n
}

export function either(a, b, c) {
  if (a > 1 || b > 2) {
    if (c > 3 || a > 4) {
      return 1
    }
  }
  return 0
}

// stores/cart-store.ts
export const notes = 1

// read-only
export const mode = 'read'

// see user.name
export const who = 'user'

// fetchUsers()
export const users = []

// await approval
export const pending = true

// import { sum } from './util'
export const summed = 0

export function pickLabel(on) {
  // return on ? 'yes' : 'no'
  return String(on)
}
