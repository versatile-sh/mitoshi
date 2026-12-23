import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { textOf } from './textOf'
import { isCut, Tooltip, type TooltipProps } from './Tooltip'

type Box = { scrollWidth: number; clientWidth: number; scrollHeight?: number; clientHeight?: number }

const sized = (box: Box) => ({ scrollHeight: 20, clientHeight: 20, ...box })

const text = (box: Box) => ({ ...sized(box), matches: () => true, querySelector: () => null })

const button = (box: Box, inside: Box) => ({
  ...sized(box),
  matches: () => false,
  querySelector: () => sized(inside),
})

const around = (props: Omit<TooltipProps, 'children'>): string =>
  renderToStaticMarkup(<Tooltip {...props}>{(bind) => <span {...bind}>x</span>}</Tooltip>)

describe('isCut', () => {
  it('is true for a text wider than its place', () => {
    expect(isCut(text({ scrollWidth: 300, clientWidth: 120 }))).toBe(true)
    expect(isCut(text({ scrollWidth: 120, clientWidth: 120 }))).toBe(false)
  })

  it('is true for a text with more lines than its place may have', () => {
    const lines = { scrollWidth: 120, clientWidth: 120, clientHeight: 60 }
    expect(isCut(text({ ...lines, scrollHeight: 100 }))).toBe(true)
    expect(isCut(text({ ...lines, scrollHeight: 62 }))).toBe(false)
  })

  it('reads the text inside a button, which is never wider than itself', () => {
    const own = { scrollWidth: 140, clientWidth: 140 }
    expect(isCut(button(own, { scrollWidth: 300, clientWidth: 120 }))).toBe(true)
    expect(isCut(button(own, { scrollWidth: 90, clientWidth: 90 }))).toBe(false)
  })
})

describe('Tooltip', () => {
  it('adds nothing to the page but its words for assistive technology and the mark of a readout', () => {
    expect(around({ title: 'Remove from favourites', description: 'It goes to the end' })).toBe(
      '<span aria-description="Remove from favourites. It goes to the end" data-tip="">x</span>',
    )
  })

  it('says nothing more to assistive technology when it only repeats a text that was cut', () => {
    expect(around({ title: 'name', whenCut: true })).toBe('<span data-tip="">x</span>')
  })

  it('leaves its element as it is when it is off', () => {
    expect(around({ title: 'name', disabled: true })).toBe('<span>x</span>')
  })
})

describe('textOf', () => {
  it('writes the parts of a small piece of interface as one line', () => {
    const count = 3
    expect(
      textOf(
        <>
          <span>20 Dec, 14:03</span>
          <span>
            {count} runs, <b>last</b>
          </span>
        </>,
      ),
    ).toBe('20 Dec, 14:03 3 runs, last')
    expect(textOf(null)).toBe('')
  })
})
