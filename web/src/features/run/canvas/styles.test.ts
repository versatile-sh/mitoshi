import { describe, expect, it } from 'vite-plus/test'

const ours = import.meta.glob<string>(['./*.css', '../timeline.css'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const kit = import.meta.glob<string>('../../../ui/*.css', { query: '?raw', import: 'default', eager: true })

const COMMA = /,(?![^()]*\))/

const selectorsOf = (sheets: Record<string, string>): string[] =>
  Object.values(sheets)
    .flatMap((css) => [...css.matchAll(/([^{};]+)\{/g)].flatMap((m) => (m[1] ?? '').split(COMMA)))
    .map((s) => s.trim())
    .filter((s) => /^[.#:]/.test(s))

const namesIn = (selector: string): string[] =>
  [...selector.matchAll(/[.#]([a-z][\w-]*)/g)]
    .map((m) => m[1] ?? '')
    .filter((name) => !/^(?:is|has)-/.test(name))

describe('the styles of the canvas and of the timeline', () => {
  const shared = new Set(selectorsOf(kit).flatMap(namesIn))

  it('are read here together with those of the kit', () => {
    expect(selectorsOf(ours)).toContain('.strip-piece')
    expect(shared.has('note')).toBe(true)
  })

  it('never restyle a part of the kit for every page: each rule holds a name of its own', () => {
    const global = selectorsOf(ours).filter((s) => {
      const names = namesIn(s)
      return names.length > 0 && names.every((name) => shared.has(name))
    })
    expect(global).toEqual([])
  })
})
