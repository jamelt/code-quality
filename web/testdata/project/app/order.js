// order.js: functions above and below their first caller.

export function main(items) {
  return items.map(format).filter(keep)
}

function format(item) {
  return label(item).trim()
}

function label(item) {
  return `${item.name}`
}

function keep(item) {
  return item.ok
}

function early(x) {
  return x + 1
}

export function late(x) {
  return early(x) * 2
}

const parse = (text) => text.split(',')
export const rows = parse('a,b')

export function useLoader() {
  const fetchAll = () => fetchOne(1)
  function fetchOne(id) {
    return id
  }
  function unused() {
    return fetchAll()
  }
  return { fetchAll, unused }
}

export function even(n) {
  return n === 0 ? true : odd(n - 1)
}

function odd(n) {
  return n === 0 ? false : even(n - 1)
}

export class Cart {
  total() {
    return this.sum() + this.tax()
  }

  tax() {
    return 1
  }

  sum() {
    return 2
  }
}

class Report {
  width() {
    return 3
  }

  render() {
    return this.width()
  }
}

export const report = new Report()
