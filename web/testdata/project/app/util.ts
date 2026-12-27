export function doc(): number {
  return 1
}
export const handler = (x: unknown): string => {
  if (typeof x === 'string') { return x } else { return '' }
}
export class Foo {
  bar(a: number) { return a }
}
