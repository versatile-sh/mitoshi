import { describe, expect, it } from 'vite-plus/test'
import { namesNothing, oneByOne, partsOf } from '../../../testing/selectors'

const ours = import.meta.glob<string>(['./*.css', '../timeline.css'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const kit = import.meta.glob<string>('../../../ui/*.css', { query: '?raw', import: 'default', eager: true })

const selectorsOf = (sheets: Record<string, string>): string[] =>
  Object.values(sheets)
    .flatMap((css) => [...css.matchAll(/([^{};]+)\{/g)].flatMap((m) => oneByOne(m[1] ?? '')))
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

describe('a line that ends in an ellipsis', () => {
  const lines = Object.values(ours)
    .flatMap((css) => Array.from(css.matchAll(/([^{};]+)\{([^{}]*)\}/g)))
    .filter(([, , body = '']) => body.includes('text-overflow: ellipsis'))

  it('is found in both views', () => {
    expect(lines.length).toBeGreaterThan(3)
  })

  it('is cut at its side only, so that the tail of a g or a p stays also where the line is low', () => {
    expect(lines.filter(([, , body = '']) => !body.includes('overflow-x: clip')).map(([, s]) => s)).toEqual(
      [],
    )
  })
})

describe('the rules for a level of detail', () => {
  const levels = selectorsOf(ours).filter((s) =>
    /data-(?:row-)?detail/.test(partsOf(s).slice(0, -1).join(' ')),
  )

  it('are read here', () => {
    expect(levels.length).toBeGreaterThan(5)
  })

  it('name what they change: one for anything in a node restyles all the rows of a large matrix', () => {
    expect(levels.filter(namesNothing)).toEqual([])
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
