import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PickPanel } from './sdk/MultiSelect'

const FEW = ['main', 'dev']
const MANY = [...FEW, ...Array.from({ length: 7 }, (_, i) => `fix/${i}`)]

const draw = (single: boolean, value: string[] = [], options: string[] = FEW): string =>
  renderToStaticMarkup(
    <PickPanel label="Branch" options={options} value={value} onChange={() => {}} single={single} />,
  )

const checked = (out: string): string[] =>
  [...out.matchAll(/<[^>]*aria-selected="true"[^>]*>(.*?)<\/span>/g)].map(([, text]) =>
    (text ?? '').replaceAll(/<[^>]*>/g, ''),
  )

describe('the options of a filter', () => {
  it('offer Any in place of the shortcuts for many where only one can be on', () => {
    expect(draw(true, [], MANY)).toContain('>Any<')
    expect(draw(true, [], MANY)).not.toContain('Select shown')
    expect(draw(false, [], MANY)).toContain('Select shown')
    expect(draw(false, [], MANY)).not.toContain('>Any<')
  })

  it('have a box to search them only when there are many, so that a phone opens no keyboard for a few', () => {
    expect(draw(false, [], MANY)).toContain('<input')
    expect(draw(false)).not.toContain('<input')
    expect(draw(false)).not.toContain('Select shown')
  })

  it('can all be taken off at once, also in a short list, as soon as one is on', () => {
    expect(draw(false)).not.toContain('>Clear<')
    expect(draw(false, ['dev'])).toContain('>Clear<')
  })

  it('check Any while nothing narrows the list, and else the one that does', () => {
    expect(checked(draw(true))).toEqual(['Any'])
    expect(checked(draw(true, ['dev']))).toEqual(['dev'])
    expect(checked(draw(false, ['main', 'dev']))).toEqual(['main', 'dev'])
  })
})
