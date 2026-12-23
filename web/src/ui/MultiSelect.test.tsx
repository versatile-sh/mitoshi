import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PickPanel } from './sdk/MultiSelect'

const draw = (single: boolean, value: string[] = []): string =>
  renderToStaticMarkup(
    <PickPanel label="Branch" options={['main', 'dev']} value={value} onChange={() => {}} single={single} />,
  )

const checked = (out: string): string[] =>
  [...out.matchAll(/<[^>]*aria-selected="true"[^>]*>(.*?)<\/span>/g)].map(([, text]) =>
    (text ?? '').replaceAll(/<[^>]*>/g, ''),
  )

describe('the options of a filter', () => {
  it('offer Any in place of the shortcuts for many where only one can be on', () => {
    expect(draw(true)).toContain('>Any<')
    expect(draw(true)).not.toContain('Select shown')
    expect(draw(false)).toContain('Select shown')
    expect(draw(false)).not.toContain('>Any<')
  })

  it('check Any while nothing narrows the list, and else the one that does', () => {
    expect(checked(draw(true))).toEqual(['Any'])
    expect(checked(draw(true, ['dev']))).toEqual(['dev'])
    expect(checked(draw(false, ['main', 'dev']))).toEqual(['main', 'dev'])
  })
})
