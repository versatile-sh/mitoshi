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

const bodyOf = (selector: string): string => {
  for (const css of Object.values(ours))
    for (const [, name = '', body = ''] of css.matchAll(/([^{};]+)\{([^{}]*)\}/g))
      if (name.trim() === selector) return body
  return ''
}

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

describe('what a zoom or a clock writes again and again', () => {
  it.each([
    ['the level beside the zoom tools', '.zoom-level'],
    ['the names of the moments on the axis', '.tl-ticks'],
    ['the rows with their height', '.tl-rows'],
    ['the time of a job that runs', '.tl-pick > em.is-counting'],
  ])('is out of the flow, where the boxes around it would lay out every row once more: %s', (_, selector) => {
    expect(bodyOf(selector)).toMatch(/position: absolute;/)
  })
})
