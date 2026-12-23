import { describe, expect, it } from 'vite-plus/test'
import { job } from '../testViews'
import { namesNothing, oneByOne, partsOf } from '../../../testing/selectors'
import { faceOf } from './fold'
import { sizeOf } from './node'
import { HALF } from './words'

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

const px = (selector: string, name: string): number =>
  Number(new RegExp(`(?:^|\\s)${name}: (-?[\\d.]+)px;`).exec(bodyOf(selector))?.[1])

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

describe('a row of the timeline that is too low for its notes', () => {
  it('keeps no room for them, which would make the drawing higher than its rows', () => {
    expect(bodyOf('& .tl-notes')).toContain('display: none')
  })
})

describe('the wait in a box of the canvas', () => {
  it('gets shorter at its end where the box has no room for its cause', () => {
    expect(bodyOf('.is-long > .strip-word')).toContain('text-overflow: ellipsis')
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

describe('the parts of a single job', () => {
  const one = faceOf({ id: 'a', name: 'a', legs: [{ job: job({ id: 1 }), name: 'a' }] }, false)

  it('have about the same room between them and under them', () => {
    const [nameHigh, noteHigh, border] = [15.6, 19.4, 2]
    const lineHigh = px('.cv-world .cv-job > .strip', '--line-size')
    const head = px('.cv-head', 'block-size')
    const over = px('.cv-head', 'padding-block-start')
    const line = head + 2
    const note =
      line +
      lineHigh +
      2 +
      px('.cv-job > .cv-notes', 'margin-block-start') +
      (px('.cv-notes', 'block-size') - noteHigh) / 2
    const rooms = [
      line - (over + head + nameHigh) / 2,
      note - line - lineHigh,
      sizeOf(one, true).height - border - note - noteHigh,
      sizeOf(one, false).height - border - line - lineHigh,
    ]
    for (const room of rooms) {
      expect(room).toBeGreaterThan(6)
      expect(room).toBeLessThan(9.5)
    }
  })
})

describe('a word on the timeline', () => {
  it('stands in a line as high as the room that is kept free for it', () => {
    expect(px('.tl-word', 'line-height')).toBe(HALF * 2)
  })
})

describe('the mark of a state in the row of a matrix', () => {
  const column = /grid-template-columns:\s*(calc\(\d+px \* var\(--text\)\))/.exec(bodyOf('.cv-leg'))?.[1]

  it('has a column of its own', () => {
    expect(column).toBeDefined()
  })

  it('is as large as that column, which presses a larger one out of its square', () => {
    const mark = bodyOf('.cv-leg > .status-icon svg')
    expect(mark).toContain(`inline-size: ${column};`)
    expect(mark).toContain(`block-size: ${column};`)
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
