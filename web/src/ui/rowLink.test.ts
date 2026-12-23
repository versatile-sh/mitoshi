import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import kit from './parts.css?raw'
import { followRows, READOUTS } from './rowLink'

class Part {
  parentElement: Part | null = null
  readonly within: Part[] = []
  readonly click = vi.fn()

  constructor(
    readonly is: readonly string[],
    readonly href = '',
  ) {}

  with(...parts: Part[]): this {
    for (const part of parts) part.parentElement = this
    this.within.push(...parts)
    return this
  }

  matches(selector: string): boolean {
    return selector.split(', ').some((s) => this.is.includes(s))
  }

  closest(selector: string): Part | null {
    return this.matches(selector) ? this : (this.parentElement?.closest(selector) ?? null)
  }

  querySelectorAll(selector: string): Part[] {
    return this.within.flatMap((p) => [...(p.matches(selector) ? [p] : []), ...p.querySelectorAll(selector)])
  }
}

class Anchor extends Part {}

const link = (href = '/r/acme/web'): Anchor => new Anchor(['a', '.row-link', '.route-link'], href)
const readout = (): Part => new Part(['[data-tip]'])
const row = (...parts: Part[]): Part => new Part(['tr']).with(...parts)

type Heard = (e: object) => void

let heard: Record<string, Heard> = {}
let open = vi.fn()
let selected = false

const press = (target: Part, more: { button?: number; ctrlKey?: boolean; defaultPrevented?: boolean } = {}) =>
  heard[more.button === 1 ? 'auxclick' : 'click']?.({
    target,
    button: 0,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    defaultPrevented: false,
    ...more,
  })

beforeEach(() => {
  heard = {}
  open = vi.fn()
  selected = false
  vi.stubGlobal('Element', Part)
  vi.stubGlobal('HTMLAnchorElement', Anchor)
  vi.stubGlobal('window', { open })
  vi.stubGlobal('location', { pathname: '/repos', search: '?range=7d' })
  vi.stubGlobal('getSelection', () => ({ isCollapsed: !selected }))
  vi.stubGlobal('document', {
    addEventListener: (type: string, hear: Heard) => (heard[type] = hear),
    removeEventListener: (type: string) => delete heard[type],
  })
})

afterEach(() => vi.unstubAllGlobals())

describe('a click on a readout', () => {
  beforeEach(() => void followRows())

  it('goes where its row goes, for each kind of readout and from a piece inside of it', () => {
    for (const kind of READOUTS) {
      const [to, bar] = [link(), new Part(['rect'])]
      row(to, new Part([kind]).with(bar))
      press(bar)
      expect(to.click).toHaveBeenCalledOnce()
    }
    expect(open).not.toHaveBeenCalled()
  })

  it('opens a new tab with a key held or with the middle button', () => {
    const [to, bars] = [link('/r/acme/web'), readout()]
    row(to, bars)
    press(bars, { ctrlKey: true })
    press(bars, { button: 1 })
    expect(open.mock.calls).toEqual([
      ['/r/acme/web?range=7d', '_blank', 'noopener'],
      ['/r/acme/web?range=7d', '_blank', 'noopener'],
    ])
    expect(to.click).not.toHaveBeenCalled()
  })

  it('leaves the address of another site as it is', () => {
    const [to, bars] = [new Anchor(['a', '.row-link'], 'https://github.com/acme/web'), readout()]
    row(to, bars)
    press(bars, { button: 1 })
    expect(open).toHaveBeenCalledWith('https://github.com/acme/web', '_blank', 'noopener')
  })

  it('follows the link of its own row, never that of a row inside of it', () => {
    const [inner, outer, head] = [link('/inner'), link('/outer'), readout()]
    const list = new Part(['li']).with(head, new Part(['li']).with(inner))
    press(head)
    list.with(outer)
    press(head)
    expect(outer.click).toHaveBeenCalledOnce()
    expect(inner.click).not.toHaveBeenCalled()
  })

  it('is left to what does something by itself', () => {
    const [to, icon] = [link(), readout()]
    row(to, new Part(['button']).with(icon))
    press(icon)
    expect(to.click).not.toHaveBeenCalled()
  })

  it('is left alone when it ends a selection, or when the page has used it', () => {
    const [to, bars] = [link(), readout()]
    row(to, bars)
    press(bars, { defaultPrevented: true })
    selected = true
    press(bars)
    expect(to.click).not.toHaveBeenCalled()
  })

  it('does nothing for a text beside the readouts, whose click reaches the link itself', () => {
    const [to, text] = [link(), new Part(['span'])]
    row(to, text)
    press(text)
    expect(to.click).not.toHaveBeenCalled()
  })
})

describe('followRows', () => {
  it('hears clicks until the page is taken down', () => {
    const stop = followRows()
    expect(Object.keys(heard)).toEqual(['click', 'auxclick'])
    stop()
    expect(heard).toEqual({})
  })
})

const files = import.meta.glob<string>('../**/*.tsx', { query: '?raw', import: 'default', eager: true })

describe('a readout in a row that is a link', () => {
  it('is lifted above the link by the kit, whatever its kind', () => {
    const lifted =
      /:where\((.+?)\):where\(:not\(\.row-link, :has\(\.row-link\)\)\) \{\s*position: relative;\s*z-index: var\(--z-float\);/
    expect(lifted.exec(kit)?.[1]?.split(', ')).toEqual([...READOUTS])
  })

  it('can be told by its attribute: who takes single handlers of a tooltip marks it, is an image or holds a button', () => {
    const picks = Object.entries(files).flatMap(([file, code]) =>
      [...code.matchAll(/\{\(\{ ([^}]*onPointerEnter[^}]*) \}\) =>[\s\S]{0,400}/g)]
        .filter(([shown, taken = '']) => !/data-tip|\.\.\./.test(taken) && !/role="img"|<Button/.test(shown))
        .map(() => file),
    )
    expect(picks).toEqual([])
  })
})
